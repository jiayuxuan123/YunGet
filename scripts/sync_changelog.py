#!/usr/bin/env python3
"""云取 YunGet 全端更新日志单一数据源同步脚本（纯标准库）。

单一源：changelog/whatsnew.json
自动同步输出：
  1. yunget-mygo/internal/uiapp/whatsnew_data.json  (Windows Go //go:embed)
  2. changelog/RELEASE_NOTES.md                     (GitHub Release / 公告通用 Markdown)

Android 端由 app/build.gradle.kts 直接把 changelog/ 挂为 assets.srcDir，无需拷贝。
官网 website/content.py 直接读取 changelog/whatsnew.json，无需拷贝。
"""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SOURCE = ROOT / "changelog" / "whatsnew.json"
WIN_EMBED_TARGET = ROOT / "yunget-mygo" / "internal" / "uiapp" / "whatsnew_data.json"
RELEASE_NOTES_MD = ROOT / "changelog" / "RELEASE_NOTES.md"


def render_release_notes(data: dict) -> str:
    version = data["version"]
    engine = data.get("engineVersion", "").strip()
    headline = data.get("headline", "").strip()
    lines = [f"# 云取 YunGet v{version}"]
    meta_parts = []
    if engine:
        meta_parts.append(f"内置 TurboDL `{engine}`")
    if data.get("versionCode"):
        meta_parts.append(f"Android `versionCode {data['versionCode']}`")
    meta_parts.append("Android & Windows 双端同步")
    lines.append("")
    lines.append(" · ".join(meta_parts))
    if headline:
        lines.append("")
        lines.append(f"> {headline}")
    lines.append("")
    lines.append("## 本版主要更新")
    lines.append("")
    for item in data.get("items", []):
        if item.get("excludeFromReleaseNotes"):
            continue
        platforms = item.get("platforms") or ["android", "windows"]
        tag = ""
        if platforms == ["android"]:
            tag = "（Android）"
        elif platforms == ["windows"]:
            tag = "（Windows）"
        lines.append(f"- **{item['title']}{tag}**：{item['description']}")
    lines.append("")
    lines.append("---")
    lines.append("完整源码、SHA-256 校验与历史版本请访问 [云取官网](https://yunget.yunl.us.ci/) 或 GitHub Releases。")
    lines.append("")
    return "\n".join(lines)


def main() -> int:
    parser = argparse.ArgumentParser(description="Sync unified YunGet changelog")
    parser.add_argument("--check", action="store_true", help="Fail if generated files are out of sync")
    args = parser.parse_args()

    raw_bytes = SOURCE.read_bytes()
    data = json.loads(raw_bytes.decode("utf-8"))
    # Normalize JSON formatting for deterministic cross-platform embed comparison
    normalized_json = (json.dumps(data, ensure_ascii=False, indent=2) + "\n").encode("utf-8")
    rendered_md = render_release_notes(data).encode("utf-8")

    outputs = [
        (WIN_EMBED_TARGET, normalized_json),
        (RELEASE_NOTES_MD, rendered_md),
    ]

    if args.check:
        stale = []
        for path, expected in outputs:
            if not path.is_file() or path.read_bytes() != expected:
                stale.append(str(path.relative_to(ROOT)))
        if stale:
            print("Changelog outputs out of sync:", ", ".join(stale), file=sys.stderr)
            print("Run: python scripts/sync_changelog.py", file=sys.stderr)
            return 1
        print(f"OK: changelog synced for v{data['version']} ({len(data.get('items', []))} items)")
        return 0

    for path, content in outputs:
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(content)
    print(f"Synced changelog v{data['version']} -> {WIN_EMBED_TARGET.relative_to(ROOT)}, {RELEASE_NOTES_MD.relative_to(ROOT)}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
