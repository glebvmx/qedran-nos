"""Two isolated Ethernet peers, attached only to the guest via socket pairs."""
import ipaddress
import os
import re
import select
import socket
import struct
import subprocess
import sys
import time
from pathlib import Path

from ready import probe, receive, send

if len(sys.argv) < 2 or sys.argv[2:] not in ([], ["--arp"]):
    raise SystemExit("usage: test.py ARTIFACTS [--arp]")

ports = [socket.socketpair() for _ in range(2)]
fds = [b.fileno() for _, b in ports]
vm = subprocess.Popen(
    [str(Path(__file__).with_name("boot.sh")), sys.argv[1], *map(str, fds)],
    pass_fds=fds, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
    stderr=subprocess.STDOUT, bufsize=0)
for a, b in ports:
    a.settimeout(8)
    b.close()
left, right = [a for a, _ in ports]


def console(needle=b"nos> ", timeout=15):
    end = time.monotonic() + timeout
    data = bytearray()
    while needle not in data:
        if not select.select([vm.stdout], [], [], max(0, end-time.monotonic()))[0]:
            raise TimeoutError(data[-2000:])
        chunk = os.read(vm.stdout.fileno(), 4096)
        if not chunk:
            raise EOFError(data[-2000:])
        data.extend(chunk)
    print(data.decode(errors="replace").strip(), flush=True)
    return bytes(data)


def command(line, expected):
    vm.stdin.write((line+"\n").encode())
    if expected.encode() not in console():
        raise AssertionError((line, expected))


def checksum(data):
    value = sum(struct.unpack("!10H", data))
    while value >> 16:
        value = (value & 65535) + (value >> 16)
    return (~value) & 65535


def packet(dst, hops, proto=17):
    addr = ipaddress.ip_address(dst)
    body = struct.pack("!HHHH", 1000, 2000, 40, 0) + bytes(range(32))
    if addr.version == 4:
        src = ipaddress.ip_address("192.0.2.5").packed
        hdr = struct.pack("!BBHHHBBH", 0x45, 0, 60, 1, 0x4000, hops, proto, 0) + src + addr.packed
        return hdr[:10] + struct.pack("!H", checksum(hdr)) + hdr[12:] + body
    src = ipaddress.ip_address("2001:db8:2::5").packed
    return struct.pack("!IHBB", 6 << 28, len(body), proto, hops) + src + addr.packed + body


def mac(n):
    return bytes([2, 0, 0, 0, 0, n])


def wire(src, dst, payload):
    kind = 0x0800 if payload[0] >> 4 == 4 else 0x86dd
    return mac(dst) + mac(src) + struct.pack("!H", kind) + payload


def wait_ports():
    # Distinct destinations identify retries independently of the later corpus.
    deadline = time.monotonic() + 15
    attempts = 0
    for ingress, egress, src, dst, subnet in (
            (left, right, 1, 2, "198.51.100."), (right, left, 2, 1, "192.0.2.")):
        def frames(seq):
            ip = subnet + str(100 + seq)
            return (wire(src + 16, src, packet(ip, 37, 253)),
                    wire(dst, dst + 16, packet(ip, 36, 253)))
        attempts += probe(ingress, egress, frames, deadline, f"eth{src-1}->eth{dst-1}")
    sent, dropped = counters()
    if sent < 2 or sent + dropped > attempts:
        raise AssertionError(("startup counters", sent, dropped, attempts))
    return sent, dropped


def counters():
    vm.stdin.write(b"show stats\n")
    match = re.search(rb"(?m)^forwarded=(\d+) dropped=(\d+)\r?$", console())
    if not match:
        raise AssertionError("missing forwarding counters")
    return tuple(map(int, match.groups()))


def stats(forwarded, dropped=None):
    sent, lost = counters()
    delta = (sent - initial[0], lost - initial[1])
    if delta[0] != forwarded or dropped is not None and delta[1] != dropped:
        raise AssertionError((delta, (forwarded, dropped)))
    print(f"corpus forwarded={delta[0]} dropped={delta[1]}", flush=True)


def transit(ingress, egress, src, dst, ip, proto, hops):
    send(ingress, wire(src + 16, src, packet(ip, hops, proto)))
    received = receive(egress)
    expected = wire(dst, dst + 16, packet(ip, hops - 1, proto))
    if received != expected:
        raise AssertionError((received.hex(), expected.hex()))


try:
    if b"Rattler NOS lab ready" not in console(timeout=90):
        raise RuntimeError("boot failed")
    command("show ports", "eth1 02:00:00:00:00:02")
    command("add 0.0.0.0/0 eth0 02:00:00:00:00:11", "added")
    command("add 198.51.100.0/24 eth1 02:00:00:00:00:12", "added")
    command("add 2001:db8:1::/48 eth0 02:00:00:00:00:11", "added")
    command("lookup 198.51.100.9", "/24 eth1")
    command("lookup 192.0.2.7", "/0 eth0")
    command("lookup 2001:db8:ffff::1", "no route")
    command("show routes", "3 routes")
    initial = wait_ports()
    for proto in (6, 17, 1, 253):
        transit(left, right, 1, 2, "198.51.100.9", proto, 2)
    for proto in (6, 17, 58, 253):
        transit(right, left, 2, 1, "2001:db8:1::7", proto, 64)
    send(left, wire(17, 1, packet("198.51.100.9", 1)))
    bad = bytearray(packet("198.51.100.9", 64))
    bad[10] ^= 1
    send(left, wire(17, 1, bad))
    send(right, wire(18, 2, packet("2001:db8:1::7", 1)))
    send(right, wire(18, 2, packet("2001:db8:ffff::1", 64)))
    send(left, wire(17, 1, packet("192.0.2.7", 64)))  # default points back to ingress
    if select.select([left, right], [], [], 1)[0]:
        raise AssertionError("unexpected output on a drop")
    stats(8, 5)
    command("del 0.0.0.0/0", "deleted")
    command("lookup 192.0.2.7", "no route")
    frame = wire(17, 1, packet("198.51.100.9", 64))
    for tci in (0, 100):
        send(left, frame[:12] + struct.pack("!HH", 0x8100, tci) + frame[12:])
    if select.select([left, right], [], [], 1)[0]:
        raise AssertionError("VLAN tag crossed the untagged boundary")
    stats(8, 7)
    if sys.argv[2:] == ["--arp"]:
        from arp import check
        check(left, right, command, stats, send, receive, wire, mac, packet)
    vm.stdin.write(b"poweroff\n")
    console(b"NOS shutdown")
    if vm.wait(timeout=20):
        raise RuntimeError("guest failed")
    print("PASS dual-stack, longest prefix, exact frames, expiry, bad checksum and miss")
finally:
    if vm.poll() is None:
        vm.terminate()
        try:
            vm.wait(timeout=10)
        except subprocess.TimeoutExpired:
            vm.kill()
            vm.wait()
    left.close()
    right.close()
