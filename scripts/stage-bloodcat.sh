#!/bin/sh
set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
out=${1:?destination required}
mkdir -p "$out"
source="$root/src/bloodcat"
[ -f "$source/package.blood" ]
dups=$(find "$source" -type f -name '*.blood' -exec basename {} \; | sort | uniq -d)
if [ -n "$dups" ]; then printf 'Duplicate source names: %s\n' "$dups" >&2; exit 1; fi
find "$source" -type f -name '*.blood' -exec cp '{}' "$out/" \;
printf 'Staged %s Blood sources.\n' "$(find "$source" -type f -name '*.blood' | wc -l)"