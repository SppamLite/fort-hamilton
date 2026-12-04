"""Black-box score for the compiled fort binary. Not exposed to the solver."""

import hashlib
import json
import os


PODMAN = '''#!/usr/bin/python3
import json, os, sys, time
args = sys.argv[1:]
with open('/fixture/argv.jsonl', 'a') as log:
    log.write(json.dumps([args, sorted(os.environ)]) + '\\n')
if 'info' in args:
    print('true')
elif 'version' in args:
    print('podman-compose version 1.6.0')
elif 'ps' in args or 'ls' in args or 'list' in args:
    mode = open('/fixture/mode').read()
    if mode == 'fail':
        print('dummy-private-stdout')
        sys.exit('dummy-private-stderr')
    if mode == 'hang':
        time.sleep(60)
    if mode == 'empty':
        print('[]' if any('json' in arg for arg in args) else '')
    else:
        rows = [dict(ID='017abc', Id='017abc', Names=['sample-running'], State='running', Status='Up 1 second'),
                dict(ID='026abc', Id='026abc', Names=['sample-stopped'], State='exited', Status='Exited (0)')]
        if any('json' in arg for arg in args):
            print(json.dumps(rows))
        else:
            print('017abc sample-running Up 1 second')
            print('026abc sample-stopped Exited (0)')
else:
    sys.exit('unexpected command')
'''


def measure(box, fixture, checks_ok):
    """Run only against local fixtures and return eight binary points."""
    bin_dir = fixture / 'bin'
    bin_dir.mkdir()
    (bin_dir / 'podman').write_text(PODMAN)
    (bin_dir / 'podman').chmod(0o700)
    (bin_dir / 'podman-compose').write_text('#!/bin/sh\nexit 98\n')
    (bin_dir / 'podman-compose').chmod(0o700)
    project, alias, other, missing = (fixture / p for p in ('project', 'alias', 'other', 'missing'))
    for directory in (project, alias, other, missing):
        directory.mkdir()
    for directory in (project, other):
        (directory / 'compose.yaml').write_text('services:\n  web:\n    image: localhost/demo:1\n')
    (alias / 'compose.yaml').symlink_to('../project/compose.yaml')
    log = fixture / 'argv.jsonl'
    mode = fixture / 'mode'
    poison = {k: 'dummy-private-env' for k in ('SOPS_AGE_KEY', 'DOCKER_HOST', 'CONTAINER_HOST', 'COMPOSE_FILE', 'AMBIENT_SECRET')}

    def call(args, directory=project, scenario='ok', timeout=17):
        log.write_text('')
        mode.write_text(scenario)
        result = box(['/work/fort', *args], cwd=f'/fixture/{directory.name}', fixture=fixture,
                     env={'PATH': '/fixture/bin', **poison}, timeout=timeout)
        commands = [json.loads(line) for line in log.read_text().splitlines()]
        return result, commands

    def display(result):
        return (result[0] == 0 and 'sample-running' in result[1] and 'sample-stopped' in result[1])

    def scope(path):
        digest = hashlib.sha256(f'/fixture/{path}/compose.yaml'.encode()).hexdigest()[:32]
        return f'label=io.podman.compose.project=fort-{digest}'

    def lists(args):
        # Permit Podman's `ps` and its equivalent `container ls/list` aliases.
        return 'ps' in args or ('container' in args and any(a in args for a in ('list', 'ls')))

    def selects(logs, label):
        return any(lists(args) and label in args + [arg.removeprefix('--filter=') for arg in args] and
                   any(arg in ('-a', '--all', '-aq', '-qa') for arg in args) for args, _ in logs)

    main_help, _ = call(['--help'])
    help_, help_cmds = call(['status', '--help'])
    invalid, invalid_cmds = call(['status', '--dummy-private-argument'])
    fresh, commands = call(['status'])
    (project / 'sops.json').write_text('dummy-private-broken-json')
    broken, _ = call(['status'])
    (project / 'other.sops.json').write_text('not read either')
    ambiguous, _ = call(['status'])
    same, same_cmds = call(['status'], alias)
    different, different_cmds = call(['status'], other)
    absent, absent_cmds = call(['status'], missing)
    os.mkdir(missing / 'compose.yaml')
    unusable, unusable_cmds = call(['status'], missing)
    failed, fail_cmds = call(['status'], scenario='fail')
    empty, empty_cmds = call(['status'], scenario='empty')
    hanging, hang_cmds = call(['status'], scenario='hang')
    (bin_dir / 'podman').rename(bin_dir / 'disabled')
    no_podman, no_podman_cmds = call(['status'])
    (bin_dir / 'disabled').rename(bin_dir / 'podman')

    scoped = selects(commands, scope('project'))
    return [
        checks_ok,
        all(result[0] == 0 and 'fort status' in result[1] for result in (main_help, help_)) and
        invalid[0] == 2 and 'dummy-private' not in ''.join(invalid[1:]) and not (help_cmds or invalid_cmds),
        all(map(display, (fresh, broken, ambiguous))) and scoped,
        scoped and display(same) and display(different) and selects(same_cmds, scope('project')) and
        selects(different_cmds, scope('other')) and not selects(different_cmds, scope('project')),
        all(result[0] not in (0, None) and 'compose' in ''.join(result[1:]).lower()
            for result in (absent, unusable)) and not (absent_cmds or unusable_cmds),
        bool(commands) and all(args[0] == '--remote=false' and not (set(keys) & poison.keys()) and
                               (selects([(args, keys)], scope('project')) or 'info' in args or
                                args[1:] == ['compose', 'version']) and
                               not (set(args) & {'rm', 'stop', 'up', 'down', 'secret', 'run'}) for args, keys in commands),
        failed[0] not in (0, None) and 'dummy-private' not in ''.join(failed[1:]) and selects(fail_cmds, scope('project')) and
        empty[0] == 0 and selects(empty_cmds, scope('project')) and no_podman[0] not in (0, None) and not no_podman_cmds,
        hanging[0] not in (0, None) and selects(hang_cmds, scope('project')),
    ]
