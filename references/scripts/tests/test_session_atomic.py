"""Tests for save_session() atomic write behavior in dep_session."""
import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent.parent))
import dep_session


class TestSaveSessionBasic(unittest.TestCase):

    def test_produces_valid_json(self):
        """save_session() writes valid JSON that round-trips cleanly."""
        session = {'session_version': 1, 'queue': ['a', 'b'], 'done': {}}
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / 'session.json'
            dep_session.save_session(path, session)
            data = json.loads(path.read_text(encoding='utf-8'))
        self.assertEqual(data, session)

    def test_output_ends_with_newline(self):
        """save_session() appends a trailing newline (POSIX text file convention)."""
        session = {'session_version': 1}
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / 'session.json'
            dep_session.save_session(path, session)
            raw = path.read_bytes()
        self.assertTrue(raw.endswith(b'\n'))

    def test_overwrites_existing_file(self):
        """save_session() replaces a pre-existing session file completely."""
        old = {'session_version': 1, 'queue': ['old']}
        new = {'session_version': 1, 'queue': ['new']}
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / 'session.json'
            dep_session.save_session(path, old)
            dep_session.save_session(path, new)
            data = json.loads(path.read_text(encoding='utf-8'))
        self.assertEqual(data['queue'], ['new'])


class TestSaveSessionAtomic(unittest.TestCase):

    def test_no_tmp_file_left_after_success(self):
        """After a successful save, no .tmp file remains on disk."""
        session = {'session_version': 1}
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / 'session.json'
            dep_session.save_session(path, session)
            tmp_path = path.with_suffix('.tmp')
        self.assertFalse(tmp_path.exists())

    def test_target_file_present_after_success(self):
        """The canonical session.json is present and readable after save."""
        session = {'session_version': 1, 'value': 42}
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / 'session.json'
            dep_session.save_session(path, session)
            self.assertTrue(path.exists())
            data = json.loads(path.read_text(encoding='utf-8'))
        self.assertEqual(data['value'], 42)

    def test_write_is_idempotent(self):
        """Calling save_session() twice with the same data produces identical output."""
        session = {'session_version': 1, 'queue': []}
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / 'session.json'
            dep_session.save_session(path, session)
            first = path.read_bytes()
            dep_session.save_session(path, session)
            second = path.read_bytes()
        self.assertEqual(first, second)

    def test_stale_tmp_from_prior_crash_is_overwritten(self):
        """A .tmp file left from a prior crash does not block the next save."""
        session = {'session_version': 1, 'recovered': True}
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / 'session.json'
            tmp_path = path.with_suffix('.tmp')
            # Simulate a crash mid-write: stale .tmp exists with corrupt content
            tmp_path.write_text('CORRUPT', encoding='utf-8')
            dep_session.save_session(path, session)
            data = json.loads(path.read_text(encoding='utf-8'))
        self.assertTrue(data['recovered'])
        self.assertFalse(tmp_path.exists())


if __name__ == '__main__':
    unittest.main()
