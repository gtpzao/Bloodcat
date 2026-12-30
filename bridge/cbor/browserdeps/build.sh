#!/bin/sh
set -eu
src=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
out=${1:?output WASM required}
case "$out" in /*) ;; *) out="$PWD/$out";; esac
cd "$src"
GOOS=js GOARCH=wasm CGO_ENABLED=0 go build -mod=readonly -trimpath -ldflags '-s -w' -o "$out" .