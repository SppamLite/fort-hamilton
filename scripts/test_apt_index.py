import unittest
from datetime import datetime, timedelta, timezone

from apt_index import check_date


class IndexDateTest(unittest.TestCase):
    now = datetime(2026, 12, 21, 12, tzinfo=timezone.utc)
    release = "Suite: trixie\nDate: Mon, 21 Dec 2026 12:00:00 UTC\n"

    def test_signed_date_and_age(self):
        report = check_date(self.release, self.now + timedelta(days=7))
        self.assertIn("2026-12-21T12:00:00+00:00", report)
        self.assertIn("7 days", report)

    def test_stale_or_future(self):
        with self.assertRaisesRegex(ValueError, "older"):
            check_date(self.release, self.now + timedelta(days=7, seconds=1))
        with self.assertRaisesRegex(ValueError, "future"):
            check_date(self.release, self.now - timedelta(minutes=6))

    def test_missing_duplicate_or_invalid(self):
        for release in ("", self.release * 2, "Date: invalid", self.release.replace(" UTC", "")):
            with self.subTest(release=release), self.assertRaises(ValueError):
                check_date(release, self.now)
