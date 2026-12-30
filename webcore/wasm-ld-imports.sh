#!/bin/sh
exec "${WASM_LD:-wasm-ld}" --allow-undefined "$@"