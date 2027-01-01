# Rattler NOS engineering handoff

[Run the current lab](README.md#run) · [Milestones](ROADMAP.md) · [Kernel experiment](kernel/README.md)

## Known working state

The 0.1.0 image was built from [72e8331](https://github.com/glebvmx/rattler-nos/commit/72e83310ce5c009d39554de4ff0955fe81d79f42). [PR #1](https://github.com/glebvmx/rattler-nos/pull/1) merged as [8c1099b](https://github.com/glebvmx/rattler-nos/commit/8c1099b4997cb84c7d03d574e67c717f3389dbf4) with the same tree. The original build, four unit tests and two-port QEMU TCG check passed. The saved transcript records eight exact IP frames and seven drops. No KVM result or local transport endpoint was established.

Use the retained 0.1.0 bundle on the authorized test stand. The repository contains no binary distribution. Check the manifest against this trusted SHA-256 before booting.

```sh
set -e
export MANIFEST_SHA256=b55955f821aeeb3506ca2770347710d8077ac57472ec5994957cf8d5328b1deb
(cd "${ARTIFACTS:?set the 0.1.0 directory}" && printf '%s  SHA256SUMS\n' "$MANIFEST_SHA256" | sha256sum --strict -c - && sha256sum --strict -c SHA256SUMS)
python3 lab/test.py "$ARTIFACTS"
```

Stop on a missing artifact or digest mismatch. Recover the original bundle by its pin. The old image needs its own Debian kernel, initramfs, e1000 and TCG boot script. Keep them together for rollback.

## First implementation PR

Use the [offline consumer](replay/README.md) to evaluate IP 0.6.5, ARP 1.4.0 and Switch 0.1.11. The [candidate digests](replay/inputs.sha256) apply only to replay. Keep the original guest and the initial integration references below until the comparison passes.

Prove the module boundary before changing the guest. Build a small external Bazel consumer against the three original archives below. Verify each SHA-256 first. Pin the compiler and AnTT from the matching [toolchain manifest](https://github.com/glebvmx/rattler-ip/blob/v0.6.0/ci/stand/compiler.sha256). Check transitive Bazel dependency resolution from the consumer root, including the STP and ACL archive overrides declared by Switch.

| Source archive | SHA-256 | Consumer entry point |
| --- | --- | --- |
| [IP 0.6.0](https://github.com/glebvmx/rattler-ip/releases/tag/v0.6.0) | `60ab94a815b60d52411190e1a29a7a72fb7a3cd3775e471883990af17fd0837c` | `@rattler_ip//:rattler_ip`, packet and forward targets |
| [ARP 1.3.2](https://github.com/glebvmx/rattler-arp/releases/tag/v1.3.2) | `4236173e5ad86cdb644b20662969eb240489f7cb2a23eb99469a7daae0de3b00` | `@rattler_arp//:arp` |
| [Switch 0.1.11](https://github.com/glebvmx/rattler-switch/releases/tag/v0.1.11) | `b7f070a7e209802fe784e06348271fb5aba2b7c01b538c810cedf734ba0530bd` | `@rattler_switch//ethernet:ethernet` |

Replay one cold IPv4 next hop, one cache hit, one expired binding and one route withdrawal. Compare against an independent Go trace before permitting output on an isolated link. A pending packet must complete or cancel once. Do not decrement its TTL again on resolution. Keep one owner for transmission. The ARP SDK has fixed peer slots, so use the library directly for arbitrary on-link neighbors.

## Parallel work and blockers

- [ICMP](https://github.com/glebvmx/rattler-icmp/blob/main/HANDOFF.md) supplies the ICMPv6 boundary for [NDP](https://github.com/glebvmx/rattler-ndp/blob/main/HANDOFF.md). Wait for pinned, verified versions before integrating them. Validate IPv4 headers before sending any error, including for expired TTL.
- [UDP](https://github.com/glebvmx/rattler-udp/blob/main/HANDOFF.md) and [TCP](https://github.com/glebvmx/rattler-tcp/blob/main/HANDOFF.md) are separate projects. Neither is required in the static 0.2.0 guest.
- The test account lacked access to /dev/kvm during the documentation audit. Verify access before scheduling the KVM run. Stage the guest source and build prerequisites separately. Do not replace the host kernel.
- Retain 0.1.0 until both acceleration modes pass the [acceptance sequence](ROADMAP.md#integration-sequence). Verify the exact reviewed commit, stand results, merged tree and any required post-merge checks. Reserve one new version per changed build input set. Documentation alone does not change VERSION.
