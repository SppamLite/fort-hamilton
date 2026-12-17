#!/usr/bin/env bash
# Pages replaces the entire site. This is the complete homepage, not a docs tree.
set -euo pipefail

files=(docs/index.html docs/fort.css docs/fort-editor.png)
if (( $# == 2 )) && [[ $2 == --with-cloudsmith ]]; then
    files+=(docs/fort-hamilton-testing.sources)
elif (( $# != 1 )); then
    echo 'Usage: stage-homepage.sh NEW_DIRECTORY [--with-cloudsmith]' >&2
    exit 2
fi
for file in "${files[@]}"; do
    if [[ -L docs || -L $file || ! -f $file || ! -s $file ]]; then
        echo "Expected a nonempty regular homepage file: $file" >&2
        exit 1
    fi
done
mkdir -m755 -- "$1"
install -m644 -t "$1" -- "${files[@]}"
