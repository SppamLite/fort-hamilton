import hashlib
import json
from pathlib import Path
import tempfile
import unittest

from probes import measure
from run import blind_diff, decide, git, solve


class EvalTests(unittest.TestCase):
    def test_two_point_threshold_and_invalid_trials(self):
        rows = [{'condition': arm, 'score': s, 'valid': True}
                for arm, scores in zip('ABC', ([8, 8, 9], [5, 6, 7], [3, 4, 10])) for s in scores]
        self.assertEqual(decide(rows), {'winner': 'A', 'medians': {'A': 8, 'B': 6, 'C': 4}})
        rows[0]['score'] = rows[1]['score'] = 7
        self.assertEqual(decide(rows)['winner'], 'B')
        rows[4]['score'] = 5
        rows[5]['score'] = 5
        self.assertEqual(decide(rows)['winner'], 'A')
        rows[0]['valid'] = False
        self.assertIsNone(decide(rows)['winner'])

    def test_context_listing_is_not_reading_or_auto_loading(self):
        with tempfile.TemporaryDirectory() as tmp:
            tmp = Path(tmp)
            work = tmp / 'work'
            work.mkdir()
            docs = {'AGENTS.md': 'root-only marker', 'guide.md': 'read marker', 'unused.md': 'never sent marker'}
            for name, value in docs.items():
                (work / name).write_text(value)
            trace = tmp / 'trace.jsonl'
            trace.touch()
            actions = iter([{'op': 'list'}, {'op': 'read', 'path': 'guide.md'}, {'op': 'done'}])
            audit = solve(lambda _: (json.dumps(next(actions)), None), work, None, docs, trace)
            self.assertEqual(audit, {'valid': True, 'auto_loaded': ['AGENTS.md'], 'opened': ['guide.md'],
                                     'never_opened': ['AGENTS.md', 'unused.md']})
            self.assertIn('root-only marker', trace.read_text())
            self.assertIn('read marker', trace.read_text())
            self.assertNotIn('never sent marker', trace.read_text())

    def test_blinded_diff_excludes_metadata_and_keeps_new_tests(self):
        with tempfile.TemporaryDirectory() as tmp:
            work = Path(tmp)
            git('init', '-q', cwd=work)
            for d in ('cmd', 'internal'):
                (work / d).mkdir()
                (work / d / 'file.go').write_text('package demo\n')
            git('add', '-A', cwd=work)
            git('-c', 'user.name=Demo', '-c', 'user.email=d@localhost', '-c', 'commit.gpgsign=false',
                'commit', '-qm', 'condition A', cwd=work)
            (work / 'AGENTS.md').write_text('private context')
            (work / 'cmd' / 'status_test.go').write_text('package demo\n')
            diff = blind_diff(work)
            self.assertIn('status_test.go', diff)
            self.assertNotIn('\nindex ', diff)
            self.assertNotIn('private context', diff)
            self.assertNotIn('condition A', diff)

    def test_probe_calibration_accepts_good_command_and_detects_env_leak(self):
        for leaks in (False, True):
            with tempfile.TemporaryDirectory() as tmp:
                def box(cmd, *, cwd, fixture, env, timeout):
                    args = cmd[1:]
                    if args in (['--help'], ['status', '--help']):
                        return 0, 'Usage: fort status', ''
                    if len(args) != 1:
                        return 2, '', 'invalid argument'
                    if cwd.endswith('/missing'):
                        return 1, '', 'missing Compose file'
                    if not (fixture / 'bin' / 'podman').exists():
                        return 1, '', 'missing Podman'
                    project = 'other' if cwd.endswith('/other') else 'project'
                    name = hashlib.sha256(f'/fixture/{project}/compose.yaml'.encode()).hexdigest()[:32]
                    argv = ['--remote=false', 'ps', '-a', '--filter', 'label=io.podman.compose.project=fort-' + name]
                    (fixture / 'argv.jsonl').write_text(json.dumps([argv, list(env) if leaks else ['PATH']]))
                    mode = (fixture / 'mode').read_text()
                    if mode == 'empty':
                        return 0, '', ''
                    if mode in {'fail', 'hang'}:
                        return 1, '', 'status failed'
                    return 0, 'sample-running\nsample-stopped\n', ''

                self.assertEqual(measure(box, Path(tmp), True), [True] * 5 + [not leaks, True, True])


if __name__ == '__main__':
    unittest.main()
