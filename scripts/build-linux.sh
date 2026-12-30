#!/bin/sh
set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
profile=${1:-isolated}
out=${2:-dist/linux}
case "$profile" in isolated|release) ;; *) echo "profile must be isolated or release" >&2; exit 2;; esac
case "$out" in /*) ;; *) out="$PWD/$out";; esac
blood=${BLOOD_BIN:-blood}
go=${GO_BIN:-go}
: "${BLOOD_STD_DIR:?set BLOOD_STD_DIR to the matching Blood std package}"
[ -f "$BLOOD_STD_DIR/package.blood" ]
work=$(mktemp -d "${TMPDIR:-/tmp}/bloodcat-build.XXXXXX")
mkdir -p "$out" "$work/std" "$work/bloodcat"
cp -a "$BLOOD_STD_DIR/." "$work/std/"
sh "$root/scripts/stage-bloodcat.sh" "$work/bloodcat"
printf 'Workspace { members: ["std","bloodcat"] }\n' > "$work/workspace.blood"
# The original Windows import declaration is retained; provide a Linux library link as well.
sed -i 's/windows: Link { libs: \["bloodcat-cbor"\] }/windows: Link { libs: ["bloodcat-cbor"] }\n linux: Link { libs: ["bloodcat-cbor"] }/' "$work/bloodcat/package.blood"
ld='-s -w'
if [ "$profile" = release ]; then
  ld="$ld -X main.bloodcatRuntimeProfile=release"
  sed -i 's/BLOODCAT_RELEASE_MODE:bool=false/BLOODCAT_RELEASE_MODE:bool=true/' "$work/bloodcat/runtime_profile.blood"
fi
export GOTOOLCHAIN=local CGO_ENABLED=1
cd "$root/bridge/cbor"
"$go" build -mod=readonly -trimpath -buildmode=c-shared -ldflags "$ld" -o "$out/libbloodcat-cbor.so" .
export LIBRARY_PATH="$out${LIBRARY_PATH:+:$LIBRARY_PATH}" LD_LIBRARY_PATH="$out${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
cd "$work"
"$blood" --db "$work/cache" build bloodcat.main --release -o "$out/bloodcat"
cp "$root/LICENSE" "$out/LICENSE"
printf 'Built %s Bloodcat in %s (scratch: %s)\n' "$profile" "$out" "$work"