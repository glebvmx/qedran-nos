# Minimal Linux guest for 0.2.0

Design and acceptance plan. This directory has no kernel build or tested configuration yet. [0.1.0](../README.md) boots the Debian kernel under TCG and loads e1000 from the initramfs.

## First experiment

Use an isolated x86-64 guest. Leave the host kernel, bootloader, interfaces and other builds untouched. Select a maintained Linux 6.12 source revision after checking current fixes. Record the source archive, checksum from authenticated upstream metadata, toolchain and patch list. Stage missing build tools in a private build directory.

1. Use [KCONFIG_ALLCONFIG with allnoconfig](https://docs.kernel.org/kbuild/kconfig.html) and a versioned fragment. Save the resolved configuration and check each required symbol after dependency resolution. Fix the [build timestamp and identity](https://docs.kernel.org/kbuild/reproducible-builds.html).
2. Keep x86-64 ELF, SMP, KVM guest support, PCI/MSI, VirtIO PCI and VirtIO Net, serial 8250/ttyS0, initramfs and gzip, devtmpfs, sysfs, procfs, futex, epoll, timers, AF_PACKET, routing netlink and orderly poweroff. Preserve required hardening. Test whether transport and in-kernel IP stacks can be omitted without losing interface discovery or packet sockets.
3. Build the network device into the guest kernel. Remove the e1000 module load from PID 1 together with the module, its input pin and the packaging step. Keep the complete 0.1.0 bundle for rollback. Omit unused physical devices, disk drivers, module loading, graphics and host virtualization support.
4. Before the first image build, extend the version check in [the current builder](../lab/build.sh), which accepts only 0.1.x. Pin the full source and input set, including the kernel configuration and protocol libraries. Produce a kernel, initramfs, resolved config, module manifest, boot scripts and a checksum manifest.

## Test matrix

Use [direct Linux boot](https://www.qemu.org/docs/master/system/linuxboot.html) with two isolated virtio-net-pci devices, a serial console and no host networking or disks. Disable checksum and segmentation offloads for byte comparisons. Test the same artifact pair twice, with no implicit accelerator fallback.

| Run | Required evidence |
| --- | --- |
| QEMU TCG, `-accel tcg -cpu max` | Boot log, two MAC addresses, CLI, exact frames, drops and clean poweroff |
| QEMU KVM, `-accel kvm -cpu host` | Confirm KVM enabled with QMP query-kvm and repeat the same tests |

If the assigned account cannot open /dev/kvm, record a blocked KVM run and request the normal access path from the stand owner. Do not change device permissions or run QEMU as root.

Start at 128 MiB and try 64 MiB separately. Record compressed kernel and initramfs sizes, guest memory use, boot-to-prompt time, CPU model and accelerator. Aim for a kernel of at most 5 MiB and a KVM prompt within five seconds. These are measurement targets. Report regressions, including any retained dependency needed for correct operation.
