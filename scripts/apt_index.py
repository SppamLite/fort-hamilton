"""Report the age of Cloudsmith's authenticated Debian 13 index."""

import subprocess
import sys
from datetime import datetime, timedelta, timezone
from email.utils import parsedate_to_datetime
from pathlib import Path
from tempfile import TemporaryDirectory

SOURCE = Path(__file__).resolve().parents[1] / "docs/fort-hamilton.sources"
# Alert maintainers, not APT clients, while we measure the refresh interval.
MAX_AGE = timedelta(days=7)


def signed_release():
    source = SOURCE.read_text(encoding="ascii")
    fields, key = source.split("Signed-By:\n")
    uri, = [line.removeprefix("URIs: ") for line in fields.splitlines() if line.startswith("URIs: ")]
    armor = key.replace("\n .\n", "\n\n").replace("\n ", "\n").lstrip()
    with TemporaryDirectory() as work:
        keyring = str(Path(work).resolve() / "cloudsmith.gpg")
        subprocess.run(["gpg", "--no-options", "--batch", "--dearmor", "-o", keyring],
                       input=armor.encode("ascii"), check=True)
        subprocess.run(["curl", "-fsSL", "--proto", "=https", "--max-time", "60",
                        "-o", "InRelease", uri + "/dists/trixie/InRelease"], cwd=work, check=True)
        # Parse only gpgv's authenticated output, never the downloaded envelope.
        return subprocess.check_output(["gpgv", "--keyring", keyring, "--output", "-", "InRelease"],
                                       cwd=work, text=True)


def check_date(release, now):
    dates = [line[5:].strip() for line in release.splitlines() if line.lower().startswith("date:")]
    if len(dates) != 1:
        raise ValueError("expected exactly one signed Date field")
    date = parsedate_to_datetime(dates[0])
    if date.tzinfo is None:
        raise ValueError("signed Date has no time zone")
    age = now - date
    report = f"Signed trixie index: {date.astimezone(timezone.utc).isoformat()}, age: {age}"
    if age < -timedelta(minutes=5):
        raise ValueError(report + " (more than five minutes in the future)")
    if age > MAX_AGE:
        raise ValueError(report + " (older than seven days)")
    return report


if __name__ == "__main__":
    try:
        print(check_date(signed_release(), datetime.now(timezone.utc)))
    except (ValueError, OSError, subprocess.CalledProcessError) as error:
        sys.exit(f"APT index check failed: {error}")
