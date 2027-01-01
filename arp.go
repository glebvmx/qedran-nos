package main

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"
)

const (
	neighborLimit = 64
	retry         = time.Second
	attempts      = 3
	lifetime      = 5 * time.Second
)

type neighborKey struct {
	port int
	ip   netip.Addr
}

type neighbor struct {
	local   netip.Addr
	mac     net.HardwareAddr
	expires time.Time
	// One transit frame per unresolved neighbor, already advanced once.
	src, dst netip.Addr
	pending  []byte
	tries    int
	next     time.Time
}

func (r *router) showARP() string {
	var rows []string
	for k, n := range r.neighbors {
		state := n.mac.String()
		if n.pending != nil {
			state = "pending"
		}
		rows = append(rows, fmt.Sprintf("eth%d %s %s", k.port, k.ip, state))
	}
	slices.Sort(rows)
	return strings.Join(append(rows, fmt.Sprintf("%d neighbors", len(rows))), "\n")
}

// A more specific route can change the next hop of a queued packet.
// Address changes also retire bindings on the affected port and queued
// sources that may now be local, network or broadcast addresses.
func (r *router) invalidate(prefix netip.Prefix, port int) {
	for k, n := range r.neighbors {
		if k.port == port || prefix.Contains(n.dst) || port >= 0 && prefix.Contains(n.src) {
			r.retire(k)
		}
	}
}

func (r *router) arpSend(k neighborKey, local netip.Addr, reply net.HardwareAddr) error {
	body := append(slices.Clone(r.mac[k.port]), local.AsSlice()...)
	body = append(body, k.ip.AsSlice()...)
	body = append(body, reply...)
	frame, err := r.worker.call(1, body)
	if err != nil {
		return err
	}
	if len(frame) != 60 {
		return errors.New("invalid ARP output")
	}
	if r.send(k.port, frame) != nil {
		return rejected
	}
	return nil
}

func (r *router) resolve(k neighborKey, local, src, dst netip.Addr, frame []byte, now time.Time) error {
	if n := r.neighbors[k]; n != nil {
		if now.Before(n.expires) {
			if n.pending != nil {
				return rejected
			}
			return r.transmit(k.port, n.mac, frame)
		}
		r.retire(k)
	}
	count := 0
	for key := range r.neighbors {
		if key.port == k.port {
			count++
		}
	}
	if count >= neighborLimit {
		return rejected
	}
	if err := r.arpSend(k, local, nil); err != nil {
		return err
	}
	if r.neighbors == nil {
		r.neighbors = make(map[neighborKey]*neighbor)
	}
	r.neighbors[k] = &neighbor{local: local, src: src, dst: dst, pending: frame, tries: 1, next: now.Add(retry), expires: now.Add(attempts * retry)}
	return nil
}

func (r *router) retire(k neighborKey) {
	if r.neighbors[k].pending != nil {
		r.dropped++
	}
	delete(r.neighbors, k)
}

func (r *router) tick(now time.Time) error {
	for k, n := range r.neighbors {
		if !now.Before(n.expires) {
			r.retire(k)
			continue
		}
		if n.pending == nil || now.Before(n.next) || n.tries >= attempts {
			continue
		}
		if err := r.arpSend(k, n.local, nil); err != nil {
			if !errors.Is(err, rejected) {
				return err
			}
			r.retire(k)
			continue
		}
		n.tries++
		n.next = now.Add(retry)
	}
	return nil
}

func (r *router) arp(port int, frame []byte, now time.Time) error {
	body, err := r.worker.call(2, append(slices.Clone(r.mac[port]), frame...))
	if err != nil {
		return err
	}
	if len(body) != 28 {
		return errors.New("invalid ARP view")
	}
	spa, _ := netip.AddrFromSlice(body[14:18])
	tpa, _ := netip.AddrFromSlice(body[24:28])
	k := neighborKey{port, spa}
	if r.localIP(spa, port) {
		return rejected
	}
	sha := net.HardwareAddr(body[8:14])
	switch be.Uint16(body[6:8]) {
	case 1:
		// Answer on-link requests without learning from them.
		for _, c := range r.routes {
			if c.connected() && c.port == port && c.local == tpa && usable(c.prefix, spa) {
				return r.arpSend(k, tpa, sha)
			}
		}
	case 2:
		// The worker checks Ethernet source == SHA and destination == THA == local.
		n := r.neighbors[k]
		if n == nil || n.pending == nil || n.local != tpa || !now.Before(n.expires) {
			return rejected
		}
		data := n.pending
		*n = neighbor{local: tpa, mac: sha, expires: now.Add(lifetime)}
		return r.transmit(port, sha, data)
	}
	return rejected
}
