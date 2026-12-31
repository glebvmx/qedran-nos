# Rattler NOS roadmap

## Static routing lab

Boot an isolated x86-64 VM with two Ethernet ports. Configure routes and static neighbor MACs over the serial console. Exercise IPv4 and IPv6 transit, overlapping prefixes, route withdrawal, expired hops, bad checksums and misses. Compare output bytes with an independent oracle. Keep IP routing in the guest kernel disabled.

## Protocol and component inventory

Each dependency needs a pinned revision and a test against the NOS before claiming integration. No live HOP NOS interoperability is assumed.

| Capability | Starting point | Acceptance in Rattler NOS |
| --- | --- | --- |
| IP parser, LPM, TTL, Hop Limit and IPv4 checksum | [rattler-ip](https://github.com/glebvmx/rattler-ip) | Exact transit bytes and negative controls in the two-port lab |
| Ethernet, 802.1Q and loop control | [rattler-switch](https://github.com/glebvmx/rattler-switch), [rattler-stp](https://github.com/glebvmx/rattler-stp) | VLAN admission, per-port state, safe topology transitions |
| IPv4 neighbor resolution | [rattler-arp](https://github.com/glebvmx/rattler-arp) | Bounded pending queues, expiry and eviction. One neighbor writer per link |
| IPv6 neighbor discovery | New Rattler component | ICMPv6 NS/NA, DAD, NUD, link-local scope and checksums |
| ICMP and ICMPv6 | New Rattler component | Echo, time exceeded, unreachable and packet too big, suppression and rate limits |
| MTU and packet policy | rattler-ip and [ACL](https://github.com/glebvmx/rattle-acl-engine) | IPv4 DF, IPv6 extensions, fragment policy and counters |
| Local TCP, UDP and raw IP | Linux sockets plus Go adapter | Separate local delivery from transit. Test socket ownership, VRF and link binding |
| RIB and FIB | Static table, then Rattler route selection | Connected networks, recursion, administrative preference, atomic publication and rollback |
| BGP | [rattler-bgp](https://github.com/glebvmx/rattler-bgp) | TCP sessions, import/export policy, dual-stack updates, withdrawals |
| OSPFv2 and OSPFv3 | New Rattler components | IP protocol 89, neighbor state, LSDB, SPF, partition and recovery |
| BFD | New Rattler component | UDP sessions, negotiated timers, fault detection and route invalidation |
| Operations | Serial CLI | Persistent validated configuration, snapshots, counters and recovery |

TCP, UDP and ICMP payloads in transit do not require a local transport implementation. Test local endpoints separately. Use AnTT for the Rattler algorithms and compare the running system with an independent reference. The third-party rattle_network stack is for comparison only.

## Later OS research

Retain the Linux guest as the reference platform. Specify separate capabilities for memory, interrupts, timers, IPC and port queues before trying a Rattler microkernel. Replay the same packet corpus on both systems.
