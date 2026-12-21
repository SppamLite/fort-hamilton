#!/usr/bin/env python3
"""Exercise Fort against the local rootless Podman store using public dummy data."""

import argparse
import errno

import functools
import hashlib
import os
import platform
import pathlib
import pty
import re
import select
import shutil
import signal

import subprocess
import tempfile
import termios
import time

from offline import session

HERE = pathlib.Path(__file__).resolve().parent
REPO = HERE.parent.parent

IMAGE = "docker.io/library/busybox:1.38.0"
VALUES = (b" private-sample-first 'one' \"two\" \\next ", b"private-sample-env", b"private-sample-rotated")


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


def create_fixtures(directory, debian):
    if debian:
        command = [HERE / "fixtures.test", "-test.run=^TestLaunchFixtures$"]
    else:
        command = ["go", "test", "-mod=readonly", "-count=1", "-run", "^TestLaunchFixtures$", "./examples/podman-secrets-smoke"]
    subprocess.run(command, cwd=directory if debian else REPO,
                   env=dict(os.environ, FORT_SMOKE_DIR=str(directory)), check=True, timeout=120)
    return directory / "fixtures"


def confirm_up(binary, project, env, unlock=None, expected_error=None, wrong_key=False):
    master, slave = pty.openpty()
    termios.tcsetwinsize(slave, (48, 140))
    args = [binary, "up"]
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
            if unlock is None:
                assert b"Confirm launch" not in captured and b"Enter the private key for" not in captured, "preflight reached review or unlock"
                continue
            if not confirmed:
                assert b"Enter the private key for" not in captured, "unlock before review"
                if b"Confirm launch" in captured and b"y Confirm" in captured:
                    os.write(master, b"y")
                    confirmed = True
                continue
            if not entered and b"Enter the private key for fort-smoke:" in captured:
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
            assert confirmed, "missing launch review"
            assert submitted, "missing named unlock prompt or masked input"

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


def check_logs(binary, project, env, name):
    # Make the 100-line tail fit without scrolling; assert the stopped state in the picker.
    output = session(project, dict(env, TERM="xterm-256color"), [], [
        (b"Create secrets", b"\x1b[A\r"),
        (os.fsencode(name) + b"  [exited]", b"\r"),
        (b"fort-smoke-log-stderr", b"\x1b"),
        (b"Container logs", b"\x1b"),
        (b"FORT HAMILTON", b"q"),
    ], rows=120, timeout=32, binary=binary)
    assert b"private-sample-" not in output
    # The first two stdout lines fall outside the 100-line tail.
    lines = {int(n) for n in re.findall(rb"fort-smoke-log-stdout-(\d+)", output)}
    assert lines == set(range(3, 102)), "unexpected stdout lines in the Logs tail"


def check_baseline(binary, runtime, provider, env):
    env['PODMAN_COMPOSE_PROVIDER'] = provider
    assert runtime('--version') == 'podman version 5.4.2', 'Expected Podman 5.4.2.'
    assert 'podman-compose version 1.3.0' in runtime('compose', 'version').splitlines(), 'Expected podman-compose 1.3.0.'
    assert not runtime('ps', '-aq') and not runtime('pod', 'ps', '-q') and not runtime('secret', 'ls', '-q'), \
        'Use a disposable account with no containers, pods or secrets.'
    version = subprocess.check_output([binary, '--version'], text=True, timeout=10).strip()
    print(f'Debian 13 amd64, rootless Podman 5.4.2, podman-compose 1.3.0, {version}')
    print('Fort SHA256:', hashlib.sha256(binary.read_bytes()).hexdigest())
    print('BusyBox image ID:', runtime('images', '--no-trunc', '-q', IMAGE), flush=True)


def debian_compose(network):
    # The application reads both secrets at startup. Serve only a digest of dummy data.
    app = COMPOSE.replace('    network_mode: none\n', '').replace(
        '        seq 101',
        '        set -e\n'
        '        mkdir -p /tmp/www\n'
        '        (cat /run/secrets/app-token; printenv FORT_SMOKE_TOKEN) | sha256sum > /tmp/www/proof\n'
        '        httpd -p 8080 -h /tmp/www\n'
        '        seq 101')
    return app.replace('\nsecrets:\n', f'''
  observer:
    image: {IMAGE}
    depends_on: [check]
    command: ["sleep", "86400"]
networks:
  default:
    name: {network}
    external: true
secrets:
''')


def check_application(runtime, observer, expected_env):
    runtime('exec', observer, 'sh', '-ec',
            'test ! -e /run/secrets/app-token && test -z "${FORT_SMOKE_TOKEN+x}"')
    expected = hashlib.sha256(VALUES[0] + expected_env + b'\n').hexdigest()
    for _ in range(15):
        result = runtime('exec', observer, 'sh', '-c', 'wget -q -T 1 -O - http://check:8080/proof || :')
        if result and result.split()[0] == expected:
            return
        time.sleep(0.25)
    raise AssertionError('Observer did not receive proof of the expected application credentials.')


def self_test(binary):
    with tempfile.TemporaryDirectory(prefix='fort-kit-') as directory:
        root = pathlib.Path(directory)
        fixtures = create_fixtures(root, True)
        project = root / 'project'
        project.mkdir()
        (fixtures / 'initial.json').rename(project / 'fort-smoke.fort.json')
        (project / 'compose.yaml').write_text(debian_compose('fort-offline'))
        stub = root / 'podman'
        stub.write_text('''#!/bin/sh
case "$*" in
  '--remote=false compose version') /bin/cat "$HOME/version" ;;
  '--remote=false info --format {{.Host.Security.Rootless}}') echo true ;;
  '--remote=false image inspect --format {{.Id}} {{.Digest}} '*)
    test -f "$HOME/image" || exit 1
    /bin/cat "$HOME/image"
    /bin/rm "$HOME/image" ;;
  '--remote=false ps --all --no-trunc --format json') echo '[]' ;;
  *) : > "$HOME/unexpected"; exit 125 ;;
esac
''')
        stub.chmod(0o700)
        (root / 'podman-compose').symlink_to(stub)
        env = dict(PATH=str(root), HOME=str(root))
        for provider, podman, error in [
            ('1.2.9', '5.4.2', b'needs podman-compose 1.3.0'),
            ('2.0.0', '6.2.1', b'needs podman-compose 1.3.0'),
            ('1.3.0', '5.4.1', b'needs Podman 5.4.2'),
            ('1.3.0', '5.4.2', None),
            ('1.6.0', '6.2.1', None),
        ]:
            (root / 'version').write_text(f'podman-compose version {provider}\npodman version {podman}\n')
            if error:
                confirm_up(binary, project, env, expected_error=error)
            else:
                (root / 'image').write_text('a' * 64 + ' sha256:' + 'b' * 64)
                confirm_up(binary, project, env, (fixtures / 'launch.private').read_bytes(),
                           expected_error=b'not available in the local Podman store')
        assert not (root / 'unexpected').exists(), 'Unexpected runtime call during preflight.'
    print('PASS: offline Debian kit, version gate and missing-image preflight. No containers ran.')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--self-test", action="store_true", help="test the kit without Podman or containers")
    mode.add_argument("--debian13", action="store_true", help="require a disposable Debian 13 amd64 account and the acceptance kit")
    parser.add_argument("--binary", type=pathlib.Path, help="test this exact executable instead of the default build")
    args = parser.parse_args()
    if not __debug__ or os.geteuid() == 0:
        raise SystemExit("Use an unprivileged account and Python without -O.")
    if args.self_test:
        return self_test((args.binary or HERE / 'fort').resolve(strict=True))
    if args.debian13:
        release = platform.freedesktop_os_release()
        if (release.get("ID"), release.get("VERSION_ID"), platform.machine()) != ("debian", "13", "x86_64"):
            raise SystemExit("This test requires Debian 13 amd64.")
    binary = (args.binary or (HERE if args.debian13 else REPO) / "fort").resolve(strict=True)
    real = shutil.which("podman")
    provider = shutil.which("podman-compose")
    assert real and provider and os.path.isabs(real) and os.path.isabs(provider), "Use absolute Podman and podman-compose paths."
    if args.debian13:
        assert real == '/usr/bin/podman' and provider == '/usr/bin/podman-compose', 'Use the Debian packaged tools on PATH.'
        assert (HERE / 'fixtures.test').is_file(), 'Run from the acceptance kit.'
    else:
        assert shutil.which('go'), 'Install Go first.'
    podman = [real, "--remote=false"]
    env = {name: value for name, value in os.environ.items() if name in {
        "HOME", "PATH", "XDG_RUNTIME_DIR", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME",
    }}

    def runtime(*args):
        return subprocess.check_output([*podman, *args], env=env, text=True, timeout=30).strip()

    assert runtime("info", "--format", "{{.Host.Security.Rootless}}") == "true", "Use local rootless Podman."
    if args.debian13:
        check_baseline(binary, runtime, provider, env)
    subprocess.run([*podman, "image", "exists", IMAGE], env=env, check=True, timeout=15)
    with tempfile.TemporaryDirectory(prefix="fort-up-smoke-", dir="/tmp") as directory:
        path = pathlib.Path(directory).resolve()
        fixtures = create_fixtures(path, args.debian13)
        key = fixtures / "launch.private"

        project = path / "project"
        project.mkdir()
        compose = project / "compose.yaml"
        scope = "fort-" + hashlib.sha256(os.fsencode(compose)).hexdigest()[:32]
        definition = debian_compose(scope) if args.debian13 else COMPOSE
        compose.write_text(definition)
        encrypted = project / "fort-smoke.fort.json"
        (project / ".env").write_text("FORT_SMOKE_TOKEN=do-not-load\n")
        test_env = dict(env, PATH=f"{path}:{env['PATH']}", AMBIENT_SECRET="private-sample-ambient")
        up = functools.partial(confirm_up, binary, project, test_env)
        recorder = path / "podman"
        called = path / "podman-called"
        violation = path / "violation"
        recorder.write_text(f"""#!/usr/bin/env python3
import os
import pathlib
import sys
args = sys.argv[1:]
if args != ['--remote=false', 'compose', 'version'] and args[:1] != ['--version'] and args[:3] != ['--remote=false', 'image', 'inspect']:
    pathlib.Path({str(called)!r}).touch()
if any('private-sample-' in a or 'AGE-SECRET-KEY-' in a for a in [*args, *os.environ.values()]):
    pathlib.Path({str(violation)!r}).touch()
    sys.exit(1)
command = args[1:] if args and args[0] == '--remote=false' else args
no_pull = '--pull=never' in command or any(command[i:i+2] == ['--pull', 'never'] for i in range(len(command)))
if command and ((command[0] in ('create', 'run') and not no_pull) or command[0] in ('pull', 'build')):
    pathlib.Path({str(violation)!r}).touch()
    sys.exit(1)
if command and command[0] in ('create', 'run') and 'com.docker.compose.service=observer' in command:
    fault = pathlib.Path({str(path / 'fail-observer')!r})
    if fault.exists():
        fault.rename(fault.with_name('injected'))
        sys.exit(125)
os.execv({real!r}, [{real!r}, *args])
""")
        recorder.chmod(0o700)


        def ids():
            return set(runtime("secret", "ls", "-q", "--filter", f"name=^{scope}-").split())

        def containers(service=None):
            filters = ['--filter', f'label=com.docker.compose.project={scope}']
            if service:
                filters.extend(['--filter', f'name=^{scope}_{service}_1$'])
            return runtime('ps', '-aq', '--no-trunc', *filters).split()

        def pods():
            return runtime("pod", "ps", "-q", "--no-trunc", "--filter", f"name=^pod_{scope}$").split()

        def check_values(expected_env):
            (container,) = containers('check')
            if args.debian13:
                (observer,) = containers('observer')
                assert set(containers()) == {container, observer}
                check_application(runtime, observer, expected_env)
                for member in (observer, container):
                    logs = subprocess.check_output([*podman, 'logs', member], env=env, stderr=subprocess.STDOUT, timeout=10)
                    assert b'private-sample-' not in logs and b'AGE-SECRET-KEY-' not in logs, 'Secret in container logs.'
            file_hash = runtime("exec", container, "sha256sum", "/run/secrets/app-token").split()[0]
            env_hash = runtime("exec", container, "sh", "-c", 'printf "%s" "$FORT_SMOKE_TOKEN" | sha256sum').split()[0]
            assert file_hash == hashlib.sha256(VALUES[0]).hexdigest(), "mounted bytes did not match"
            assert env_hash == hashlib.sha256(expected_env).hexdigest(), "environment bytes did not match"
            return container

        assert not ids() and not containers() and not pods(), "smoke project already has Podman resources"
        network = None
        try:
            if args.debian13:
                network = runtime('network', 'create', '--internal', scope)
                assert network == scope, 'Unexpected network name.'
            compose.unlink()
            up(expected_error=b"needs a regular compose.yaml")
            compose.write_text(definition)

            up(expected_error=b"needs a .fort.json or <name>.fort.json")
            initial = fixtures / "initial.json"
            encrypted.symlink_to(initial)
            up(expected_error=b"encrypted document must be a regular file")
            encrypted.unlink()
            initial.rename(encrypted)
            up((fixtures / "wrong.private").read_bytes(), wrong_key=True)
            assert not called.exists(), "failed discovery or unlock invoked more than version and image probes"
            assert not ids() and not containers() and not pods(), "failed discovery or unlock started the stack"

            up(key.read_bytes())
            assert called.exists(), "launch bypassed the Podman recorder"
            for file in project.iterdir():
                if file.is_file() and not file.is_symlink():
                    data = file.read_bytes()
                    assert b"AGE-SECRET-KEY-" not in data and b"private-sample-" not in data, "plaintext left in project"
            original_container = check_values(VALUES[1])
            old_ids = ids()
            assert len(old_ids) == 2, "Fort should stage exactly the two selected keys"
            compose.write_text(definition.replace(IMAGE, f"localhost/{scope}-missing:1"))
            up(expected_error=b"not available in the local Podman store")
            assert ids() == old_ids and check_values(VALUES[1]) == original_container, "failed preflight changed the stack"
            if args.debian13:
                reserved = scope + '-reserved'
                foreign = runtime('create', '--pull=never', '--network=none', '--name', reserved, IMAGE, 'sleep', '300')
                assert re.fullmatch(r'[0-9a-f]{64}', foreign)
                try:
                    compose.write_text(definition.replace('  check:\n', f'  check:\n    container_name: {reserved}\n'))
                    up(key.read_bytes(), expected_error=b'not uniquely owned')
                    assert runtime('ps', '-aq', '--no-trunc', '--filter', f'name=^{reserved}$') == foreign
                    assert runtime('inspect', '--format', '{{.State.Running}}', foreign) == 'false'
                    assert ids() == old_ids and check_values(VALUES[1]) == original_container
                finally:
                    runtime('rm', foreign)
            compose.write_text(definition)
            (fixtures / "rotated.json").replace(encrypted)
            if args.debian13:
                (path / 'fail-observer').touch()
                up(key.read_bytes(), expected_error=b'staged secrets were retained')
                assert (path / 'injected').exists(), 'Observer failure was not exercised.'
                (partial,) = containers('check')
                assert partial != original_container and not containers('observer'), 'Expected only the updated app.'
                retained = ids()
                assert old_ids < retained and len(retained) == 4, 'Failed launch did not retain both generations.'
                old_ids = retained
            up(key.read_bytes())
            rotated_container = check_values(VALUES[2])
            assert rotated_container != original_container, "rotation did not recreate the container"
            new_ids = ids()
            assert len(new_ids) == 2 and not new_ids & old_ids, "old secrets were not pruned"
            runtime("restart", "--time", "2", rotated_container)
            check_values(VALUES[2])

            assert re.fullmatch(r"[0-9a-f]{64}", rotated_container), "expected a full Podman container ID"
            name = runtime("inspect", "--format", "{{.Name}}", rotated_container).lstrip("/")
            if args.debian13:
                (observer,) = containers('observer')
                runtime('rm', '-f', '-t', '2', observer)
            runtime("stop", "--time", "5", rotated_container)
            encrypted.unlink()
            key.unlink()
            (fixtures / "wrong.private").unlink()
            inspection_env = dict(env, PATH=test_env["PATH"])

            check_logs(binary, project, inspection_env, name)
            assert not violation.exists(), "a value reached Podman argv/env or pulling was attempted"
        finally:
            for container in containers():
                runtime("rm", "-f", "-t", "2", container)
            for secret in ids():
                runtime("secret", "rm", secret)
            # Compose can recreate the pod during rotation. Remove only the final empty pod.
            for pod in pods():
                runtime("pod", "rm", pod)
            if network:
                runtime('network', 'rm', scope)
        assert not ids() and not containers() and not pods(), "fixture cleanup left Podman resources behind"
    if args.debian13:
        print('PASS: service isolation, network credential proof, name collision, partial failure and recovery.')
    print("PASS: Fort launch, mounted and env secrets, missing-image preflight, rotation, restart, status, logs, and cleanup.")


if __name__ == "__main__":
    main()
