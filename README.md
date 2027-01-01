<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/qedran-dark.svg">
  <img src="assets/qedran-light.svg" width="360" alt="QEDRAN — Quod Erat Demonstrandum.">
</picture>

# Qedran NOS

[Qedran](https://github.com/glebvmx/rattler) · **Designed for AI. Verified by mathematics.**

AnTT results apply only to the stated properties and assumptions. Full compiler correctness remains open.

Research router for an isolated Linux VM. The first milestone is static IPv4 and IPv6 forwarding between two virtual Ethernet ports. The forwarding primitives come from Qedran. Go connects the serial CLI, the port sockets and the worker.

[Русский](README.ru.md) · [Roadmap](ROADMAP.md) · [Engineering handoff](HANDOFF.md) · [Minimal guest kernel](kernel/README.md)

**0.2.0-alpha.1** adds interface addresses, connected prefixes, static IP gateways and IPv4 ARP. See the [lab record](lab/RESULTS.md) for pinned artifacts. [0.1.0](HANDOFF.md) is the fixed-MAC baseline.

## Lab profile

Only use this experimental guest on isolated links. QEMU boots Linux and an initramfs without a disk or host network. Two e1000 ports connect to Go PID 1 via AF_PACKET. Linux owns no IP addresses on the ports. One event loop owns the console, routes, timers, neighbor records and packet output. Configuration is volatile. Port identities are fixed until shutdown. Restart the guest to replace a port or recover from a stalled worker.

The [packet worker](replay/engine/src/main.rt) links Switch Ethernet 0.1.11, IP 0.6.5 and ARP 1.4.0. It checks and encodes ARP frames, searches prefixes and validates and advances IP datagrams. The host owns ARP policy and the bounded queue. The AnTT results cover the individual library operations. They give no end-to-end guarantee for the driver, Go state machine, guest or network.

Up to 256 canonical prefixes share the routing table. Each address owns its connected route. Connected networks must be disjoint except for IPv6 link-local networks scoped by port. Use a gateway of the same family on the chosen port. Delete dependent routes before removing an address. A fixed MAC bypasses discovery. IPv6 gateway entries support configuration and lookup only until NDP is integrated. Use fixed MACs for IPv6 transit. Local sockets, ICMP generation and dynamic routing remain out of scope.

ARP resolves the destination on a connected route and the gateway on a static route. Each port allows 64 neighbors and one queued packet per unresolved IPv4 address. A miss sends a request immediately, with up to two retries one second apart. The datagram expires after three seconds. A matching unicast reply releases it once. A binding expires after five seconds without refresh on use. The router answers on-link requests for its own address without learning from them. ARP provides no authentication. Route edits cancel queued traffic to the changed prefix. Address edits also flush that port and cancel packets from the affected prefix. The forwarded counter excludes ARP traffic. Rejections, cancelled packets and timeouts count as drops.

The IP MTU is 1500. The guest rejects VLANs, same-port transit, local destinations, misses, invalid IPv4 checksums, expired hops, IPv4 options and fragments. Use plain IPv6 base headers.

## Run

Use Linux amd64, QEMU and a trusted existing artifact directory. TCG is the default. Set `NOS_ACCEL=kvm` on a host with KVM access for hardware acceleration. A failed KVM launch stops the test. Set MANIFEST_SHA256 to the independently recorded digest of SHA256SUMS. Use the accompanying kernel and initramfs together.

```sh
export MANIFEST_SHA256=ce2da4fb7a3ffa1bf2aa7ca67d48e6095b89dbaa26a1e7190bb6071c6734fda5
lab/boot.sh /path/to/artifacts/0.2.0-alpha.1
```

At the serial console try these commands.

```text
show version
show modules
show ports
address add eth0 192.0.2.1/24
address add eth1 198.51.100.1/24
show interfaces
route add 203.0.113.0/24 via 198.51.100.2 eth1
lookup 203.0.113.9
show arp
address add eth0 fe80::1/64
lookup fe80::2%eth0
add 2001:db8:1::/48 eth0 02:00:00:00:00:11
show routes
lookup 198.51.100.9
lookup 2001:db8:1::7
route del 203.0.113.0/24
address del eth1 198.51.100.1/24
del 2001:db8:1::/48
show stats
poweroff
```

For the automated check run `python3 lab/test.py /path/to/artifacts/0.2.0-alpha.1 --arp`. It connects two anonymous socket pairs to QEMU. The test generates IP packets with opaque payloads, including protocol numbers for TCP, UDP and ICMP. It checks exact bytes in both directions and compares drop counters. It does not establish transport sessions.

After route setup, the harness probes both directions with distinct IPv4 destinations and checks every returned frame byte for byte. Only startup probes are retried, with a shared 15-second deadline. The latest probe must arrive on each path. The harness records guest counters at that point and checks subsequent changes against the original expectations. The raw counters include startup traffic. The ARP expiry and negative traffic checks keep their separate observation windows.

```sh
python3 -m unittest discover -s lab -p test_ready.py
NOS_ACCEL=kvm python3 lab/test.py "$ARTIFACTS" --arp
NOS_ACCEL=tcg python3 lab/test.py "$ARTIFACTS" --arp
```

## Build on the stand

Keep inputs and outputs outside the checkout. Supply the [four pinned files](lab/inputs.sha256) from retained artifacts, including the retained packet-engine, Go archive and matching Debian kernel and module (6.12.122+deb13-amd64). The build needs Bash, Git, GNU cpio, xz, gzip and coreutils. It never downloads dependencies. No binaries are stored in this repository.

For a changed packet engine, follow the [pinned input procedure](replay/README.md#building-a-new-candidate) with a fourth argument `engine` to `replay/check`. Reserve the worker separately, verify its verdict and pin that executable in `lab/inputs.sha256` before packaging. Only the worker enters the guest. Keep compilers on the stand.

After checking the version registry and reviewing the exact commit, reserve the next free version for changed inputs in VERSION. For a new version only, set EXPECTED_SHA and run `lab/build.sh /path/to/inputs /path/to/artifacts`. The caller must hold the stand lock for the entire build. The script reserves a fresh directory, writes source and input digests before compiling, and prints the manifest digest. Retain that pin with the run. Reuse the original bytes for subsequent boots. Never delete the version directory to retry.
