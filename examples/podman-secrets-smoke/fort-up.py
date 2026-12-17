#!/usr/bin/env python3
"""Exercise Fort against the local rootless Podman store using public dummy data."""

import errno
import fcntl
import hashlib

import os
import pathlib
import pty
import re
import select
import shutil
import signal
import struct
import subprocess
import tempfile
import termios
import time

REPO = pathlib.Path(__file__).resolve().parents[2]

IMAGE = "docker.io/library/busybox:1.38.0"
VALUES = (b" private-sample-first\nsecond line \n", b"private-sample-env", b"private-sample-rotated")
LOGS_PROMPT = b"Container number (Enter to cancel): "

COMPOSE = f"""services:
  check:
    image: {IMAGE}
    pull_policy: always
    network_mode: none
    command:
      - sh
      - -c
      - |
        trap 'echo fort-smoke-log-stderr >&2; exit 0' TERM
        seq 101 | sed 's/^/fort-smoke-log-stdout-/'
        while true; do sleep 1; done
    secrets:
      - source: smoke-file
        target: app-token
      - source: smoke-env
        target: FORT_SMOKE_TOKEN
        type: env
secrets:
  smoke-file: {{x-fort-sops: APP_ENV}}
  smoke-env: {{x-fort-sops: API_TOKEN}}
  unused: {{x-fort-sops: OPTIONAL_VALUE}}
"""


def create_fixtures(directory):
    subprocess.run(
        ["go", "test", "-mod=readonly", "-count=1", "-run", "^TestLaunchFixtures$", "./examples/podman-secrets-smoke"],
        cwd=REPO, env=dict(os.environ, FORT_SMOKE_DIR=str(directory)), check=True, timeout=120,
    )
    return directory / "fixtures"


def confirm_up(project, env, unlock=None, expected_error=None, wrong_key=False):
    master, slave = pty.openpty()
    fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 100, 0, 0))
    args = [REPO / "fort", "up"]
    process = subprocess.Popen(args, cwd=project, env=dict(env, TERM="xterm-256color"), stdin=slave, stdout=slave, stderr=slave)
    os.close(slave)
    captured = bytearray()
    confirmed = entered = submitted = canceled = False
    deadline = time.monotonic() + 45
    try:
        while time.monotonic() < deadline:
            if not select.select([master], [], [], 0.1)[0]:
                continue
            try:
                chunk = os.read(master, 65536)
            except OSError as error:
                if error.errno != errno.EIO:
                    raise
                break  # Linux PTYs report EIO when their slave closes.
            if not chunk:
                break
            captured.extend(chunk)
            if not confirmed and b"y Confirm" in captured:
                assert unlock is not None, "unexpected launch confirmation"
                os.write(master, b"y")
                confirmed = True
            if confirmed and not entered and b"Enter the private key for fort-smoke:" in captured:
                os.write(master, b"\x1b[200~" + unlock + b"\x1b[201~")
                entered = True
            if entered and not submitted and "••••".encode() in captured:
                os.write(master, b"\r")
                submitted = True
            if wrong_key and submitted and not canceled and b"match fort-smoke" in captured:
                os.write(master, b"\x1b")
                canceled = True
        code = process.wait(timeout=1)
        assert b"private-sample-" not in captured and b"AGE-SECRET-KEY-" not in captured
        if unlock is not None:
            assert submitted, "missing named unlock prompt or masked input"
            if unlock.startswith(b"@"):
                assert unlock not in captured, "private key path was echoed"
        if wrong_key:
            assert canceled and code == 1 and b"fort up: canceled" in captured, "expected wrong-key retry and cancellation"
        elif expected_error:
            assert code == 1 and expected_error in captured, f"expected launch error: {expected_error!r}"
        else:
            assert code == 0, "fort up failed"
            assert b"health was not checked" in captured and b"Warning:" not in captured
    finally:
        if process.poll() is None:
            process.send_signal(signal.SIGTERM)
            process.wait(timeout=18)
        os.close(master)


def check_status(project, env, name):
    result = subprocess.run(
        [REPO / "fort", "status"], cwd=project, env=env,
        stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=30,
    )
    output = result.stdout + result.stderr
    assert "private-sample-" not in output and "AGE-SECRET-KEY-" not in output
    assert result.returncode == 0, "fort status failed: " + output
    assert any(name in row and re.search(r"\bexited\b", row) for row in result.stdout.splitlines()), (
        f"fort status did not list {name} as exited: {result.stdout}"
    )


def check_logs(project, env, name):
    master, slave = pty.openpty()
    process = None
    captured = bytearray()
    selected = False
    try:
        try:
            process = subprocess.Popen(
                [REPO / "fort", "logs"], cwd=project, env=env,
                stdin=slave, stdout=slave, stderr=slave,
            )
        finally:
            os.close(slave)
        deadline = time.monotonic() + 30
        while time.monotonic() < deadline:
            if not select.select([master], [], [], 0.1)[0]:
                continue
            try:
                chunk = os.read(master, 65536)
            except OSError as error:
                if error.errno != errno.EIO:
                    raise
                break  # Linux PTYs report EIO when their slave closes.
            if not chunk:
                break
            captured.extend(chunk)
            if not selected and LOGS_PROMPT in captured:
                os.write(master, b"1\r")
                selected = True
        assert b"private-sample-" not in captured and b"AGE-SECRET-KEY-" not in captured
        output = captured.decode(errors="replace")
        assert selected, "fort logs did not show the selection prompt: " + output
        assert process.wait(timeout=1) == 0, "fort logs failed: " + output
        menu = output.partition(LOGS_PROMPT.decode())[0]
        assert any(re.match(r"\s*\[?1\b", row) and name in row for row in menu.splitlines()), (
            f"fort logs did not list {name} as option 1: {menu}"
        )
        lines = [line for line in output.splitlines() if line.startswith("fort-smoke-log-")]
        # The first two stdout lines fall outside the 100-line tail.
        expected_stdout = [f"fort-smoke-log-stdout-{i}" for i in range(3, 102)]
        stderr_line = "fort-smoke-log-stderr"
        assert lines.count(stderr_line) == 1, "expected one stderr line in fort logs: " + output
        assert [line for line in lines if line != stderr_line] == expected_stdout, (
            "unexpected stdout lines in fort logs tail: " + output
        )
    finally:
        os.close(master)
        if process is not None and process.poll() is None:
            process.kill()
            process.wait(timeout=5)


def main():
    real = shutil.which("podman")
    assert real and shutil.which("podman-compose") and shutil.which("go"), "Install Podman, podman-compose and Go first."
    podman = [real, "--remote=false"]
    env = {name: value for name, value in os.environ.items() if name in {
        "HOME", "PATH", "XDG_RUNTIME_DIR", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME",
    }}

    def runtime(*args):
        return subprocess.check_output([*podman, *args], env=env, text=True).strip()

    assert runtime("info", "--format", "{{.Host.Security.Rootless}}") == "true", "Use local rootless Podman."
    subprocess.run([*podman, "image", "exists", IMAGE], env=env, check=True)
    with tempfile.TemporaryDirectory(prefix="fort-up-smoke-", dir="/tmp") as directory:
        path = pathlib.Path(directory).resolve()
        fixtures = create_fixtures(path)
        key = fixtures / "launch.private"
        key_path = b"@" + os.fsencode(key)
        project = path / "project"
        project.mkdir()
        compose = project / "compose.yaml"
        compose.write_text(COMPOSE)
        scope = "fort-" + hashlib.sha256(os.fsencode(compose)).hexdigest()[:32]
        encrypted = project / ".fort.json"
        (project / ".env").write_text("FORT_SMOKE_TOKEN=do-not-load\n")
        test_env = dict(env, PATH=f"{path}:{env['PATH']}", AMBIENT_SECRET="private-sample-ambient")
        recorder = path / "podman"
        called = path / "podman-called"
        violation = path / "violation"
        recorder.write_text(f"""#!/usr/bin/env python3
import os
import pathlib
import sys
pathlib.Path({str(called)!r}).touch()
args = sys.argv[1:]
if any('private-sample-' in a or 'AGE-SECRET-KEY-' in a for a in [*args, *os.environ.values()]):
    pathlib.Path({str(violation)!r}).touch()
    sys.exit(1)
command = args[1:] if args and args[0] == '--remote=false' else args
if command and ((command[0] == 'create' and '--pull=never' not in command) or command[0] in ('pull', 'build')):
    pathlib.Path({str(violation)!r}).touch()
    sys.exit(1)
os.execv({real!r}, [{real!r}, *args])
""")
        recorder.chmod(0o700)


        def ids():
            return set(runtime("secret", "ls", "-q", "--filter", f"name=^{scope}-").split())

        def containers():
            return runtime("ps", "-aq", "--no-trunc", "--filter", f"label=com.docker.compose.project={scope}").split()

        def pods():
            return runtime("pod", "ps", "-q", "--no-trunc", "--filter", f"name=^pod_{scope}$").split()

        def check_values(expected_env):
            (container,) = containers()
            file_hash = runtime("exec", container, "sha256sum", "/run/secrets/app-token").split()[0]
            env_hash = runtime("exec", container, "sh", "-c", 'printf "%s" "$FORT_SMOKE_TOKEN" | sha256sum').split()[0]
            assert file_hash == hashlib.sha256(VALUES[0]).hexdigest(), "mounted bytes did not match"
            assert env_hash == hashlib.sha256(expected_env).hexdigest(), "environment bytes did not match"
            return container

        assert not ids() and not containers() and not pods(), "smoke project already has Podman resources"
        try:
            compose.unlink()
            confirm_up(project, test_env, expected_error=b"needs a regular compose.yaml")
            compose.write_text(COMPOSE)

            confirm_up(project, test_env, expected_error=b"needs .fort.json")
            initial = fixtures / "initial.json"
            encrypted.symlink_to(initial)
            confirm_up(project, test_env, expected_error=b".fort.json must be a regular file")
            encrypted.unlink()
            initial.rename(encrypted)
            confirm_up(project, test_env, (fixtures / "wrong.private").read_bytes(), wrong_key=True)
            assert not called.exists(), "failed discovery or unlock invoked Podman"
            assert not ids() and not containers() and not pods(), "failed discovery or unlock started the stack"

            confirm_up(project, test_env, key.read_bytes())
            assert called.exists(), "launch bypassed the Podman recorder"
            for file in project.iterdir():
                if file.is_file() and not file.is_symlink():
                    data = file.read_bytes()
                    assert b"AGE-SECRET-KEY-" not in data and b"private-sample-" not in data, "plaintext left in project"
            original_container = check_values(VALUES[1])
            old_ids = ids()
            assert len(old_ids) == 2, "Fort should stage exactly the two selected keys"
            compose.write_text(COMPOSE.replace(IMAGE, f"localhost/{scope}-missing:1"))
            confirm_up(project, test_env, key_path, expected_error=b"not available in the local Podman store")
            assert ids() == old_ids and check_values(VALUES[1]) == original_container, "failed preflight changed the stack"
            compose.write_text(COMPOSE)
            (fixtures / "rotated.json").replace(encrypted)
            confirm_up(project, test_env, key_path)
            rotated_container = check_values(VALUES[2])
            assert rotated_container != original_container, "rotation did not recreate the container"
            new_ids = ids()
            assert len(new_ids) == 2 and not new_ids & old_ids, "old secrets were not pruned"
            runtime("restart", "--time", "2", rotated_container)
            check_values(VALUES[2])

            assert re.fullmatch(r"[0-9a-f]{64}", rotated_container), "expected a full Podman container ID"
            name = runtime("inspect", "--format", "{{.Name}}", rotated_container).lstrip("/")
            runtime("stop", "--time", "5", rotated_container)
            encrypted.unlink()
            key.unlink()
            (fixtures / "wrong.private").unlink()
            inspection_env = dict(env, PATH=test_env["PATH"])
            check_status(project, inspection_env, name)
            check_logs(project, inspection_env, name)
            assert not violation.exists(), "a value reached Podman argv/env or pulling was attempted"
        finally:
            for container in containers():
                runtime("rm", "-f", "-t", "2", container)
            for secret in ids():
                runtime("secret", "rm", secret)
            # Compose can recreate the pod during rotation. Remove only the final empty pod.
            for pod in pods():
                runtime("pod", "rm", pod)
        assert not ids() and not containers() and not pods(), "fixture cleanup left Podman resources behind"
    print("Fort launch, mounted and env secrets, missing-image preflight, rotation, restart, status, logs, and cleanup passed.")


if __name__ == "__main__":
    main()
