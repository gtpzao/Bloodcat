#!/usr/bin/env python3
"""Copy notices for the actual native/desktop/browser dependency closures."""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess


def objects(raw):
    decoder = json.JSONDecoder()
    raw = raw.lstrip()
    while raw:
        item, end = decoder.raw_decode(raw)
        yield item
        raw = raw[end:].lstrip()


def dependency_modules(go, cwd, platform, arch, cgo):
    env = dict(os.environ, GOOS=platform, GOARCH=arch, CGO_ENABLED=cgo, GOTOOLCHAIN="local")
    result = subprocess.check_output([go, "list", "-mod=readonly", "-deps", "-json", "."], cwd=cwd, env=env, text=True, encoding="utf-8")
    for pkg in objects(result):
        mod = pkg.get("Module")
        if mod and not mod.get("Main"):
            if mod.get("Replace"):
                raise RuntimeError(f"Unreviewed module replacement: {mod['Path']}")
            yield mod["Path"], mod["Version"], Path(mod["Dir"])


def notices(source, destination):
    candidates = [p for p in source.iterdir() if p.is_file() and p.name.upper().startswith(("LICENSE", "LICENCE", "COPYING", "NOTICE", "COPYRIGHT", "PATENTS"))]
    if not candidates:
        raise RuntimeError(f"No license/notice files found for {source.name}")
    destination.mkdir(parents=True, exist_ok=True)
    for p in candidates:
        shutil.copyfile(p, destination / p.name)
    return len(candidates)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--go", default=os.environ.get("GO_BIN", "go"))
    parser.add_argument("--distribution", type=Path, required=True)
    args = parser.parse_args()
    repo = Path(__file__).resolve().parent.parent
    dist = args.distribution.resolve()
    root = dist / "licenses"
    root.mkdir(parents=True, exist_ok=True)
    modules = {}
    for cwd, os_name, arch, cgo in [(repo / "bridge/cbor", "windows", "amd64", "1"), (repo / "desktop/host", "windows", "amd64", "1"), (repo / "bridge/cbor/browserdeps", "js", "wasm", "0")]:
        for path, version, directory in dependency_modules(args.go, cwd, os_name, arch, cgo):
            modules[(path, version)] = directory
    lines = ["Bloodcat dependency notices (build package closure, module versions pinned).", "Original Tailcat license: LICENSE."]
    for (path, version), directory in sorted(modules.items()):
        name = path.replace("/", "_") + "@" + version
        notices(directory, root / name)
        lines.append(f"{path} {version} : licenses/{name}")
    goroot = Path(subprocess.check_output([args.go, "env", "GOROOT"], text=True).strip())
    go_version = subprocess.check_output([args.go, "version"], text=True).split()[2]
    notices(goroot, root / go_version)
    lines.append(f"Go toolchain and standard library {go_version} : licenses/{go_version}")
    (dist / "THIRD-PARTY-NOTICES.txt").write_text("\n".join(lines) + "\n", encoding="utf-8", newline="\n")
    print(f"Included notices for {len(modules)} modules plus Go {go_version}")


if __name__ == "__main__":
    main()