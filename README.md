# Rattler NOS

Research router for an isolated Linux VM. The first milestone is static IPv4 and IPv6 forwarding between two virtual Ethernet ports. The forwarding primitives come from Rattler. Go connects the serial CLI, the port sockets and the worker.

[Русский](README.ru.md) · [Roadmap](ROADMAP.md) · [Engineering handoff](HANDOFF.md) · [Minimal guest kernel](kernel/README.md)

**Current lab image 0.1.0** It uses fixed next-hop MACs and the IP worker. The 0.2.0 plan adds neighbor discovery and ICMP for static routes. The instructions below apply to the existing 0.1.0 image.

## Lab profile

Only use this experimental guest on isolated links. It boots a Linux kernel and an initramfs directly in QEMU, without a disk or host network. Two e1000 ports connect to a Go PID 1 via AF_PACKET. Linux owns no IP addresses on those ports. The CLI and all packets share a single writer. Routes are volatile and select a port and a fixed next-hop MAC. A reboot clears the table.

The unmodified [rattler-ip 0.6.0 worker](https://github.com/glebvmx/rattler-ip/blob/611a1ca292c5351f62732418ceba5be52feb767c/driver/src/main.rt) performs packet parsing (14), longest-prefix search (9), hop decrement and IPv4 checksum handling (15). Its executable must match the [AnTT verdict digest](https://github.com/glebvmx/rattler-ip/blob/611a1ca292c5351f62732418ceba5be52feb767c/ci/stand/proofs.sha256). The existing proofs cover individual IP operations. The Go adapter, worker framing, CLI and guest are outside their scope.

The lab supports up to 256 canonical prefixes and an IP MTU of 1500. It drops same-port forwarding, misses, invalid IPv4 checksums, expired hops, IPv4 options and fragments. Use plain IPv6 base headers only. There is no ARP, NDP, dynamic routing, ICMP error generation, local endpoint, congestion control or persistent configuration yet. A stalled worker can stall the lab. Restart the VM to recover.

## Run

Use Linux amd64, QEMU with TCG and a trusted existing artifact directory. Set MANIFEST_SHA256 to the independently recorded digest of SHA256SUMS. Use the accompanying kernel and initramfs together.

```sh
export MANIFEST_SHA256=b55955f821aeeb3506ca2770347710d8077ac57472ec5994957cf8d5328b1deb
lab/boot.sh /path/to/artifacts/0.1.0
```

At the serial console try these commands.

```text
show ports
add 198.51.100.0/24 eth1 02:00:00:00:00:12
add 2001:db8:1::/48 eth0 02:00:00:00:00:11
show routes
lookup 198.51.100.9
lookup 2001:db8:1::7
del 198.51.100.0/24
show stats
poweroff
```

For the automated check run `python3 lab/test.py /path/to/artifacts/0.1.0`. It connects two anonymous socket pairs to QEMU. The test generates IP packets with opaque payloads, including protocol numbers for TCP, UDP and ICMP. It checks exact bytes in both directions and compares drop counters. It does not establish transport sessions.

## Build on the stand

Keep inputs and outputs outside the checkout. Supply the [four pinned files](lab/inputs.sha256) from retained artifacts, including the original worker, Go archive and matching Debian kernel and module (6.12.122+deb13-amd64). The build needs Bash, Git, GNU cpio, xz, gzip and coreutils. It never downloads dependencies. No binaries are stored in this repository.

After checking the version registry and reviewing the exact commit, reserve the next free version for changed inputs in VERSION. For a new version only, set EXPECTED_SHA and run `lab/build.sh /path/to/inputs /path/to/artifacts`. The caller must hold the stand lock for the entire build. The script reserves a fresh directory, writes source and input digests before compiling, and prints the manifest digest. Retain that pin with the run. Reuse the original bytes for subsequent boots. Never delete the version directory to retry.
