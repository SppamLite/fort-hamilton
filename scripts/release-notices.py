"""Collect license notices for the release binary's Go toolchain and dependencies."""

import json
import os
import re
import subprocess
import sys

from collections import defaultdict
from pathlib import Path


MPL = re.compile(rb"Mozilla Public License|\bMPL-\d", re.I)
LICENSE = re.compile(r"(?:licen[cs]e|copying)(?:[.-].+)?", re.I)
NOTICE = re.compile(
    r"(?:notice|patents|authors|copyright|third-party-notices|opensourcesoftwarenotice)(?:\.(?:txt|md))?",
    re.I,
)
SOURCE_FIELDS = ("GoFiles", "SFiles", "HFiles", "EmbedFiles")
# Go's math sources separate SunPro notices from algorithm notes with // === lines.
COMMENT = re.compile(rb"(?:^//(?! ===).*\n?)+", re.M)
INLINE_GRANT = re.compile(
    rb"Permission is hereby granted|Permission to use, copy, modify|Redistribution and use in source",
    re.I,
)


def go(*args):
    return subprocess.check_output([os.environ.get("GO", "go"), *args], text=True)


def packages():
    fields = ",".join(("Dir", "Module", "Standard", *SOURCE_FIELDS))
    data = go("list", "-mod=readonly", "-deps", "-json=" + fields, "./cmd/fort")
    # go list emits a stream of JSON objects, not an array.
    decoder = json.JSONDecoder()
    pos = 0
    while pos < len(data):
        if data[pos].isspace():
            pos += 1
            continue
        pkg, pos = decoder.raw_decode(data, pos)
        yield pkg


def read_for_notices(file):
    text = file.read_bytes()
    if MPL.search(text):
        sys.exit(f"MPL terms in {file}: review source distribution before packaging")
    return text


def main(binary):
    build = json.loads(go("version", "-m", "-json", binary))
    # Match the release target even when the host enables cgo by default.
    for setting in build["Settings"]:
        if setting["Key"] in ("CGO_ENABLED", "GOOS", "GOARCH", "GOAMD64"):
            os.environ[setting["Key"]] = setting["Value"]
    goroot = Path(go("env", "GOROOT").strip())

    modules = {}
    directories = defaultdict(set)
    sources = defaultdict(set)
    for pkg in packages():
        if pkg.get("Standard"):
            name, version, root = "Go", build["GoVersion"], goroot
        else:
            module = pkg["Module"]
            if module.get("Main"):
                continue
            if module.get("Replace"):
                sys.exit(f"Cannot verify release licenses for replaced module: {module['Path']}")
            name, version, root = module["Path"], module["Version"], Path(module["Dir"])
        modules[name] = (version, root)
        directory = Path(pkg["Dir"])
        # Nested packages can carry a different license from the module root.
        relative = directory.relative_to(root)
        directories[name].add(directory)
        directories[name].update(root / parent for parent in relative.parents)
        for field in SOURCE_FIELDS:
            sources[name].update(directory / f for f in pkg.get(field, []))

    expected = {dep["Path"]: dep["Version"] for dep in build["Deps"]}
    for name, version in expected.items():
        if name not in modules or modules[name][0] != version:
            sys.exit(f"License inventory does not match the binary: {name} {version}")

    notices = defaultdict(list)
    for name, (version, root) in sorted(modules.items()):
        files = sorted(f for d in directories[name] for f in d.iterdir()
                       if f.is_file() and (LICENSE.fullmatch(f.name) or NOTICE.fullmatch(f.name)))
        if not any(f.parent == root and LICENSE.fullmatch(f.name) and f.stat().st_size for f in files):
            sys.exit(f"Missing license for {name} {version}")
        for file in files:
            notices[read_for_notices(file)].append(f"{name} {version} / {file.relative_to(root)}")
        for file in sorted(sources[name]):
            text = read_for_notices(file)
            if file.suffix not in (".go", ".s", ".h"):
                continue
            for block in COMMENT.finditer(text):
                if INLINE_GRANT.search(block[0]):
                    notices[block[0]].append(f"{name} {version} / {file.relative_to(root)}")

    out = Path("dist/licenses")
    out.mkdir(exist_ok=True)
    notice_file = out / "THIRD-PARTY-NOTICES.txt"
    with notice_file.open("wb") as notice:
        notice.write(b"Fort Hamilton - third-party notices\n")
        for text, origins in notices.items():
            notice.write(b"\n---\n" + "\n".join(origins).encode() + b"\n\n" + text + b"\n")
    (out / "copyright").write_bytes(Path("LICENSE").read_bytes() + b"\n" + notice_file.read_bytes())


if __name__ == "__main__":
    main(sys.argv[1])
