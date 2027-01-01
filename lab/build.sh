#!/bin/bash
# Run once per version on a clean, isolated Linux amd64 stand.
set -euo pipefail
umask 077
original=$(realpath -e "${1:?input directory}")
out=$(realpath -e "${2:?artifact root}")
test -z "$(git status --porcelain)"
rev=$(git rev-parse HEAD)
test "$rev" = "${EXPECTED_SHA:?reviewed SHA required}"
work=$(mktemp -d "$out/work-XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
src="$work/src"
mkdir "$src"
git archive "$rev" | tar -xf - -C "$src"
cd "$src"
version=$(cat VERSION)
[[ $version =~ ^0\.2\.0-alpha\.[0-9]+$ ]]
inputs="$work/inputs"
mkdir "$inputs"
cp -L "$original"/{packet-engine,go1.27.5.linux-amd64.tar.gz,vmlinuz,e1000.ko.xz} "$inputs/"
(cd "$inputs"; sha256sum --strict -c "$src/lab/inputs.sha256")
dest="$out/$version"
mkdir "$dest"
printf '%s %s\n' "$version" "$rev" > "$dest/source"
sha256sum replay/inputs.sha256 go.mod *.go VERSION lab/build.sh lab/inputs.sha256 > "$dest/build-inputs.sha256"
tar -xzf "$inputs/go1.27.5.linux-amd64.tar.gz" -C "$work"
unset GOFLAGS GOEXPERIMENT GODEBUG GOAMD64 GOOS GOARCH GOROOT GOPATH GO111MODULE GO_EXTLINK_ENABLED
export GOROOT="$work/go" PATH="$work/go/bin:$PATH" CGO_ENABLED=0 GOTOOLCHAIN=local GOPROXY=off GOWORK=off GOENV=off
export GOCACHE="$out/go-cache" GOMAXPROCS=2
test "$(go env GOVERSION)" = go1.27.5
test -z "$(gofmt -l *.go)"
go vet ./...
NOS_ENGINE="$inputs/packet-engine" go test -count=1 -v ./...
mkdir -p "$work/root"/{dev,sys,proc}
go build -trimpath -buildvcs=false -o "$work/root/init" .
install -m755 "$inputs/packet-engine" "$work/root/packet-engine"
xz -dc "$inputs/e1000.ko.xz" > "$work/root/e1000.ko"
install -m644 "$inputs/vmlinuz" "$dest/vmlinuz"
(cd "$work/root"
 sha256sum init packet-engine e1000.ko > "$dest/guest.sha256"
 find . -exec touch -d @0 {} +
 find . -print0 | LC_ALL=C sort -z | cpio --null --quiet --reproducible --owner=0:0 -o -H newc | gzip -n > "$dest/initramfs.cpio.gz")
sha256sum --strict --quiet -c "$dest/build-inputs.sha256"
(cd "$dest"; sha256sum source build-inputs.sha256 guest.sha256 vmlinuz initramfs.cpio.gz > SHA256SUMS; sha256sum SHA256SUMS)
