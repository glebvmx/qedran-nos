"""Establish both directions over the isolated QEMU socket pairs."""
import select
import struct
import time


def send(peer, frame):
    peer.sendall(struct.pack("!I", len(frame)) + frame)


def receive(peer, deadline=None):
    def exact(size):
        data = bytearray()
        while len(data) < size:
            if deadline is not None:
                remaining = deadline - time.monotonic()
                if remaining <= 0 or not select.select([peer], [], [], remaining)[0]:
                    raise TimeoutError("incomplete Ethernet record during link startup")
            chunk = peer.recv(size - len(data))
            if not chunk:
                raise EOFError("virtual port closed")
            data.extend(chunk)
        return bytes(data)

    size, = struct.unpack("!I", exact(4))
    if size > 1514:
        raise ValueError(size)
    return exact(size)


def probe(ingress, egress, frames, deadline, direction):
    # Only retry startup probes. The most recent sequence must return so that
    # older frames on this ordered link cannot spill into the packet tests.
    pending = set()
    interval = 0.05
    count = 0
    while time.monotonic() < deadline:
        count += 1
        request, expected = frames(count)
        pending.add(expected)
        timeout = ingress.gettimeout()
        try:
            ingress.settimeout(max(0, deadline - time.monotonic()))
            send(ingress, request)
        finally:
            ingress.settimeout(timeout)
        retry_at = min(deadline, time.monotonic() + interval)
        interval = min(0.5, interval * 2)
        while (remaining := retry_at - time.monotonic()) > 0:
            if not select.select([egress], [], [], remaining)[0]:
                break
            frame = receive(egress, deadline)
            if frame not in pending:
                raise AssertionError(f"unexpected {direction} probe: {frame.hex()}")
            pending.remove(frame)
            if frame == expected:
                print(f"READY {direction} attempts={count}", flush=True)
                return count
    raise TimeoutError(f"link startup failed for {direction} after {count} probes")
