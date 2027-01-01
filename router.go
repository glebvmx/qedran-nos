package main

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"time"
)

const maxRoutes = 256

var be = binary.BigEndian
var rejected = errors.New("packet operation rejected")

// One owner serializes all exchanges with the pinned packet worker.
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

//go:embed VERSION
var version string

//go:embed replay/inputs.sha256
var modules string

//go:embed lab/inputs.sha256
var inputs string

type router struct {
	worker        worker
	mac           [2]net.HardwareAddr
	routes        []route
	neighbors     map[neighborKey]*neighbor
	send          func(int, []byte) error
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
func (r *router) peerMAC(m net.HardwareAddr) bool {
	return validMAC(m) && !bytes.Equal(m, r.mac[0]) && !bytes.Equal(m, r.mac[1])
}

func (r *router) command(line string) (string, error) {
	f := strings.Fields(line)
	switch strings.Join(f, " ") {
	case "show version":
		return "Rattler NOS " + strings.TrimSpace(version), nil
	case "show modules":
		var rows []string
		for _, line := range strings.Split(modules+inputs, "\n") {
			if strings.Contains(line, "  rattler_ip-") || strings.Contains(line, "  rattler-switch-") || strings.Contains(line, "  rattler-arp-") || strings.HasSuffix(line, "  packet-engine") {
				rows = append(rows, line)
			}
		}
		return strings.Join(rows, "\n"), nil
	case "show interfaces":
		return r.interfaces(), nil
	case "show arp", "show neighbors":
		return r.showARP(), nil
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
		return "show ports|interfaces|routes|arp|neighbors|stats|version|modules | address add|del PORT CIDR | route add PREFIX via IP PORT | add PREFIX PORT MAC | del PREFIX | lookup IP | poweroff", nil
	}
	if len(f) == 2 && f[0] == "lookup" {
		a, err := netip.ParseAddr(f[1])
		if err == nil && a.Is6() && a.IsLinkLocalUnicast() {
			port := portIndex(a.Zone())
			if port < 0 {
				return "error link-local scope", nil
			}
			for _, e := range r.routes {
				if e.connected() && e.port == port && e.prefix.Contains(a.WithZone("")) {
					return e.String(), nil
				}
			}
			return "no route", nil
		}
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
	if len(f) == 4 && f[0] == "address" && (f[1] == "add" || f[1] == "del") {
		return r.configureAddress(f[1], f[2], f[3]), nil
	}
	if len(f) > 0 {
		return r.configureRoute(f), nil
	}
	return "error command (try help)", nil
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

// All ingress, timers and CLI changes run on one goroutine.
func (r *router) receive(ingress int, frame []byte, now time.Time) error {
	if len(frame) < 14 || !r.peerMAC(frame[6:12]) {
		return rejected
	}
	if be.Uint16(frame[12:14]) == 0x0806 {
		return r.arp(ingress, frame, now)
	}
	ip := datagram(frame)
	if ip == nil || !bytes.Equal(frame[:6], r.mac[ingress]) {
		return rejected
	}
	next, err := r.worker.call(15, ip)
	if err != nil {
		return err
	}
	if len(next) != len(ip) {
		return errors.New("invalid hop reply")
	}
	start, width := 12, 4
	if ip[0]>>4 == 6 {
		start, width = 8, 16
	}
	src, _ := netip.AddrFromSlice(ip[start : start+width])
	dst, _ := netip.AddrFromSlice(ip[start+width : start+2*width])
	if !host(src) || !host(dst) || src.IsLinkLocalUnicast() || dst.IsLinkLocalUnicast() || r.localIP(src, ingress) || r.localIP(dst, ingress) {
		return rejected
	}
	for _, c := range r.routes {
		if !c.connected() {
			continue
		}
		if c.prefix.Contains(dst) && !usable(c.prefix, dst) || c.prefix.Contains(src) && !usable(c.prefix, src) {
			return rejected
		}
	}
	index, err := r.lookup(dst)
	if err != nil {
		return err
	}
	if index < 0 {
		return rejected
	}
	e := r.routes[index]
	if e.port == ingress {
		return rejected
	}
	out := make([]byte, 14+len(next))
	copy(out[6:], r.mac[e.port])
	copy(out[12:14], frame[12:14])
	copy(out[14:], next)
	if e.neighbor != nil {
		return r.transmit(e.port, e.neighbor, out)
	}
	if !dst.Is4() {
		return rejected
	} // NDP is a separate milestone.
	peer := e.gateway
	if e.connected() {
		peer = dst
	}
	return r.resolve(neighborKey{e.port, peer}, e.local, src, dst, out, now)
}

func (r *router) transmit(port int, mac net.HardwareAddr, frame []byte) error {
	copy(frame, mac)
	if r.send(port, frame) != nil {
		return rejected
	}
	r.sent++
	return nil
}
