# Rattler NOS engineering handoff

[Run the current lab](README.md#run) · [Milestones](ROADMAP.md) · [Kernel experiment](kernel/README.md)

## Current guest

[0.2.0-alpha.1](lab/RESULTS.md) adds interface addresses, static IP gateways and automatic ARP. Reuse the retained image and worker by their digests. Run the [two-port test](README.md#run) with `--arp`. The port identities last for one boot. An address change flushes its port and cancels queued packets whose source or destination falls in that prefix. Route changes cancel queued packets to the changed prefix. Do not add runtime hotplug without fencing old input and timers.

## 0.1.0 baseline

The 0.1.0 image was built from [72e8331](https://github.com/glebvmx/rattler-nos/commit/72e83310ce5c009d39554de4ff0955fe81d79f42). [PR #1](https://github.com/glebvmx/rattler-nos/pull/1) merged as [8c1099b](https://github.com/glebvmx/rattler-nos/commit/8c1099b4997cb84c7d03d574e67c717f3389dbf4) with the same tree. The original build, four unit tests and two-port QEMU TCG check passed. The saved transcript records eight exact IP frames and seven drops. No KVM result or local transport endpoint was established.

Use the retained 0.1.0 bundle on the authorized test stand. The repository contains no binary distribution. Check the manifest against this trusted SHA-256 before booting.

```sh
set -e
export MANIFEST_SHA256=b55955f821aeeb3506ca2770347710d8077ac57472ec5994957cf8d5328b1deb
(cd "${ARTIFACTS:?set the 0.1.0 directory}" && printf '%s  SHA256SUMS\n' "$MANIFEST_SHA256" | sha256sum --strict -c - && sha256sum --strict -c SHA256SUMS)
python3 lab/test.py "$ARTIFACTS"
```

Stop on a missing artifact or digest mismatch. Recover the original bundle by its pin. The old image needs its own Debian kernel, initramfs, e1000 and TCG boot script. Keep them together for rollback.

## First offline integration

[PR #3](https://github.com/glebvmx/rattler-nos/pull/3) exercised the standalone
[Ethernet, IP and ARP consumer](replay/README.md) on the isolated stand.
The [recorded results](replay/README.md#stand-results) cover a single static
IPv4 next hop. Reuse those pinned outputs. The running 0.1.0 guest still
uses its original IP 0.6.0 worker and fixed MACs.

The live guest uses a separate [packet engine](replay/engine/src/main.rt).
The Go adapter manages multiple outstanding neighbors. Preserve the isolated
replay as an independent single-slot reference.

## Parallel work and blockers

- [ICMP](https://github.com/glebvmx/rattler-icmp/blob/main/HANDOFF.md) supplies the ICMPv6 boundary for [NDP](https://github.com/glebvmx/rattler-ndp/blob/main/HANDOFF.md). Wait for pinned, verified versions before integrating them. Validate IPv4 headers before sending any error, including for expired TTL.
- [UDP](https://github.com/glebvmx/rattler-udp/blob/main/HANDOFF.md) and [TCP](https://github.com/glebvmx/rattler-tcp/blob/main/HANDOFF.md) are separate projects. Neither is required in the static 0.2.0 guest.
- The [KVM and TCG checks](lab/RESULTS.md#port-readiness-on-kvm-and-tcg) passed on the pinned guest. For KVM, use the test account with the kvm group for that run only. Do not replace the host kernel.
- Retain 0.1.0 until both acceleration modes pass the [acceptance sequence](ROADMAP.md#integration-sequence). Verify the exact reviewed commit, stand results, merged tree and any required post-merge checks. Reserve one new version per changed build input set. Documentation alone does not change VERSION.
