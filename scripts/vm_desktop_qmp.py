#!/usr/bin/env python3
"""Host side of scripts/vm-desktop.sh: talk to QEMU over QMP.

    python3 -I scripts/vm_desktop_qmp.py port                      a free TCP port on 127.0.0.1
    python3 -I scripts/vm_desktop_qmp.py screendump SOCKET FILE    PPM, or PNG when FILE ends in .png
    python3 -I scripts/vm_desktop_qmp.py powerdown SOCKET          press the machine's power button
    python3 -I scripts/vm_desktop_qmp.py keys SOCKET KEY...        press each key (QMP qcode name), in turn
"""

import json
import pathlib
import socket
import sys


def qmp(path, *commands):
    """Run each (name, arguments) on one connection; every read is bounded by the socket timeout."""
    with socket.socket(socket.AF_UNIX) as sock:
        sock.settimeout(30)
        sock.connect(path)
        with sock.makefile("rw") as stream:
            stream.readline()  # the greeting
            for name, args in (("qmp_capabilities", None), *commands):
                stream.write(json.dumps({"execute": name, **({"arguments": args} if args else {})}) + "\n")
                stream.flush()
                while True:
                    line = stream.readline()
                    if not line:
                        sys.exit(f"vm-desktop: QMP {name}: the connection closed")
                    reply = json.loads(line)
                    if "error" in reply:
                        sys.exit(f"vm-desktop: QMP {name}: {reply['error']}")
                    if "return" in reply:
                        break


def main(argv):
    match argv:
        case ["port"]:
            with socket.socket() as sock:
                sock.bind(("127.0.0.1", 0))
                print(sock.getsockname()[1])
        case ["screendump", path, target]:
            arguments = {"filename": str(pathlib.Path(target).resolve())}
            if target.endswith(".png"):
                arguments["format"] = "png"
            qmp(path, ("screendump", arguments))
        case ["powerdown", path]:
            qmp(path, ("system_powerdown", None))
        case ["keys", path, *keys] if keys:
            qmp(path, *(("send-key", {"keys": [{"type": "qcode", "data": key}]}) for key in keys))
        case _:
            print(__doc__, file=sys.stderr)
            return 2
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
