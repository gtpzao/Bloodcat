#!/bin/sh
# Requires the frozen Tailcat v0.8.0 source tree, a release-profile Bloodcat Linux build,
# Go, OpenSSH, Python 3, iproute2 and user/network namespace support.
# Only the synthetic test runs inside the isolated loopback namespace.
set -eu
: "${TAILCAT_REFERENCE:?set the Tailcat v0.8.0 reference checkout}"
: "${BLOODCAT_LINUX_CANDIDATE:?set the verified Linux candidate path}"
fixture=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)/forward_e2e_test.go
reference=$(CDPATH= cd -- "$TAILCAT_REFERENCE" && pwd)
work=$(mktemp -d)
python3 - "$reference" "$fixture" "$work/overlay.json" <<'PY'
import json,sys
ref,fixture,out=sys.argv[1:]
with open(out,'w') as f:json.dump({'Replace':{ref+'/bloodcat_yolo_test.go':fixture}},f)
PY
cd "$reference"
go test -mod=readonly -overlay "$work/overlay.json" -c -o "$work/forward.test" .
export BLOODCAT_OUTER_NS=$(readlink /proc/self/ns/net)
export BLOODCAT_LINUX_CANDIDATE
export LD_LIBRARY_PATH="$(dirname "$BLOODCAT_LINUX_CANDIDATE")${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
export BLOODCAT_FORWARD_TEST="$work/forward.test"
unshare --user --map-root-user --net sh -eu -c '
 [ "$(readlink /proc/self/ns/net)" != "$BLOODCAT_OUTER_NS" ]; [ "$(ip -o link show|wc -l)" = 1 ]; [ -z "$(ip route show)" ]; [ -z "$(ip -6 route show)" ]; ip link set lo up
 timeout 45s "$BLOODCAT_FORWARD_TEST" -test.run "^TestBloodcatVisualForward$" -test.count=1 -test.timeout=40s -test.v
'