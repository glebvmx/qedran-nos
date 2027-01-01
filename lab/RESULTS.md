# IPv4 lab · 0.2.0-alpha.1

## Packet worker

The stand built [0f91ddf](https://github.com/glebvmx/rattler-nos/commit/0f91ddfc6fb0d895207c9b4e0328cd22eed7c74d) once on 2027-01-01. Bazel 9.3.1 took 344.140 seconds. The [pinned inputs](../replay/inputs.sha256) include Rattle and AnTT from the same controlled toolchain as the [original replay](../replay/README.md#stand-results). No compiler was rebuilt. The new target uses Ethernet from Switch 0.1.11, IP 0.6.5 and ARP 1.4.0. All 15 library proof artifacts matched their published digests. The checked executable and verdict matched byte for byte. The separate AnTT standard library check accepted 2,178 declarations in 85 modules. These checks do not prove the host queue or guest behavior.

| Worker artifact | SHA-256 |
| --- | --- |
| engine and engine.verdict | `7e3c1359ebad566867a84297bca6cc0700939936b4e275d34b68d5babd059416` |
| engine.theorem | `97cff9770e5eb1ff29f35c1e585e92c0d1f4fd7fe56e26c518d76a089d733c59` |
| build-inputs.sha256 | `8c5933fa214236d54b64665b3cffda5b2b7a418b34f52f8952a784626c105ce5` |
| libraries.sha256 | `5cac24e40c7cd358e1cde690d63c6b8b7112e172dbad375d58757c3098a4706f` |

## Guest

The isolated amd64 stand packaged [42ed7b3](https://github.com/glebvmx/rattler-nos/commit/42ed7b3f43a9b19fa4f053f4c997a67b431877e1) once with [Go 1.27.5 and Debian 6.12.122+deb13-amd64](inputs.sha256). Only init, the packet worker and e1000 entered the initramfs. Reuse the retained `artifacts/0.2.0-alpha.1` directory under the private NOS root. Check the manifest before booting. All 14 Go tests passed with the verified engine and retained replay, including the source address change regression. Formatting and vet passed.

| Guest artifact | SHA-256 |
| --- | --- |
| SHA256SUMS | `ce2da4fb7a3ffa1bf2aa7ca67d48e6095b89dbaa26a1e7190bb6071c6734fda5` |
| build-inputs.sha256 | `f64736c1ac9626cc13373f092ee3250bd168eb5cadc755ad3126bed4ccf3a98b` |
| init | `d5cd908d4b675c98019fc17c0c5a1daede88793bbc06567857ad0e4eb84331a6` |
| initramfs.cpio.gz | `db1802f360d32026e5b920a2489d1a8f6866ca353e8a60e4749087025f26c875` |

## Initial QEMU TCG run

QEMU 10.0.13 ran the pinned guest with 384 MiB, two vCPUs and two private e1000 socket pairs. The baseline retained eight exact IPv4/IPv6 frames and seven drops. The [ARP extension](arp.py) compared the router's reply, gateway request, cold and warm IP frames and direct neighbor request and delivery byte for byte. It exercised tagged and wrong-target replies, cache expiry, route withdrawal and a late reply. Final counters were `forwarded=11 dropped=12` with zero neighbors. The guest powered off. The harness took 16.14 s with a maximum RSS of 264,760 KiB and exited 0.

The private trace `artifacts/boot-LttZEPgG/console` has SHA-256 `b9e8797ea49b156971ad152478d626715c9b8d5bc20d42e15ce17aefc00a5210`. The account had no KVM device access. No KVM, physical network, production or IPv6 neighbor discovery result is claimed.

## Port readiness on KVM and TCG

On 2027-01-01 the stand ran [the updated harness](https://github.com/glebvmx/rattler-nos/commit/4e7df8bf3b4d5f5af35b232fe413fc72728596d9) with the same pinned guest above. QEMU 10.0.13 used `pc,accel=kvm` with CPU `host` or `pc,accel=tcg` with CPU `max`. KVM device access was scoped to the test process. The previous two-second startup delay had timed out twice on KVM. The new harness proceeded as soon as it observed exact probe frames in both directions.

All six readiness tests passed. All four guest runs exited 0 and powered off. Each took eight probes from eth0 to eth1 and one in reverse. This is an observation for these runs. The test does not require a particular attempt count. After subtracting the nine startup forwards, each baseline recorded eight forwards and seven drops. Both ARP runs ended with eleven forwards, twelve drops and zero neighbors.

| Scenario | KVM elapsed | TCG elapsed | Console SHA-256 in both modes |
| --- | ---: | ---: | --- |
| Fixed MAC | 5.60 s | 8.75 s | `9fe5acb5fa63000fbeb9be9012a67f6508f12f6db5d85454b694fc5b1a04d19e` |
| Fixed MAC and ARP | 13.24 s | 16.24 s | `0b174c880f824038fb13d4e4a8ca7cdfa5973abca8a3a3b717cfd87415bddbb3` |

The private stand directory `artifacts/ready-mwc02qpy` retains the harness hashes, revision, console logs and resource measurements. The fixed-MAC scenario used the same 0.2.0-alpha.1 guest.
