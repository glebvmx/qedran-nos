#!/bin/bash
set -euo pipefail
cd "${1:?directory with the pinned kernel and initramfs}"
echo "${MANIFEST_SHA256:?pin SHA256SUMS}  SHA256SUMS" | sha256sum --strict --quiet -c -
sha256sum --quiet --strict -c SHA256SUMS
left=hubport,hubid=0,id=left
right=hubport,hubid=1,id=right
if [[ $# == 3 ]]; then
 [[ $2 =~ ^[0-9]+$ && $3 =~ ^[0-9]+$ ]]
 left=socket,id=left,fd=$2
 right=socket,id=right,fd=$3
fi
case ${NOS_ACCEL:-tcg} in
 tcg) machine=pc,accel=tcg; cpu=max ;;
 kvm) machine=pc,accel=kvm; cpu=host ;;
 *) echo 'NOS_ACCEL must be tcg or kvm' >&2; exit 2 ;;
esac
exec "${QEMU:-qemu-system-x86_64}" -machine "$machine" -cpu "$cpu" -m 384 -smp 2 -nodefaults -no-reboot \
 -display none -monitor none -serial stdio -kernel vmlinuz -initrd initramfs.cpio.gz \
 -append 'console=ttyS0 quiet panic=1 ipv6.disable_ipv6=1' \
 -netdev "$left" -device e1000,netdev=left,mac=02:00:00:00:00:01,romfile= \
 -netdev "$right" -device e1000,netdev=right,mac=02:00:00:00:00:02,romfile=
