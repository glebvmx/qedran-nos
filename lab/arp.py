"""Additional 0.2 checks in the same isolated guest as the baseline."""
import ipaddress
import select
import struct
import time


def check(left, right, command, send, receive, wire, mac, packet):
    def arp(src, spa, tpa, dst=None):
        target = mac(dst) if dst else bytes(6)
        header = (target if dst else b"\xff"*6) + mac(src) + b"\x08\x06"
        fields = struct.pack("!HHBBH", 1, 0x0800, 6, 4, 2 if dst else 1)
        return (header + fields + mac(src) + ipaddress.ip_address(spa).packed
                + target + ipaddress.ip_address(tpa).packed + bytes(18))

    def expect(peer, expected):
        data = receive(peer)
        if data != expected:
            raise AssertionError((data.hex(), expected.hex()))

    def quiet(seconds=0.2):
        if select.select([left, right], [], [], seconds)[0]:
            raise AssertionError("unexpected frame")

    local, gateway, dst = "198.51.100.1", "198.51.100.2", "203.0.113.99"
    command("show version", "0.2.0-alpha.")
    command("show modules", "rattler-arp-1.4.0")
    command("del 198.51.100.0/24", "deleted")
    command("address add eth0 192.0.2.1/24", "added")
    command("address add eth1 198.51.100.1/24", "added")
    command("show interfaces", "198.51.100.1/24")
    command("route add 203.0.113.0/24 via 192.0.2.2 eth1", "error off-link gateway")
    command("route add 203.0.113.0/24 via 198.51.100.2 eth1", "added")
    command("lookup "+dst, "via 198.51.100.2 eth1")
    command("lookup "+gateway, "eth1 connected")

    # The peer can discover the router. An inbound request never seeds the cache.
    send(right, arp(18, gateway, local))
    expect(right, arp(2, local, gateway, 18))
    command("show arp", "0 neighbors")
    request = arp(2, local, gateway)
    reply = arp(18, gateway, local, 2)
    data = wire(17, 1, packet(dst, 64))
    forwarded = wire(2, 18, packet(dst, 63))
    send(left, data)
    expect(right, request)
    send(right, reply[:12] + struct.pack("!HH", 0x8100, 0) + reply[12:])
    send(right, arp(18, gateway, "198.51.100.9", 2))
    quiet()
    send(right, reply)
    expect(right, forwarded)
    command("show neighbors", "eth1 198.51.100.2 02:00:00:00:00:12")
    send(right, reply)
    send(left, data)
    expect(right, forwarded)
    quiet()
    command("show stats", "forwarded=10 ")

    # A distinct on-link destination must have its own slot.
    direct = "198.51.100.9"
    send(left, wire(17, 1, packet(direct, 2)))
    expect(right, arp(2, local, direct))
    send(right, arp(19, direct, local, 2))
    expect(right, wire(2, 19, packet(direct, 1)))
    command("show stats", "forwarded=11 ")

    time.sleep(6)
    send(left, data)
    expect(right, request)
    command("address del eth1 198.51.100.1/24", "error address in use")
    command("route del 203.0.113.0/24", "deleted")
    send(right, reply)
    quiet(1.2)
    command("lookup "+dst, "no route")
    command("address del eth1 198.51.100.1/24", "deleted")
    command("show arp", "0 neighbors")
    command("show stats", "forwarded=11 dropped=12")
    print("PASS ARP responder, gateway, warm hit, direct neighbor, expiry and withdrawal")
