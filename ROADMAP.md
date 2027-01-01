# Rattler NOS roadmap

[Current lab](README.md) · [Handoff](HANDOFF.md) · [Guest kernel](kernel/README.md)

## 0.1.0 · Verified baseline

- [x] Boot a diskless Linux guest under QEMU TCG with two isolated e1000 ports.
- [x] Set static IPv4 and IPv6 routes with explicit next-hop MACs. Verify longest prefix, withdrawal, eight exact frames and seven drops in the [lab test](lab/test.py).

Only the IP worker is integrated. The tests use opaque transport payloads. The [baseline record](https://github.com/glebvmx/rattler-nos/pull/1) covers the lab, including its proof boundaries.

## 0.2.0 · Static dual-stack router

The operator controls connected networks and static routes. ARP and NDP resolve the chosen next hop. Neither protocol can install a route. No BGP, OSPF, BFD, learned default routes or local TCP/UDP sockets in this image.

| Component | Intended input | Acceptance |
| --- | --- | --- |
| Ethernet | [Switch 0.1.11](https://github.com/glebvmx/rattler-switch/tree/v0.1.11/ethernet) | Use only the Ethernet II codec. Reject tags, including stripped tags reported through AF_PACKET. |
| IP | [IP 0.6.5](https://github.com/glebvmx/rattler-ip/tree/v0.6.5) | Preserve family-aware LPM and exact hop updates. Validate the original IPv4 checksum before deciding on an error. |
| IPv4 neighbors | [ARP 1.4.0](https://github.com/glebvmx/rattler-arp/blob/v1.4.0/API.md) | A cold miss sends a request, a valid reply releases queued data once, and expiry requires new resolution. |
| Control messages | [ICMP roadmap](https://github.com/glebvmx/rattler-icmp/blob/main/ROADMAP.md) | Echo in both families, unreachable, expiry, MTU errors, suppression and rate limits. |
| IPv6 neighbors | [NDP roadmap](https://github.com/glebvmx/rattler-ndp/blob/main/ROADMAP.md) | Test NS/NA, link-local scope, multicast mapping, duplicate addresses and neighbor reachability. |
| Guest | [Minimal Linux](kernel/README.md) | Boot the same kernel and initramfs under KVM and TCG. Record results separately. |

### Integration sequence

1. [x] Build a standalone Bazel consumer from pinned archives. Link the protocol libraries into one Rattler packet engine. Keep the Go adapter responsible for CLI, packet I/O, timers and bounded buffers. Expose actual linked versions and digests through `show modules`.
2. [x] Add interface addresses, connected routes and static next hops. Preserve all fixed-MAC commands. Reject mismatched families and off-link gateways. Scope link-local addresses to the named port.
3. [ ] ARP is integrated in the [IPv4 lab](lab/RESULTS.md). Complete NDP. Validate ICMPv6 before NDP consumes it. Admit only the required broadcasts and multicast groups in addition to unicast. Maintain one state writer per link. Fence stale work on port replacement and cancel queued sends after route withdrawal.
4. [ ] Generate errors from the original datagram. Test expiry only after validation. Exercise IPv4 DF with an undersized egress MTU and IPv6 Packet Too Big. Use unequal port MTUs so the packet fits the ingress link. Verify suppression for malformed packets and errors in response to errors.
5. [ ] Run the unchanged 0.1.0 behavior tests in fixed-MAC mode, then run cold and warm neighbor tests with interface addresses. Repeat with the packaged image. Save the exact revision, manifests, proof reports, resource measurements and console traces.

### Proposed CLI

The alpha supports addresses, gateways, version, modules, interfaces, routes and ARP. Kernel, NDP, ICMP and ping commands remain planned. Keep `add PREFIX PORT MAC`, `del PREFIX`, `lookup IP` and `show ports` from 0.1.0.

```text
address add eth0 192.0.2.1/24
address add eth1 198.51.100.1/24
address add eth0 2001:db8:1::1/64
address add eth1 2001:db8:2::1/64
route add 203.0.113.0/24 via 198.51.100.2 eth1
route add 2001:db8:3::/64 via 2001:db8:2::2 eth1
show version
show kernel
show modules
show interfaces
show routes
show arp
show ndp
show neighbors
show stats icmp
show stats icmp6
ping 192.0.2.2
ping 2001:db8:1::2
```

## Independent projects and later milestones

[UDP](https://github.com/glebvmx/rattler-udp/blob/main/ROADMAP.md) and [TCP](https://github.com/glebvmx/rattler-tcp/blob/main/ROADMAP.md) have independent codec tests and release cycles. Their progress does not gate static transit. The third-party rattle_network stack is for comparison only.

| Later work | Acceptance before enabling |
| --- | --- |
| RIB and FIB | Recursive lookup, route preference, atomic publication and rollback |
| VLANs, [STP](https://github.com/glebvmx/rattler-stp) and [ACLs](https://github.com/glebvmx/rattle-acl-engine) | VLAN admission, safe port transitions, fragment policy and counters |
| Local transport and raw IP | Explicit endpoint ownership, link binding and live interoperability tests |
| Persistent configuration | Validate, commit and restore a known-good snapshot |
| [BGP](https://github.com/glebvmx/bgp) and [RIB](https://github.com/glebvmx/rib) | Deferred. Test stream framing and import policy before candidate selection. Compare each proposed forwarding snapshot against an independent oracle. |
| [OSPF](https://github.com/glebvmx/ospf) and [IS-IS](https://github.com/glebvmx/isis) | Deferred. Replay adjacency events and small topologies before testing convergence. |
| [BFD](https://github.com/glebvmx/bfd) and [VRRP](https://github.com/glebvmx/vrrp) | Deferred. Isolate liveness notifications from virtual router ownership. Test delayed timers and failover separately. |
| [DHCP](https://github.com/glebvmx/dhcp) | Deferred. Check the IPv4 and IPv6 codecs independently before testing relay behavior. No automatic route installation. |
| Microkernel research | Specify memory, interrupts, timers, IPC and port capabilities. Replay the Linux reference corpus on both systems. |
