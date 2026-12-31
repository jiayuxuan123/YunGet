#!/usr/bin/env python3
"""云取 YunGet 官网共享 HTML 片段助手。"""

from __future__ import annotations

import html
import re
from pathlib import Path


def esc(text: object) -> str:
    """转义成安全的 HTML 文本（属性与正文通用）。"""
    return html.escape(str(text), quote=True)


_ASSET_FINGERPRINTS: dict[str, str] = {}


def set_asset_fingerprints(assets_dir: Path) -> None:
    """为 assets/ 下的 .css / .js 计算内容指纹。"""
    import hashlib

    _ASSET_FINGERPRINTS.clear()
    if not assets_dir.is_dir():
        return
    for f in sorted(assets_dir.iterdir()):
        if f.name.startswith(".") or f.is_symlink() or not f.is_file() or f.suffix not in (".css", ".js"):
            continue
        digest = hashlib.sha256(f.read_bytes()).hexdigest()[:8]
        _ASSET_FINGERPRINTS[f.name] = f"{f.stem}.{digest}{f.suffix}"


def rel(from_dir: str, to_path: str) -> str:
    """把站点内路径表达成相对当前页面目录的链接。"""
    from_parts = [p for p in from_dir.split("/") if p]
    to_parts = [p for p in to_path.split("/") if p]
    while from_parts and to_parts and from_parts[0] == to_parts[0]:
        from_parts.pop(0)
        to_parts.pop(0)
    return "/".join([".."] * len(from_parts) + to_parts) or "."


def asset_fingerprint(name: str) -> str:
    """资源名转带内容指纹的文件名。"""
    return _ASSET_FINGERPRINTS.get(name, name)


def asset(from_dir: str, name: str) -> str:
    """引用 assets/ 下的静态资源（自动附加指纹）。"""
    base = _ASSET_FINGERPRINTS.get(name, name)
    return rel(from_dir, f"assets/{base}")


def write(path: Path, text: str) -> None:
    """写文本文件，统一使用 LF 换行。"""
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8", newline="\n")


def fmt_bytes(n: int) -> str:
    if n >= 1024 * 1024:
        return f"{n / 1048576:.1f} MB"
    if n >= 1024:
        return f"{n / 1024:.0f} KB"
    return f"{n} B"


def code_block(code: str, caption: str = "") -> str:
    """代码块。"""
    cap = f'<div class="code-cap">{esc(caption)}</div>' if caption else ""
    return f'<div class="code">{cap}<pre><code>{esc(code.strip(chr(10)))}</code></pre></div>'


def table(headers: list[str], rows: list[list[str]], caption: str = "数据表格") -> str:
    """无障碍响应式数据表，支持键盘横向滚动与窄屏卡片堆叠。"""
    head = "".join(f'<th scope="col">{h}</th>' for h in headers)
    body = "".join(
        "<tr>"
        + "".join(
            f'<td data-label="{esc(_plain(h))}">{c}</td>'
            for h, c in zip(headers, r)
        )
        + "</tr>"
        for r in rows
    )
    return (
        f'<div class="table-wrap" tabindex="0" role="region" aria-label="{esc(caption)}">'
        f"<table><thead><tr>{head}</tr></thead><tbody>{body}</tbody></table></div>"
    )


def _plain(fragment: str) -> str:
    text = re.sub(r"<[^>]+>", "", str(fragment))
    return html.unescape(text).strip()


def md_inline(text: object) -> str:
    out = re.sub(r"\*\*(.+?)\*\*", r"<strong>\1</strong>", esc(text))
    return out.replace("**", "")


def cards(items: list[tuple[str, str]], columns: int = 3) -> str:
    inner = "".join(
        f'<div class="card"><h3>{t}</h3><div class="card-body">{b}</div></div>' for t, b in items
    )
    return f'<div class="cards cols-{columns}">{inner}</div>'


def buttons(items: list[tuple[str, str]], kind: str = "") -> str:
    cls = f"btn-row {kind}".strip()
    inner = "".join(f'<a class="button" href="{h}">{t}</a>' for t, h in items)
    return f'<div class="{cls}">{inner}</div>'


def section(title: str, body: str, anchor: str = "") -> str:
    aid = f' id="{anchor}"' if anchor else ""
    return f'<section{aid} class="section"><div class="wrap"><h2>{title}</h2>{body}</div></section>'


def seg_rule(segments: list[tuple[int, bool]] | None = None) -> str:
    return '<hr class="section-divider" aria-hidden="true">'


def note(text: str, tone: str = "") -> str:
    cls = f"notice notice-{tone}".strip() if tone else "notice"
    return f'<div class="{cls}">{text}</div>'


def breadcrumb(items: list[tuple[str, str]]) -> str:
    parts = []
    for i, (text, href) in enumerate(items):
        if i == len(items) - 1 or not href:
            parts.append(f'<span aria-current="page">{esc(text)}</span>')
        else:
            parts.append(f'<a href="{href}">{esc(text)}</a>')
    return (
        '<nav class="crumbs" aria-label="页面路径"><div class="wrap crumbs-inner">'
        + '<span class="sep" aria-hidden="true">/</span>'.join(parts)
        + "</div></nav>"
    )
