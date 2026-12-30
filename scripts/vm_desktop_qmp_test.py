"""The `keys` verb of scripts/vm_desktop_qmp.py against a fake QMP server on a Unix socket."""

import contextlib
import io
import json
import pathlib
import socket
import sys
import tempfile
import threading
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).parent))
import vm_desktop_qmp as qmp  # noqa: E402


def serve(server, received, answers):
    """One connection: the greeting, then one answer per command; None hangs up."""
    connection = server.accept()[0]
    with connection, connection.makefile("rw") as stream:
        stream.write('{"QMP": {}}\n')
        stream.flush()
        for answer in answers:
            received.append(json.loads(stream.readline()))
            if answer is None:  # hang up with the command read
                return
            stream.write(json.dumps(answer) + "\n")
            stream.flush()


class KeysTest(unittest.TestCase):
    def keys(self, answers, *keys):
        received = []
        with tempfile.TemporaryDirectory() as folder, socket.socket(socket.AF_UNIX) as server:
            path = f"{folder}/qmp"
            server.bind(path)
            server.listen()
            thread = threading.Thread(target=serve, args=(server, received, answers), daemon=True)
            thread.start()
            try:
                return qmp.main(["keys", path, *keys]), received
            finally:
                server.shutdown(socket.SHUT_RDWR)  # ends an accept() that no client reached
                thread.join()

    def test_sends_one_command_per_key_in_order(self):
        status, received = self.keys([{"return": {}}] * 3, "meta_l", "ret")
        self.assertEqual(status, 0)
        sent = [
            {"execute": "send-key", "arguments": {"keys": [{"type": "qcode", "data": key}]}}
            for key in ("meta_l", "ret")
        ]
        self.assertEqual(received, [{"execute": "qmp_capabilities"}, *sent])

    def test_an_error_ends_the_run(self):
        with self.assertRaisesRegex(SystemExit, "send-key"):
            self.keys([{"return": {}}, {"error": {"desc": "no such key"}}], "nope")

    def test_a_closed_connection_ends_the_run(self):
        with self.assertRaisesRegex(SystemExit, "closed"):
            self.keys([{"return": {}}, None], "ret")

    def test_no_key_is_a_usage_error(self):
        with contextlib.redirect_stderr(io.StringIO()):
            self.assertEqual(qmp.main(["keys", "socket"]), 2)


if __name__ == "__main__":
    unittest.main()
