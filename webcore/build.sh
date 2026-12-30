#!/bin/sh
set -eu
src=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
out=${1:?output wasm path required}
case "$out" in /*) ;; *) out="$PWD/$out";; esac
: "${BLOOD_STD_DIR:?set BLOOD_STD_DIR to matching Blood std}"
blood=${BLOOD_BIN:-blood}
work=$(mktemp -d "${TMPDIR:-/tmp}/bloodcat-webcore.XXXXXX")
mkdir -p "$work/std" "$work/bloodcat_web"
cp -a "$BLOOD_STD_DIR/." "$work/std/"
cp "$src"/*.blood "$work/bloodcat_web/"
printf 'Workspace { members: ["std","bloodcat_web"] }\n' > "$work/workspace.blood"
export BLOOD_WASM_LD="$src/wasm-ld-imports.sh"
cd "$work"
"$blood" --db "$work/cache" build bloodcat_web.main --release --target wasm32-unknown-unknown --emit cdylib -o "$out"