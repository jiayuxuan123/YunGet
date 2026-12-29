#!/usr/bin/env python3
"""云取 YunGet 官网页面模板。

结合真实品牌 Logo、10 枚实机网盘图标、双端视觉展示与 Bento 技术说明。
"""

from __future__ import annotations

from html import escape

from sitekit import code_block, esc, md_inline, table

DRIVE_ICONS = {
    "夸克网盘": "drives/quark.png",
    "UC 网盘": "drives/uc.png",
    "迅雷网盘": "drives/xunlei.png",
    "百度网盘": "drives/baidu.png",
    "123 云盘": "drives/123pan.png",
    "139 网盘（和彩云）": "drives/c139.png",
    "115 网盘": "drives/pan115.png",
    "光鸭云盘": "drives/guangya.png",
    "蓝奏云": "drives/lanzou.png",
    "蓝奏云优享版": "drives/ilanzou.png",
}

ICON_ANDROID = (
    '<svg class="btn-svg" viewBox="0 0 24 24" width="17" height="17" fill="currentColor" aria-hidden="true">'
    '<path d="M17.523 15.34a.97.97 0 0 1-.97-.97.97.97 0 0 1 .97-.97.97.97 0 0 1 .97.97.97.97 0 0 1-.97.97m-11.046 0a.97.97 0 0 1-.97-.97.97.97 0 0 1 .97-.97.97.97 0 0 1 .97.97.97.97 0 0 1-.97.97m11.39-5.86 1.94-3.36a.4.4 0 0 0-.15-.55.4.4 0 0 0-.55.15l-1.97 3.41A12.14 12.14 0 0 0 12 8.05c-1.84 0-3.59.4-5.14 1.08L4.89 5.72a.4.4 0 0 0-.55-.15.4.4 0 0 0-.15.55l1.94 3.36C2.63 11.39.32 14.94 0 19.1h24c-.32-4.16-2.63-7.71-6.133-9.62Z"/>'
    "</svg>"
)

ICON_WINDOWS = (
    '<svg class="btn-svg" viewBox="0 0 24 24" width="15" height="15" fill="currentColor" aria-hidden="true">'
    '<path d="M2 3.5 11.1 2.2v9.2H2V3.5Zm10.2-1.4L22 .7v10.7h-9.8V2.1ZM2 12.6h9.1v9.2L2 20.5v-7.9Zm10.2 0H22v10.7l-9.8-1.4v-9.3Z"/>'
    "</svg>"
)

ICON_CHECK = (
    '<svg class="inline-check" viewBox="0 0 20 20" width="15" height="15" fill="none" '
    'stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">'
    '<path d="m4.5 10.5 3.5 3.5 7.5-8"/></svg>'
)


def _mb(size: int) -> str:
    if size >= 1048576:
        return f"{size / 1048576:.1f}&nbsp;MB"
    if size >= 1024:
        return f"{size / 1024:.0f}&nbsp;KB"
    return f"{size}&nbsp;B"


def _edge(facts: dict, url: str) -> str:
    prefix = "https://github.com/jiayuxuan123/YunGet/releases/download/"
    if url.startswith(prefix):
        return facts["download_edge"] + "/yunget/releases/download/" + url[len(prefix):]
    return url


def _button(label: str, url: str, primary: bool = False, external: bool = False, icon_html: str = "") -> str:
    cls = "button button-primary" if primary else "button"
    attrs = ' rel="noopener"' if external and url.startswith("http") else ""
    return f'<a class="{cls}" href="{esc(url)}"{attrs}>{icon_html}<span>{label}</span></a>'


def _page_intro(title: str, lead: str, links: list[tuple[str, str]] | None = None) -> str:
    actions = ""
    if links:
        actions = '<div class="page-actions">' + "".join(
            _button(label, url, i == 0, url.startswith("http")) for i, (label, url) in enumerate(links)
        ) + "</div>"
    return (
        '<section class="page-intro"><div class="wrap page-intro-inner">'
        f"<h1>{esc(title)}</h1>"
        f'<p class="page-lead">{lead}</p>'
        f"{actions}"
        "</div></section>"
    )


def _section(title: str, lead: str, body: str, anchor: str = "", alt: bool = False) -> str:
    aid = f' id="{anchor}"' if anchor else ""
    cls = "section section-alt" if alt else "section"
    lead_html = f'<p class="section-lead">{lead}</p>' if lead else ""
    return (
        f'<section class="{cls}"{aid}><div class="wrap">'
        f'<header class="section-head"><h2>{esc(title)}</h2>{lead_html}</header>'
        f"{body}</div></section>"
    )


def _step_list(items: list[tuple[str, str]]) -> str:
    rows = []
    for idx, (title, body) in enumerate(items, 1):
        rows.append(
            '<li class="step-item">'
            f'<span class="step-num mono" aria-hidden="true">0{idx}</span>'
            '<div class="step-copy">'
            f"<h3>{esc(title)}</h3>"
            f"<p>{body}</p>"
            "</div></li>"
        )
    return '<ol class="step-list">' + "".join(rows) + "</ol>"


def _status(key: str, label: str) -> str:
    return f'<span class="status status-{esc(key)}">{esc(label)}</span>'


def _empty_plugin_state(facts: dict) -> str:
    return (
        '<div class="notice notice-warn"><strong>当前未载入官方插件索引。</strong>'
        "构建时未读取到本地 <code>YunGet-Plugins/plugins.json</code>，"
        f'请直接查看 <a href="{esc(facts["plugin_index_url"])}" rel="noopener">GitHub 官方索引</a>。</div>'
    )


def _hero_showcase(facts: dict) -> str:
    """双端产品主视觉：真实 Windows 桌面端 2.8.15 渲染图 + 真实 Android 2.8.15 渲染图，支持 Tab 同步联动与深浅色切换。"""
    gallery = facts["screenshots"]
    screens = gallery["screens"]
    desktop_screens = gallery.get("desktop_screens", [])
    chosen = screens[:4]
    tabs = []
    phone_panels = []
    desktop_panels = []
    for idx, screen in enumerate(chosen):
        light = screen["light"]
        dark = screen.get("dark")
        light_url = "{IMG:" + light["file"].rsplit(".", 1)[0] + "}"
        dark_attr = ""
        if dark:
            dark_url = "{IMG:" + dark["file"].rsplit(".", 1)[0] + "}"
            dark_attr = f' data-dark-src="{dark_url}" data-light-src="{light_url}"'
        active = idx == 0
        tab_id = f"preview-tab-{idx}"
        panel_id = f"preview-panel-{idx}"
        tabs.append(
            f'<button type="button" role="tab" id="{tab_id}" aria-controls="{panel_id}" '
            f'aria-selected="{"true" if active else "false"}" data-preview-tab="{idx}">'
            f'{esc(screen["title"])}</button>'
        )
        hidden = "" if active else " hidden"
        phone_panels.append(
            f'<div class="phone-panel" role="tabpanel" id="{panel_id}" aria-labelledby="{tab_id}" data-preview-panel="{idx}"{hidden}>'
            f'<a href="{light_url}" aria-label="查看 Android {esc(screen["title"])} 原图">'
            f'<img src="{light_url}"{dark_attr} width="{light["width"]}" height="{light["height"]}" '
            f'decoding="async" alt="云取 Android {esc(screen["title"])} 实拍界面预览">'
            "</a></div>"
        )
        if idx < len(desktop_screens):
            dscreen = desktop_screens[idx]
            dlight = dscreen["light"]
            ddark = dscreen.get("dark")
            dlight_url = "{IMG:" + dlight["file"].rsplit(".", 1)[0] + "}"
            ddark_attr = ""
            if ddark:
                ddark_url = "{IMG:" + ddark["file"].rsplit(".", 1)[0] + "}"
                ddark_attr = f' data-dark-src="{ddark_url}" data-light-src="{dlight_url}"'
            desktop_panels.append(
                f'<div class="desktop-panel" data-preview-panel="{idx}"{hidden}>'
                f'<a href="{dlight_url}" aria-label="查看 Windows {esc(dscreen["title"])} 原图">'
                f'<img src="{dlight_url}"{ddark_attr} width="{dlight["width"]}" height="{dlight["height"]}" '
                f'decoding="async" alt="云取 Windows {esc(dscreen["title"])} 实拍界面预览">'
                "</a></div>"
            )

    desktop_window = (
        '<div class="desktop-mock">'
        '<div class="desktop-titlebar">'
        '<div class="desktop-title-left">'
        '<img src="{ASSET:yunget-logo.png}" width="18" height="18" alt="">'
        f'<span>云取桌面端 · v{esc(gallery.get("version", facts["version"]))}</span>'
        "</div>"
        '<div class="win-controls" aria-hidden="true"><i></i><i></i><i></i></div>'
        "</div>"
        '<div class="desktop-screen">'
        + "".join(desktop_panels)
        + "</div></div>"
    )

    return (
        '<div class="hero-showcase" data-preview-root>'
        '<div class="showcase-canvas">'
        + desktop_window
        + '<div class="phone-device">'
        '<div class="phone-notch" aria-hidden="true"></div>'
        '<div class="phone-screen">'
        + "".join(phone_panels)
        + "</div></div></div>"
        '<div class="showcase-controls">'
        '<div class="preview-tabs" role="tablist" aria-label="同步切换桌面端与 Android 界面预览">'
        + "".join(tabs)
        + "</div>"
        '<span class="small muted">Windows 桌面端 + Android 真实渲染预览（深浅色同步）</span>'
        "</div></div>"
    )


def _drive_wall_and_resolver(facts: dict) -> str:
    tiles = []
    for name, _, _ in facts["platforms"]:
        icon_path = DRIVE_ICONS.get(name)
        if icon_path:
            tiles.append(
                '<div class="drive-tile">'
                f'<img src="{{ASSET:{icon_path}}}" width="28" height="28" loading="lazy" alt="{esc(name)}">'
                f"<span>{esc(name)}</span></div>"
            )
        else:
            short = name[:2]
            tiles.append(
                '<div class="drive-tile">'
                f'<span class="drive-monogram" aria-hidden="true">{esc(short)}</span>'
                f"<span>{esc(name)}</span></div>"
            )
    resolver_html = (
        '<form class="resolver-panel" data-resolver novalidate>'
        '<div class="resolver-head">'
        '<label for="share-input">浏览器本地链接识别</label>'
        '<span class="small muted">仅在当前网页解析域名与提取码，不发起任何网络请求</span>'
        "</div>"
        '<div class="resolver-row">'
        '<input id="share-input" name="share" type="text" autocomplete="off" '
        'spellcheck="false" placeholder="粘贴任意网盘分享链接或整段口令文案，如 https://pan.quark.cn/s/... 提取码：abcd">'
        '<button class="button button-primary" type="submit">识别平台</button>'
        "</div>"
        '<div class="resolver-result" data-resolver-result aria-live="polite">'
        f'<p class="resolver-idle">支持检测以上全部 {len(facts["platforms"])} 个网盘链接；实际目录浏览与高速下载在云取客户端本地完成。</p>'
        "</div></form>"
    )
    return '<div class="drive-wall">' + "".join(tiles) + "</div>" + resolver_html


def _bento_features(facts: dict, href) -> str:
    return (
        '<div class="bento-grid">'
        '<article class="bento-card bento-wide">'
        '<div class="bento-copy">'
        f'<h3>内置 TurboDL {esc(facts["turbodl_version"])} C++20 统一原生引擎</h3>'
        "<p>Android 四大架构与 Windows 桌面端共享同一份 C++20 原生内核，按偏移直接写入目标文件，消除 99% 合并等待；原生承载 HTTP/1.1/2/3、FTP/SFTP、HLS/DASH 与 BT/磁力，支持快速断点校验与 SHA-256 完整性核验。</p>"
        f'<p class="small"><a href="{href("doc-engines")}">了解下载引擎原理 →</a></p>'
        "</div>"
        '<div class="segment-visual" aria-hidden="true">'
        '<div class="seg-lane"><span class="mono">Range 01</span><div class="seg-track"><i style="width:100%"></i></div><span class="mono">0 – 25%</span></div>'
        '<div class="seg-lane"><span class="mono">Range 02</span><div class="seg-track"><i style="width:88%"></i></div><span class="mono">25 – 50%</span></div>'
        '<div class="seg-lane"><span class="mono">Range 03</span><div class="seg-track"><i style="width:94%"></i></div><span class="mono">50 – 75%</span></div>'
        '<div class="seg-lane"><span class="mono">Range 04</span><div class="seg-track"><i style="width:76%"></i></div><span class="mono">75 – 100%</span></div>'
        '<div class="seg-caption"><span>定位直写目标文件 · 无合并等待</span><span class="mono">SHA-256 校验</span></div>'
        "</div>"
        "</article>"
        '<article class="bento-card bento-side">'
        "<h3>纯本地直连，凭证系统级加密</h3>"
        "<p>云取不运营任何网盘文件中转服务器。分享解析、登录态与直链请求全部由你的设备直连网盘；凭证通过 Android Keystore AES-256-GCM 或本机密文保护。</p>"
        '<div class="direct-diagram" aria-hidden="true">'
        '<div class="dir-node"><strong>你的设备</strong><span>本地解析与下载</span></div>'
        '<div class="dir-arrow"><span>直连</span><i></i></div>'
        '<div class="dir-node"><strong>目标网盘</strong><span>无云取中转</span></div>'
        "</div>"
        f'<p class="small"><a href="{href("legal-privacy")}">阅读完整隐私边界 →</a></p>'
        "</article>"
        '<article class="bento-card">'
        "<h3>Android 与 Windows 双端同步</h3>"
        "<p>两套原生客户端保持一致的解析内核与下载体验；Windows 端附带 Manifest V3 浏览器链接助手，自动接管网页下载并嗅探 HLS/音视频直链。</p>"
        "</article>"
        '<article class="bento-card">'
        "<h3>高频网盘深度容错</h3>"
        "<p>针对夸克、迅雷、百度、蓝奏、天翼、微云、城通等平台优化并发上限、403 自动换链、分页完整性与限流平滑退避，显著降低断连与失败率。</p>"
        "</article>"
        '<article class="bento-card">'
        "<h3>受限权限 JavaScript 插件</h3>"
        "<p>通过官方插件源与标准 JS ABI 灵活扩展新站点解析，附带四级来源信任标识；下载引擎与文件系统权限始终由宿主严格隔离。</p>"
        "</article>"
        "</div>"
    )


def _yunui_lab_section(facts: dict, href) -> str:
    """真实接入 YunUI 0.7.0 嵌入运行时：左侧为响应式 JSX 估算器，右侧为语义大纲生成式实时体验台。"""
    estimator_script = (
        '<script type="text/yunui" data-theme="yunget-3">\n'
        'const [conns, setConns] = useState(64)\n'
        'const [adaptive, setAdaptive] = useState(true)\n'
        'const active = adaptive ? Math.min(conns, Math.max(8, Math.round(conns * 0.35))) : conns\n'
        'const rssMb = Math.round(10.5 + active * 0.09)\n'
        'const budgetPct = Math.min(100, Math.round((rssMb / 64) * 100))\n'
        '\n'
        '<Grid cols={2}>\n'
        '  <Metric label="目标并发上限" value={conns + " 路"} tone="accent" />\n'
        '  <Metric label="预计活跃连接" value={active + " 路"} delta={adaptive ? "自适应按吞吐收敛" : "固定满额直跑"} tone="ok" />\n'
        '</Grid>\n'
        '<Grid cols={2}>\n'
        '  <Metric label="原生引擎常驻内存" value={rssMb + " MiB"} delta="Slab 固定池" />\n'
        '  <Metric label="内置核心版本" value="' + facts["turbodl_version"] + '" />\n'
        '</Grid>\n'
        '<Slider label="并发连接数" min={1} max={512} value={conns} unit=" 路" onChange={(v) => setConns(v)} />\n'
        '<Switch label="开启自适应并发收敛" checked={adaptive} onChange={(v) => setAdaptive(v)} />\n'
        '<Progress label="内存预算占用（基准 64 MiB）" value={budgetPct} />\n'
        '</script>'
    )
    body = (
        '<div class="yunui-lab-grid">'
        '<div class="yunui-card">'
        '<div class="yunui-card-head">'
        '<h3>TurboDL 并发与内存估算</h3>'
        '<span class="mono small muted">YunUI 0.7.0 JSX Embed</span>'
        '</div>'
        + estimator_script
        + '</div>'
        '<div class="yunui-card" data-yunui-playground>'
        '<div class="yunui-card-head">'
        '<h3>YunUI 语义大纲实时渲染</h3>'
        '<div class="yunui-preset-bar" role="group" aria-label="切换大纲示例">'
        '<button type="button" class="preset-chip" data-outline-preset="download" aria-pressed="true">下载策略</button>'
        '<button type="button" class="preset-chip" data-outline-preset="card" aria-pressed="false">自定义卡片</button>'
        '<button type="button" class="preset-chip" data-outline-preset="ai" aria-pressed="false">任务调度</button>'
        '</div>'
        '</div>'
        '<div class="outline-split">'
        '<div class="outline-source-col">'
        '<label class="small muted" for="yunui-outline-input">编辑 YunUI Outline DSL（即时编译渲染）</label>'
        '<textarea id="yunui-outline-input" class="outline-editor mono" rows="9" spellcheck="false" data-outline-input></textarea>'
        '</div>'
        '<div class="outline-preview-col">'
        '<div class="outline-host" data-yunui-outline-host></div>'
        '<div class="outline-log mono small" data-outline-log aria-live="polite">拖动滑块或点击生成按钮查看稳定 ID 事件回调</div>'
        '</div>'
        '</div>'
        f'<div class="yunui-card-foot"><a class="text-link" href="{href("doc-custom-ui")}">阅读自定义 UI 与 RenderIR 完整文档 →</a></div>'
        '</div>'
        '</div>'
    )
    return _section(
        "YunUI 0.7.0 实时交互与生成式体验",
        "官网已直接挂载与客户端同源的 YunUI 0.7.0 引擎；切换顶栏皮肤或深浅色，整站与下方实时组件同步响应。",
        body,
        "yunui-lab",
    )


def _interface_gallery(facts: dict) -> str:
    gallery = facts["screenshots"]

    def render_cards(items: list[dict], frame_cls: str, alt_prefix: str) -> str:
        cards = []
        for screen in items:
            image = screen["light"]
            image_url = "{IMG:" + image["file"].rsplit(".", 1)[0] + "}"
            dark_link = ""
            dark_attr = ""
            if screen.get("dark"):
                dark_url = "{IMG:" + screen["dark"]["file"].rsplit(".", 1)[0] + "}"
                dark_link = f'<a href="{dark_url}" aria-label="查看 {esc(screen["title"])} 深色版">深色版</a>'
                dark_attr = f' data-dark-src="{dark_url}" data-light-src="{image_url}"'
            cards.append(
                '<figure class="gallery-card">'
                f'<a class="gallery-frame {frame_cls}" href="{image_url}" aria-label="放大查看 {esc(screen["title"])} 界面">'
                f'<img src="{image_url}"{dark_attr} width="{image["width"]}" height="{image["height"]}" '
                f'loading="lazy" decoding="async" alt="{esc(alt_prefix)} {esc(screen["title"])} 界面预览">'
                f'</a><figcaption><span>{esc(screen["title"])}</span>{dark_link}</figcaption></figure>'
            )
        return "".join(cards)

    body = ""
    desktop_items = gallery.get("desktop_screens", [])
    if desktop_items:
        body += (
            f'<h3 class="gallery-group-title">Windows 桌面端（v{esc(gallery.get("version", facts["version"]))} 实拍渲染）</h3>'
            '<div class="gallery-grid-desktop">'
            + render_cards(desktop_items, "gallery-frame-desktop", "云取 Windows")
            + "</div>"
        )
    body += (
        f'<h3 class="gallery-group-title">Android 移动端（v{esc(gallery.get("version", facts["version"]))} 实拍渲染）</h3>'
        '<div class="gallery-grid">'
        + render_cards(gallery["screens"], "", "云取 Android")
        + "</div>"
    )
    return _section(
        "完整界面一览",
        f'Windows 桌面端与 Android 客户端 v{esc(gallery.get("version", facts["version"]))} 真实界面脱敏预览（深浅色主题自动同步，点击查看大图）。',
        body,
        "screenshots",
        alt=True,
    )


def home(facts: dict, href) -> str:
    universal = facts["apk"]
    win_installer = facts.get("win_installer")
    apk_size = _mb(universal["size"]) if universal else ""
    win_size = _mb(win_installer["size"]) if win_installer else ""
    plugin_index = facts["plugin_index"] or {}
    plugins = plugin_index.get("plugins") or []

    faq_items = [
        (
            "使用云取必须登录网盘账号吗？",
            "取决于网盘类型与分享链接策略。部分公开分享支持游客解析；完整目录浏览和稳定直链通常需要按网盘要求在应用内完成登录。",
        ),
        (
            "解析和下载会经过云取的中转服务器吗？",
            "不会。云取不运营网盘文件中转服务。分享解析、目录加载、直链换取和多线程下载都由设备直接发往对应网盘和源站。",
        ),
        (
            "网盘账号凭证如何存储？",
            "Android 端使用 Android Keystore 生成的不可导出密钥执行 AES-256-GCM 加密；Windows 端采用本机密文保护。具体边界与例外见隐私说明。",
        ),
        (
            "Android 和 Windows 分别应该下载哪个包？",
            f"Android 手机推荐选择通用包 {universal['name'] if universal else 'universal APK'}（兼容自动更新）；Windows 10/11 64 位电脑可直接下载安装版 Setup.exe 或便携版 ZIP。",
        ),
        (
            "插件系统能扩展什么？",
            "JavaScript 插件负责识别新站点分享链接、解析目录和获取直链；多线程传输、续传与完整性校验统一交由内置 TurboDL 执行。",
        ),
    ]
    faq = "".join(
        f'<details class="faq-item"><summary>{esc(q)}</summary><div class="faq-answer"><p>{esc(a)}</p></div></details>'
        for q, a in faq_items
    )

    platform_rows = []
    for name, login, capability in facts["platforms"]:
        icon_path = DRIVE_ICONS.get(name)
        icon_html = (
            f'<img class="table-drive-icon" src="{{ASSET:{icon_path}}}" width="20" height="20" loading="lazy" alt="">'
            if icon_path
            else f'<span class="table-drive-dot" aria-hidden="true">{esc(name[:1])}</span>'
        )
        platform_rows.append(
            [
                f'<span class="table-drive-cell">{icon_html}<strong>{esc(name)}</strong></span>',
                esc(login),
                md_inline(capability),
                _status("ready", "支持"),
            ]
        )

    hero_downloads = [
        _button(
            f"Android APK · {apk_size}" if apk_size else "下载 Android APK",
            _edge(facts, universal["url"]) if universal else href("download"),
            primary=True,
            icon_html=ICON_ANDROID,
        )
    ]
    if win_installer:
        hero_downloads.append(
            _button(
                f"Windows 版 · {win_size}",
                _edge(facts, win_installer["url"]),
                primary=False,
                icon_html=ICON_WINDOWS,
            )
        )

    return (
        '<section class="home-hero"><div class="wrap hero-grid">'
        '<div class="hero-copy">'
        f'<a class="release-pill" href="{href("changelog")}">'
        f'<span class="pill-dot" aria-hidden="true"></span>'
        f'<span>{esc(facts["latest"]["tag"])} 正式版 · Android &amp; Windows 双端同步</span>'
        "</a>"
        '<h1>把网盘分享链接，直接变成设备里的<span class="accent-text">本地文件</span></h1>'
        f'<p class="hero-lead">开源跨平台网盘解析与下载客户端。支持 {len(facts["platforms"])} 个主流网盘，内置 TurboDL {esc(facts["turbodl_version"])} 原生引擎本地直连下载，不经中转服务器。</p>'
        '<div class="hero-actions">'
        + "".join(hero_downloads)
        + "</div>"
        '<div class="hero-trust small">'
        f"<span>{ICON_CHECK}零中转直连</span>"
        f"<span>{ICON_CHECK}Keystore 本地加密</span>"
        f"<span>{ICON_CHECK}AGPL-3.0 开源</span>"
        f'<a href="{href("download")}">全部架构与校验 →</a>'
        "</div>"
        "</div>"
        + _hero_showcase(facts)
        + "</div></section>"
        + _section(
            f"覆盖 {len(facts['platforms'])} 个主流网盘，粘贴即识别",
            "复制网盘分享链接或口令，在客户端内即可完成目录浏览与直链下载，也可直接在下方检测链接所属平台。",
            _drive_wall_and_resolver(facts),
            "recognize",
        )
        + _section(
            "为高速与稳定重构的本地下载体验",
            "围绕真实大文件下载与网盘容错场景打磨，不做多余封装。",
            _bento_features(facts, href),
            "features",
            alt=True,
        )
        + _yunui_lab_section(facts, href)
        + _interface_gallery(facts)
        + _section(
            "网盘平台能力总表",
            "以下能力与客户端源码声明一致，实际可用性与速度以各网盘当前策略为准。",
            table(["网盘平台", "登录方式", "支持能力", "状态"], platform_rows, f"{len(facts['platforms'])} 个网盘平台能力列表"),
            "platforms",
        )
        + _section(
            "常见问题",
            f"若需要插件扩展（官方索引当前收录 {len(plugins)} 项）或反馈具体网盘故障，可前往插件页与云取社区。",
            f'<div class="faq-list">{faq}</div>',
            "faq",
            alt=True,
        )
        + '<section class="closing-cta"><div class="wrap closing-card">'
        '<div class="closing-copy">'
        f'<h2>立即下载云取 {esc(facts["version"])}</h2>'
        f'<p>支持 {esc(facts["min_sdk"])} 与 Windows 10/11 64 位，提供 Cloudflare 边缘加速与 GitHub 原始附件及完整 SHA-256 校验。</p>'
        "</div>"
        '<div class="closing-actions">'
        + _button("前往下载页", href("download"), primary=True)
        + _button("进入云取社区", facts["community"], primary=False, external=True)
        + "</div></div></section>"
    )


def download(facts: dict, href) -> str:
    universal = facts["apk"]
    if not universal:
        return _page_intro("下载云取", "当前发布数据中暂未找到 APK 安装包。", [("前往 GitHub Releases", facts["latest"]["url"])])

    win_installer = facts.get("win_installer")
    win_portable = facts.get("win_portable")
    ext_asset = facts.get("extension_asset")
    sha = universal.get("sha256") or ""

    arch_rows = []
    descriptions = {
        "universal": ("Android 通用包", "推荐首选，兼容全部常见架构与应用内自动更新。"),
        "arm64": ("Android ARM64", "绝大多数近年发布的 64 位 Android 手机。"),
        "armeabi": ("Android ARMv7", "仍在使用的 32 位 ARM 设备。"),
        "x86_64": ("Android x86_64", "x86 架构平板、模拟器或 Chromebook。"),
    }
    for asset in facts["apks"]:
        name = asset["name"].lower()
        key = "universal" if "universal" in name else "x86_64" if "x86" in name else "arm64" if "arm64" in name else "armeabi"
        label, why = descriptions[key]
        arch_rows.append(
            [
                f'<strong>{esc(label)}</strong><br><span class="mono small muted">{esc(asset["name"])}</span>',
                why,
                _mb(asset["size"]),
                f'<span class="mono small">{esc((asset.get("sha256") or "")[:16])}…</span>',
                f'<a class="table-link" href="{esc(_edge(facts, asset["url"]))}">高速下载</a> · '
                f'<a class="table-link" href="{esc(asset["url"])}" rel="noopener">GitHub</a>',
            ]
        )
    for asset in facts.get("win_installers") or []:
        arch_rows.append(
            [
                f'<strong>Windows x64 安装版</strong><br><span class="mono small muted">{esc(asset["name"])}</span>',
                "Windows 10/11 64 位标准安装向导，内置 TurboDL 原生引擎。",
                _mb(asset["size"]),
                f'<span class="mono small">{esc((asset.get("sha256") or "")[:16])}…</span>',
                f'<a class="table-link" href="{esc(_edge(facts, asset["url"]))}">高速下载</a> · '
                f'<a class="table-link" href="{esc(asset["url"])}" rel="noopener">GitHub</a>',
            ]
        )
    for asset in facts.get("win_portables") or []:
        arch_rows.append(
            [
                f'<strong>Windows x64 便携版</strong><br><span class="mono small muted">{esc(asset["name"])}</span>',
                "免安装绿色压缩包，解压即用。",
                _mb(asset["size"]),
                f'<span class="mono small">{esc((asset.get("sha256") or "")[:16])}…</span>',
                f'<a class="table-link" href="{esc(_edge(facts, asset["url"]))}">高速下载</a> · '
                f'<a class="table-link" href="{esc(asset["url"])}" rel="noopener">GitHub</a>',
            ]
        )

    release_rows = [
        [
            f'<span class="mono">{esc(item["tag"])}</span>'
            + (' <span class="status status-planned">预发布</span>' if item.get("prerelease") else ""),
            esc((item.get("published") or "")[:10]),
            f"{len(item.get('assets') or [])}",
            f'<a class="table-link" href="{esc(item["url"])}" rel="noopener">查看发布页</a>',
        ]
        for item in facts["releases"][:10]
    ]

    checksum_lines = [
        f"{asset['sha256']}  {asset['name']}"
        for asset in facts["latest"].get("assets") or []
        if asset.get("sha256")
    ]
    if not checksum_lines and sha:
        checksum_lines = [f"{sha}  {universal['name']}"]
    checksum = code_block("\n".join(checksum_lines), "SHA-256（全部正式附件）")

    arm64_apk = next((a for a in facts["apks"] if "arm64" in a["name"].lower()), None)
    armv7_apk = next((a for a in facts["apks"] if "armeabi" in a["name"].lower()), None)
    x86_apk = next((a for a in facts["apks"] if "x86_64" in a["name"].lower()), None)

    android_variants = []
    if arm64_apk:
        android_variants.append(
            f'<a class="variant-pill" href="{esc(_edge(facts, arm64_apk["url"]))}"><strong>ARM64 手机</strong><span>{_mb(arm64_apk["size"])}</span></a>'
        )
    if armv7_apk:
        android_variants.append(
            f'<a class="variant-pill" href="{esc(_edge(facts, armv7_apk["url"]))}"><strong>ARMv7 32位</strong><span>{_mb(armv7_apk["size"])}</span></a>'
        )
    if x86_apk:
        android_variants.append(
            f'<a class="variant-pill" href="{esc(_edge(facts, x86_apk["url"]))}"><strong>x86_64 平板/模拟器</strong><span>{_mb(x86_apk["size"])}</span></a>'
        )
    android_variants.append(
        f'<a class="variant-pill" href="{esc(universal["url"])}" rel="noopener"><strong>GitHub 原链</strong><span>通用包</span></a>'
    )

    ext_href = _edge(facts, ext_asset["url"]) if ext_asset else "{ASSET:extensions/yunget-link-relay.zip}"
    ext_size = _mb(ext_asset["size"]) if ext_asset else "MV3"
    ext_label = f"下载扩展 ZIP（{_mb(ext_asset['size'])}）" if ext_asset else "下载扩展 ZIP"

    win_card = ""
    if win_installer or win_portable:
        primary_win = win_installer or win_portable
        win_actions = []
        if win_installer:
            win_actions.append(
                _button(
                    f"安装版 Setup.exe · {_mb(win_installer['size'])}",
                    _edge(facts, win_installer["url"]),
                    primary=True,
                    icon_html=ICON_WINDOWS,
                )
            )
        if win_portable:
            win_actions.append(
                _button(
                    f"便携版 ZIP · {_mb(win_portable['size'])}",
                    _edge(facts, win_portable["url"]),
                    primary=not bool(win_installer),
                )
            )
        win_variants = [
            f'<a class="variant-pill" href="{ext_href}" download><strong>浏览器链接助手扩展</strong><span>{ext_size}</span></a>',
        ]
        if win_installer:
            win_variants.append(
                f'<a class="variant-pill" href="{esc(win_installer["url"])}" rel="noopener"><strong>GitHub 安装版</strong><span>原链</span></a>'
            )
        if win_portable:
            win_variants.append(
                f'<a class="variant-pill" href="{esc(win_portable["url"])}" rel="noopener"><strong>GitHub 便携版</strong><span>原链</span></a>'
            )
        win_card = (
            '<div class="download-box download-box-featured">'
            '<div class="download-box-top"><span class="platform-badge is-primary">Windows 10/11 x64</span>'
            f'<span class="mono small muted">{_mb(primary_win["size"])}</span></div>'
            "<h2>Windows 桌面端</h2>"
            f'<p class="small muted mono">{esc(primary_win["name"])}</p>'
            "<p>完整桌面端解析与多线程下载，内置 TurboDL 原生引擎；安装版覆盖升级保留全部数据，便携版解压即用。</p>"
            '<div class="download-box-actions">'
            + "".join(win_actions)
            + '</div><div class="download-variants">'
            + "".join(win_variants)
            + "</div></div>"
        )

    win_platform_note = (
        f'64 位安装版（{_mb(win_installer["size"])}）'
        + (f'与便携版（{_mb(win_portable["size"])}）。' if win_portable else "。")
        if win_installer
        else "尚无公开安装包。"
    )

    android_actions = [
        _button(f"通用版 APK · {_mb(universal['size'])}", _edge(facts, universal["url"]), primary=True, icon_html=ICON_ANDROID)
    ]
    if arm64_apk:
        android_actions.append(
            _button(f"ARM64 专版 · {_mb(arm64_apk['size'])}", _edge(facts, arm64_apk["url"]), primary=False)
        )

    return (
        _page_intro(
            f"下载云取 {facts['version']}",
            f"当前最新正式版 <strong>{esc(facts['latest']['tag'])}</strong>，发布于 {esc((facts['latest'].get('published') or '')[:10])}。"
            "所有安装包默认走 Cloudflare 边缘高速分发，同时提供 GitHub 原始附件与完整 SHA-256 校验值。",
        )
        + '<section class="section"><div class="wrap">'
        '<div class="download-boxes">'
        '<div class="download-box download-box-featured">'
        f'<div class="download-box-top"><span class="platform-badge is-primary">{esc(facts["min_sdk"])}</span>'
        f'<span class="mono small muted">{_mb(universal["size"])}</span></div>'
        "<h2>Android 客户端</h2>"
        f'<p class="small muted mono">{esc(universal["name"])}</p>'
        "<p>同签名版本可直接覆盖升级并保留账号与任务。主流 64 位手机可选更轻的 ARM64 专版，不确定架构选通用版。</p>"
        '<div class="download-box-actions">'
        + "".join(android_actions)
        + '</div><div class="download-variants">'
        + "".join(android_variants)
        + "</div></div>"
        + win_card
        + "</div></div></section>"
        + _section(
            "全部安装包与 SHA-256 校验",
            "不确定设备架构时选通用包即可；安装前建议核对文件名与摘要。",
            table(["安装包", "适用说明", "大小", "SHA-256 前缀", "下载入口"], arch_rows, "安装包列表")
            + checksum,
            "packages",
            alt=True,
        )
        + _section(
            "平台支持状态",
            "仅对已发布正式构建的平台提供下载入口。",
            table(
                ["平台", "状态", "说明"],
                [
                    ["Android", _status("ready", "可下载"), f"{esc(facts['min_sdk'])}，targetSdk {esc(facts['target_sdk'])}。"],
                    ["Windows", _status("ready" if win_installer else "planned", "可下载" if win_installer else "规划中"), win_platform_note],
                    ["macOS", _status("planned", "规划中"), "尚无公开安装包。"],
                    ["Linux", _status("planned", "规划中"), "尚无公开安装包。"],
                ],
                "平台支持状态",
            ),
            "platforms",
        )
        + _section(
            "浏览器链接助手扩展",
            "配合云取 Windows 桌面端自动拦截浏览器下载并嗅探网页音视频直链，仅与本机 127.0.0.1 通信。",
            '<div class="extension-bar">'
            "<div><h3>云取链接助手（Manifest V3）</h3>"
            "<p>携带 Cookie/Referer 转发下载任务至桌面端，支持 HLS/DASH/音视频嗅探与右键直接发送。</p></div>"
            '<div class="extension-actions">'
            f'<a class="button button-primary" href="{ext_href}" download><span>{ext_label}</span></a>'
            '<a class="text-link" href="https://developer.chrome.com/docs/extensions/get-started/tutorial/hello-world#load-unpacked" rel="noopener">查看加载步骤 →</a>'
            "</div></div>",
            "extension",
            alt=True,
        )
        + _section(
            "历史版本与安装说明",
            "新安装与日常升级建议直接使用当前最新版。",
            '<details class="history-drawer"><summary>展开最近 10 次发布记录</summary>'
            + table(["版本", "发布日期", "附件数", "入口"], release_rows, "历史发布列表")
            + "</details>"
            '<div class="info-cards">'
            "<div><h3>存储权限</h3><p>Android 11+ 写入默认 Download 目录无需额外权限；自定义其他公共目录时按系统提示授权。</p></div>"
            "<div><h3>覆盖升级</h3><p>同签名版本直接覆盖安装，本地账号、配置与历史下载任务均可完整保留。</p></div>"
            "<div><h3>来源核对</h3><p>请只从官网下载页或官方 GitHub Releases 获取安装包，校验摘要不一致请勿安装。</p></div>"
            "</div>",
            "history",
        )
    )


def _doc_rows(facts: dict, keys: list[str], href) -> str:
    by_key = {item["key"]: item for item in facts["doc_pages"]}
    rows = []
    for key in keys:
        item = by_key.get(key)
        if not item:
            continue
        rows.append(
            '<li class="doc-row"><a href="' + href(key) + '">'
            f'<div class="doc-row-main"><span class="doc-row-title">{esc(item["title"])}</span>'
            f'<span class="doc-row-copy">{esc(item["blurb"])}</span></div>'
            f'<span class="doc-row-file mono small">{esc(item.get("src") or "自动生成")}</span>'
            "</a></li>"
        )
    return '<ul class="doc-list">' + "".join(rows) + "</ul>"


def docs(facts: dict, href) -> str:
    return (
        _page_intro(
            "文档中心",
            "每篇文档均由仓库源文件直接渲染，官网与 GitHub 保持完全一致。",
            [("阅读使用说明", href("doc-guide"))],
        )
        + _section("快速上手", "", _doc_rows(facts, ["doc-readme", "doc-guide", "doc-faq"], href), "start")
        + _section("构建与下载引擎", "", _doc_rows(facts, ["doc-build", "doc-engines", "doc-custom-ui", "doc-cli-mcp"], href), "implementation", alt=True)
        + _section(
            "插件开发与整合包",
            "",
            _doc_rows(facts, ["doc-plugin-dev", "doc-plugin-api", "doc-plugin-publish", "doc-plugin-security", "doc-modpack"], href),
            "plugins",
        )
        + _section(
            "协议与法律说明",
            "",
            _doc_rows(facts, ["legal-license", "legal-notice", "legal-privacy", "legal-terms"], href),
            "legal",
            alt=True,
        )
    )


CATEGORY_LABELS = {
    "turbodl-parser": "链接解析",
    "turbodl-backend": "下载后端",
    "turbodl-adapter": "适配器",
    "turbodl-protocol": "协议",
    "turbodl-hook": "生命周期钩子",
    "turbodl-loader": "加载器",
    "yung-support": "支持页",
}


def _plugin_entry(entry: dict) -> str:
    versions = entry.get("versions") or []
    latest = versions[0] if versions else {}
    meta_parts = [
        CATEGORY_LABELS.get(entry.get("category"), entry.get("category") or "未分类"),
        entry.get("level") or "js",
        f'v{latest.get("version") or "-"}',
    ]
    for protocol in entry.get("protocols") or []:
        meta_parts.append(f"{protocol}://")
    meta_text = " · ".join(meta_parts)

    links = []
    for label, url in (
        ("源码", entry.get("sourceUrl") or entry.get("homepage")),
        ("清单", entry.get("manifestUrl")),
        ("脚本", latest.get("downloadUrl")),
    ):
        if url:
            links.append(f'<a href="{esc(url)}" rel="noopener">{label}</a>')
    link_html = '<div class="plugin-links">' + " · ".join(links) + "</div>" if links else ""
    return (
        '<li class="plugin-row"><div class="plugin-main">'
        f'<h3>{esc(entry.get("name") or entry.get("id") or "未命名")}</h3>'
        f'<p>{esc(entry.get("summary") or "")}</p>'
        f'<p class="plugin-meta mono small muted">{esc(meta_text)}</p></div>'
        f"{link_html}</li>"
    )


def _plugin_groups(facts: dict) -> str:
    index = facts["plugin_index"]
    if not index:
        return _empty_plugin_state(facts)
    entries = index.get("plugins") or []
    if not entries:
        return '<div class="notice">官方索引已加载，当前暂无插件条目。</div>'
    groups: dict[str, list[dict]] = {}
    for entry in entries:
        category = entry.get("category") or ""
        groups.setdefault(category, []).append(entry)
    sections = []
    for category, members in sorted(groups.items(), key=lambda item: CATEGORY_LABELS.get(item[0], item[0])):
        label = CATEGORY_LABELS.get(category, category or "未分类")
        sections.append(
            f'<div class="plugin-group"><h3>{esc(label)}</h3><ul class="plugin-list">'
            + "".join(_plugin_entry(entry) for entry in members)
            + "</ul></div>"
        )
    return "".join(sections)


def plugins(facts: dict, href) -> str:
    index = facts["plugin_index"] or {}
    entries = index.get("plugins") or []
    generated = (index.get("generatedAt") or "")[:10]
    source = index.get("source") or {}
    count_line = (
        f"官方索引当前收录 {len(entries)} 个条目"
        + (f"（更新于 {generated}）" if generated else "")
        + "，同步自官方仓库 <code>plugins.json</code>。"
    )
    trust_rows = [
        [_status("ready", "官方"), "来自官方源，且签名密钥与该源匹配。", "显示官方标记", "安装前仍建议查看权限声明"],
        [_status("info", "已验证"), "用户自添源，清单签名与来源密钥校验通过。", "显示已验证标记", "需自行评估源站可信度"],
        [_status("planned", "社区"), "用户自添且附带签名信息的社区源。", "显示社区标记", "不等同官方安全审计"],
        [_status("warn", "未验证"), "缺少可核对签名链（如手动导入本地脚本）。", "明确警示", "运行前应先审阅源码"],
    ]
    source_rows = []
    if index:
        verification = index.get("verification") or {}
        source_rows.append(
            [
                esc(source.get("name") or "官方插件源"),
                esc(source.get("trustLevel") or "official"),
                esc(verification.get("algorithm") or "-"),
                esc(verification.get("payload") or "-"),
                f'<a class="table-link" href="{esc(facts["plugin_index_url"])}" rel="noopener">plugins.json</a>',
            ]
        )
    return (
        _page_intro(
            "插件与信任模型",
            "云取使用受限权限的 JavaScript 插件扩展解析能力；底层下载始终由内置 TurboDL 执行。",
            [("开发者指南", href("developers"))],
        )
        + _section(
            "官方插件索引",
            count_line,
            _plugin_groups(facts)
            + (
                table(["来源", "信任等级", "签名算法", "签名对象", "索引"], source_rows, "官方插件源信息")
                if source_rows
                else ""
            ),
            "index",
        )
        + _section(
            "安装方式",
            "",
            '<div class="two-col-cards">'
            '<div class="surface-card"><h3>应用内插件市场</h3>'
            f'<p>打开「插件 → 插件市场」，添加索引地址 <code>{esc(facts["plugin_index_raw"])}</code>，确认权限和来源后安装与更新。</p></div>'
            '<div class="surface-card"><h3>手动导入脚本（未验证）</h3>'
            "<p>支持导入本地 <code>.js</code> 文件或粘贴代码。无签名链的脚本会明确标为未验证，请自行审阅后再启用。</p></div>"
            "</div>",
            "install",
            alt=True,
        )
        + _section(
            "四级信任说明",
            "信任等级反映发布来源与签名一致性，不替代人工审阅。",
            table(["等级", "判定条件", "界面表现", "建议"], trust_rows, "插件信任等级表"),
            "trust",
        )
        + _section(
            "继续阅读",
            "",
            _doc_rows(facts, ["doc-plugin-dev", "doc-plugin-api", "doc-plugin-publish", "doc-plugin-security"], href),
            alt=True,
        )
    )


def developers(facts: dict, href) -> str:
    sample = (
        'plugin.protocols = ["demo://"];\n\n'
        "plugin.onResolve(async (ctx) => {\n"
        "  const url = await host.http.request({\n"
        '    method: "GET",\n'
        '    url: "https://example.com/file",\n'
        "  });\n"
        "  return {\n"
        "    name: host.path.basename(url),\n"
        "    url,\n"
        "  };\n"
        "});"
    )
    return (
        _page_intro(
            "插件开发者指南",
            "编写受宿主能力约束的 JavaScript 解析插件，将分享链接转换为结构化下载源。",
            [("阅读开发教程", href("doc-plugin-dev"))],
        )
        + _section(
            "运行流程",
            "",
            _step_list(
                [
                    ("声明协议", "在清单中声明识别的协议或域名规则，供客户端建立索引。"),
                    ("申请权限", "将所需网络、轻量存储或日志权限写入清单，安装前向用户展示。"),
                    ("解析取链", "读取页面或接口响应，返回文件名、直链与必要请求头。"),
                    ("交由引擎", "由内置 TurboDL 完成多线程分片、续传与落盘校验。"),
                ]
            ),
        )
        + _section("最小脚本示例", "", code_block(sample, "parser.demo.js"), "example", alt=True)
        + _section(
            "开发文档",
            "",
            _doc_rows(facts, ["doc-plugin-dev", "doc-plugin-api", "doc-plugin-publish", "doc-plugin-security"], href),
            "path",
        )
    )


def changelog(facts: dict, href) -> str:
    rows = []
    whatsnew = facts.get("whatsnew")
    published_tags = {(r.get("tag") or "").lstrip("v") for r in facts["releases"]}
    if whatsnew and whatsnew.get("version") and whatsnew["version"].lstrip("v") not in published_tags:
        items_html = "".join(
            f"<li><strong>{esc(it['title'])}</strong>：{esc(it['description'])}</li>"
            for it in whatsnew.get("items", [])
            if not it.get("excludeFromReleaseNotes")
        )
        engine_tag = f" · TurboDL {esc(whatsnew.get('engineVersion', ''))}" if whatsnew.get("engineVersion") else ""
        rows.append(
            '<article class="release-item release-item-current">'
            '<div class="release-head">'
            f'<h3><span class="mono">v{esc(whatsnew["version"])}</span> <span class="status status-info">当前构建 · 统一日志源</span></h3>'
            f'<time class="small muted mono">{esc(whatsnew.get("date") or "")}{engine_tag}</time>'
            "</div>"
            f'<div class="release-body"><ul class="release-bullets">{items_html}</ul></div>'
            f'<div class="release-foot"><span class="small muted">与 Android / Windows 客户端共用 changelog/whatsnew.json</span></div>'
            "</article>"
        )
    for release in facts["releases"][:16]:
        raw_summary = (release.get("summary") or "").replace("**", "").replace("`", "")
        summary = escape(raw_summary).replace("\n", "<br>")
        rows.append(
            '<article class="release-item">'
            '<div class="release-head">'
            f'<h3><span class="mono">{esc(release["tag"])}</span></h3>'
            f'<time class="small muted mono">{esc((release.get("published") or "")[:10])}</time>'
            "</div>"
            f'<div class="release-body">{summary}</div>'
            f'<div class="release-foot"><a class="text-link" href="{esc(release["url"])}" rel="noopener">GitHub 发布页 →</a></div>'
            "</article>"
        )
    return (
        _page_intro(
            "更新日志",
            "当前版本日志与 Android / Windows 客户端共用同一份源数据，历史版本同步自 GitHub Releases。",
            [("下载最新版", href("download"))],
        )
        + _section("最近发布", "", '<div class="release-list">' + "".join(rows) + "</div>", "releases")
    )


def community(facts: dict, href) -> str:
    return (
        _page_intro(
            "云取社区与反馈",
            "公告、问题反馈与开发者回复统一集中在云取社区，反馈时附带脱敏日志可显著加快排查。",
            [("进入云取社区", facts["community"])],
        )
        + _section(
            "反馈流程",
            "",
            _step_list(
                [
                    ("设置昵称进入", "无需复杂注册，通过基础验证即可发帖。"),
                    ("选择公开或私密", "涉及账号、链接或敏感文件名时选择仅自己与管理员可见。"),
                    ("开发者跟进", "维护者会在帖下直接回复并更新处理状态。"),
                    ("归档备查", "解决后保留记录，方便后续检索同类问题。"),
                ]
            ),
        )
        + _section(
            "有效反馈建议",
            "请勿在公开帖中粘贴 Cookie、Token 或仍有效的签名直链。",
            '<div class="info-cards">'
            "<div><h3>版本与设备</h3><p>注明客户端版本号、Android/Windows 系统版本和安装包架构。</p></div>"
            "<div><h3>复现步骤</h3><p>写明网盘类型、操作顺序以及实际报错文字。</p></div>"
            "<div><h3>脱敏日志</h3><p>优先使用客户端导出或反馈自带的脱敏诊断日志。</p></div>"
            "</div>",
            "report-guide",
            alt=True,
        )
        + _section(
            "项目关系与管理入口",
            "云取是 CYQawa/YunX 的二次开发版本，遵循 GNU AGPL-3.0 协议，两者独立维护。",
            '<div class="notice">开发者后台入口：'
            f'<a href="{esc(facts["community"])}/admin" rel="noopener">{esc(facts["community"])}/admin</a>（仅授权维护者通过 Cloudflare Access 访问）。</div>',
            "admin",
        )
    )


def support(facts: dict, href) -> str:
    return (
        _page_intro(
            "支持开发",
            "云取完全免费开源，所有核心功能均不设付费门槛。",
            [("GitHub Issues", f"{facts['repo']}/issues")],
        )
        + _section(
            "赞赏说明",
            "赞赏仅用于支持云取二次开发版本的维护开销，与上游 CYQawa/YunX 无关联。",
            '<div class="support-layout">'
            '<figure class="support-figure"><img src="{IMG:weixin}" width="1190" height="1190" '
            'loading="lazy" decoding="async" alt="云取 YunGet 微信赞赏码">'
            "<figcaption>微信赞赏码</figcaption></figure>"
            "</div>",
        )
    )


def legal(facts: dict, href) -> str:
    return (
        _page_intro(
            "协议与隐私说明",
            "全部正文直接取自源码仓库原始文档。",
            [("隐私说明", href("legal-privacy"))],
        )
        + _section(
            "正式文件",
            "",
            _doc_rows(facts, ["legal-license", "legal-notice", "legal-privacy", "legal-terms"], href),
        )
    )
