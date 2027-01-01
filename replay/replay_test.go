package replay

import (
	"bytes"
	"context"
	"encoding/binary"
	"net/netip"
	"os"
	"os/exec"
	"testing"
	"time"
)

const (
	data byte = iota + 1
	reply
	withdraw
	tick
)

const (
	ignored byte = iota
	requested
	forwarded
	cancelled
	waiting
	timedOut
)

var be = binary.BigEndian

func mac(id byte) []byte { return []byte{2, 0, 0, 0, 0, id} }

func wire(dst, src []byte, protocol uint16, payload []byte) []byte {
	frame := append(append([]byte{}, dst...), src...)
	return append(be.AppendUint16(frame, protocol), payload...)
}

// Construct the Ethernet and ARP headers independently of the Rattler codecs.
func arpFrame(response bool, peer byte) []byte {
	local, remote := netip.MustParseAddr("198.51.100.1"), netip.MustParseAddr("198.51.100.2")
	op := byte(1)
	src, dst, target := mac(2), bytes.Repeat([]byte{255}, 6), make([]byte, 6)
	if response {
		op, src, dst, target = 2, mac(peer), mac(2), mac(2)
		local, remote = remote, local
	}
	body := []byte{0, 1, 8, 0, 6, 4, 0, op}
	body = append(body, src...)
	body = append(body, local.AsSlice()...)
	body = append(body, target...)
	body = append(body, remote.AsSlice()...)
	return wire(dst, src, 0x0806, append(body, make([]byte, 18)...))
}

// Build both input and expected output from scratch, including a full checksum.
func frame(ttl, dst, peer byte) []byte {
	ip := []byte{0x45, 0, 0, 46, 1, 2, 0x40, 0, ttl, 253, 0, 0, 192, 0, 2, 9, 203, 0, dst, 7}
	var sum uint32
	for i := 0; i < 20; i += 2 {
		sum += uint32(be.Uint16(ip[i:]))
	}
	for sum > 65535 {
		sum = sum&65535 + sum>>16
	}
	be.PutUint16(ip[10:], ^uint16(sum))
	ip = append(ip, []byte("abcdefghijklmnopqrstuvwxyz")...)
	if peer == 0 {
		return wire(mac(1), mac(9), 0x0800, ip)
	}
	return wire(mac(peer), mac(2), 0x0800, ip)
}

type event struct {
	ms     uint32
	op     byte
	input  []byte
	result byte
	output []byte
}

func record(stream []byte, kind byte, body []byte) []byte {
	return append(be.AppendUint16(append(stream, kind), uint16(len(body))), body...)
}

func trace(t *testing.T, events ...event) {
	t.Helper()
	checkTrace(t, 0, events...)
}

func checkTrace(t *testing.T, exit int, events ...event) {
	t.Helper()
	var in, want []byte
	for _, e := range events {
		in = be.AppendUint32(append(in, e.op), e.ms)
		in = append(be.AppendUint16(in, uint16(len(e.input))), e.input...)
		want = record(want, e.result, e.output)
	}
	path := os.Getenv("NOS_REPLAY")
	if path == "" {
		t.Skip("use replay/check on the isolated stand for the Rattler comparison")
	}
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	cmd := exec.CommandContext(ctx, path)
	cmd.Stdin = bytes.NewReader(in)
	cmd.Stderr = os.Stderr
	got, err := cmd.Output()
	if err != nil && cmd.ProcessState == nil {
		t.Fatal(err)
	}
	if code := cmd.ProcessState.ExitCode(); code != exit {
		t.Fatalf("got exit %d (%v), want %d", code, err, exit)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("trace mismatch\n got %x\nwant %x", got, want)
	}
}

func TestResolution(t *testing.T) {
	ask := arpFrame(false, 0)
	trace(t,
		event{0, data, frame(64, 113, 0), requested, ask},
		event{1, data, frame(16, 113, 0), ignored, nil},
		event{2, reply, arpFrame(true, 7), forwarded, frame(63, 113, 7)},
		event{3, reply, arpFrame(true, 8), ignored, nil},
		event{5001, data, frame(7, 113, 0), forwarded, frame(6, 113, 7)},
		event{5002, data, frame(2, 113, 0), requested, ask},
		event{5003, reply, arpFrame(true, 8), forwarded, frame(1, 113, 8)},
		event{5004, tick, nil, ignored, nil},
	)
}

func TestWithdrawal(t *testing.T) {
	trace(t,
		event{0, data, frame(64, 113, 0), requested, arpFrame(false, 0)},
		event{1, withdraw, nil, cancelled, nil},
		event{2, withdraw, nil, ignored, nil},
		event{3, reply, arpFrame(true, 7), ignored, nil},
		event{1000, tick, nil, ignored, nil},
		event{1001, data, frame(64, 113, 0), ignored, nil},
	)
}

func TestTimeout(t *testing.T) {
	ask := arpFrame(false, 0)
	trace(t,
		event{0, data, frame(64, 113, 0), requested, ask},
		event{999, tick, nil, waiting, nil},
		event{1000, tick, nil, requested, ask},
		event{2000, tick, nil, requested, ask},
		event{3000, tick, nil, timedOut, nil},
		event{3001, reply, arpFrame(true, 7), ignored, nil},
		event{3002, tick, nil, ignored, nil},
		event{3003, data, frame(8, 113, 0), requested, ask},
		event{3004, reply, arpFrame(true, 8), forwarded, frame(7, 113, 8)},
	)
}

func TestReject(t *testing.T) {
	badChecksum := frame(64, 113, 0)
	badChecksum[24] ^= 1
	tagged := wire(mac(1), mac(9), 0x8100, append([]byte{0, 0}, frame(64, 113, 0)[12:]...))
	foreign := arpFrame(true, 8)
	foreign[31]++
	spoof := arpFrame(true, 8)
	spoof[11]++
	trace(t,
		event{0, data, badChecksum, ignored, nil},
		event{0, data, frame(1, 113, 0), ignored, nil},
		event{0, data, frame(64, 114, 0), ignored, nil},
		event{0, data, tagged, ignored, nil},
		event{0, data, []byte{1}, ignored, nil},
		event{1, data, frame(64, 113, 0), requested, arpFrame(false, 0)},
		event{2, reply, foreign, ignored, nil},
		event{3, reply, spoof, ignored, nil},
		event{4, reply, arpFrame(true, 7), forwarded, frame(63, 113, 7)},
	)
}

func TestIncompleteTrace(t *testing.T) {
	checkTrace(t, 4, event{0, data, frame(64, 113, 0), requested, arpFrame(false, 0)})
}
