package main

import (
	"bytes"
	"errors"
	"net"
	"net/netip"
	"testing"
)

func TestCLI(t *testing.T) {
	r := router{}
	for _, v := range [][2]string{
		{"add 192.0.2.1/24 eth0 02:00:00:00:00:01", "error canonical prefix required"},
		{"add ::/0 eth2 02:00:00:00:00:01", "error port"},
		{"add ::/0 eth0 ff:ff:ff:ff:ff:ff", "error neighbor"},
		{"add ::/0 eth0 02:00:00:00:00:01", "added"},
		{"add ::/0 eth1 02:00:00:00:00:02", "error duplicate prefix"},
		{"del ::/0", "deleted"}, {"del ::/0", "no route"}, {"show routes", "0 routes"},
	} {
		if got, err := r.command(v[0]); got != v[1] || err != nil {
			t.Fatalf("%s got %q %v", v[0], got, err)
		}
	}
}
func TestAbsentOrInvalidWorker(t *testing.T) {
	for _, reply := range [][]byte{nil, {1, 0, 0, 0, 0}, {0, 0, 0, 0, 4, 0, 0, 0, 7}, {0, 0, 0, 0, 5, 0}, {0, 255, 0, 0, 0}} {
		r := router{worker: worker{new(bytes.Buffer), bytes.NewReader(reply)}}
		i, err := r.lookup(netip.MustParseAddr("192.0.2.1"))
		if err == nil || i != -1 {
			t.Fatal("invalid reply accepted")
		}
		if len(reply) > 0 && reply[0] == 1 && !errors.Is(err, rejected) {
			t.Fatal(err)
		}
	}
}
func TestFraming(t *testing.T) {
	f := make([]byte, 60)
	copy(f, net.HardwareAddr{2, 0, 0, 0, 0, 1})
	f[12] = 8
	f[14] = 0x45
	f[17] = 20
	if len(datagram(f)) != 20 {
		t.Fatal("Ethernet padding")
	}
	for i := 0; i < len(f); i++ {
		if datagram(f[:i]) != nil && i != 34 {
			t.Fatal(i)
		}
	}
	for _, m := range []int{1, 32, 128} {
		f[20] = byte(m)
		if datagram(f) != nil {
			t.Fatal("fragment or reserved bit")
		}
	}
}
