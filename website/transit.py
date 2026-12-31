#!/usr/bin/env python3
"""云取 YunGet 官网页面模板。

结合真实品牌 Logo、10 枚实机网盘图标、双端视觉展示与 Bento 技术说明。
"""

from __future__ import annotations

from html import escape
from datetime import datetime, timedelta, timezone

from sitekit import code_block, esc, md_inline, table
from workflow_demo import workflow_demo
from transfer_story import transfer_story
from hero_scene import hero_scene
from page_visual import visual, feature_visual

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
        return f"{size / 1048576:.1f}&nbsp;MiB"
    if size >= 1024:
        return f"{size / 1024:.0f}&nbsp;KiB"
    return f"{size}&nbsp;B"


def _edge(facts: dict, url: str) -> str:
    prefix = "https://github.com/jiayuxuan123/YunGet/releases/download/"
    if url.startswith(prefix):
        return facts["download_edge"] + "/yunget/releases/download/" + url[len(prefix):]
    return url


def _button(label: str, url: str, primary: bool = False, external: bool = False, icon_html: str = "") -> str:
    cls = "button button-primary yg-action" if primary else "button yg-action"
    attrs = ' rel="noopener"' if external and url.startswith("http") else ""
    path = "M10 1.5v11m-4-4 4 4 4-4M5 15h10" if "/releases/download/" in url else "M3 8h13m-5-5 5 5-5 5"
    cue = f'<span class="yg-action-cue" aria-hidden="true"><svg viewBox="0 0 20 16" width="18" height="16" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" focusable="false" aria-hidden="true"><path d="{path}"/></svg></span>'
    return f'<a class="{cls}" href="{esc(url)}"{attrs}>{icon_html}<span class="yg-action-label">{label}</span>{cue}</a>'


def _page_intro(title: str, lead: str, links: list[tuple[str, str]] | None = None, visual_body: str | None = None) -> str:
    actions = ""
    if links:
        actions = '<div class="page-actions">' + "".join(
            _button(label, url, i == 0, url.startswith("http")) for i, (label, url) in enumerate(links)
        ) + "</div>"
    return (
        '<section class="page-intro"><div class="wrap page-intro-inner"><div class="page-intro-copy">'
        f"<h1>{esc(title)}</h1>"
        f'<p class="page-lead">{lead}</p>'
        f"{actions}</div>{visual(title) if visual_body is None else visual_body}"
        "</div></section>"
    )


def _route_map(label,items):
    return ('<nav class="route-map" aria-label="'+esc(label)+'"><div class="route-map-status"><span class="route-live-dot" aria-hidden="true"></span><strong>'+esc(label)+'</strong></div><ol>'+''.join(f'<li><a href="{esc(url)}"><span class="route-ordinal" aria-hidden="true">{i:02d}</span><span><strong>{esc(title)}</strong><small>{esc(desc)}</small></span><span class="route-arrow" aria-hidden="true">↗</span></a></li>' for i,(title,desc,url) in enumerate(items,1))+'</ol></nav>')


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


def _hero_showcase(facts: dict, href) -> str:
    gallery = facts['screenshots']
    screens = gallery['screens'][:4]
    desktop = {entry['title']: entry for entry in gallery.get('desktop_screens') or []}
    tasks = {
      '下载管理': ('管理正在下载的文件','在下载页继续手头任务。',['查看正在进行或已经完成的任务。','按需暂停、继续；完成后定位文件或交给其他应用打开。'],'doc-guide','下载-并发与失败恢复'),
      '解析链接': ('从一条分享开始','粘贴链接，选择想保留的文件。',['复制分享链接或口令，在解析页粘贴识别。','浏览目录、勾选所需文件，按网盘要求取得直链。'],'doc-guide','一条分享链接的完整旅程'),
      '网盘账号': ('管理网盘登录','需要账号时在客户端完成。',['按网盘要求通过网页或相应登录方式登入。','同一网盘可添加多个账号、备注与切换；以来源支持为准。'],'doc-guide','支持的网盘与登录方式'),
      '设置中心': ('调整下载与界面','将下载和外观设置为自己的习惯。',['在设置中配置网盘并发上限或跟随全局。','Android「主题与外观」或 Windows「外观与通知」中打开 YunUI 专业工作室。'],'doc-custom-ui','一-打开-yunui-专业工作室'),
    }
    tabs, panels = [], []
    version=str(gallery.get('version') or '')
    def picture(screen:dict, platform:str, key:str)->str:
        light,dark=screen['light'],screen.get('dark')
        src='{IMG:'+light['file'].rsplit('.',1)[0]+'}'
        dark_attrs=''
        if dark:
            dark_src='{IMG:'+dark['file'].rsplit('.',1)[0]+'}'
            dark_attrs=f' data-dark-src="{dark_src}" data-light-src="{src}" data-dark-width="{dark["width"]}" data-dark-height="{dark["height"]}" data-light-width="{light["width"]}" data-light-height="{light["height"]}"'
        label=f'{platform} · {screen["title"]}'
        return (f'<figure class="studio-platform" data-studio-platform="{key}"><a class="studio-art" href="{src}" data-full-preview aria-label="放大查看 {esc(label)} 原图">'
            f'<img src="{src}"{dark_attrs} width="{light["width"]}" height="{light["height"]}" loading="lazy" decoding="async" alt="云取 {esc(label)} 组件渲染预览"></a>'
            f'<figcaption class="studio-platform-caption"><strong>{esc(label)}</strong><span>局部预览 · 点击放大</span></figcaption></figure>')
    for i,screen in enumerate(screens):
        title=screen['title']
        headline,desc,steps,route,fragment=tasks.get(title,(title,'查看客户端界面。',['点击原图查看完整界面。'],'doc-guide',''))
        tab_id,panel_id=f'preview-tab-{i}',f'preview-panel-{i}'
        selected=i==0
        tabs.append(f'<button class="studio-task" type="button" role="tab" id="{tab_id}" aria-controls="{panel_id}" aria-selected="{"true" if selected else "false"}" data-preview-tab="{i}"><span class="studio-task-number" aria-hidden="true">{i+1:02d}</span><span class="studio-task-copy"><strong>{esc(title)}</strong><span>{esc(desc)}</span></span><span class="studio-task-arrow" aria-hidden="true">›</span></button>')
        pair=picture(desktop[title],'Windows','windows') if title in desktop else ''
        pair+=picture(screen,'Android','android')
        hidden='' if selected else ' hidden'
        step_html=''.join(f'<li>{esc(text)}</li>' for text in steps)
        target=href(route)+(('#'+fragment) if fragment else '')
        panels.append(f'<div class="studio-panel" role="tabpanel" id="{panel_id}" aria-labelledby="{tab_id}" data-preview-panel="{i}"{hidden}><div class="studio-screen-column">{pair}</div><div class="studio-task-caption"><span class="studio-annotation">操作路径 / {i+1:02d}</span><h3>{esc(headline)}</h3><ol>{step_html}</ol><a href="{esc(target)}" class="studio-guide">阅读这一步的使用说明 →</a></div></div>')
    caption=('v'+esc(version)+' · ') if version else ''
    first_src='{IMG:'+screens[0]['light']['file'].rsplit('.',1)[0]+'}' if screens else href('doc-guide')
    return ('<div class="studio-preview studio-workbench" data-preview-root><div class="studio-controls"><div><strong>客户端预览</strong>'
        f'<p class="studio-caption">{caption}真实组件渲染，示例数据，非设备实拍。操作说明来自当前文档。</p></div>'
        '<div class="studio-device-switch" role="group" aria-label="选择预览设备" hidden><button type="button" data-studio-choice="windows" aria-pressed="true">Windows</button><button type="button" data-studio-choice="android" aria-pressed="false">Android</button></div></div>'
        '<div class="studio-content"><div class="studio-task-list preview-tabs" role="tablist" aria-label="切换操作场景" hidden>'+''.join(tabs)+'</div>'
        '<div class="studio-stage">'+''.join(panels)+'</div></div><noscript><p>已展示第一项；更多界面见完整图库。</p></noscript>'
        f'<dialog class="studio-lightbox" data-studio-lightbox aria-labelledby="studio-lightbox-title"><div class="studio-lightbox-head"><h3 id="studio-lightbox-title">界面原图</h3><a data-studio-original href="{first_src}" target="_blank" rel="noopener">打开原图</a><button class="button" type="button" data-studio-scale aria-pressed="false">原尺寸</button><button class="button" type="button" data-studio-close>关闭</button></div><div class="studio-lightbox-view" data-studio-view></div></dialog></div>')


def _drive_wall_and_resolver(facts: dict) -> str:
    tiles = []
    for name, _, _ in facts["platforms"]:
        icon_path = DRIVE_ICONS.get(name)
        if icon_path:
            tiles.append(
                f'<button type="button" class="drive-tile" data-provider-choice="{esc(name)}" aria-pressed="false" disabled>'
                f'<img src="{{ASSET:{icon_path}}}" width="28" height="28" loading="lazy" alt="">'
                f"<span>{esc(name)}</span></button>"
            )
        else:
            short = name[:2]
            tiles.append(
                f'<button type="button" class="drive-tile" data-provider-choice="{esc(name)}" aria-pressed="false" disabled>'
                f'<span class="drive-monogram" aria-hidden="true">{esc(short)}</span>'
                f"<span>{esc(name)}</span></button>"
            )
    import json
    data=json.dumps({name:{'login':login,'capabilities':cap.replace('**','')} for name,login,cap in facts['platforms']},ensure_ascii=False).replace('<','\\u003c')
    resolver_html = (
        '<script type="application/json" data-resolver-platforms>'+data+'</script>'
        '<p class="resolver-fallback" data-resolver-fallback>你也可以直接把链接粘贴到云取客户端。本页识别工具需要 JavaScript。</p>'
        '<div class="resolver-panel" data-resolver role="group" aria-labelledby="resolver-label" hidden>'
        '<div class="resolver-head">'
        '<label id="resolver-label" for="share-input">浏览器本地链接识别</label>'
        '<span class="small muted">仅在当前网页解析域名与提取码，不发起任何网络请求</span>'
        "</div>"
        '<div class="resolver-row">'
        '<input id="share-input" type="text" autocomplete="off" '
        'spellcheck="false" placeholder="粘贴任意网盘分享链接或整段口令文案，如 https://pan.quark.cn/s/... 提取码：abcd">'
        '<button class="button button-primary" type="button" data-identify>识别平台</button><button class="button" type="button" data-resolver-clear>清除</button>'
        "</div>"
        '<div class="resolver-result" data-resolver-result aria-live="polite">'
        f'<p class="resolver-idle">支持检测以上全部 {len(facts["platforms"])} 个网盘链接；实际目录浏览与高速下载在云取客户端本地完成。</p>'
        "</div></div>"
    )
    return resolver_html + '<p class="provider-note small muted">选择一个网盘可查看文档声明的登录方式与适配能力；不会跳转或联网。</p><div class="drive-wall">' + "".join(tiles) + "</div>"


def _bento_features(facts: dict, href) -> str:
    return (
        '<div class="bento-grid">'
        '<article class="bento-card bento-wide">'
        '<div class="bento-copy">'
        f'<h3>内置 TurboDL {esc(facts["turbodl_version"])} C++20 统一原生引擎</h3>'
        "<p>Android 与 Windows 桌面端共享同一份 C++20 原生内核，按偏移直接写入目标文件，减少合并步骤；原生承载 HTTP/1.1/2/3、FTP/SFTP、HLS/DASH 与 BT/磁力，支持快速断点校验与 SHA-256 完整性核验。</p>"
        f'<p class="small"><a href="{href("doc-engines")}">了解下载引擎原理 →</a></p>'
        "</div>"
        '<p class="small muted">字节偏移直写 · 断点记录 · SHA-256 核验</p>'
        "</article>"
        '<article class="bento-card bento-side">'
        "<h3>纯本地直连，凭证系统级加密</h3>"
        "<p>云取不运营任何网盘文件中转服务器。分享解析、登录态与直链请求全部由你的设备直连网盘；凭证通过 Android Keystore AES-256-GCM 或本机密文保护。</p>"
        f'<p class="small"><a href="{href("legal-privacy")}">阅读完整隐私边界 →</a></p>'
        "</article>"
        '<article class="bento-card">'
        "<h3>Android / Windows，共用原生下载引擎</h3>"
        "<p>两端共享下载引擎，界面和附加功能因平台而异；Windows 端附带 Manifest V3 浏览器链接助手，自动接管网页下载并嗅探 HLS/音视频直链。</p>"
        "</article>"
        '<article class="bento-card">'
        "<h3>高频网盘深度容错</h3>"
        "<p>针对夸克、迅雷、百度、蓝奏、天翼、微云、城通等平台按平台配置并发和分页，对可恢复的过期链接或断连尝试换链、退避。</p>"
        "</article>"
        '<article class="bento-card">'
        "<h3>受限权限 JavaScript 插件</h3>"
        "<p>通过官方插件源与标准 JS ABI 灵活扩展新站点解析，附带四级来源信任标识；下载引擎与文件系统权限始终由宿主严格隔离。</p>"
        "</article>"
        "</div>"
    )


def _yunui_lab_section(facts: dict, href) -> str:
    from theme_maker import theme_maker
    body = ('<div class="yunui-lab-grid">'
        + theme_maker(facts,href)
        + '<p class="notice" data-yunui-fallback>实时组件需要支持 YunUI 的 JavaScript；仍可阅读<a href="'+esc(href('doc-custom-ui'))+'">完整文档</a>。</p>'
        '<div class="yunui-card" data-yunui-playground hidden>'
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
        '<textarea id="yunui-outline-input" class="outline-editor mono" rows="9" maxlength="12000" spellcheck="false" data-outline-input></textarea>'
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
        "自己设计界面。",
        "直接生成 Spec v2 主题 JSON，或编辑 YunUI 语义组件。实时 Outline 演示事件回调，不执行下载、AI 或系统设置。",
        body,
        "yunui-lab",
    )


def _interface_gallery(facts: dict, embedded: bool = False) -> str:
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
                dark_attr = f' data-dark-src="{dark_url}" data-light-src="{image_url}" data-dark-width="{screen["dark"]["width"]}" data-dark-height="{screen["dark"]["height"]}" data-light-width="{image["width"]}" data-light-height="{image["height"]}"'
            cards.append(
                '<figure class="gallery-card">'
                f'<a class="gallery-frame {frame_cls}" href="{image_url}" data-full-preview aria-label="放大查看 {esc(screen["title"])} 界面">'
                f'<img src="{image_url}"{dark_attr} width="{image["width"]}" height="{image["height"]}" '
                f'loading="lazy" decoding="async" alt="{esc(alt_prefix)} {esc(screen["title"])} 界面预览">'
                f'</a><figcaption><span>{esc(screen["title"])}</span>{dark_link}</figcaption></figure>'
            )
        return "".join(cards)

    body = ""
    desktop_items = gallery.get("desktop_screens", [])
    if desktop_items:
        body += (
            f'<h3 class="gallery-group-title">Windows 桌面端（v{esc(gallery.get("version", facts["version"]))} 组件渲染）</h3>'
            '<div class="gallery-grid-desktop">'
            + render_cards(desktop_items, "gallery-frame-desktop", "云取 Windows")
            + "</div>"
        )
    body += (
        f'<h3 class="gallery-group-title">Android 移动端（v{esc(gallery.get("version", facts["version"]))} 组件渲染）</h3>'
        '<div class="gallery-grid">'
        + render_cards(gallery["screens"], "", "云取 Android")
        + "</div>"
    )
    if embedded:
        return body
    return _section(
        "完整界面一览",
        f'Windows 桌面端与 Android 客户端 v{esc(gallery.get("version", facts["version"]))} 客户端组件渲染（示例数据，非设备实拍；深浅色主题自动同步，点击查看大图）。',
        body,
        "screenshots",
        alt=True,
    )


def home(facts: dict, href) -> str:
    platforms = facts['platforms']
    count = len(platforms)
    release = facts.get('latest') or {}
    tag = release.get('tag') or facts['version']
    channel = '预发布' if release.get('prerelease') else '发布记录'
    apk = next((a for a in facts.get('apks') or [] if a['name'].lower().endswith(('-universal.apk','-universal-release.apk'))),None)
    win = next((a for a in facts.get('win_installers') or [] if a['name'].lower().startswith('yunget-') and a['name'].lower().endswith('-x64-setup.exe')),None)
    quick = []
    if apk: quick.append(f'<a href="{esc(_edge(facts,apk["url"]))}">Android 通用 APK</a>')
    if win: quick.append(f'<a href="{esc(_edge(facts,win["url"]))}">Windows x64 安装版</a>')
    quick_html = '<div class="hero-quick"><span>直接获取</span>' + ''.join(quick) + '</div>' if quick else ''
    hero = (
        '<section class="hero-v3 hero-v5" aria-labelledby="home-title"><div class="wrap hero-v3-grid"><div class="hero-v3-copy"><div class="hero-mast-title">'
        '<p class="hero-kicker">云取 / YunGet · 开源下载客户端</p>'
        '<h1 id="home-title">多个网盘，<br>一个下载器。</h1></div><div class="hero-mast-action">'
        '<p class="hero-lead">粘贴分享链接，选中需要的文件。交给本机 TurboDL，直接从源站获取。</p>'
        '<div class="hero-actions">' + _button('下载客户端',href('download'),primary=True) + _button('使用指南',href('doc-guide')) + '</div>'
        + quick_html + '<div class="hero-footnote">Android · Windows x64 <span aria-hidden="true">/</span> '
        + f'<a class="release-pill" href="{esc(href("changelog"))}">{esc(tag)} · {channel}</a></div></div></div>'
        + hero_scene(facts,href) + '</div></section>'
    )
    nav_links = '<a href="#recognize"><span aria-hidden="true">01</span>识别链接</a><a href="#platforms">支持平台</a><a href="#screenshots"><span aria-hidden="true">02</span>客户端界面</a><a href="#features"><span aria-hidden="true">03</span>下载技术</a><a href="#workflow-demo">续传演示</a><a href="#yunui-lab"><span aria-hidden="true">04</span>自定义界面</a>'
    index = ('<div class="chapter-rail"><nav class="wrap home-index chapter-desktop" aria-label="本页章节">'+nav_links+'</nav><details class="wrap chapter-mobile"><summary>探索云取 <span>6 个章节</span></summary><nav class="home-index" aria-label="本页章节">'+nav_links+'</nav></details></div>')
    studio = ('<section id="screenshots" class="section product-studio" aria-labelledby="studio-title"><div class="wrap">'
        '<header class="studio-head section-head"><p class="section-kicker">02 / 产品</p><h2 id="studio-title">先挑文件，再开始。</h2><p class="section-lead">任务、目录、账号与设置。切换 Android 和 Windows 的实际组件渲染示例。</p></header>'
        + _hero_showcase(facts,href) + '<details class="gallery-disclosure"><summary>查看完整 Windows 与 Android 界面图库</summary><div class="gallery-content">'
        + _interface_gallery(facts,embedded=True) + '</div></details></div></section>')
    feature_specs = [
        ('下载内核', f'TurboDL {facts["turbodl_version"]}', '源站支持分段时可并行接收字节范围；按偏移写入文件，适用任务可断点恢复及完整性校验。', 'doc-engines'),
        ('本地处理', '文件不必中转', '文件响应由你的设备直接获取。凭证由 Android Keystore 或 Windows 本机密文保护；同步备份另有隐私边界。', 'legal-privacy'),
        ('按需扩展', '解析插件与开放接口', 'JavaScript 插件扩展来源解析，下载引擎负责数据传输；开发者可使用文档中公开的接口。', 'developers'),
    ]
    feature_items = ''.join(f'<article class="feature-fact">{feature_visual(i)}<div class="feature-copy"><span class="feature-tag">{esc(label)}</span><h3>{esc(title)}</h3><p>{esc(body)}</p><a href="{esc(href(key))}">深入了解</a></div></article>' for i,(label,title,body,key) in enumerate(feature_specs))
    engine = ('<section id="features" class="section engine-v3" aria-labelledby="engine-title"><div class="wrap">'
        '<header class="section-head"><p class="section-kicker">03 / 技术</p><h2 id="engine-title">从你的设备，直接下载。</h2><p class="section-lead">传输、凭证和来源解析各有清晰的职责边界。</p></header><div class="feature-register">'
        + feature_items + '</div><nav class="task-links" aria-label="进阶功能">' + f'<a href="{esc(href("doc-custom-ui"))}">换一种界面</a><a href="{esc(href("plugins"))}">添加新来源</a><a href="{esc(href("doc-cli-mcp"))}">自动管理（Windows）</a></nav><details class="transfer-disclosure"><summary>展开四步传输原理图</summary>' + transfer_story(facts,href) + '</details></div></section>')
    rows = []
    for name,login,capability in platforms:
        icon = DRIVE_ICONS.get(name)
        mark = f'<img class="table-drive-icon" src="{{ASSET:{icon}}}" alt="" width="20" height="20" loading="lazy">' if icon else f'<span class="table-drive-dot" aria-hidden="true">{esc(name[:1])}</span>'
        rows.append([f'<span class="table-drive-cell">{mark}<strong>{esc(name)}</strong></span>',esc(login),md_inline(capability)])
    sources = ('<section id="platforms" class="section providers-v3" aria-labelledby="providers-title"><div class="wrap">'
        '<header class="section-head"><p class="section-kicker">01 / 来源</p><h2 id="providers-title">这条链接，云取认识吗？</h2>'
        + f'<p class="section-lead">目前客户端声明适配 {count} 个网盘。实际可用性取决于网盘策略、账号条件和已装插件。网页工具只识别网址，不上传链接或口令。</p></header>'
        + '<div class="provider-content" id="realize"><div id="recognize" class="provider-recognize">' + _drive_wall_and_resolver(facts) + '</div></div>'
        + f'<details class="platform-disclosure"><summary>展开 {count} 个网盘的登录方式与适配范围</summary>'
        + table(['网盘','登录方式','可以做什么'],rows,f'{count} 个网盘的平台与能力') + '</details></div></section>')
    faq = [
        ('我需要先登录吗？','取决于分享链接；需要账号时客户端会按网盘要求提示登录。'),
        ('手机和电脑该下哪个包？','Android 请按设备架构选择 APK。Windows 10/11 x64 请在下载页查看本版实际安装或便携附件和 SHA-256 校验值。'),
        ('文件是否经过云取服务器？','云取不提供网盘文件中转。客户端从目标网盘或源站获取文件。'),
        ('插件能做什么？','解析插件负责识别、浏览与取得直链；文件传输由下载引擎执行。'),
    ]
    answers = ''.join(f'<details class="faq-item"><summary>{esc(q)}</summary><div class="faq-answer"><p>{esc(a)}</p></div></details>' for q,a in faq)
    return ''.join([
        hero,index,sources,studio,engine,workflow_demo(facts,href),_yunui_lab_section(facts,href),
        _section('下载前，你可能想知道','', '<div class="faq-list">'+answers+'</div>'+f'<p><a class="text-link" href="{esc(href("doc-faq"))}">查看完整常见问题</a></p>', 'faq'),
        '<section class="closing-cta"><div class="wrap closing-card"><div class="closing-copy"><h2>开始下载。</h2>',
        f'<p>{esc(facts["min_sdk"])} 起，或 Windows 10/11 x64。</p></div><div class="closing-actions">',
        _button('下载客户端',href('download'),primary=True),_button('访问云取社区',facts['community'],external=True),'</div></div></section>'
    ])

def download(facts: dict, href) -> str:
    latest = facts["latest"]
    assets = latest.get("assets") or []
    apks = facts.get("apks") or []
    installers = [a for a in facts.get("win_installers") or [] if a["name"].lower().startswith("yunget-") and a["name"].lower().endswith("-x64-setup.exe")]
    portables = [a for a in facts.get("win_portables") or [] if a["name"].lower().startswith("yunget-") and a["name"].lower().endswith("-windows-x64-portable.zip")]
    win_installer = next(iter(installers), None)
    win_portable = next(iter(portables), None)
    ext_asset = facts.get("extension_asset")
    release_url = latest.get("url") or facts["repo"] + "/releases"
    descriptions = {
        "universal": ("Android 通用包", "不确定设备架构时，优先选择此版本。"),
        "arm64": ("Android ARM64", "绝大多数近年的 64 位 ARM 手机。"),
        "armeabi": ("Android ARMv7", "仍在使用的 32 位 ARM 设备。"),
        "x86_64": ("Android x86_64", "x86_64 平板、模拟器或 Chromebook。"),
        "x86": ("Android x86", "32 位 x86 设备。"),
        "unknown": ("Android APK（请核对架构）", "此附件名称未标明易识别的架构，请先阅读发布说明。"),
    }

    def abi(asset: dict) -> str:
        name = asset["name"].lower()
        for key, suffixes in (
            ("universal", ("universal",)), ("arm64", ("arm64-v8a", "arm64")),
            ("armeabi", ("armeabi-v7a", "armv7")), ("x86_64", ("x86_64",)), ("x86", ("x86",)),
        ):
            if any(name == f"app-{s}-release.apk" or name.endswith(f"-{s}.apk") or name.endswith(f"-{s}-release.apk") for s in suffixes):
                return key
        return "unknown"

    def has_sha(asset):
        sha = asset.get("sha256") or ""
        return isinstance(sha, str) and len(sha) == 64 and all(c in "0123456789abcdefABCDEF" for c in sha)

    def checksum_prefix(asset: dict) -> str:
        sha = asset.get("sha256") or ""
        return f'<span class="mono small">{esc(sha[:16])}…</span>' if has_sha(asset) else "未提供"

    def links(asset: dict) -> str:
        url = asset["url"]
        edge = _edge(facts, url)
        github = f'<a class="table-link" href="{esc(url)}" rel="noopener">GitHub 原链</a>'
        return (f'<a class="table-link" href="{esc(edge)}">边缘下载</a> · ' if edge != url else "") + github

    def row(asset: dict, label: str, why: str) -> list[str]:
        return [
            f'<strong>{esc(label)}</strong><br><span class="mono small muted">{esc(asset["name"])}</span>',
            esc(why), _mb(asset["size"]), checksum_prefix(asset), links(asset),
        ]

    def package_action(asset: dict, label: str, primary: bool = False, icon_html: str = "") -> str:
        return _button(f"{label} · {_mb(asset['size'])}", _edge(facts, asset["url"]), primary=primary, icon_html=icon_html)

    def github_variant(asset: dict, label: str) -> str:
        return (f'<a class="variant-pill" href="{esc(asset["url"])}" rel="noopener">'
                f'<strong>GitHub 原链</strong><span>{esc(label)}</span></a>')

    universal = next((a for a in apks if abi(a) == "universal"), None)
    arm64_apk = next((a for a in apks if abi(a) == "arm64"), None)
    android_order = sorted(apks, key=lambda a: (("universal", "arm64", "armeabi", "x86_64", "x86", "unknown").index(abi(a)), a["name"]))
    primary_apk = universal or arm64_apk or next(iter(android_order), None)
    arch_rows = [row(a, *descriptions[abi(a)]) for a in android_order]
    arch_rows += [row(a, "Windows x64 安装版", "Windows 10/11 64 位标准安装向导。") for a in installers]
    arch_rows += [row(a, "Windows x64 便携版", "免安装 ZIP 压缩包，解压使用。") for a in portables]
    android_card = '<div class="download-box"><h2>Android 客户端</h2><p>本发布快照暂无 Android 安装包，请查看正式发布页。</p>' + _button("查看发布页", release_url, external=True) + '</div>'
    if primary_apk:
        note = ("不确定架构选通用包；主流 64 位 ARM 手机可选择更小的 ARM64 版。" if universal else "本发布快照没有通用 APK，请按设备架构选择，不要将分架构包当作通用包。")
        android_card = (
            '<div class="download-box download-box-featured">'
            f'<div class="download-box-top"><span class="platform-badge is-primary">{esc(facts["min_sdk"])}</span>'
            f'<span class="mono small muted">{_mb(primary_apk["size"])}</span></div>'
            '<h2>Android 客户端</h2>'

            f'<p>{esc(note)}</p><div class="download-box-actions">'
            + package_action(primary_apk, descriptions[abi(primary_apk)][0], True, ICON_ANDROID)
            + (package_action(arm64_apk, "ARM64 专版") if universal and arm64_apk else "")
            + '</div><details class="download-more"><summary>文件名与备用下载</summary>' + f'<p class="small mono">{esc(primary_apk["name"])}</p><div class="download-variants">'
            + github_variant(primary_apk, descriptions[abi(primary_apk)][0])
            + '</div><p class="small"><a href="#packages">所有架构及完整校验</a></p></details></div>'
        )
    win_card = '<div class="download-box"><h2>Windows 桌面端</h2><p>本发布快照暂无 Windows 安装包，请查看正式发布页。</p>' + _button("查看发布页", release_url, external=True) + '</div>'
    if win_installer or win_portable:
        primary_win = win_installer or win_portable
        win_actions = []
        if win_installer:
            win_actions.append(package_action(win_installer, "安装版 EXE", True, ICON_WINDOWS))
        if win_portable:
            win_actions.append(package_action(win_portable, "便携版 ZIP", not bool(win_installer)))
        win_card = (
            '<div class="download-box download-box-featured">'
            '<div class="download-box-top"><span class="platform-badge is-primary">Windows 10/11 x64</span>'
            f'<span class="mono small muted">{_mb(primary_win["size"])}</span></div>'
            '<h2>Windows 桌面端</h2>'

            '<p>安装版带安装向导；便携版解压使用。双端共享 TurboDL 原生下载引擎。</p>'
            '<div class="download-box-actions">' + ''.join(win_actions) + '</div><details class="download-more"><summary>文件名与备用下载</summary>' + f'<p class="small mono">{esc(primary_win["name"])}</p><div class="download-variants">'
            + ''.join(github_variant(a, "安装版") for a in installers)
            + ''.join(github_variant(a, "便携版") for a in portables)
            + '<a class="variant-pill" href="#extension"><strong>浏览器链接助手</strong><span>Chrome / Edge</span></a>'
            '</div></details></div>'
        )
    sha_txt = next((a for a in assets if a["name"] == "SHA256SUMS.txt"), None)
    checksum_lines = [f"{a['sha256']}  {a['name']}" for a in assets if has_sha(a)]
    checksum = code_block("\n".join(checksum_lines), "SHA-256（已提供校验值的附件）") if checksum_lines else '<p>当前发布数据没有提供 SHA-256 值，请在发布页核对后再安装。</p>'
    if sha_txt:
        checksum = '<p>官方校验清单 SHA256SUMS.txt：' + links(sha_txt) + '</p>' + checksum
    manifest = next((a for a in assets if a["name"] == "delta-manifest.json"), None)
    deltas = [a for a in assets if a["name"].lower().endswith(".ygdp")]
    delta_body = '<p>本发布快照未列出差分附件。使用对应设备的完整安装包升级。</p>'
    if deltas or manifest:
        delta_body = '<p>差分包仅用于兼容的旧版本升级，不是完整安装包；请按清单确认基线版本，失败时改用完整安装包。</p>'
        if manifest:
            delta_body += '<p>增量校验清单 delta-manifest.json：' + links(manifest) + '</p>'
        if deltas:
            delta_body += '<details class="history-drawer"><summary>查看本版发布的差分附件</summary>' + table(["差分包", "用途", "大小", "SHA-256 前缀", "下载入口"], [row(a, a["name"], "仅对匹配基线版本使用") for a in deltas], "差分附件列表") + '</details>'
    ext_href = _edge(facts, ext_asset["url"]) if ext_asset else '{ASSET:extensions/yunget-link-relay.zip}'
    ext_label = f"下载扩展 ZIP · {_mb(ext_asset['size'])}" if ext_asset else "下载站点随附的扩展 ZIP"
    ext_original = '<p class="small">原始附件：' + links(ext_asset) + '</p>' if ext_asset else '<p class="small">此为官网随附版本，不属于当前发布快照附件。安装前请核对来源。</p>'
    release_rows = [[
        f'<span class="mono">{esc(item["tag"])}</span>' + (' <span class="status status-planned">预发布</span>' if item.get("prerelease") else ""),
        esc(_release_day(item)), str(len(item.get("assets") or [])),
        f'<a class="table-link" href="{esc(item["url"])}" rel="noopener">查看发布页</a>',
    ] for item in (facts.get("releases") or [])[:10]]
    win_info = " · ".join(([f'安装版（{_mb(win_installer["size"])}）'] if win_installer else []) + ([f'便携版（{_mb(win_portable["size"])}）'] if win_portable else [])) or "本发布快照暂无可下载构建。"
    release_type = "预发布" if latest.get("prerelease") else "正式发布"
    def asset_listing(entries, labeler):
        if not entries:
            return '<p class="muted">此发布快照暂无对应附件。</p>'
        items = []
        for a in entries:
            label, desc = labeler(a)
            original = a['url']
            edge = _edge(facts, original)
            actions = (f'<a class="dl-asset-link is-direct" href="{esc(edge)}">边缘下载</a>' if edge != original else '') + f'<a class="dl-asset-link" href="{esc(original)}" rel="noopener">GitHub 原链</a>'
            items.append(f'<li class="dl-asset"><div class="dl-asset-info"><strong>{esc(label)}</strong><span class="mono small dl-filename">{esc(a["name"])}</span><p>{esc(desc)}</p></div><div class="dl-asset-meta"><span>{_mb(a["size"])}</span><span>SHA-256：{checksum_prefix(a)}</span></div><div class="dl-asset-actions">{actions}</div></li>')
        return '<ul class="dl-asset-list">'+''.join(items)+'</ul>'

    def chapter(key, num, title, intro, body):
        return (f'<section id="{key}" class="dl-chapter" aria-label="{esc(title)}"><div class="wrap dl-chapter-grid"><header class="dl-chapter-head"><p class="section-kicker">{num} / 下载中心</p><h2>{esc(title)}</h2><p>{esc(intro)}</p></header><div class="dl-chapter-body">{body}</div></div></section>')

    mast = ('<section class="dl-v4-head"><div class="wrap"><div class="dl-mast-grid dl-mast-compact"><div><p class="section-kicker">YUNGET / 获取客户端</p><h1>下载云取。</h1><p class="page-lead">选设备，立即获取适合的安装包。</p></div>'
        + f'<aside class="dl-release-line" aria-label="当前发布快照"><span class="dl-release-mark"></span><strong>{esc(latest["tag"])}</strong><span>{release_type} · {esc(_release_day(latest))}</span></aside></div>'
        + '<nav class="dl-device-jumps" aria-label="选择设备"><a href="#android-download">Android <span aria-hidden="true">↓</span></a><a href="#windows-download">Windows <span aria-hidden="true">↓</span></a></nav>'
        + '<div class="dl-platforms download-boxes"><div id="android-download">'+android_card+'</div><div id="windows-download">'+win_card+'</div></div>'
        + f'<nav class="dl-release-links" aria-label="版本资源"><a href="#packages">全部附件</a><a href="#verify-package">本地文件校验</a><a href="{esc(release_url)}" rel="noopener">本版发布说明</a><a href="#history">历史版本</a><a href="{esc(facts["repo"]+"/releases")}" rel="noopener">GitHub Releases</a><a href="{esc(href("doc-guide"))}">安装后使用指南</a></nav></div></section>')
    def verifier():
        options = ''.join(f'<option value="{esc(a["name"])}" data-size="{a["size"]}" data-sha="{esc(a["sha256"])}"{" selected" if a==primary_apk else ""}>{esc(a["name"])}</option>' for a in assets if has_sha(a) and isinstance(a.get("size"),int) and a["size"]>0)
        return ('<section id="verify-package" class="local-verifier"><header><p class="section-kicker">LOCAL / SHA-256</p><h3>核验你下载的文件</h3><p>选择本版附件与本机文件；网页只在设备上计算摘要，不上传文件。浏览器单文件上限 64 MiB。</p></header>'
                + ('<div data-file-verifier hidden><label for="vf-asset">选择发行附件</label><select id="vf-asset">'+options+'</select><output data-vf-name></output><output data-vf-expected></output><label for="vf-file">选择本地文件</label><input id="vf-file" type="file"><div class="vf-actions"><button type="button" class="button button-primary" data-vf-run disabled>计算并核对 SHA-256</button><button type="button" class="button" data-vf-clear>清除</button></div><p role="status" data-vf-status>请选择文件。</p><output data-vf-digest></output></div><p data-vf-fallback>需要支持 WebCrypto 的安全浏览器；也可展开上方校验清单使用本机工具。</p>' if options else '<p>此构建没有带完整摘要的附件，请使用官方清单。</p>')+'</section>')
    index = ('<div class="chapter-bridge"><nav class="wrap home-index" aria-label="下载页章节"><span class="home-index-label">跳到</span><a href="#packages"><span aria-hidden="true">01</span>全部附件</a><a href="#platforms"><span aria-hidden="true">02</span>兼容性</a><a href="#extension"><span aria-hidden="true">03</span>浏览器扩展</a><a href="#delta"><span aria-hidden="true">04</span>差分升级</a><a href="#history"><span aria-hidden="true">05</span>历史与说明</a></nav></div>')
    packages = ('<h3>Android APK</h3>' + asset_listing(android_order,lambda a: descriptions[abi(a)])
        + '<h3>Windows x64</h3>' + asset_listing(installers+portables,lambda a: ('Windows 安装版','标准安装向导。') if a in installers else ('Windows 便携版','解压使用，无需安装。'))
        + '<details class="history-drawer"><summary>核对完整 SHA-256 校验值与清单</summary>' + checksum + '</details>' + verifier())
    compat = table(['平台','状态','说明'],[
        ['Android',_status('ready' if apks else 'planned','可下载' if apks else '暂无附件'),f'{esc(facts["min_sdk"])}，targetSdk {esc(facts["target_sdk"])}。'],
        ['Windows',_status('ready' if win_installer or win_portable else 'planned','可下载' if win_installer or win_portable else '暂无附件'),win_info],
        ['macOS',_status('planned','暂无公开构建'),'本发布快照未提供安装包。'],['Linux',_status('planned','暂无公开构建'),'本发布快照未提供安装包。']], '平台支持状态')
    extension = ('<div class="dl-extension"><div><h3>云取链接助手（Manifest V3）</h3><p>配合 Windows 桌面端进行下载接管与 HLS/DASH、音视频链接发现；扩展与本机 127.0.0.1 通信。</p><p>使用凭据转交前，请核对扩展权限。</p>'+ext_original+'</div><div class="extension-actions">'
        f'<a class="button button-primary" href="{esc(ext_href)}" download>{ext_label}</a><a class="text-link" href="https://developer.chrome.com/docs/extensions/get-started/tutorial/hello-world#load-unpacked" rel="noopener">安装步骤</a></div></div>')
    updates = '<p>首次安装请选择完整安装包。差分包仅用于兼容的旧版本升级，且要求与清单匹配的基线版本；失败时改用完整安装包。</p>'
    if manifest: updates += '<p>增量校验清单 delta-manifest.json：'+links(manifest)+'</p>'
    if deltas: updates += '<details class="history-drawer"><summary>查看本版差分附件（非安装包）</summary>'+asset_listing(deltas,lambda a: ('差分附件','仅对匹配基线版本使用。'))+'</details>'
    if not manifest and not deltas: updates += '<p>当前发布快照未列出差分附件。</p>'
    old_items = []
    for item in (facts.get('releases') or [])[:10]:
        old_items.append(f'<li><strong>{esc(item["tag"])}</strong><span>{esc(_release_day(item))} · {len(item.get("assets") or [])} 个附件'+(' · 预发布' if item.get('prerelease') else '')+f'</span><a href="{esc(item["url"])}" rel="noopener">查看发布页</a></li>')
    history = ('<details class="history-drawer"><summary>最近 10 次发布记录</summary><ol class="dl-release-list">'+''.join(old_items)+'</ol></details><div class="dl-install-notes"><h3>安装前核对三件事</h3><dl><dt>存储权限</dt><dd>Android 11+ 使用默认 Download 目录无需额外授权；自定义其他公共目录时按系统提示授权。</dd><dt>覆盖升级</dt><dd>使用同签名、适配设备的包；建议升级前备份账号、配置及重要任务。</dd><dt>来源核对</dt><dd>从官网或官方 GitHub Releases 获取，摘要不一致请勿安装。</dd></dl></div>')
    return ''.join([mast,index,chapter('packages','01','全部安装包','按设备架构选择文件，并核对完整 SHA-256。',packages),chapter('platforms','02','平台支持','这里只展示本次发布清单的实际安装包状态。',compat),chapter('extension','03','浏览器链接助手','供 YunGet Windows 客户端使用。',extension),chapter('delta','04','差分升级','仅兼容的旧版本才能使用差分补丁。',updates),chapter('history','05','历史版本与安装说明','最新发布以 GitHub 官方记录为准。',history)])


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


DOC_HUB_GROUPS = [
 ('start','开始使用','了解安装、平台支持与第一条下载任务。',['doc-guide','doc-readme']),
 ('troubleshoot','解决问题','查找解析、速度、断点与账号问题。',['doc-faq','doc-engines']),
 ('appearance','自定义外观','核对 YunUI Spec v2 与主题、首页布局的导入导出。',['doc-custom-ui']),
 ('implementation','开发与自动化','构建 Android / Windows；Windows 随包 CLI 与 stdio MCP 可用于自动化。',['doc-build','doc-cli-mcp']),
 ('plugins','插件与整合包','按能力边界、ABI、安全模型、签名发布和整合包逐步浏览。',['doc-plugin-dev','doc-plugin-api','doc-plugin-security','doc-plugin-publish','doc-modpack']),
 ('legal','许可与隐私','查看许可、署名、凭证处理及使用责任。',['legal-license','legal-notice','legal-privacy','legal-terms']),
]

def docs(facts: dict, href) -> str:
    quick = [('初次使用','安装后的第一条下载任务','doc-guide'),('遇到问题','查解析/速度/断点问题','doc-faq'),('开发扩展','编写第一个解析插件','doc-plugin-dev')]
    quick_html = ''.join(f'<a class="doc-quick-link" href="{esc(href(key))}"><strong>{esc(title)}</strong><span>{esc(desc)}</span><span aria-hidden="true">↗</span></a>' for title,desc,key in quick)
    finder = ('<div class="doc-finder" data-doc-finder hidden><label for="doc-find-input">搜索文档标题与小节</label><div class="doc-find-control"><input type="search" id="doc-find-input" data-doc-find-input placeholder="例如：断点、主题、MCP" autocomplete="off" spellcheck="false"><button type="button" class="button" data-doc-find-clear>清空</button></div><p data-doc-find-status aria-live="polite" role="status"></p><ul class="doc-find-results" data-doc-find-results hidden></ul></div>')
    topic_index = '<template data-doc-topic-index>'+''.join(f'<a href="{esc(href(key)+"#"+anchor)}" data-doc-title="{esc(title)}">{esc(label)}</a>' for key,title,anchor,label in facts.get("doc_topics",[]))+'</template>'
    finder += topic_index
    mast = ('<section class="doc-hub-mast"><div class="wrap doc-hub-mast-grid"><div><p class="section-kicker">GUIDES / 文档中心</p><h1>文档与使用指南。</h1><p class="page-lead">使用云取、解决问题、自定义界面，或编写你自己的插件。文档与仓库源文件同步生成。</p><div class="page-actions">'+_button('下载客户端',href('download'),primary=True)+_button('使用指南',href('doc-guide'))+'</div></div>'+finder+'<div class="doc-hub-shortcuts">'+quick_html+'</div></div></section>')
    directory = ''.join(f'<li><a href="#{key}">{esc(title)}</a></li>' for key,title,_,_ in DOC_HUB_GROUPS)
    sections = ''.join(f'<section id="{key}" class="doc-catalog-group"><header><p class="section-kicker">{i:02d} / 文档</p><h2>{esc(title)}</h2><p>{esc(desc)}</p></header>'+_doc_rows(facts,keys,href)+'</section>' for i,(key,title,desc,keys) in enumerate(DOC_HUB_GROUPS,1))
    return mast + '<section class="doc-hub-catalog"><div class="wrap doc-hub-grid"><nav class="docs-index" aria-label="文档分类"><strong>文档分类</strong><ol>'+directory+'</ol></nav><div class="doc-catalog">'+sections+'</div></div></section>'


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
        ("发行文件", latest.get("downloadUrl")),
    ):
        if url:
            links.append(f'<a href="{esc(url)}" rel="noopener">{label}</a>')
    link_html = '<div class="plugin-links">' + " · ".join(links) + "</div>" if links else ""
    platforms = entry.get("platforms") or []
    platforms_label = " / ".join({"android":"Android","windows":"Windows"}.get(p,p) for p in platforms) or "未声明"
    def field(name, value):
        if isinstance(value, list): value = " · ".join(map(str,value)) or "无"
        if value is None: value = "未声明"
        return f'<div><dt>{esc(name)}</dt><dd>{esc(str(value))}</dd></div>'
    fields = [("插件 ID",entry.get("id")),("发布者",entry.get("author")),("许可证",entry.get("license")),("ABI",entry.get("abiMajor")),("最低宿主版本",latest.get("minHostVersion")),("入口语言",latest.get("entryLanguage")),("发行日期",(latest.get("releasedAt") or "")[:10]),("附件字节数",latest.get("sizeBytes")),("SHA-256",latest.get("sha256")),("签名密钥 ID",latest.get("keyId")),("索引发行记录权限",latest.get("permissions")),("能力",entry.get("capabilities")),("协议",entry.get("protocols"))]
    manifest_permissions=(latest.get("manifest") or {}).get("permissions")
    index_permissions=latest.get("permissions")
    discrepancy=''
    if isinstance(manifest_permissions,list) and isinstance(index_permissions,list) and sorted(manifest_permissions)!=sorted(index_permissions):
        fields.append(("附带清单权限",manifest_permissions))
        discrepancy='<p class="small">发行记录与附带清单权限不同；以客户端安装验签与权限确认流程为准。</p>'
    details='<details class="plugin-declaration"><summary>发行声明与权限</summary><dl>'+''.join(field(k,v) for k,v in fields)+'</dl>'+discrepancy+'<p class="small muted">以上为索引声明，官网未对本记录独立执行签名或兼容性测试。</p></details>'
    return (
        f'<li class="plugin-row" id="plugin-{esc(entry.get("id") or "")}" data-plugin-platforms="{esc(" ".join(platforms))}"><div class="plugin-main">'
        f'<h3>{esc(entry.get("name") or entry.get("id") or "未命名")}</h3>'
        f'<p>{esc(entry.get("summary") or "")}</p>'
        f'<p class="plugin-meta mono small muted">{esc(meta_text)} · {esc(platforms_label)}</p></div>'
        f"{link_html}{details}</li>"
    )



def _catalog_group_rows(facts):
    groups={}
    for item in ((facts.get('plugin_index') or {}).get('plugins') or []):
        groups.setdefault(item.get('category') or '',[]).append(item)
    return [(f'plugin-category-{i}',CATEGORY_LABELS.get(cat,cat or '未分类'),members) for i,(cat,members) in enumerate(sorted(groups.items(),key=lambda kv:CATEGORY_LABELS.get(kv[0],kv[0])),1)]


def _plugin_intro_map(facts):
    rows=_catalog_group_rows(facts)
    if not rows:
        return visual("插件目录")
    return ('<nav class="plugin-manifold" aria-label="按扩展能力浏览官方目录"><div class="pm-hub"><img src="{ASSET:yunget-logo.png}" width="36" height="36" loading="eager" alt=""><strong>YunGet</strong><span>客户端宿主</span></div><ul class="pm-track">' + ''.join(f'<li><a href="#{slug}"><span>{esc(label)}</span><small>{len(members)}</small><span aria-hidden="true">↗</span></a></li>' for slug,label,members in rows) + '</ul></nav>')


def _plugin_groups(facts: dict) -> str:
    index = facts.get('plugin_index')
    if not index:
        return _empty_plugin_state(facts)
    entries = index.get('plugins') or []
    if not entries:
        return '<div class="notice">官方索引已加载，当前暂无插件条目。</div>'
    group_nav, group_body = [], []
    for slug,label,members in _catalog_group_rows(facts):
        group_nav.append(f'<a href="#{slug}"><span>{esc(label)}</span><small>{len(members)}</small></a>')
        group_body.append(f'<section class="plugin-group catalog-group" id="{slug}" data-catalog-group><header><h3>{esc(label)}</h3><span>{len(members)} 项</span></header><ul class="plugin-list">' + ''.join(_plugin_entry(e) for e in members) + '</ul></section>')
    return ('<div class="catalog-layout" data-catalog><nav class="catalog-nav" aria-label="插件分类">'
            '<strong>按能力查找</strong>' + ''.join(group_nav) + '</nav><div class="catalog-records"><div class="catalog-search" data-catalog-search hidden><label for="plugin-search">查找插件</label><div class="catalog-filter-fields"><input id="plugin-search" type="search" placeholder="名称、权限、协议…"><select aria-label="适用平台" data-catalog-platform><option value="all">全部平台</option><option value="android">Android</option><option value="windows">Windows</option><option value="both">双端支持</option></select><button class="button" type="button" data-catalog-clear>清除</button></div><span role="status" data-catalog-status></span><p data-catalog-empty hidden>未找到符合条件的插件，请更换筛选。</p></div>' + ''.join(group_body) + '</div></div>')


def plugins(facts: dict, href) -> str:
    from permission_lab import permission_lab
    index = facts.get('plugin_index') or {}
    entries = index.get('plugins') or []
    generated = (index.get('generatedAt') or '')[:10]
    source = index.get('source') or {}
    verify = index.get('verification') or {}
    index_info = (f'<div class="catalog-provenance"><div><strong>{len(entries)}</strong><span>索引条目</span></div><div><strong>{esc(generated or "未记录")}</strong><span>索引日期</span></div><div><strong>{esc(source.get("name") or "官方插件源")}</strong><span>来源</span></div></div>' if index else '<p class="notice">此构建未载入官方索引，不代表没有可用插件。</p>')
    provenance = ''
    if index:
        provenance = table(['来源', '信任等级', '签名算法', '签名对象', '索引'], [[esc(source.get('name') or '官方插件源'), esc(source.get('trustLevel') or 'official'), esc(verify.get('algorithm') or '—'), esc(verify.get('payload') or '—'), f'<a href="{esc(facts["plugin_index_url"])}" rel="noopener">plugins.json</a>']], '官网引用的官方插件索引')
    install_body = ('<div class="plugin-installation"><div class="plugin-install-flow">'
        '<h3>在客户端添加来源</h3>' + _step_list([
            ('打开插件市场', '在 Android / Windows 客户端打开扩展中心或插件市场。'),
            ('添加官方源', '使用下方索引地址，查看插件的能力与所需权限。'),
            ('检查后安装', '核对来源和权限，再安装/启用需要的插件。'),
        ]) + '</div><aside class="plugin-source-box"><h3>官方索引地址</h3>' + code_block(facts['plugin_index_raw'], '插件源 URL')
        + f'<p><a href="{esc(facts["plugin_index_url"])}" rel="noopener">查看官方仓库索引 →</a></p>'
        '<h3>手动导入脚本</h3><p>可导入本地 .js 或粘贴代码。缺乏签名链的脚本标为未验证，启用前请审阅源码。</p></aside></div>')
    trust_rows = [
        [_status('ready', '官方'), '来自官方源，且签名密钥与该源匹配。', '显示官方标记', '安装前仍应查看权限'],
        [_status('info', '已验证'), '用户添加的源已通过其来源密钥与签名校验。', '显示已验证标记', '自行评估来源可信度'],
        [_status('planned', '社区'), '用户添加的社区来源，附带其签名信息。', '显示社区标记', '不等同官方安全审计'],
        [_status('warn', '未验证'), '缺少可核对签名链。', '明确警示', '运行前审阅源码'],
    ]
    return (
        _page_intro('按需扩展云取', '连接新来源、添加解析能力或扩展客户端功能。插件权限由宿主控制。', [('查找可用插件', '#index'), ('编写插件', href('developers'))], visual_body=_plugin_intro_map(facts))
        + _section('官方插件目录', '只展示已载入索引中的真实条目。', index_info + _plugin_groups(facts) + provenance, 'index')
        + _section('把插件安装到客户端', '先核对来源，再决定是否授予所需权限。', install_body, 'install', alt=True)
        + _section('认识四级信任', '签名用于确认来源与内容一致性，不是安全审计的替代品。', table(['等级', '含义', '界面表现', '建议'], trust_rows, '插件来源信任等级') + permission_lab(facts,href), 'trust')
        + _section('从使用走向开发', '', _doc_rows(facts, ['doc-plugin-dev', 'doc-plugin-api', 'doc-plugin-publish', 'doc-plugin-security', 'doc-modpack', 'doc-cli-mcp'], href), 'plugin-docs', alt=True)
    )


def developers(facts: dict, href) -> str:
    from pathlib import Path
    sample = ''
    try:
        doc = (Path(__file__).resolve().parent.parent / 'docs' / 'PLUGIN-DEV.md').read_text(encoding='utf-8')
        block = doc.split('## 三、最小可运行 ABI v2 网盘插件', 1)[1]
        sample = block.split('```js', 1)[1].split('```', 1)[0].strip()
    except (OSError, ValueError, IndexError):
        pass
    extensions = [
        ('网盘提供者', 'plugin.registerCloudProvider', '分享、目录、凭证与直链。'),
        ('策略层', 'Resolver / Request / Strategy / PostProcess', '通过受控接口扩展下载策略。'),
        ('网页辅助', 'plugin.registerWebViewScript', '受控登录页与网页桥接。'),
        ('原生面板', 'plugin.registerUiPanel', '以 RenderIR 描述设置与交互面板。'),
    ]
    register = '<dl class="developer-register">' + ''.join(f'<div><dt>{esc(name)}</dt><dd><code>{esc(api)}</code><span>{esc(summary)}</span></dd></div>' for name, api, summary in extensions) + '</dl>'
    scaffold = code_block('yunget-cli plugin scaffold cloudProvider provider.demo .\\demo-plugin\nyunget-cli plugin validate .\\demo-plugin\\provider.demo.js', 'Windows · CLI 示例（文档命令）')
    route = ('<div class="developer-workbench"><div><h3>从模板到本地校验</h3>' + _step_list([
        ('选择扩展点', '先确定插件需要的接口与最小权限。'),
        ('声明与注册', '编写脚本、元信息和 ABI 版本。'),
        ('校验再安装', '在隔离沙盒检查语法与注册项，审阅权限后安装。'),
        ('打包分发', '按发布规范提交签名和校验信息。'),
    ]) + '</div><aside><h3>使用 Windows CLI</h3><p>随 Windows 桌面包提供的 yunget-cli 可生成脚手架并校验插件。</p>' + scaffold + f'<p><a href="{esc(href("doc-cli-mcp"))}">完整 CLI 与 MCP 文档 →</a></p></aside></div>')
    code_body = ('<div class="developer-example"><div><h3>ABI v2 网盘提供者示例</h3><p>选取自仓库正式开发文档。这是示例源码，不会在网页中执行；实际来源需编写对应协议逻辑。</p>' + f'<a href="{esc(href("doc-plugin-dev"))}">阅读完整教程 →</a></div>' + (code_block(sample, 'PLUGIN-DEV.md / JavaScript') if sample else '<p>示例正文请查看完整开发文档。</p>') + '</div>')
    return (
        _page_intro('为云取编写一种能力', '在受控的 JavaScript 扩展环境里构建插件。下载与存储安全由宿主管理。', [('开发工作台', '#workflow'), ('API 参考', href('doc-plugin-api'))], visual_body=_route_map('开发路径', [('扩展点','选择 ABI 能力','#extension-points'),('工作台','脚手架与校验','#workflow'),('源码示例','读取实际插件','#example'),('开发文档','签名与安全','#path')]))
        + _section('先选择你要扩展什么', '四类常用扩展入口，能力与权限以 ABI 文档为准。', register, 'extension-points')
        + _section('开发工作台', '从脚手架到本地校验，再连接真实来源。', route, 'workflow', alt=True)
        + _section('读一份真实示例', '使用当前 ABI v2 文档中的源码，不让官网示例与运行时接口脱节。', code_body, 'example')
        + _section('继续开发', '从能力定义到安全边界、打包分发与自动化。', _doc_rows(facts, ['doc-plugin-dev', 'doc-plugin-api', 'doc-plugin-security', 'doc-plugin-publish', 'doc-modpack', 'doc-cli-mcp', 'doc-custom-ui', 'doc-build'], href), 'path', alt=True)
    )


def _release_day(release):
    raw = release.get("published") or ""
    try:
        stamp = datetime.fromisoformat(raw.replace("Z", "+00:00"))
        if stamp.tzinfo is not None:
            return stamp.astimezone(timezone(timedelta(hours=8))).date().isoformat()
    except ValueError:
        pass
    return raw[:10]


def _release_items(notes):
    rows = []
    for item in notes.get("items", []):
        if item.get("excludeFromReleaseNotes"):
            continue
        platforms = item.get("platforms") or []
        label = {"android": "Android", "windows": "Windows"}.get(platforms[0]) if len(platforms) == 1 else ""
        badge = f'<small>{esc(label)}</small>' if label else ""
        rows.append(f'<li><strong>{esc(item["title"])}</strong>{badge}<p>{esc(item["description"])}</p></li>')
    return '<ul class="release-changes">' + ''.join(rows) + '</ul>' if rows else ""


def changelog(facts: dict, href) -> str:
    releases = facts.get('releases') or []
    latest = facts['latest']
    whatsnew = facts.get('whatsnew')
    published_tags = {(r.get('tag') or '').lstrip('v') for r in releases}
    def release_text(r):
        if whatsnew and whatsnew.get("version", "").lstrip("v") == r["tag"].lstrip("v"):
            items = _release_items(whatsnew)
            if items:
                return items
        lines = []
        for line in (r.get("summary") or "").splitlines():
            line = line.strip().removeprefix("> ").replace("**", "").replace("`", "")
            if line.startswith(("云取 YunGet v", "内置 TurboDL ")) or line in ("本版主要更新", "---"):
                continue
            if line:
                lines.append(esc(line))
        return "<br>".join(lines)
    latest_channel = '预发布' if latest.get('prerelease') else '正式发布'
    spotlight = ('<article class="release-spotlight"><header><div><span class="release-kicker">当前版本</span>'
                 f'<h3>{esc(latest["tag"])}</h3><p>{latest_channel} · {esc(_release_day(latest))}</p></div>'
                 '<div class="release-spotlight-actions">' + _button('下载此版本', href('download'), primary=True)
                 + _button('GitHub 发布页', latest['url'], external=True) + '</div></header><div class="release-spotlight-body">'
                 + release_text(latest) + '</div></article>')
    pending = ''
    if whatsnew and whatsnew.get('version') and whatsnew['version'].lstrip('v') not in published_tags:
        items = _release_items(whatsnew)
        engine_tag = f' · TurboDL {esc(whatsnew.get("engineVersion"))}' if whatsnew.get('engineVersion') else ''
        pending = _section('开发预览', '以下改动尚未正式发布，下载页仍提供当前版本。',
            '<details class="release-unpublished"><summary>'
            f'<strong>v{esc(whatsnew["version"])}</strong> <span>尚未发布</span><time>{esc(whatsnew.get("date") or "")}{engine_tag}</time></summary>'
            f'{items}</details>', 'development', alt=True)
    history = []
    for r in releases[:16]:
        if r.get('tag') == latest.get('tag'):
            continue
        label = '预发布' if r.get('prerelease') else '正式发布'
        history.append(f'<article class="release-timeline-row" data-release-tag="{esc(r.get("tag") or "")}" data-release-channel="{"pre" if r.get("prerelease") else "stable"}">'
            f'<time>{esc(_release_day(r))}</time>'
            '<details><summary><strong>' + esc(r['tag']) + '</strong><span>' + label + '</span></summary>'
            + '<div class="release-body">' + release_text(r) + '</div>'
            f'<p><a href="{esc(r["url"])}" rel="noopener">GitHub 发布页 →</a></p></details></article>')
    return (
        _page_intro('云取的发布记录', '查看每次更新的功能和修复，发布日期按北京时间显示。', [('下载客户端', href('download')), ('全部历史', '#release-history')], visual_body=_route_map('发行目录',[('当前 '+str(latest['tag']),latest_channel,'#releases'),('历史版本','已发行记录','#release-history'),('下载附件','安装包与 SHA-256',href('download')+'#packages')]))
        + _section('本次发行', '从下载页选择安装包，也可以在 GitHub 查看完整发行说明。', spotlight, 'releases')
        + pending
        + _section('此前发布', '按版本查找。展开某次记录可阅读完整的站点发布摘要。', '<div data-release-history><div class="release-search" data-release-filter hidden><label for="release-q">查找历史发行</label><div><input id="release-q" type="search" placeholder="输入版本号或发行关键词"><select aria-label="发行类型" data-release-channel><option value="all">全部发行</option><option value="stable">正式发布</option><option value="pre">预发布</option></select><button class="button" type="button" data-release-reset>清除</button></div><p role="status" data-release-status></p></div><div class="release-timeline">' + ''.join(history) + '</div></div>' + f'<p><a href="{esc(facts["repo"] + "/releases")}" rel="noopener">在 GitHub 查看全部历史发布 →</a></p>', 'release-history')
    )


def community(facts: dict, href) -> str:
    community_url = facts['community']
    repo_issues = facts['repo'] + '/issues'
    entry = ('<div class="community-gateway"><article><span class="gateway-index">01</span><h3>云取社区</h3><p>讨论、公告、使用问题与维护者回复。通过基础验证后可发帖。</p>' + _button('进入社区', community_url, primary=True, external=True) + '</article>'
             '<article><span class="gateway-index">02</span><h3>GitHub Issues</h3><p>代码问题与技术复现可使用仓库的问题列表。</p>' + _button('查看 Issues', repo_issues, external=True) + '</article></div>')
    template = '客户端版本：\nAndroid / Windows 版本与安装包架构：\n网盘或来源类型：\n复现步骤：\n实际报错：\n已脱敏日志（如有）：'
    fields = [('version','客户端版本','如：'+str(facts.get('version') or ''),False),('device','系统与安装包架构','如：Windows 11 x64',False),('source','来源类型','仅写网盘/协议名称，不写链接',False),('steps','复现步骤','逐步描述你做了什么',True),('error','实际报错','请移除链接、Cookie、账号和令牌',True)]
    composer='<div class="report-builder" data-report-builder hidden><p class="small muted">仅在本机临时整理问题；不上传、不发布、不保存。请不要输入账号、完整分享链接或凭证。</p>'+''.join(f'<label for="report-{key}">{esc(label)}</label>'+ (f'<textarea id="report-{key}" data-report-field="{esc(label)}" rows="3" maxlength="1000" placeholder="{esc(hint)}"></textarea>' if multiline else f'<input id="report-{key}" data-report-field="{esc(label)}" type="text" maxlength="140" placeholder="{esc(hint)}" autocomplete="off">') for key,label,hint,multiline in fields)+'<label for="report-preview">生成的文本</label><textarea id="report-preview" data-report-preview rows="7" readonly></textarea><div class="report-builder-actions"><button class="button button-primary" type="button" data-report-copy>复制反馈</button><button class="button" type="button" data-report-reset>清除</button></div><p data-report-status role="status"></p></div>'
    report = ('<div class="community-report"><div><h3>反馈前，请检查这三项</h3><ol class="report-checklist">'
              '<li><strong>版本与设备</strong><span>记录客户端版本、系统版本及安装包架构。</span></li>'
              '<li><strong>复现步骤</strong><span>网盘类型、操作顺序、实际报错。</span></li>'
              '<li><strong>脱敏日志</strong><span>使用客户端导出的脱敏日志，不粘贴仍有效的直链与凭证。</span></li></ol>'
              '<p class="notice notice-warn">不要在公开帖中分享 Cookie、Token、提取码或有效签名直链。涉及敏感内容时请选择社区私密反馈。</p></div>'
              '<aside><h3>反馈模板</h3><p>复制模板，填写必要信息后自行发布。官网不会收集或发送这些字段。</p>' + composer + '<details class="report-static"><summary>查看空白模板</summary>'+code_block(template, '复制反馈模板')+'</details></aside></div>')
    steps = _step_list([
        ('设置昵称进入', '通过社区的基础验证。'),
        ('选择公开或私密反馈', '如实描述遇到的问题，并注意保护隐私。'),
        ('维护者跟进', '在帖子下查看回复与处理状态。'),
        ('记录解决办法', '问题解决后保留记录，便于后续查询。'),
    ])
    return (
        _page_intro('和维护者一起解决问题', '遇到解析、下载、安装或账号问题？先保留复现信息，再选择合适的反馈入口。', [('进入反馈入口', '#community-entry'), ('反馈模板', '#report-guide')], visual_body=_route_map('反馈入口',[('社区与 Issues','选择反馈渠道','#community-entry'),('整理复现信息','生成自己的问题模板','#report-guide'),('后续反馈','了解处理流程','#feedback-flow')]))
        + _section('从这里进入', '', entry, 'community-entry')
        + _section('提供一次有效反馈', '少一些来回追问，多一些可复现的信息。', report, 'report-guide', alt=True)
        + _section('社区如何处理反馈', '', steps, 'feedback-flow')
        + _section('项目与管理入口', '云取源自 CYQawa/YunX，双方独立维护，项目采用 GNU AGPL-3.0。',
            '<div class="community-admin"><div><a href="https://github.com/CYQawa/YunX" rel="noopener">原项目</a> · '
            f'<a href="{esc(href("legal-notice"))}">署名与致谢</a></div><p>仅授权维护者可以访问 <a href="{esc(community_url + "/admin")}" rel="noopener">社区后台</a>（Cloudflare Access）。</p></div>', 'admin', alt=True)
    )


def support(facts: dict, href) -> str:
    return (
        _page_intro('让云取继续成长', '云取免费开源，核心功能不设付费门槛。赞赏完全自愿。', [('查看支持方式', '#donation'), ('反馈问题', href('community'))], visual_body=_route_map('支持方式',[('自愿赞赏','维护支持','#donation'),('报告问题','提供复现信息',href('community')),('参与开发','了解源码构建',href('doc-build'))]))
        + _section('支持维护', '赞赏用于云取二次开发版的维护开销，与上游项目无关联。',
            '<div class="support-stage"><figure class="support-figure"><a class="support-qr" href="{IMG:weixin}" target="_blank" rel="noopener" aria-label="查看微信赞赏码原图"><img src="{IMG:weixin}" width="1190" height="1190" loading="lazy" decoding="async" alt="云取 YunGet 微信赞赏码"></a><figcaption>微信赞赏码 · 点击查看原图</figcaption></figure>'
            '<div class="support-message"><span class="section-kicker">自愿赞赏</span><h3>感谢你使用云取。</h3><p>不需要赞赏也可以正常使用软件。你也可以在 GitHub 点亮 Star、提交反馈或参与已有开源文档。</p><nav aria-label="其他支持方式">'
            f'<a href="{esc(facts["repo"])}" rel="noopener">前往 GitHub 仓库 →</a><a href="{esc(facts["repo"] + "/issues")}" rel="noopener">报告一个问题 →</a><a href="{esc(href("doc-build"))}">了解源码构建 →</a></nav></div></div>', 'donation')
    )


def legal(facts: dict, href) -> str:
    return (
        _page_intro('边界与责任，写清楚', '云取如何处理数据、使用者应注意什么、源码怎样分发，均以仓库原始文档为准。', [('阅读隐私说明', href('legal-privacy')), ('查看开源协议', href('legal-license'))], visual_body=_route_map('协议索引',[('隐私说明','个人数据',href('legal-privacy')),('使用条款','使用者责任',href('legal-terms')),('AGPL-3.0','许可证原文',href('legal-license')),('署名与致谢','来源与作者',href('legal-notice'))]))
        + _section('使用与个人数据', '先了解软件和服务的边界，再使用账号、链接和下载功能。',
            '<div class="legal-reading"><div><span>01 / 数据</span><h3>我的数据会怎样处理？</h3>' + _doc_rows(facts, ['legal-privacy'], href) + '</div><div><span>02 / 使用</span><h3>使用软件需要了解什么？</h3>' + _doc_rows(facts, ['legal-terms'], href) + '</div></div>', 'legal-use')
        + _section('开源与署名', '需要阅读、修改或重新分发源码？请以协议原文及署名文件为准。',
            '<div class="legal-reading"><div><span>03 / 许可证</span><h3>AGPL-3.0 原文</h3>' + _doc_rows(facts, ['legal-license'], href) + '</div><div><span>04 / 署名</span><h3>项目来源与致谢</h3>' + _doc_rows(facts, ['legal-notice'], href) + '</div></div>', 'legal-source', alt=True)
    )
