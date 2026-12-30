#!/bin/sh
set -eu
src=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
repo=$(dirname "$src")
out=${1:?output distribution path required}
case "$out" in /*) ;; *) out="$PWD/$out";; esac
native=${BLOODCAT_NATIVE:?set BLOODCAT_NATIVE to the native Bloodcat executable}
go=${GO_BIN:-go}
stage=$(mktemp -d "${TMPDIR:-/tmp}/bloodcat-webdist.XXXXXX")
export GOTOOLCHAIN=local
cd "$repo/bridge/cbor/browserdeps"
GOOS=js GOARCH=wasm CGO_ENABLED=0 "$go" build -mod=readonly -trimpath -ldflags '-s -w' -o "$stage/main.wasm" .
sh "$repo/webcore/build.sh" "$stage/core.wasm"
cp "$("$go" env GOROOT)/lib/wasm/wasm_exec.js" "$stage/wasm_exec.js"
cp "$src/index.html" "$src/app.js" "$src/core_host.mjs" "$src/browser_transport.mjs" "$src/host_adapter.mjs" "$stage/"
LD_LIBRARY_PATH="$(dirname "$native")${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}" "$native" webdist -o "$out" --web-dir "$stage" --wasm "$stage/main.wasm" --runtime-js "$stage/wasm_exec.js"