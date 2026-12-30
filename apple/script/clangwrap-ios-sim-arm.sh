#!/bin/sh
# SPDX-License-Identifier: BSD-3-Clause
exec "${BLOODCAT_BIN:-bloodcat}" apple-clangwrap ios-sim-arm "$@"
