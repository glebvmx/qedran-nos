package main

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func devices() {
	must(syscall.Mount("devtmpfs", "/dev", "devtmpfs", 0, ""))
	tty, err := os.OpenFile("/dev/ttyS0", os.O_RDWR, 0)
	must(err)
	for i := 0; i < 3; i++ {
		must(syscall.Dup2(int(tty.Fd()), i))
	}
	must(syscall.Mount("proc", "/proc", "proc", 0, ""))
	must(syscall.Mount("sysfs", "/sys", "sysfs", 0, ""))
	module, err := os.ReadFile("/e1000.ko")
	must(err)
	empty := byte(0)
	_, _, e := syscall.Syscall(syscall.SYS_INIT_MODULE, uintptr(unsafe.Pointer(&module[0])), uintptr(len(module)), uintptr(unsafe.Pointer(&empty)))
	if e != 0 {
		panic(e)
	}
}

type packet struct {
	port  int
	bytes []byte
	err   error
}
type link struct {
	fd    int
	index int
}

const packetAuxdata = 8 // linux/if_packet.h

// The kernel may move a VLAN tag from Ethernet bytes to tpacket_auxdata.
// Require a complete, untagged record, including for priority-tagged VLAN 0.
func untagged(oob []byte, flags int) bool {
	if flags&(syscall.MSG_CTRUNC|syscall.MSG_TRUNC) != 0 {
		return false
	}
	msgs, err := syscall.ParseSocketControlMessage(oob)
	if err != nil || len(msgs) != 1 {
		return false
	}
	m := msgs[0]
	if m.Header.Level != syscall.SOL_PACKET || m.Header.Type != packetAuxdata || len(m.Data) < 20 {
		return false
	}
	const vlanValid = 1 << 4
	const tpidValid = 1 << 6
	return binary.NativeEndian.Uint32(m.Data)&(vlanValid|tpidValid) == 0
}

func openLink(i int, rx chan<- packet) (link, net.HardwareAddr) {
	name := fmt.Sprintf("eth%d", i)
	dev, err := net.InterfaceByName(name)
	must(err)
	if !validMAC(dev.HardwareAddr) || dev.MTU != 1500 {
		panic("unexpected Ethernet device")
	}
	const all = 0x0300 // htons(ETH_P_ALL) on amd64
	fd, err := syscall.Socket(syscall.AF_PACKET, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, 0)
	must(err)
	var req struct {
		name  [16]byte
		flags uint16
		pad   [22]byte
	}
	copy(req.name[:], name)
	ioctl := func(op uintptr) {
		_, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), op, uintptr(unsafe.Pointer(&req)))
		if e != 0 {
			panic(e)
		}
	}
	ioctl(syscall.SIOCGIFFLAGS)
	req.flags |= syscall.IFF_UP
	ioctl(syscall.SIOCSIFFLAGS)
	must(syscall.SetsockoptInt(fd, syscall.SOL_PACKET, packetAuxdata, 1))
	must(syscall.Bind(fd, &syscall.SockaddrLinklayer{Protocol: all, Ifindex: dev.Index}))
	go func() {
		for {
			buf := make([]byte, 2048)
			oob := make([]byte, syscall.CmsgSpace(20))
			n, size, flags, from, err := syscall.Recvmsg(fd, buf, oob, 0)
			if err == syscall.EINTR {
				continue
			}
			if err != nil {
				rx <- packet{err: err}
				return
			}
			if a, ok := from.(*syscall.SockaddrLinklayer); ok && (a.Pkttype == syscall.PACKET_HOST || a.Pkttype == syscall.PACKET_BROADCAST && n >= 14 && be.Uint16(buf[12:14]) == 0x0806) {
				if !untagged(oob[:size], flags) {
					rx <- packet{port: i}
					continue
				}
				rx <- packet{i, buf[:n], nil}
			}
		}
	}()
	return link{fd, dev.Index}, dev.HardwareAddr
}

func run() {
	cmd := exec.Command("/packet-engine")
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	must(err)
	out, err := cmd.StdoutPipe()
	must(err)
	must(cmd.Start())
	defer func() { in.Close(); cmd.Wait() }()
	r := router{worker: worker{in, out}}
	rx := make(chan packet, 64)
	var links [2]link
	for i := range links {
		links[i], r.mac[i] = openLink(i, rx)
	}
	r.send = func(port int, frame []byte) error {
		l := links[port]
		dst := syscall.SockaddrLinklayer{Ifindex: l.index, Halen: 6}
		copy(dst.Addr[:], frame[:6])
		return syscall.Sendto(l.fd, frame, 0, &dst)
	}
	timer := time.NewTicker(100 * time.Millisecond)
	defer timer.Stop()
	lines := make(chan string)
	go func() {
		scanner := bufio.NewScanner(os.Stdin)
		defer close(lines)
		for scanner.Scan() {
			lines <- strings.TrimSpace(scanner.Text())
		}
		if err := scanner.Err(); err != nil {
			fmt.Fprintln(os.Stderr, "console read error", err)
		}
	}()
	fmt.Println("Rattler NOS lab ready")
	fmt.Print("nos> ")
	for {
		select {
		case line, ok := <-lines:
			if !ok || line == "poweroff" {
				return
			}
			response, err := r.command(line)
			must(err)
			fmt.Printf("%s\nnos> ", response)
		case p := <-rx:
			must(p.err)
			err := r.receive(p.port, p.bytes, time.Now())
			if errors.Is(err, rejected) {
				r.dropped++
			} else {
				must(err)
			}
		case <-timer.C:
			must(r.tick(time.Now()))
		}
	}
}
func main() {
	if os.Getpid() != 1 {
		fmt.Fprintln(os.Stderr, "boot as /init in the lab guest")
		os.Exit(2)
	}
	devices()
	run()
	fmt.Println("NOS shutdown")
	must(syscall.Reboot(syscall.LINUX_REBOOT_CMD_POWER_OFF))
}
