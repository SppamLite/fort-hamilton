"""Exercise the built CLI through a PTY; never invoke a container runtime."""

import errno
import hashlib
import json
import os
from pathlib import Path
import pty
import select
import shutil
import subprocess
import tempfile
import termios
import time


ROOT = Path(__file__).resolve().parent.parent.parent
VALUE = b" dummy 'one' = $HOME \"two\" \\next "
MASK = "••••".encode()


def paste(data):
    return b"\x1b[200~" + data + b"\x1b[201~"


def session(directory, env, args, steps, status=0, *, rows=48, timeout=12, binary=ROOT / "fort"):
    master, slave = pty.openpty()
    termios.tcsetwinsize(slave, (rows, 140))
    proc = subprocess.Popen([binary, *args], cwd=directory, env=env,
                            stdin=slave, stdout=slave, stderr=slave)
    os.close(slave)
    output = bytearray()
    step = offset = 0
    deadline = time.monotonic() + timeout
    try:
        while time.monotonic() < deadline:
            if not select.select([master], [], [], 0.1)[0]:
                continue
            try:
                chunk = os.read(master, 65536)
            except OSError as exc:
                if exc.errno == errno.EIO:
                    break
                raise
            if not chunk:
                break
            output.extend(chunk)
            if step < len(steps) and steps[step][0] in output[offset:]:
                os.write(master, steps[step][1])
                offset = len(output)
                step += 1
        # Do not print captured terminal contents, even on failure.
        assert b"AGE-SECRET-KEY-" not in output and b"dummy" not in output
        assert step == len(steps), f"{args}: step {step + 1}/{len(steps)} expected {steps[step][0]!r}"
        assert proc.wait(timeout=2) == status, f"{args}: unexpected exit status"
        return output
    finally:
        if proc.poll() is None:
            proc.kill()
            proc.wait()
        os.close(master)


def main(root):
    dev, server, tools = root / "sandbox", root / "server", root / "bin"
    for path in (dev, server, tools):
        path.mkdir()
    # A closed PATH prevents an accidental call to a real Podman installation.
    env = dict(PATH=str(tools), TERM="xterm-256color", HOME=str(root))
    name = "bath-beach-sandbox"
    session(dev, env, [], [(b"Create secrets", b"\r"), (b"Key name", paste(name.encode()) + b"\r"),
                           (b"Save private key to", b"\r"), (b"y Confirm", b"y"),
                           (b"No rows.", b"n"), (b"[Done]", b"API_TOKEN\t" + paste(VALUE)),
                           (MASK, b"\x1b[B\r"), (b"Unsaved changes", b"\x1b[Z\r"), (b"Encrypted document saved", b"\x03")])
    key_file = root / f".config/fort/keys/{name}.private"
    key = key_file.read_bytes()
    prompt = f"Enter the private key for {name}:".encode()
    session(dev, env, [], [(b"Edit secrets", b"\r"), (prompt, paste(b"@" + os.fsencode(key_file))),
                           (MASK, b"\r"), (b"not a file path", paste(key)), (MASK, b"\r"),
                           (b"API_TOKEN", b"\x03")])
    # Only the encrypted document is transferred. Simulate a different HOME.
    env["HOME"] = str(server)
    path = server / f"{name}.fort.json"
    shutil.copyfile(dev / path.name, path)
    shutil.copyfile(ROOT / "examples/secret-api/compose.yaml", server / "compose.yaml")
    fake = tools / "podman"
    fake.write_text('''#!/usr/bin/python3
import hashlib, json, os, sys
from pathlib import Path
assert all('dummy' not in v and 'AGE-SECRET-KEY-' not in v for v in [*sys.argv, *os.environ.values()])
root = Path(__file__).parent
assert sys.argv[1] == '--remote=false'
op = sys.argv[2:4]
(root / ('probe' if op in (['compose', 'version'], ['image', 'inspect']) else 'called')).touch()
if op == ['compose', 'version']:
    print('podman version 6.2.1')
    print('podman-compose version 1.6.0')
elif op == ['image', 'inspect']: print('a' * 64 + ' sha256:' + 'b' * 64)
elif op == ['info', '--format']: print('true')
elif op == ['ps', '--all']:
    print((root / 'containers').read_text() if (root / 'started').exists() else '[]')
elif op == ['secret', 'create']:
    (root / 'digest').write_text(hashlib.sha256(sys.stdin.buffer.read()).hexdigest())
    scope, generation, _ = sys.argv[-2].rsplit('-', 2)
    labels = {'io.podman.compose.project': scope, 'com.docker.compose.project': scope,
              'com.docker.compose.service': 'api', 'com.docker.compose.container-number': '1',
              'io.fort-hamilton.generation': generation}
    (root / 'containers').write_text(json.dumps([dict(Id='a'*64, Names=['fort-secret-api'], State='running', Labels=labels)]))
elif op == ['compose', '--podman-path']:
    assert b'dummy' not in sys.stdin.buffer.read()
    (root / 'started').touch()
elif op != ['secret', 'ls']: sys.exit(1)
''')
    fake.chmod(0o700)
    (tools / "podman-compose").symlink_to(fake)
    good = path.read_bytes()
    legacy = server / ".fort.json"
    legacy.write_bytes(good)
    output = session(server, env, ["up"], [], status=1)
    assert b"keep exactly one" in output and b"Confirm launch" not in output and prompt not in output
    legacy.unlink()
    compose = server / "compose.yaml"
    original = compose.read_text()
    for setting, error in [("env_file: private-marker.env", b"env_file"),
                           ("environment: [API_TOKEN=private-marker]", b"environment")]:
        mixed = original.replace("type: mount", "type: env").replace("target: api-token", "target: API_TOKEN")
        compose.write_text(mixed.replace("    secrets:", f"    {setting}\n    secrets:"))
        output = session(server, env, ["up"], [], status=1)
        assert error in output and b"private-marker" not in output
        assert b"Confirm launch" not in output and prompt not in output
        assert not (tools / "probe").exists() and not (tools / "called").exists()
    compose.write_text(original)
    bad = json.loads(good)
    bad["mac"] = ("A" if bad["mac"][0] != "A" else "B") + bad["mac"][1:]
    path.write_text(json.dumps(bad))
    # At 15 rows this fixture needs two pages. Wait for each footer, not
    # page numbers: the terminal can redraw just the changed digits.
    steps = [("↓ Next".encode(), b"\x1b[B"), (b"y Confirm", b"y"), (prompt, paste(key)), (MASK, b"\r")]
    output = session(server, env, ["up"], steps, status=1, rows=15)
    assert b"Confirm launch" in output and b"authenticate" in output
    assert b"API_TOKEN" in output and b"/run/secrets/api-token" in output
    assert os.fsencode(path) in output and os.fsencode(server / "compose.yaml") in output
    assert (tools / "probe").exists() and not (tools / "called").exists()
    path.write_bytes(good)
    assert b"started" in session(server, env, ["up"], steps, rows=15)
    assert (tools / "started").exists()
    assert (tools / "digest").read_text() == hashlib.sha256(VALUE).hexdigest()
    assert set(server.iterdir()) == {path, server / "compose.yaml"}
    assert path.read_bytes() == good and b"AGE-SECRET-KEY-" not in good
    print("PASS: named setup, editor, transfer, rejected mixed sources and MAC, exact secret stdin, no server key file")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        main(Path(tmp))
