#!/usr/bin/env bash
# Exercise the draft Pages workflow's assembly step with the disposable handoff.
set -euo pipefail
work=${1:?missing rehearsal directory}
previous=${2:?missing previous signed metadata}
export APT_SIGNER=${3:?missing signer}
export APT_TAG=${4:?missing release tag}
export APT_COMMIT=${5:?missing release commit}
keyring=$work/trusted.gpg
candidate=$work/candidate
out=$work/deployment
channel=$candidate/metadata/testing
sources=$channel/fort-hamilton-testing.sources
dist=$channel/dists/trixie
sha() { sha256sum < "$1" | cut -d ' ' -f1; }
APT_KEYRING_SHA256=$(sha "$keyring")
APT_SOURCES_SHA256=$(sha "$work/https.sources")
APT_RELEASE_SHA256=$(sha "$work/metadata/testing/dists/trixie/Release")
export APT_KEYRING_SHA256 APT_SOURCES_SHA256 APT_RELEASE_SHA256

mkdir -p "$channel/dists" "$candidate/docs" "$candidate/scripts"
cp docs/{index.html,fort.css,fort-editor.png} "$candidate/docs/"
printf '\n<!-- candidate only -->\n' >> "$candidate/docs/index.html"
printf 'exit 1\n' > "$candidate/scripts/stage-homepage.sh"
cp "$work/https.sources" "$sources"
cp -R "$previous" "$dist"
assemble() { bash scripts/assemble-apt-pages.sh "$out" "$candidate" "$keyring"; }
reject() {
    if assemble > "$work/check.log" 2>&1 || [[ -e $out ]] || ! grep -Fq "$1" "$work/check.log"; then
        cat "$work/check.log" >&2
        echo "Expected Pages assembly rejection: $1" >&2
        exit 1
    fi
}
# The old signatures are valid for another 30 days, but the approval is for the renewal.
reject "digest mismatch: $dist/Release"
cp "$work/metadata/testing/dists/trixie/"{Release,InRelease,Release.gpg} "$dist/"
APT_RELEASE_SHA256= reject 'missing approved Release pin'
APT_KEYRING_SHA256=$APT_RELEASE_SHA256 reject "digest mismatch: $keyring"
APT_SOURCES_SHA256=$APT_RELEASE_SHA256 reject "digest mismatch: $sources"
cp "$work/fort-hamilton-testing.sources" "$sources"
APT_SOURCES_SHA256=$(sha "$sources") reject 'expected the public HTTPS testing repository'
cp "$work/https.sources" "$sources"
mv "$dist/main" "$work/redirected"
ln -s "$work/redirected" "$dist/main"
reject 'expected a regular file'
rm "$dist/main"
mv "$work/redirected" "$dist/main"

assemble
cmp "$candidate/docs/index.html" "$out/index.html"
cmp "$sources" "$out/apt/testing/fort-hamilton-testing.sources"
diff -r "$dist" "$out/apt/testing/dists/trixie"
if assemble > "$work/check.log" 2>&1 || ! grep -Fq 'output already exists' "$work/check.log"; then
    echo 'Expected refusal to replace a staged site.' >&2
    exit 1
fi
echo 'APT Pages: approved testing release reconstructed; replay, missing or incorrect pins, loopback and symlinks rejected.'
