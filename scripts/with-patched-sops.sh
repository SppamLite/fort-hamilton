#!/bin/sh
set -eu

# Run from the Fort module root: sh scripts/with-patched-sops.sh GO COMMAND [ARG...]
go_cmd=$1
shift
module=github.com/getsops/sops/v3
version=v3.13.3
patch=$PWD/patches/sops-$version-cli-audit.patch
export GOWORK=off

scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' 0
trap 'exit 1' HUP INT TERM
scratch=$(cd "$scratch" && pwd -P)
modfile=$scratch/fort.mod
cp go.mod "$modfile"
cp go.sum "$scratch/fort.sum"

# Check the copied upstream pin without inheriting another modfile or vendor mode.
pin=$(GOFLAGS=' ' "$go_cmd" list -mod=readonly -modfile="$modfile" -m \
    -f '{{if .Replace}}replaced{{else}}{{.Version}}{{end}}' "$module")
if [ "$pin" != "$version" ]; then
    echo "patch targets stock SOPS $version, but the module uses $pin" >&2
    exit 1
fi
GOFLAGS=' ' "$go_cmd" mod download -modfile="$modfile" "$module@$version"
source_dir=$(GOFLAGS=' ' "$go_cmd" list -mod=readonly -modfile="$modfile" -m -f '{{.Dir}}' "$module")
cp -R "$source_dir" "$scratch/sops"
chmod -R u+w "$scratch/sops"
GIT_CEILING_DIRECTORIES="$scratch" git -C "$scratch/sops" apply -- "$patch"

# Fort's compile guard is deliberately not part of the upstream patch.
cat > "$scratch/sops/audit/fort_cli_audit_only.go" <<'EOF'
package audit

const FortCLIAuditOnly = true
EOF
GOFLAGS=' ' "$go_cmd" mod edit -modfile="$modfile" -replace="$module@$version=$scratch/sops"

# GOFLAGS also reaches the go commands launched by govulncheck.
export GOFLAGS="${GOFLAGS:+$GOFLAGS }-mod=mod \"-modfile=$modfile\""
export FORT_SOPS_STAGE="$scratch"
"$@"
