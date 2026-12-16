#!/usr/bin/env bash
set -euo pipefail

image=${1:?missing Debian image}
out=${2:?missing output directory}
channel=${3-testing}
case $channel in
    testing|stable) ;;
    *) echo 'Expected testing or stable.' >&2; exit 1 ;;
esac
shopt -s nullglob
if [[ -n ${APT_DEB:-} ]]; then
    packages=("$APT_DEB")
else
    packages=(dist/fort-hamilton_*_amd64.deb)
fi
if (( ${#packages[@]} != 1 )) || [[ ! -f ${packages[0]} ]]; then
    echo 'Expected one Fort .deb in dist/. Run make release-snapshot or set APT_DEB to a verified package.' >&2
    exit 1
fi
deb=${packages[0]}
name=${deb##*/}
if [[ ! $name =~ ^fort-hamilton_[a-zA-Z0-9.+~-]+_amd64\.deb$ ]]; then
    echo 'Expected a package named fort-hamilton_VERSION_amd64.deb.' >&2
    exit 1
fi
if [[ -e $out || -L $out ]]; then
    echo "Move $out out of the way before building another repository." >&2
    exit 1
fi
if [[ $(podman --remote=false info --format '{{.Host.Security.Rootless}}') != true ]]; then
    echo 'Use local rootless Podman.' >&2
    exit 1
fi

# Stage a copy so SELinux relabeling never touches the input or the checkout.
umask 022
parent=$(dirname -- "$out")
mkdir -p -- "$parent"
stage=$(mktemp -d "$parent/.apt.XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT
pool=pool/main/f/fort-hamilton
install -Dm644 -- "$deb" "$stage/$pool/$name"
podman --remote=false run --rm -i --pull=missing -v "$(realpath "$stage"):/repo:Z" -w /repo \
    "$image" bash -euo pipefail -s -- "$channel" <<'BUILD'
export LC_ALL=C DEBIAN_FRONTEND=noninteractive
deb=(pool/main/f/fort-hamilton/*.deb)
if [[ $(dpkg-deb -f "${deb[0]}" Package) != fort-hamilton || $(dpkg-deb -f "${deb[0]}" Architecture) != amd64 ]]; then
    echo 'Expected the fort-hamilton package for amd64.' >&2
    exit 1
fi
apt-get -qq -o APT::Update::Error-Mode=any update
apt-get -qq install --no-install-recommends apt-utils >/dev/null
index=dists/trixie/main/binary-amd64
mkdir -p "$index"
apt-ftparchive packages pool > "$index/Packages"
grep -qx 'Package: fort-hamilton' "$index/Packages"
gzip -nk "$index/Packages"
apt-ftparchive -o APT::FTPArchive::Release::Origin=Fort-Hamilton \
    -o "APT::FTPArchive::Release::Label=Fort-Hamilton-${1^}" \
    -o APT::FTPArchive::Release::Suite=trixie \
    -o APT::FTPArchive::Release::Codename=trixie \
    -o APT::FTPArchive::Release::Components=main \
    -o APT::FTPArchive::Release::Architectures=amd64 \
    release dists/trixie > Release
# Trixie's apt-ftparchive omits the Valid-Until option from its output.
expiry=$(date -Ru -d '+7 days')
sed "/^Date: /a Valid-Until: $expiry" Release > dists/trixie/Release
rm Release
BUILD
if ! cmp -- "$deb" "$stage/$pool/$name"; then
    echo 'APT builder: SHA-256 of the input and staged package after the failed comparison:'
    sha256sum -- "$deb" "$stage/$pool/$name"
    exit 1
fi
chmod 755 "$stage"
mv -T -- "$stage" "$out"
echo "Unsigned test repository: $out ($name)"
