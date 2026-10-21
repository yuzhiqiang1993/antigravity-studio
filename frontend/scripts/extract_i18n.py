#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Extract Kotlin i18n section objects (Zh/En) into JSON dictionaries.

Parses `override val x = "..."` and `override fun x(a: T, ...) = "..."` from
core/i18n/src/main/kotlin/.../sections/*.kt and converts Kotlin interpolation
($name / ${expr}) into the JS `{name}` placeholder convention used by the
Go/Wails frontend dictionary.
"""
import json
import re
import sys
from pathlib import Path

CMP_ROOT = Path("/Users/fixture/workspace/personal/antigravity-studio-core")
SECTIONS = CMP_ROOT / "core/i18n/src/main/kotlin/com/yuzhiqiang/antigravity/i18n/sections"

# object name -> (file, kind)
OBJECTS = {
    "CoreStringsZh": ("CoreStringsZh.kt", "zh"),
    "CoreStringsEn": ("CoreStringsEn.kt", "en"),
    "ModelsStringsZh": ("ModelsStrings.kt", "zh"),
    "ModelsStringsEn": ("ModelsStrings.kt", "en"),
    "ProviderStringsZh": ("ProviderStrings.kt", "zh"),
    "ProviderStringsEn": ("ProviderStrings.kt", "en"),
    "ActivityStringsZh": ("ActivityStrings.kt", "zh"),
    "ActivityStringsEn": ("ActivityStrings.kt", "en"),
    "SettingsStringsZh": ("SettingsStrings.kt", "zh"),
    "SettingsStringsEn": ("SettingsStrings.kt", "en"),
    "AdvancedStringsZh": ("AdvancedStrings.kt", "zh"),
    "AdvancedStringsEn": ("AdvancedStrings.kt", "en"),
    "SessionStringsZh": ("SessionStrings.kt", "zh"),
    "SessionStringsEn": ("SessionStrings.kt", "en"),
    "UsageStringsZh": ("UsageStringsZh.kt", "zh"),
    "UsageStringsEn": ("UsageStringsEn.kt", "en"),
}


def kotlin_to_js_placeholders(text: str) -> str:
    """${expr} -> {expr};  $name -> {name}"""
    text = re.sub(r"\$\{([^}]*)\}", r"{\1}", text)
    text = re.sub(r"\$([A-Za-z_][A-Za-z0-9_]*)", r"{\1}", text)
    return text


def unescape_kotlin(s: str) -> str:
    out = []
    i = 0
    while i < len(s):
        c = s[i]
        if c == "\\" and i + 1 < len(s):
            n = s[i + 1]
            mapping = {"n": "\n", "t": "\t", "r": "\r", '"': '"', "\\": "\\", "$": "$", "'": "'"}
            if n in mapping:
                out.append(mapping[n])
                i += 2
                continue
            if n == "u":
                try:
                    out.append(chr(int(s[i + 2 : i + 6], 16)))
                    i += 6
                    continue
                except ValueError:
                    pass
            out.append(c)
            i += 1
            continue
        out.append(c)
        i += 1
    return "".join(out)


def extract_string_literals(body: str) -> str | None:
    """Given a right-hand-side expression, join all string literals found."""
    literals = re.findall(r'"((?:[^"\\]|\\.)*)"', body, re.S)
    if not literals:
        return None
    return "".join(unescape_kotlin(lit) for lit in literals)


def parse_object(path: Path, obj_name: str) -> dict[str, str]:
    src = path.read_text(encoding="utf-8")
    # find `object Name : Interface {` ... matching brace at column 0
    start_re = re.compile(r"^object " + re.escape(obj_name) + r"\s*:[^{]*\{", re.M)
    m = start_re.search(src)
    if not m:
        return {}
    start = m.end()
    # find the closing brace at column 0
    end_m = re.compile(r"^\}", re.M).search(src, start)
    end = end_m.start() if end_m else len(src)
    body = src[start:end]

    result: dict[str, str] = {}
    # split declarations: each starts at `    override val` / `    override fun` (4 spaces)
    decl_re = re.compile(r"^    override (val|fun) ([A-Za-z0-9_]+)", re.M)
    marks = list(decl_re.finditer(body))
    for idx, mm in enumerate(marks):
        kind = mm.group(1)
        name = mm.group(2)
        seg_end = marks[idx + 1].start() if idx + 1 < len(marks) else len(body)
        segment = body[mm.end() : seg_end]
        # Strip the parameter list for fun declarations: `(a: T, b: U) =` -> `=`
        if kind == "fun":
            eq = segment.find("=")
            if eq == -1:
                continue
            # ensure the `=` is at brace depth 0 and after the closing paren
            depth = 0
            close = -1
            for i, ch in enumerate(segment):
                if ch == "(":
                    depth += 1
                elif ch == ")":
                    depth -= 1
                    if depth == 0:
                        close = i
                        break
            if close == -1:
                continue
            segment = segment[close + 1 :]
        eq = segment.find("=")
        if eq == -1:
            continue
        rhs = segment[eq + 1 :]
        value = extract_string_literals(rhs)
        if value is None:
            continue
        result[name] = kotlin_to_js_placeholders(value)
    return result


def main() -> int:
    merged: dict[str, dict[str, str]] = {"zh": {}, "en": {}}
    for obj_name, (fname, lang) in OBJECTS.items():
        path = SECTIONS / fname
        if not path.exists():
            print(f"!! missing {path}", file=sys.stderr)
            continue
        parsed = parse_object(path, obj_name)
        merged[lang].update(parsed)
        print(f"{obj_name:22s} {len(parsed):4d} keys")

    out_dir = Path(__file__).resolve().parent
    for lang in ("zh", "en"):
        target = out_dir / f"extracted_{lang}.json"
        target.write_text(
            json.dumps(merged[lang], ensure_ascii=False, indent=2, sort_keys=True),
            encoding="utf-8",
        )
        print(f"{lang}: {len(merged[lang])} keys -> {target}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
