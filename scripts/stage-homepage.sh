#!/usr/bin/env bash
# Pages replaces the entire site. This is the complete homepage, not a docs tree.
set -euo pipefail

files=(docs/index.html docs/fort.css docs/fort-editor.png)
if (( $# == 2 )) && [[ $2 == --with-cloudsmith ]]; then
    files+=(docs/install.sh docs/fort-hamilton.sources)
elif (( $# != 1 )); then
    echo 'Usage: stage-homepage.sh NEW_DIRECTORY [--with-cloudsmith]' >&2
    exit 2
fi
for file in "${files[@]}"; do
    if [[ -L docs || -L $file || ! -f $file || ! -s $file ]]; then
        echo "Expected a nonempty regular homepage file: $file" >&2
        exit 1
    fi
    if [[ $file == docs/install.sh ]]; then
        sh -n "$file"
    elif [[ $file == *.sources ]]; then
        hash=$(sha256sum < "$file")
        if ! grep -Fxq "pin=SHA256:${hash%% *}" docs/install.sh; then
            echo 'The SHA-256 pin for the repository is missing or incorrect in docs/install.sh.' >&2
            exit 1
        fi
        for guide in docs/debian-install.md docs/index.html; do
            if ! grep -Fq "SHA256:${hash%% *}" "$guide"; then
                echo "The SHA-256 pin for $file is missing or incorrect in $guide." >&2
                exit 1
            fi
        done
    fi
done
mkdir -m755 -- "$1"
install -m644 -t "$1" -- "${files[@]}"
