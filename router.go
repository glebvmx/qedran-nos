package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"slices"
	"strings"
)

const maxRoutes = 256

var be = binary.BigEndian
var rejected = errors.New("IP operation rejected")

// One owner serializes all exchanges with the pinned rattler-ip worker.
type worker struct {
	in  io.Writer
	out io.Reader
}

func (w worker) call(op byte, body []byte) ([]byte, error) {
	if len(body) > 8192 {
		return nil, errors.New("oversized request")
	}
	req := be.AppendUint32([]byte{op}, uint32(len(body)))
	req = append(req, body...)
	if n, err := w.in.Write(req); err != nil {
		return nil, err
	} else if n != len(req) {
		return nil, io.ErrShortWrite
	}
	var header [5]byte
	if _, err := io.ReadFull(w.out, header[:]); err != nil {
		return nil, err
	}
	size := be.Uint32(header[1:])
	if header[0] == 1 && size == 0 {
		return nil, rejected
	}
	if header[0] != 0 || size > 8192 {
		return nil, errors.New("invalid reply")
	}
	result := make([]byte, size)
	_, err := io.ReadFull(w.out, result)
	return result, err
}

type route struct {
	prefix   netip.Prefix
	port     int
	neighbor net.HardwareAddr
}
type router struct {
	worker        worker
	mac           [2]net.HardwareAddr
	routes        []route
	sent, dropped uint64
}

func address(a netip.Addr) []byte {
	tag := byte(6)
	if a.Is4() {
		tag = 4
	}
	return append([]byte{tag}, a.AsSlice()...)
}
func (r *router) lookup(ip netip.Addr) (int, error) {
	query := address(ip)
	for _, e := range r.routes {
		query = append(query, address(e.prefix.Addr())...)
		query = append(query, byte(e.prefix.Bits()))
	}
	data, err := r.worker.call(9, query)
	if err != nil {
		return -1, err
	}
	if len(data) != 4 {
		return -1, errors.New("invalid LPM reply")
	}
	index := be.Uint32(data)
	if index == 0xffffffff {
		return -1, nil
	}
	if index >= uint32(len(r.routes)) {
		return -1, errors.New("invalid LPM index")
	}
	return int(index), nil
}
func validMAC(a net.HardwareAddr) bool {
	return len(a) == 6 && a[0]&1 == 0 && !bytes.Equal(a, make([]byte, 6))
}
func (e route) String() string {
	return fmt.Sprintf("%s eth%d %s", e.prefix, e.port, e.neighbor)
}
func (r *router) command(line string) (string, error) {
	f := strings.Fields(line)
	switch strings.Join(f, " ") {
	case "show ports":
		return fmt.Sprintf("eth0 %s\neth1 %s", r.mac[0], r.mac[1]), nil
	case "show stats":
		return fmt.Sprintf("forwarded=%d dropped=%d", r.sent, r.dropped), nil
	case "show routes":
		rows := []string{}
		for _, e := range r.routes {
			rows = append(rows, e.String())
		}
		return strings.Join(append(rows, fmt.Sprintf("%d routes", len(rows))), "\n"), nil
	case "help":
		return "show ports | show routes | show stats | lookup IP | add PREFIX eth0|eth1 MAC | del PREFIX | poweroff", nil
	}
	if len(f) == 2 && f[0] == "lookup" {
		a, err := netip.ParseAddr(f[1])
		if err != nil || a.Zone() != "" {
			return "error address", nil
		}
		i, err := r.lookup(a)
		if err != nil {
			return "", err
		}
		if i < 0 {
			return "no route", nil
		}
		return r.routes[i].String(), nil
	}
	if !(len(f) == 2 && f[0] == "del" || len(f) == 4 && f[0] == "add") {
		return "error command (try help)", nil
	}
	p, err := netip.ParsePrefix(f[1])
	if err != nil || p != p.Masked() {
		return "error canonical prefix required", nil
	}
	i := slices.IndexFunc(r.routes, func(e route) bool { return e.prefix == p })
	if f[0] == "del" {
		if i < 0 {
			return "no route", nil
		}
		r.routes = slices.Delete(r.routes, i, i+1)
		return "deleted", nil
	}
	if i >= 0 {
		return "error duplicate prefix", nil
	}
	if len(r.routes) >= maxRoutes {
		return "error table full", nil
	}
	port := slices.Index([]string{"eth0", "eth1"}, f[2])
	if port < 0 {
		return "error port", nil
	}
	mac, err := net.ParseMAC(f[3])
	if err != nil || !validMAC(mac) || bytes.Equal(mac, r.mac[0]) || bytes.Equal(mac, r.mac[1]) {
		return "error neighbor", nil
	}
	r.routes = append(r.routes, route{p, port, mac})
	return "added", nil
}

// Trim minimum Ethernet padding before the Rattler parser checks the exact IP length.
// The lab accepts only untagged unicast and plain IPv4/IPv6 headers.
func datagram(frame []byte) []byte {
	if len(frame) < 34 || len(frame) > 1514 {
		return nil
	}
	ip := frame[14:]
	var size int
	switch be.Uint16(frame[12:14]) {
	case 0x0800:
		if ip[0] != 0x45 || be.Uint16(ip[6:8])&0xbfff != 0 {
			return nil
		}
		size = int(be.Uint16(ip[2:4]))
		if size < 20 {
			return nil
		}
	case 0x86dd:
		if len(ip) < 40 || ip[0]>>4 != 6 {
			return nil
		}
		switch ip[6] {
		case 0, 43, 44, 50, 51, 60, 135, 139, 140:
			return nil
		}
		size = 40 + int(be.Uint16(ip[4:6]))
	default:
		return nil
	}
	if size > len(ip) || size < len(ip) && len(frame) != 60 {
		return nil
	}
	return ip[:size]
}
func (r *router) forward(ingress int, frame []byte) (int, []byte, error) {
	ip := datagram(frame)
	if ip == nil || !bytes.Equal(frame[:6], r.mac[ingress]) || !validMAC(frame[6:12]) {
		return -1, nil, nil
	}
	view, err := r.worker.call(14, ip)
	if err != nil {
		return -1, nil, err
	}
	tag, n := byte(4), 4
	if ip[0]>>4 == 6 {
		tag, n = 6, 16
	}
	offset := 2*(n+1) + 3
	if len(view) != offset+len(ip) || view[0] != tag || view[n+1] != tag || !bytes.Equal(view[offset:], ip) {
		return -1, nil, errors.New("invalid IP view")
	}
	src, _ := netip.AddrFromSlice(view[1 : 1+n])
	dst, _ := netip.AddrFromSlice(view[n+2 : 2*n+2])
	if !src.IsGlobalUnicast() || !dst.IsGlobalUnicast() || src.Is4In6() || dst.Is4In6() {
		return -1, nil, nil
	}
	index, err := r.lookup(dst)
	if err != nil || index < 0 {
		return -1, nil, err
	}
	e := r.routes[index]
	if e.port == ingress {
		return -1, nil, nil
	}
	next, err := r.worker.call(15, ip)
	if err != nil {
		return -1, nil, err
	}
	if len(next) != len(ip) {
		return -1, nil, errors.New("invalid hop reply")
	}
	out := make([]byte, 14+len(next))
	copy(out, e.neighbor)
	copy(out[6:], r.mac[e.port])
	copy(out[12:14], frame[12:14])
	copy(out[14:], next)
	return e.port, out, nil
}
