package main

import (
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
)

// Connected entries own their address. Gateway routes borrow that source
// address until they are withdrawn. Fixed routes require neither field.
type route struct {
	prefix         netip.Prefix
	port           int
	neighbor       net.HardwareAddr
	local, gateway netip.Addr
}

func (e route) connected() bool { return e.local.IsValid() && !e.gateway.IsValid() }

func (e route) String() string {
	if e.connected() {
		return fmt.Sprintf("%s eth%d connected src %s", e.prefix, e.port, e.local)
	}
	if e.gateway.IsValid() {
		return fmt.Sprintf("%s via %s eth%d", e.prefix, e.gateway, e.port)
	}
	return fmt.Sprintf("%s eth%d %s", e.prefix, e.port, e.neighbor)
}

func portIndex(name string) int { return slices.Index([]string{"eth0", "eth1"}, name) }

func host(ip netip.Addr) bool {
	if ip.Is4() {
		first := ip.As4()[0]
		return ip.IsGlobalUnicast() && first != 0 && first < 224
	}
	return ip.Is6() && !ip.Is4In6() && ip.Zone() == "" && (ip.IsGlobalUnicast() || ip.IsLinkLocalUnicast())
}

// A /31 has two usable endpoints. A /32 can only name this router.
func usable(p netip.Prefix, ip netip.Addr) bool {
	if !p.Contains(ip) || !host(ip) {
		return false
	}
	if !ip.Is4() || p.Bits() >= 31 {
		return true
	}
	a := ip.As4()
	mask := ^uint32(0) >> p.Bits()
	part := be.Uint32(a[:]) & mask
	return part != 0 && part != mask
}

func (r *router) localIP(ip netip.Addr, port int) bool {
	for _, e := range r.routes {
		if e.connected() && e.local == ip && (!ip.IsLinkLocalUnicast() || e.port == port) {
			return true
		}
	}
	return false
}

func (r *router) interfaces() string {
	var rows []string
	for i, m := range r.mac {
		row := fmt.Sprintf("eth%d %s", i, m)
		for _, e := range r.routes {
			if e.port == i && e.connected() {
				row += " " + netip.PrefixFrom(e.local, e.prefix.Bits()).String()
			}
		}
		rows = append(rows, row)
	}
	return strings.Join(rows, "\n")
}

func (r *router) configureAddress(action, name, cidr string) string {
	port := portIndex(name)
	if port < 0 {
		return "error port"
	}
	a, err := netip.ParsePrefix(cidr)
	if err != nil || a.Bits() == 0 || !usable(a, a.Addr()) || a.Addr().IsLinkLocalUnicast() && a.Bits() < 10 {
		return "error address"
	}
	ip, p := a.Addr(), a.Masked()
	if ip.Is6() && !ip.IsLinkLocalUnicast() && p.Contains(netip.MustParseAddr("fe80::")) {
		return "error address"
	}
	if action == "del" {
		i := slices.IndexFunc(r.routes, func(e route) bool { return e.connected() && e.port == port && e.local == ip && e.prefix == p })
		if i < 0 {
			return "no address"
		}
		for _, e := range r.routes {
			if e.gateway.IsValid() && e.port == port && e.local == ip {
				return "error address in use"
			}
		}
		r.routes = slices.Delete(r.routes, i, i+1)
		r.invalidate(p, port)
		return "deleted"
	}
	for _, e := range r.routes {
		if ip.Is6() && ip.IsLinkLocalUnicast() && e.port != port && e.connected() && e.local.IsLinkLocalUnicast() {
			continue
		}
		if e.prefix == p || e.connected() && e.prefix.Overlaps(p) {
			return "error overlapping network"
		}
	}
	if len(r.routes) >= maxRoutes {
		return "error table full"
	}
	r.routes = append(r.routes, route{prefix: p, port: port, local: ip})
	r.invalidate(p, port)
	return "added"
}

func (r *router) configureRoute(f []string) string {
	if f[0] == "route" {
		f = f[1:]
	}
	via := len(f) == 5 && f[0] == "add" && f[2] == "via"
	if !(len(f) == 2 && f[0] == "del" || len(f) == 4 && f[0] == "add" || via) {
		return "error command (try help)"
	}
	p, err := netip.ParsePrefix(f[1])
	if err != nil || p != p.Masked() || p.Addr().Is4In6() {
		return "error canonical prefix required"
	}
	i := slices.IndexFunc(r.routes, func(e route) bool { return e.prefix == p })
	if f[0] == "del" {
		if i < 0 {
			return "no route"
		}
		if r.routes[i].connected() {
			return "error connected route"
		}
		r.routes = slices.Delete(r.routes, i, i+1)
		r.invalidate(p, -1)
		return "deleted"
	}
	if i >= 0 {
		return "error duplicate prefix"
	}
	if len(r.routes) >= maxRoutes {
		return "error table full"
	}
	name := f[2]
	if via {
		name = f[4]
	}
	e := route{prefix: p, port: portIndex(name)}
	if e.port < 0 {
		return "error port"
	}
	if via {
		gw, err := netip.ParseAddr(f[3])
		if err != nil || gw.BitLen() != p.Addr().BitLen() || !host(gw) || r.localIP(gw, e.port) {
			return "error gateway"
		}
		for _, c := range r.routes {
			if c.connected() && c.port == e.port && usable(c.prefix, gw) && c.local.IsLinkLocalUnicast() == gw.IsLinkLocalUnicast() {
				e.local, e.gateway = c.local, gw
				break
			}
		}
		if !e.gateway.IsValid() {
			return "error off-link gateway"
		}
	} else {
		mac, err := net.ParseMAC(f[3])
		if err != nil || !r.peerMAC(mac) {
			return "error neighbor"
		}
		e.neighbor = mac
	}
	r.routes = append(r.routes, e)
	r.invalidate(p, -1)
	return "added"
}
