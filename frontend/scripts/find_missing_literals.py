#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Find CMP Chinese UI literals that are missing from the JS i18n dictionary.

Compares the set of Chinese string literals in the Kotlin/Compose Desktop
source (excluding the i18n dictionary packages themselves) against the values
already present in `frontend/src/i18n/zh_CN.ts`. Anything left over is a real
translation gap that must be added to the shared dictionary.
"""
import json
import re
import sys
from pathlib import Path

CMP_ROOT = Path("/Users/fixture/workspace/personal/antigravity-studio-core")
GO_ROOT = Path("/Users/fixture/workspace/personal/antigravity-studio-core-go")
HAN = re.compile(r"[\u4e00-\u9fff]")
LITERAL = re.compile(r'"((?:[^"\\\n]|\\.)*)"')
# Kotlin files that *are* the dictionary (their literals are already ported)
SKIP_DIR_PARTS = ("/i18n/", "/build/")

# Only UI-visible layers matter here.
SCAN_DIRS = ["ui/src", "core/i18n/src", "app/src"]


def collect_literals() -> dict[str, list[str]]:
    found: dict[str, list[str]] = {}
    for rel in SCAN_DIRS:
        base = CMP_ROOT / rel
        if not base.exists():
            continue
        for path in base.rglob("*.kt"):
            spath = str(path)
            if any(part in spath for part in SKIP_DIR_PARTS):
                continue
            try:
                text = path.read_text(encoding="utf-8")
            except (UnicodeDecodeError, OSError):
                continue
            for line_no, line in enumerate(text.splitlines(), 1):
                stripped = line.strip()
                if stripped.startswith("//") or stripped.startswith("*"):
                    continue
                code = re.sub(r"//.*$", "", line)
                for raw in LITERAL.findall(code):
                    if not HAN.search(raw):
                        continue
                    lit = raw.replace('\\"', '"').replace("\\n", "\n").replace("\\$", "$")
                    found.setdefault(lit, []).append(f"{path.relative_to(CMP_ROOT)}:{line_no}")
    return found


def collect_dict_values() -> set[str]:
    values: set[str] = set()
    for name in ("zh_CN.ts",):
        src = (GO_ROOT / "frontend/src/i18n" / name).read_text(encoding="utf-8")
        for raw in re.findall(r'"((?:[^"\\]|\\.)*)"', src):
            values.add(raw.replace('\\"', '"').replace("\\n", "\n"))
    return values


def normalise(text: str) -> str:
    """Collapse whitespace and strip Kotlin interpolation so template strings
    can be compared against dictionary templates."""
    text = re.sub(r"\$\{[^}]*\}", "\x00", text)
    text = re.sub(r"\$[A-Za-z_][A-Za-z0-9_]*", "\x00", text)
    return re.sub(r"\s+", " ", text).strip()


def main() -> int:
    literals = collect_literals()
    values = {normalise(v) for v in collect_dict_values()}

    missing: list[tuple[str, str]] = []
    for lit, locs in literals.items():
        norm = normalise(lit)
        if not HAN.search(norm):
            continue
        if norm in values:
            continue
        missing.append((norm, locs[0]))

    missing.sort(key=lambda item: item[1])
    print(f"total CMP literals: {len(literals)}   missing from JS dict: {len(missing)}\n")
    for norm, loc in missing:
        print(f"{loc}\t{norm}")

    out = GO_ROOT / "frontend/scripts/missing_literals.json"
    out.write_text(
        json.dumps([{"text": n, "first_seen": l} for n, l in missing], ensure_ascii=False, indent=2),
        encoding="utf-8",
    )
    print(f"\n-> {out}", file=sys.stderr)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
