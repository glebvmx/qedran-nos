package main

import (
	"bytes"
	"errors"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func cli(t *testing.T, r *router, cmd, want string) {
	t.Helper()
	got, err := r.command(cmd)
	if err != nil || !strings.Contains(got, want) {
		t.Fatalf("%s: got %q, %v want %q", cmd, got, err, want)
	}
}

func TestAddresses(t *testing.T) {
	r := new(router)
	for _, tc := range [][2]string{
		{"address add eth0 192.0.2.0/24", "error address"},
		{"address add eth0 192.0.2.255/24", "error address"},
		{"address add eth0 224.0.0.1/24", "error address"},
		{"address add eth0 ::ffff:192.0.2.1/120", "error address"},
		{"address add eth0 192.0.2.1/24", "added"},
		{"address add eth1 192.0.2.130/25", "error overlapping"},
		{"address add eth1 198.51.100.1/31", "added"},
		{"show interfaces", "198.51.100.1/31"},
		{"show routes", "198.51.100.0/31 eth1 connected src 198.51.100.1"},
		{"route add ::/0 via 192.0.2.2 eth0", "error gateway"},
		{"route add 0.0.0.0/0 via 192.0.2.1 eth0", "error gateway"},
		{"route add 0.0.0.0/0 via 192.0.2.255 eth0", "error off-link"},
		{"route add 0.0.0.0/0 via 192.0.2.2 eth1", "error off-link"},
		{"route add 0.0.0.0/0 via 198.51.100.0 eth1", "added"},
		{"del 198.51.100.0/31", "error connected route"},
		{"address del eth1 198.51.100.1/31", "error address in use"},
		{"route del 0.0.0.0/0", "deleted"},
		{"address del eth1 198.51.100.1/31", "deleted"},
		{"address add eth0 fe80::1/64", "added"},
		{"address add eth1 fe80::1/64", "added"},
		{"lookup fe80::2", "error link-local scope"},
		{"lookup fe80::2%eth1", "eth1 connected"},
		{"route add ::/0 via fe80::2 eth1", "added"},
		{"address del eth0 fe80::1/64", "deleted"},
		{"address del eth1 fe80::1/64", "error address in use"},
		{"show routes", "::/0 via fe80::2 eth1"},
	} {
		cli(t, r, tc[0], tc[1])
	}
}

func engine(t *testing.T) *router {
	t.Helper()
	path := os.Getenv("NOS_ENGINE")
	if path == "" {
		t.Skip("set NOS_ENGINE to the verified guest worker")
	}
	cmd := exec.Command(path)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		in.Close()
		if err := cmd.Wait(); err != nil {
			t.Error(err)
		}
	})
	r := &router{worker: worker{in, out}, mac: [2]net.HardwareAddr{{2, 0, 0, 0, 0, 1}, {2, 0, 0, 0, 0, 2}}}
	cli(t, r, "address add eth0 192.0.2.1/24", "added")
	cli(t, r, "address add eth1 198.51.100.1/24", "added")
	cli(t, r, "route add 203.0.113.0/24 via 198.51.100.2 eth1", "added")
	return r
}

// Independent exact Ethernet fixtures with a short IPv4 datagram.
func transit(dst byte, hops byte) []byte {
	b := []byte{2, 0, 0, 0, 0, 1, 2, 0, 0, 0, 0, 17, 8, 0, 69, 0, 0, 20, 0, 0, 0, 0, hops, 253, 0, 0, 192, 0, 2, 5, 203, 0, 113, dst}
	var sum uint32
	for i := 14; i < len(b); i += 2 {
		sum += uint32(be.Uint16(b[i:]))
	}
	for sum>>16 != 0 {
		sum = sum>>16 + sum&65535
	}
	be.PutUint16(b[24:], ^uint16(sum))
	return b
}
func arpReply() []byte {
	b := make([]byte, 60)
	copy(b, []byte{2, 0, 0, 0, 0, 2, 2, 0, 0, 0, 0, 18, 8, 6, 0, 1, 8, 0, 6, 4, 0, 2,
		2, 0, 0, 0, 0, 18, 198, 51, 100, 2, 2, 0, 0, 0, 0, 2, 198, 51, 100, 1})
	return b
}

func TestGateway(t *testing.T) {
	r := engine(t)
	now := time.Unix(100, 0)
	var sent [][]byte
	r.send = func(port int, b []byte) error {
		if port != 1 {
			t.Fatal(port)
		}
		sent = append(sent, bytes.Clone(b))
		return nil
	}
	rx := func(port int, b []byte, want error) {
		t.Helper()
		if err := r.receive(port, b, now); !errors.Is(err, want) {
			t.Fatalf("got %v want %v for %x", err, want, b)
		}
	}
	rx(1, arpReply(), rejected)
	rx(0, transit(9, 1), rejected)
	bad := transit(9, 64)
	bad[24] ^= 1
	rx(0, bad, rejected)
	rx(0, transit(9, 64), nil)
	rx(0, transit(10, 64), rejected)
	cli(t, r, "show arp", "eth1 198.51.100.2 pending")
	rx(0, arpReply(), rejected)
	for _, i := range []int{0, 6, 12, 14, 18, 21, 22, 31, 37, 41} {
		b := arpReply()
		b[i] ^= 4
		rx(1, b, rejected)
	}
	if len(sent) != 1 || len(sent[0]) != 60 || !bytes.Equal(sent[0][38:42], []byte{198, 51, 100, 2}) {
		t.Fatal(sent)
	}
	rx(1, arpReply(), nil)
	rx(1, arpReply(), rejected)
	rx(0, transit(10, 64), nil)
	if len(sent) != 3 || r.sent != 2 {
		t.Fatal(sent)
	}
	for i, dst := range []byte{9, 10} {
		want := transit(dst, 63)
		want[5], want[11] = 18, 2
		if !bytes.Equal(sent[i+1], want) {
			t.Fatalf("got %x want %x", sent[i+1], want)
		}
	}
	now = now.Add(lifetime)
	rx(0, transit(11, 64), nil)
	if len(sent) != 4 || !bytes.Equal(sent[3], sent[0]) {
		t.Fatal("stale cache")
	}
	cli(t, r, "route add 203.0.113.11/32 via 198.51.100.3 eth1", "added")
	rx(1, arpReply(), rejected)
	rx(0, transit(12, 64), nil)
	cli(t, r, "del 203.0.113.0/24", "deleted")
	rx(1, arpReply(), rejected)
	if len(sent) != 5 || r.sent != 2 || r.dropped != 2 {
		t.Fatal("withdrawal")
	}
}

func TestRetryAndCapacity(t *testing.T) {
	r := engine(t)
	base := time.Unix(10, 0)
	requests := 0
	r.send = func(port int, b []byte) error { requests++; return nil }
	for i := 0; i <= neighborLimit; i++ {
		peer := netip.AddrFrom4([4]byte{198, 51, 100, byte(i + 2)})
		err := r.resolve(neighborKey{1, peer}, netip.MustParseAddr("198.51.100.1"), netip.MustParseAddr("192.0.2.5"), peer, transit(9, 63), base)
		if i < neighborLimit && err != nil || i == neighborLimit && err != rejected {
			t.Fatal(i, err)
		}
	}
	for i, want := range []int{1, 1, 2, 2, 3, 3, 3} {
		if err := r.tick(base.Add(time.Duration(i) * retry / 2)); err != nil || requests != want*neighborLimit {
			t.Fatal(i, err, requests)
		}
	}
	if r.dropped != neighborLimit || len(r.neighbors) != 0 {
		t.Fatal("timeout")
	}
}

func TestOnLinkWithdrawal(t *testing.T) {
	r := engine(t)
	now := time.Unix(12, 0)
	var sent [][]byte
	r.send = func(_ int, b []byte) error { sent = append(sent, b); return nil }
	cli(t, r, "del 203.0.113.0/24", "deleted")
	cli(t, r, "address add eth1 203.0.113.1/24", "added")
	for _, ip := range []byte{0, 1, 255} {
		if err := r.receive(0, transit(ip, 64), now); err != rejected {
			t.Fatal(ip, err)
		}
	}
	for _, ip := range []byte{2, 3} {
		if err := r.receive(0, transit(ip, 64), now); err != nil {
			t.Fatal(ip, err)
		}
	}
	if len(sent) != 2 || sent[0][41] != 2 || sent[1][41] != 3 {
		t.Fatal(sent)
	}
	cli(t, r, "address del eth1 203.0.113.1/24", "deleted")
	cli(t, r, "address add eth1 203.0.113.1/24", "added")
	rep := arpReply()
	for _, i := range []int{28, 38} {
		copy(rep[i:], []byte{203, 0, 113})
	}
	if err := r.receive(1, rep, now); err != rejected || r.dropped != 2 || len(r.neighbors) != 0 || len(sent) != 2 {
		t.Fatal("stale ARP on replaced address", err)
	}
}

func TestPendingSourceBecomesLocal(t *testing.T) {
	r := engine(t)
	now := time.Unix(30, 0)
	sends := 0
	r.send = func(_ int, _ []byte) error { sends++; return nil }
	cli(t, r, "address del eth0 192.0.2.1/24", "deleted")
	if err := r.receive(0, transit(9, 64), now); err != nil {
		t.Fatal(err)
	}
	cli(t, r, "address add eth0 192.0.2.5/24", "added")
	if len(r.neighbors) != 0 || r.dropped != 1 {
		t.Fatal("pending source became local")
	}
	if err := r.receive(1, arpReply(), now); err != rejected || sends != 1 {
		t.Fatal("stale send", err)
	}
	if err := r.receive(0, transit(9, 64), now); err != rejected {
		t.Fatal("local source", err)
	}
}
