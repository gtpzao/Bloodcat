#!/usr/bin/env python3
"""Honest source composition independent of GitHub Linguist's language registry."""
import argparse
import html
import json
from pathlib import Path
import subprocess

ROOT = Path(__file__).resolve().parents[1]
LANG = {
    ".blood": "Blood", ".go": "Go", ".js": "JavaScript", ".mjs": "JavaScript",
    ".cjs": "JavaScript", ".c": "C", ".h": "C", ".ps1": "PowerShell",
    ".sh": "Shell", ".py": "Python", ".html": "HTML", ".swift": "Swift",
}
COLORS = {"Blood": "#bf1738", "Go": "#00add8", "JavaScript": "#f1e05a", "C": "#a0a0a0",
          "PowerShell": "#4276b7", "Shell": "#89e051", "Python": "#3572a5",
          "HTML": "#e34c26", "Swift": "#f05138"}
def collect():
    paths = subprocess.check_output(["git", "ls-files", "-z"], cwd=ROOT).decode().split("\0")
    langs = {}
    for name in paths:
        path = ROOT / name
        language = LANG.get(path.suffix.lower())
        if not language or not path.is_file():
            continue
        raw = path.read_bytes()
        row = langs.setdefault(language, {"files": 0, "lines": 0, "bytes": 0})
        row["files"] += 1
        row["lines"] += len(raw.splitlines())
        # Normalize line endings for a reproducible byte count across OS checkouts.
        row["bytes"] += len(raw.replace(b"\r\n", b"\n"))
    total = {k: sum(v[k] for v in langs.values()) for k in ("files", "lines", "bytes")}
    rows = []
    for name, row in sorted(langs.items(), key=lambda kv: (-kv[1]["bytes"], kv[0])):
        rows.append({"language": name, **row, "byte_share_pct": round(100 * row["bytes"] / total["bytes"], 2)})
    return {"method": "Tracked source files, including tests and adapters; excludes docs, data and binaries. Bytes normalize CRLF to LF.", "total": total, "languages": rows}
def render(stats):
    width = 850
    rows = stats["languages"]
    b = stats["total"]["bytes"]
    blood = next(r for r in rows if r["language"] == "Blood")
    height = 95 + 26 * ((len(rows) + 2) // 3)
    lines = [f'<svg xmlns="http://www.w3.org/2000/svg" width="{width}" height="{height}" viewBox="0 0 {width} {height}" role="img" aria-label="Source composition: Blood {blood["byte_share_pct"]:.2f}% by normalized bytes">', '<rect width="100%" height="100%" rx="12" fill="#171821"/>', '<text x="22" y="26" fill="#f7f4fa" font-family="system-ui,sans-serif" font-size="17" font-weight="600">Bloodcat · measured source composition</text>', '<text x="22" y="46" fill="#aaaab9" font-family="system-ui,sans-serif" font-size="12">Tracked source, normalized bytes (includes tests and platform adapters)</text>']
    x = 22.0
    for row in rows:
        span = (width - 44) * row["bytes"] / b
        lines.append(f'<rect x="{x:.2f}" y="59" width="{span:.2f}" height="13" fill="{COLORS.get(row["language"], "#777")}"/>')
        x += span
    for i, row in enumerate(rows):
        x = 22 + (i % 3) * 270
        y = 96 + (i // 3) * 26
        name = html.escape(row["language"])
        lines.append(f'<circle cx="{x+5}" cy="{y-4}" r="5" fill="{COLORS.get(row["language"], "#777")}"/>')
        lines.append(f'<text x="{x+16}" y="{y}" fill="#f7f4fa" font-family="system-ui,sans-serif" font-size="13">{name} {row["byte_share_pct"]:.2f}% · {row["files"]} files</text>')
    lines.append("</svg>")
    return "\n".join(lines) + "\n"
def main():
    p = argparse.ArgumentParser()
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    stats = collect()
    files = {
        ROOT / "docs" / "source-stats.json": json.dumps(stats, indent=2) + "\n",
        ROOT / "docs" / "assets" / "source-languages.svg": render(stats),
    }
    for path, content in files.items():
        if args.check:
            if not path.exists() or path.read_text(encoding="utf-8") != content:
                raise SystemExit(f"Outdated report: {path.relative_to(ROOT)}; run python scripts/source-stats.py")
        else:
            path.parent.mkdir(exist_ok=True, parents=True)
            path.write_text(content, encoding="utf-8", newline="\n")
    print(json.dumps(stats, indent=2))
if __name__ == "__main__":
    main()