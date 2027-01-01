# Offline Ethernet, IPv4 and ARP replay

This external Bazel module is a stand experiment. It opens no packet sockets,
does not boot a guest and leaves the 0.1.0 image and CLI unchanged.

A packet from 192.0.2.0/24 arrives on port 1. The single writer looks up
203.0.113.0/24, advances the IP header once and queues at most one datagram
for 198.51.100.2 on port 2. Port 2 owns 198.51.100.1. The Rattler ARP library
manages a persistent resolver slot and a one-row cache. An outstanding ticket
prevents a second admission. The replay accepts only a solicited reply from
the configured gateway on that link. Withdrawal is terminal for this trace.
This is a fixed test topology, with no route changes besides withdrawal.

## Building a new candidate

Use an isolated Linux x86-64 AVX2 stand under its exclusive lock. Use a clean
checkout of the reviewed commit, a private populated Bazel repository cache
and a fresh output path outside the checkout. Keep all three directories
separate. Never run concurrent builds for the same candidate.

1. Stage the original release assets named in [MODULE.bazel](MODULE.bazel)
   in the input directory. The STP and ACL overrides resolve Switch's graph.
   Only its Ethernet II library is linked from Switch.
2. Place Go 1.27.5 for linux-amd64 and the executable Bazel 9.3.1 for Linux
   x86-64 (named `bazel`) alongside them. Export `rattle`, `antt` and
   `x86-model` from [Rattler 625e6aa](https://github.com/glebvmx/rattler/tree/625e6aad8840fc38b11b022cb30f152ca87b94c8)
   into the same directory, preserving symlinks. Supply the original compiler
   and AnTT at the paths in [inputs.sha256](inputs.sha256). Keep the rest of
   `rattle/build` empty. A missing or changed input stops the check.
3. Run the following command once with the full reviewed commit.

```sh
EXPECTED_SHA="$REVIEWED_COMMIT" replay/check /path/to/inputs /path/to/cache /path/to/new-run
```

The check runs Bazel in batch mode with downloads disabled. The Rattle compiler
checks the replay verdict. An independent invocation of the pinned AnTT
executable checks its standard library in an empty cache. It checks the
consumer against its verdict and the contract, theorem and typing digests
of five library targets against their release manifests. The Rust dialect
driver has no functional theorem about its queue. The Go tests compare the
complete transcript, including Ethernet bytes, recomputed IPv4 checksum,
TTL, expiry, retry deadlines, cancellation and refusal cases. A plain
`go test ./...` without `NOS_REPLAY` skips those comparisons.

The run retains the revision, dependency lock, library and consumer digests
and Bazel outputs. Preserve the console log and the independently recorded
digest of the checked executable. Never publish the toolchain or binaries.

## Stand results

On 2027-01-01 the isolated Linux amd64 stand built the consumer once from
[fa14bfe](https://github.com/glebvmx/rattler-nos/commit/fa14bfef5a2064bab968af186b47826635c6be55)
with Bazel 9.3.1, Go 1.27.5 and the [pinned inputs](inputs.sha256).
This run used Rattler 625e6aa, Switch 0.1.11, IP 0.6.5 and ARP 1.4.0.
STP 0.1.0 and ACL 0.0.2 were transitive module overrides.

- The executable matched the verdict byte for byte. All 15 library digests
  matched the published manifests. No extra axioms were requested.
- The original check stopped after the successful build because it expected
  a separate AnTT output under bazel-bin. The checks resumed on the retained
  artifacts. Standalone AnTT checked 85 standard library modules and accepted
  2,178 declarations with zero rejections or holes.
- All four existing Go tests and all five replay comparisons passed. The
  latter cover 33 events including expiry, late replies, cancellation, timeout,
  retry, invalid input and EOF with a pending ticket.
- A separate eight-event check compared 60-byte Ethernet II frames carrying
  ARP and UDP/IPv4, including a changed gateway MAC and a late reply after
  withdrawal. All 384 output bytes matched. No traffic was sent to a network.

To repeat the comparisons on the stand under the lock, use the reviewed
source, its Go toolchain and the original run directory. Verify the
[retained output digests](outputs.sha256) before executing anything.

```sh
set -eu
pins="$PWD/replay/outputs.sha256"
out="${RUN:?original run directory}/src/replay"
(cd "$out" && sha256sum --strict -c "$pins")
GOFLAGS= GOENV=off GOWORK=off GOTOOLCHAIN=local GOPROXY=off NOS_REPLAY="$out/bazel-bin/replay" go test -count=1 -v ./replay
```

## Trace format

Each input record has an operation byte, monotonic time in milliseconds
(u32), body length (u16) and Ethernet bytes without FCS. Integers are big
endian. Operations 1 and 2 denote port 1 data and port 2 ARP respectively.
Operations 3 and 4 withdraw the route and poll a timer with empty bodies.
Records above 1514 bytes, backward time and malformed commands stop replay.
Each output is a result byte, length (u16) and optional frame. Values 0–5
mean ignored, ARP request, forwarded, cancelled, waiting and timed out.
Only requests and forwarded packets carry a frame. EOF with an unresolved
ticket fails with exit code 4.
