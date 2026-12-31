#!/usr/bin/env python3
"""云取 YunGet 官网静态站点生成器（纯标准库）。"""

from __future__ import annotations

import json
import re
import shutil
import sys
from datetime import datetime, timezone
from pathlib import Path

from sitekit import (
    asset,
    asset_fingerprint,
    breadcrumb,
    buttons,
    esc,
    rel,
    set_asset_fingerprints,
    write,
)

MANIFEST = ".site-manifest.json"


def load_content(repo_root: Path) -> dict:
    web = str(repo_root / "website")
    if web not in sys.path:
        sys.path.insert(0, web)
    import content  # type: ignore

    return content.SITE


class Site:
    """单次站点构建。"""

    def __init__(self, cfg: dict, repo_root: Path):
        self.cfg = cfg
        self.root = repo_root
        self.out = repo_root / cfg.get("out_dir", "docs")
        self.pages: list[dict] = cfg["pages"]
        self.assets_dir: Path = repo_root / cfg["assets_dir"]
        for p in self.pages:
            p.setdefault("lang", cfg["default_lang"])
            p["dir"] = str(Path(p["path"]).parent).replace("\\", "/")
            if p["dir"] == ".":
                p["dir"] = ""
        self.index: dict[str, dict[str, str]] = {}
        for p in self.pages:
            self.index.setdefault(p["key"], {})[p["lang"]] = p["path"]

    def ui(self, lang: str, key: str) -> str:
        table = self.cfg.get("ui", {})
        return table.get(lang, {}).get(key) or table.get(self.cfg["default_lang"], {}).get(key, key)

    def label(self, entry: tuple, lang: str) -> str:
        _key, labels = entry
        return labels.get(lang) or labels.get(self.cfg["default_lang"], entry[0])

    def href(self, from_page: dict, key: str) -> str:
        lang = from_page.get("lang", self.cfg["default_lang"])
        targets = self.index.get(key)
        if not targets:
            raise KeyError(f"content.py 里没有 page key={key!r}")
        target = targets.get(lang) or next(iter(targets.values()))
        return rel(from_page["dir"], target)

    def asset(self, page: dict, name: str) -> str:
        for src in sorted(self.assets_dir.glob(f"{name}.*")):
            return rel(page["dir"], "assets/" + src.name)
        raise FileNotFoundError(f"assets/ 里没有 {name}.*，但内容里引用了 {{IMG:{name}}}")

    def asset_file(self, page: dict, relative_path: str) -> str:
        candidate = (self.assets_dir / relative_path).resolve()
        root = self.assets_dir.resolve()
        if root not in candidate.parents or not candidate.is_file() or any(p.startswith(".") for p in Path(relative_path).parts):
            raise FileNotFoundError(
                f"assets/ 里没有 {relative_path}，但内容里引用了 {{ASSET:{relative_path}}}"
            )
        return rel(page["dir"], "assets/" + relative_path.replace("\\", "/"))

    def page_kind(self, page: dict) -> str:
        key = page.get("key", "")
        if key == "home":
            return "home"
        if key.startswith(("doc-", "legal-")):
            return "document"
        return "inner"

    def head(self, page: dict) -> str:
        cfg = self.cfg
        lang = page["lang"]
        base = cfg["base_url"].rstrip("/")
        title = page["title"]
        full_title = title if page.get("title_is_full") else f"{title} · {cfg['name']}"
        desc = page.get("desc", cfg["tagline"])
        og_image = f"{base}/{cfg.get('og_image', 'assets/og.png')}"
        canon = f"{base}/{page['path']}"
        return f"""<!DOCTYPE html>
<html lang="{esc(lang)}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{esc(full_title)}</title>
<meta name="description" content="{esc(desc)}">
<link rel="canonical" href="{esc(canon)}">
<meta property="og:type" content="website">
<meta property="og:site_name" content="{esc(cfg['name'])}">
<meta property="og:title" content="{esc(full_title)}">
<meta property="og:description" content="{esc(desc)}">
<meta property="og:url" content="{esc(canon)}">
<meta property="og:image" content="{esc(og_image)}">
<meta name="twitter:card" content="summary_large_image">
<meta name="color-scheme" content="light dark">
<meta name="theme-color" content="#F6F8FC" media="(prefers-color-scheme: light)">
<meta name="theme-color" content="#111620" media="(prefers-color-scheme: dark)">
<link rel="icon" href="{rel(page["dir"], "assets/favicon-32.png")}" type="image/png" sizes="32x32">
<link rel="apple-touch-icon" href="{rel(page["dir"], "assets/apple-touch-icon.png")}">
<link rel="preload" href="{rel(page["dir"], "assets/fonts/schibsted-grotesk-latin.woff2")}" as="font" type="font/woff2" crossorigin>
<script>document.documentElement.classList.add("js");try{{var s=localStorage.getItem("yunui_skin");var ok=["yunget-3","yunget-blue","rune-obsidian","editorial-ink","yunget-paper"];var skin=ok.indexOf(s)>=0?s:"yunget-3";document.documentElement.setAttribute("data-yun-theme",skin);var t=localStorage.getItem("theme");var dark=(t==="dark")||(t!=="light"&&window.matchMedia&&window.matchMedia("(prefers-color-scheme: dark)").matches);if(t==="light"||t==="dark"){{document.documentElement.setAttribute("data-theme",t)}}document.documentElement.setAttribute("data-yun-appearance",dark?"dark":"light")}}catch(e){{document.documentElement.setAttribute("data-yun-theme","yunget-3")}}</script>
<link rel="stylesheet" href="{asset(page["dir"], "yunui.css")}">
<link rel="stylesheet" href="{asset(page["dir"], "site.css")}">
{f'<link rel="stylesheet" href="{asset(page["dir"], "hero-scene.css")}">' if page["key"] == "home" else ""}
</head>
<body class="{esc(cfg.get('body_class', ''))}" data-page="{esc(page["key"])}" data-kind="{esc(self.page_kind(page))}">
<a class="skip" href="#main">{esc(self.ui(lang, "skip"))}</a>
"""

    def quick_find(self,page:dict)->str:
        entries=[]
        for item in self.pages:
            if item.get('noindex'):continue
            key=item['key']
            title='云取首页' if key=='home' else item['title']
            kind='使用文档' if key.startswith('doc-') else '协议与说明' if key.startswith('legal-') else '网站页面'
            entries.append((title,kind,item.get('desc',''),self.href(page,key),key in ('home','download','docs','plugins','changelog','community')))
        for key,anchor,title,desc in [
            ('home','recognize','识别分享链接','浏览器本地识别网盘域名与提取码，不上传。'),
            ('home','screenshots','客户端操作导览','Android 与 Windows 的真实组件预览。'),
            ('home','workflow-demo','体验断点续传','内存样本验证，不是实际下载或性能测试。'),
            ('download','packages','全部安装包与 SHA-256','官方附件、架构与文件完整性摘要。'),
            ('download','verify-package','本地 SHA-256 文件校验','选择本机文件，计算并核对官方发行摘要。'),
            ('home','yunui-lab','主题与语义组件工作室','生成 Theme Spec v2 JSON 与实际 YunUI Outline。'),
            ('download','delta','差分升级','旧版本适配清单与差分附件。'),
            ('download','extension','浏览器链接助手','Windows 扩展安装和官方原始附件。'),
            ('docs','plugins','插件开发文档','开发、ABI、安全模型、签名与发布。'),
        ]:
            entries.append((title,'快捷入口',desc,self.href(page,key)+'#'+anchor,False))
        rows=''.join(f'<li data-site-find-entry data-site-featured="{"yes" if featured else "no"}"><a href="{esc(link)}"><span class="site-find-line"><strong>{esc(title)}</strong><span>{esc(kind)}</span></span><span class="site-find-desc">{esc(desc)}</span></a></li>' for title,kind,desc,link,featured in entries)
        return (f'<dialog id="site-quick-find" class="site-finder" data-site-finder data-site-topic-src="{esc(rel(page["dir"],"assets/site-topics.json"))}" data-site-root="{esc(self.href(page,"home"))}" aria-labelledby="site-find-title">'
            '<div class="site-find-head"><h2 id="site-find-title">查找官网内容</h2><button type="button" class="button" data-site-find-close>关闭</button></div>'
            '<label for="site-find-input" class="visually-hidden">按标题、简介查找网站页面与入口</label><input id="site-find-input" type="search" data-site-find-input maxlength="100" autocomplete="off" spellcheck="false" placeholder="例如：下载、MCP、SHA-256、主题">'
            '<p class="site-find-status" data-site-find-status role="status" aria-live="polite">输入关键词，查找实际官网入口。</p><ul class="site-find-list" data-site-find-list>'+rows+'</ul></dialog>')

    def header(self, page: dict) -> str:
        cfg = self.cfg
        lang = page["lang"]
        brand_href = rel(page["dir"], self.index["home"].get(lang) or self.index["home"][cfg["default_lang"]])
        logo_src = rel(page["dir"], "assets/yunget-logo.png")
        nav_items = []
        for key, labels in cfg["nav"]:
            href = self.href(page, key)
            is_cur = page["key"] == key or (key == "docs" and page["key"].startswith("doc-"))
            active = ' aria-current="page"' if is_cur else ""
            nav_items.append(
                f'<a href="{href}"{active}>{esc(self.label((key, labels), lang))}</a>'
            )
        nav = "".join(nav_items)

        dl_href = self.href(page, "download")
        theme_label = esc(self.ui(lang, "theme"))
        menu_label = esc(self.ui(lang, "menu"))

        return f"""<header class="site-head" data-site-head>
<div class="wrap head-inner">
<a class="brand" href="{brand_href}" aria-label="{esc(cfg['name'])} 首页">
<img class="brand-logo" src="{logo_src}" width="32" height="32" loading="eager" alt="">
<span class="brand-text"><strong>云取</strong><span>YunGet</span></span>
</a>
<nav class="main-nav" id="site-nav" aria-label="主导航">
{nav}
<div class="mobile-nav-actions">
<label class="mobile-skin-row"><span>YunUI 皮肤</span><select class="skin-select" data-yun-skin-select aria-label="切换 YunUI 皮肤"><option value="yunget-3">云取默认</option><option value="yunget-blue">经典蓝</option><option value="rune-obsidian">曜石黑</option><option value="editorial-ink">墨韵纸</option><option value="yunget-paper">青竹纸</option></select></label>
<a class="button button-primary yg-action" href="{dl_href}"><span class="yg-action-label">下载客户端</span><span class="yg-action-cue" aria-hidden="true"><svg viewBox="0 0 20 16" width="18" height="16" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round"><path d="M3 8h13m-5-5 5 5-5 5"/></svg></span></a>
</div>
</nav>
<div class="head-actions">
<select class="skin-select head-skin-select" data-yun-skin-select aria-label="切换 YunUI 皮肤" title="实时切换 YunUI 皮肤">
<option value="yunget-3">云取默认</option>
<option value="yunget-blue">经典蓝</option>
<option value="rune-obsidian">曜石黑</option>
<option value="editorial-ink">墨韵纸</option>
<option value="yunget-paper">青竹纸</option>
</select>
<a class="icon-link" href="https://github.com/jiayuxuan123/YunGet" rel="noopener" aria-label="GitHub 仓库">
<svg viewBox="0 0 24 24" width="18" height="18" fill="currentColor" aria-hidden="true"><path d="M12 2C6.48 2 2 6.58 2 12.26c0 4.53 2.87 8.37 6.84 9.73.5.1.68-.22.68-.49 0-.24-.01-.88-.01-1.73-2.78.62-3.37-1.37-3.37-1.37-.45-1.18-1.11-1.49-1.11-1.49-.91-.64.07-.63.07-.63 1 .07 1.53 1.06 1.53 1.06.89 1.56 2.34 1.11 2.91.85.09-.66.35-1.11.63-1.37-2.22-.26-4.55-1.14-4.55-5.08 0-1.12.39-2.04 1.03-2.76-.1-.26-.45-1.3.1-2.71 0 0 .84-.28 2.75 1.05a9.3 9.3 0 0 1 5 0c1.91-1.33 2.75-1.05 2.75-1.05.55 1.41.2 2.45.1 2.71.64.72 1.03 1.64 1.03 2.76 0 3.95-2.34 4.82-4.57 5.07.36.32.68.94.68 1.9 0 1.37-.01 2.48-.01 2.82 0 .27.18.6.69.49A10.27 10.27 0 0 0 22 12.26C22 6.58 17.52 2 12 2Z"/></svg>
</a>
<button class="head-search" data-site-find-open type="button" aria-label="查找官网内容" aria-controls="site-quick-find" hidden><svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true"><circle cx="10.5" cy="10.5" r="6.5"/><path d="M16 16l5 5"/></svg><span>查找</span><kbd aria-hidden="true">Ctrl K</kbd></button>
<button class="theme-toggle" type="button" data-theme-toggle aria-label="{theme_label}" aria-pressed="false">
<svg class="theme-sun" viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/></svg>
<svg class="theme-moon" viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true"><path d="M20.5 14.2A8.5 8.5 0 0 1 9.8 3.5 8.5 8.5 0 1 0 20.5 14.2Z"/></svg>
<span class="visually-hidden">切换主题</span>
</button>
<a class="head-download" aria-label="下载客户端" href="{dl_href}">下载</a>
<details class="mobile-nav-fallback"><summary>{menu_label}</summary><nav class="mobile-fallback-links" aria-label="备用移动导航">{nav}<a href="{dl_href}">下载客户端</a></nav></details>
<button class="nav-toggle" type="button" aria-expanded="false" aria-controls="site-nav" aria-label="{menu_label}">
<span></span><span></span><span></span>
</button>
</div>
</div>
</header>
<main id="main">
"""

    def footer(self, page: dict) -> str:
        cfg = self.cfg
        lang = page["lang"]
        logo_src = rel(page["dir"], "assets/yunget-logo.png")
        cols_cfg = cfg["footer"][lang] if lang in cfg["footer"] else cfg["footer"][cfg["default_lang"]]
        cols = []
        for title, links in cols_cfg["columns"]:
            items = "".join(
                f'<li><a href="{self.href(page, h[1:]) if h.startswith("@") else h}">{esc(t)}</a></li>'
                for t, h in links
            )
            cols.append(f'<details class="footer-col footer-nav-group"><summary><h2>{esc(title)}</h2></summary><ul>{items}</ul></details>')

        paras = "".join(f"<p>{p}</p>" for p in cols_cfg["paragraphs"])
        return f"""</main>
{self.quick_find(page)}
<footer class="site-footer">
<div class="wrap footer-grid">
<section class="footer-brand">
<a class="brand" href="{self.href(page, "home")}" aria-label="{esc(cfg['name'])} 首页">
<img class="brand-logo" src="{logo_src}" width="28" height="28" loading="lazy" alt="">
<span class="brand-text"><strong>云取</strong><span>YunGet</span></span>
</a>
<p>{esc(cfg['tagline'])}</p>
</section>
<div class="footer-nav">{"".join(cols)}</div>
</div>
<div class="wrap footer-fine">
<div class="footer-meta">{paras}</div>
<div class="footer-bottom">
<span>云取 YunGet · Android &amp; Windows · AGPL-3.0</span>
<a href="https://github.com/jiayuxuan123/YunGet" rel="noopener">GitHub 源码仓库</a>
</div>
</div>
</footer>
{f'<script src="{asset(page["dir"], "yunui-embed.global.js")}" defer></script>' if page["key"] == "home" else ""}
<script src="{asset(page["dir"], "site.js")}" defer></script>
{f'<script src="{asset(page["dir"], "hero-scene.js")}" defer></script>' if page["key"] == "home" else ""}
</body>
</html>
"""

    def render(self, page: dict) -> str:
        body = page["body"]
        if callable(body):
            body = body(page["lang"], lambda key: self.href(page, key))
        body = re.sub(
            r"\{LINK:([a-zA-Z0-9_-]+)\}",
            lambda m: self.href(page, m.group(1)),
            body,
        )
        body = re.sub(
            r"\{IMG:([a-zA-Z0-9_.-]+)\}",
            lambda m: self.asset(page, m.group(1)),
            body,
        )
        body = re.sub(
            r"\{ASSET:([a-zA-Z0-9_./-]+)\}",
            lambda m: self.asset_file(page, m.group(1)),
            body,
        )
        crumbs = page.get("breadcrumb")
        crumb_html = breadcrumb([(t, self.href(page, k) if k else "") for t, k in crumbs]) if crumbs else ""
        head = self.head(page)
        canvas = (
            f'<div class="page-canvas" data-page="{esc(page["key"])}">'
            + crumb_html
            + body
            + "</div>"
        )
        return head + self.header(page) + canvas + self.footer(page)

    def sitemap(self) -> str:
        base = self.cfg["base_url"].rstrip("/")
        urls = []
        for p in self.pages:
            if p.get("noindex"):
                continue
            urls.append(
                f"  <url><loc>{esc(base + '/' + p['path'])}</loc>"
                f"<priority>{p.get('priority', '0.6')}</priority></url>"
            )
        return (
            '<?xml version="1.0" encoding="UTF-8"?>\n'
            '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n'
            + "\n".join(urls)
            + "\n</urlset>\n"
        )

    def robots(self) -> str:
        base = self.cfg["base_url"].rstrip("/")
        return f"User-agent: *\nAllow: /\n\nSitemap: {base}/sitemap.xml\n"

    def not_found(self) -> str:
        lang = self.cfg["default_lang"]
        title = esc(self.ui(lang, "notfound_title"))
        message = esc(self.ui(lang, "notfound_body"))
        return f"""<!doctype html><html lang="{esc(lang)}"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex">
<title>{title} · 云取 YunGet</title><link rel="canonical" href="https://yunget.yunl.us.ci/404.html">
<style>
:root{{color-scheme:light dark;background:Canvas;color:CanvasText;font-family:system-ui,sans-serif}}
body{{margin:0;padding:clamp(20px,7vw,100px);line-height:1.65}}
main{{max-width:660px;margin:auto}} p{{max-width:55ch}} h1{{font-size:clamp(2rem,6vw,3rem);line-height:1.2}}
a{{color:LinkText;display:inline-flex;align-items:center;min-height:44px;margin-right:18px}}
a:focus-visible{{outline:2px solid Highlight;outline-offset:4px}}
small{{font-family:ui-monospace,monospace}}
</style></head><body>
<main id="main"><small>404 · YUNGET</small><h1>{title}</h1><p>{message}</p>
<nav id="site-nav" aria-label="站点恢复入口">
<a href="https://jiayuxuan123.github.io/YunGet/">GitHub Pages 首页</a>
<a href="https://yunget.yunl.us.ci/">云取官网首页</a>
<a href="https://jiayuxuan123.github.io/YunGet/download/index.html">下载页</a>
<a href="https://jiayuxuan123.github.io/YunGet/docs/index.html">文档中心</a>
</nav></main></body></html>"""

    def build(self) -> int:
        manifest_path = self.out / MANIFEST
        previous: set[str] = set()
        if manifest_path.exists():
            try:
                old = json.loads(manifest_path.read_text(encoding="utf-8"))
                previous = {p for p in old if isinstance(p, str)} if isinstance(old, list) else set()
            except (ValueError, OSError):
                previous = set()

        written: set[str] = set()

        def emit(rel_path: str, text: str) -> None:
            write(self.out / rel_path, text)
            written.add(rel_path)

        set_asset_fingerprints(self.assets_dir)

        self.out.mkdir(parents=True, exist_ok=True)
        emit(".nojekyll", "")
        for page in self.pages:
            emit(page["path"], self.render(page))
        import content
        home=next(p for p in self.pages if p["key"]=="home")
        topics=[{"title": label,"kind":"文档小节","desc":title,"path":self.href(home,key)+"#"+anchor} for key,title,anchor,label in content._doc_topics(lambda key: self.href(home,key))]
        for item in (content.FACTS.get("plugin_index") or {}).get("plugins") or []:
            ident=item.get("id")
            if ident and re.fullmatch(r"[a-zA-Z0-9._-]+",ident):
                topics.append({"title":item.get("name",ident),"kind":"插件","desc":item.get("summary",""),"path":self.href(home,"plugins")+"#plugin-"+ident})
        emit("assets/site-topics.json",json.dumps(topics,ensure_ascii=False,separators=(",",":")))
        emit("sitemap.xml", self.sitemap())
        emit("robots.txt", self.robots())
        emit("404.html", self.not_found())

        release_manifest = self.out / "assets/releases.json"
        release_manifest.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(self.root / "website/data/releases.json", release_manifest)
        written.add("assets/releases.json")

        if self.assets_dir.exists():
            for src in sorted(self.assets_dir.rglob("*")):
                parts = src.relative_to(self.assets_dir).parts
                if src.is_file() and not src.is_symlink() and not any(p.startswith(".") for p in parts) and not any(p.is_symlink() for p in src.parents if self.assets_dir in p.parents):
                    rel_path = "assets/" + "/".join(parts)
                    dst = self.out / rel_path
                    dst.parent.mkdir(parents=True, exist_ok=True)
                    shutil.copy2(src, dst)
                    written.add(rel_path)

                    fingerprinted = asset_fingerprint(src.name)
                    if len(parts) == 1 and fingerprinted and fingerprinted != src.name:
                        f_dst = self.out / ("assets/" + fingerprinted)
                        shutil.copy2(src, f_dst)
                        written.add("assets/" + fingerprinted)

        # Cached HTML and newly deployed HTML may coexist briefly. Retain the two most
        # recent immutable content-addressed CSS/JS generations; never retain an unverified hash.
        import hashlib
        history_path=self.out/".site-asset-history.json"
        pattern=re.compile(r"assets/[A-Za-z0-9_.-]+\.([0-9a-f]{8})\.(?:css|js)")
        current=sorted(name for name in written if pattern.fullmatch(name))
        try:
            history=json.loads(history_path.read_text(encoding="utf-8"))
            if not isinstance(history,list) or any(not isinstance(g,list) for g in history):history=[]
        except (OSError,ValueError):history=[]
        if not history and previous:
            history=[sorted(name for name in previous if pattern.fullmatch(name))]
        generations=[current]+[g for g in history if g!=current][:2]
        for group in generations[1:]:
            for name in group:
                if not isinstance(name,str):continue
                match=pattern.fullmatch(name)
                if not match:continue
                target=self.out/name
                if target.is_symlink() or target.parent.is_symlink() or not target.is_file():continue
                if hashlib.sha256(target.read_bytes()).hexdigest()[:8]==match.group(1):written.add(name)
        emit(".site-asset-history.json",json.dumps(generations,ensure_ascii=False,indent=1)+"\n")

        output_root = self.out.resolve()
        emptied = set()
        for stale in sorted(previous - written):
            parts = stale.split("/")
            if (not stale or any(p in ("", ".", "..") for p in parts)
                or any(ch in stale for ch in ("\\", ":", "\x00"))):
                continue
            if not (parts[0] == "assets" or stale in (".nojekyll", "robots.txt", "sitemap.xml") or (stale.endswith(".html") and parts[-1] in ("index.html", "404.html"))):
                continue
            target = self.out.joinpath(*parts)
            if any(parent.is_symlink() for parent in target.parents if self.out in parent.parents):
                continue
            if not target.parent.resolve().is_relative_to(output_root):
                continue
            if target.is_symlink() or target.is_file():
                target.unlink()
                emptied.update(p for p in target.parents if self.out in p.parents)
        for d in sorted(emptied, key=lambda p: len(p.parts), reverse=True):
            if d.is_dir() and not d.is_symlink() and not any(d.iterdir()):
                d.rmdir()

        write(manifest_path, json.dumps(sorted(written), ensure_ascii=False, indent=1) + "\n")
        return len(self.pages)


def main() -> int:
    repo_root = Path(__file__).resolve().parent.parent
    cfg = load_content(repo_root)
    site = Site(cfg, repo_root)
    n = site.build()
    stamp = datetime.now(timezone.utc).strftime("%Y-%m-%d %H:%M:%SZ")
    print(f"[build] {cfg['name']}: {n} 页 → {site.out}  ({stamp})")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
