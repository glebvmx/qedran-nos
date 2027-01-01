"""Exercise startup failures without launching a guest."""
import socket
import time
import unittest

from ready import probe, receive, send


class Readiness(unittest.TestCase):
    def setUp(self):
        self.peer, self.link = socket.socketpair()
        for sock in (self.peer, self.link):
            sock.settimeout(1)
            self.addCleanup(sock.close)

    def run_probe(self, seconds=1):
        def frames(seq):
            return bytes([seq]), bytes([seq, 0])

        return probe(self.peer, self.peer, frames, time.monotonic() + seconds, "test")

    def test_immediate(self):
        send(self.link, b"\x01\x00")
        self.assertEqual(self.run_probe(), 1)
        self.assertEqual(receive(self.link), b"\x01")
        self.assertEqual(self.peer.gettimeout(), 1)

    def test_delayed(self):
        # The first response arrives only once the second request is in flight.
        def frames(seq):
            if seq == 2:
                send(self.link, b"\x01")
                send(self.link, b"\x02")
                send(self.link, b"next")
            return bytes([seq]), bytes([seq])

        self.assertEqual(probe(self.peer, self.peer, frames, time.monotonic() + 2, "test"), 2)
        self.assertEqual(receive(self.peer), b"next")

    def test_unexpected(self):
        send(self.link, b"wrong")
        with self.assertRaises(AssertionError):
            self.run_probe()

    def test_missing(self):
        with self.assertRaisesRegex(TimeoutError, "failed for test"):
            self.run_probe(0.1)

    def test_partial(self):
        self.link.sendall(b"\x00\x00")
        with self.assertRaisesRegex(TimeoutError, "incomplete Ethernet"):
            self.run_probe(0.1)

    def test_closed(self):
        self.link.shutdown(socket.SHUT_WR)
        with self.assertRaises(EOFError):
            self.run_probe()
