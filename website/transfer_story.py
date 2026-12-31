"""Interactive, illustrative transfer architecture; no downloading or telemetry."""
from sitekit import esc


def transfer_story(facts: dict, href) -> str:
    steps = [
        ('识别分享链接', '链接 → 文件目录', '客户端识别网盘类型与分享信息；需要账号时按网盘要求登录，再浏览并选择文件。',
         '<path class="tf-side" d="M16 64l58 27 75-38v10L74 101 16 74z"/><path class="tf-top" d="M16 64l75-38 58 27-75 38z"/>'
         '<g class="tf-motion"><path class="tf-side" d="M39 31l47 23 45-23v9L86 63 39 40z"/><path class="tf-top" d="M39 31L84 8l47 23-45 23z"/><path class="tf-ink" d="M65 29l11-5 11 5m-6 3 11-5 11 5M66 38l18 8 22-11"/></g>'),
        ('向源站直连', '目标网盘 / 源站 → 你的设备', '下载请求和文件响应在设备与源站之间传输。云取不提供文件中转服务。',
         '<path class="tf-side" d="M12 30l33 16 33-17v29L45 75 12 59z"/><path class="tf-top" d="M12 30l33-17 33 16-33 17z"/><path class="tf-edge" d="M45 46v29"/><path class="tf-ink" d="M21 42l16 8m-16 2 16 8"/>'
         '<path class="tf-side" d="M100 64l24 12 31-16v20l-31 16-24-12z"/><path class="tf-top" d="M100 64l31-16 24 12-31 16z"/><path class="tf-edge" d="M124 76v20"/>'
         '<g class="tf-motion"><path class="tf-flow" d="M77 45l23 12"/><path class="tf-flow" d="M89 57l11 0-5-10"/></g>'),
        ('按需接收区间', '可分段源站 → 对应字节范围', '源站支持 Range 时可并行接收不同字节范围；不支持分段时，按适用协议及策略下载。',
         '<path class="tf-side" d="M15 67l64 31 70-35v8l-70 35-64-31z"/><path class="tf-top" d="M15 67l70-35 64 31-70 35z"/>'
         '<g class="tf-motion"><path class="tf-piece" d="M23 52l35-18 23 11-35 18z"/><path class="tf-piece" d="M64 31l23-12 23 11-23 12z"/><path class="tf-piece" d="M50 66l35-18 23 11-35 18z"/><path class="tf-piece" d="M91 45l23-12 23 11-23 12z"/></g>'),
        ('保存到本地文件', '已接收字节 → 目标文件对应位置', '分段数据可按偏移写入目标文件。适用下载任务支持断点记录及完整性校验；下载完成后从设备打开文件。',
         '<path class="tf-side" d="M20 72l56 27 71-36v9l-71 36-56-27z"/><path class="tf-top" d="M20 72l71-36 56 27-71 36z"/>'
         '<g class="tf-motion"><path class="tf-side" d="M36 43l43 21 53-27v14L79 78 36 57z"/><path class="tf-top" d="M36 43L89 16l43 21-53 27z"/><path class="tf-edge" d="M50 50l53-27m-40 34 53-27M79 64v14"/><path class="tf-flow" d="M76 37l8 4 15-14"/></g>'),
    ]
    cards = []
    for i, (title, relation, desc, art) in enumerate(steps, 1):
        cards.append(
            '<li class="tf-step" data-transfer-step>'
            f'<div class="tf-meta"><span class="tf-num">0{i}</span><button type="button" class="tf-select" data-transfer-select aria-label="查看第{i}步：{esc(title)}" aria-pressed="false" hidden>聚焦本步</button></div>'
            '<svg class="tf-graphic" viewBox="0 0 164 116" width="164" height="116" aria-hidden="true" focusable="false">'
            + art + '</svg>'
            f'<h3>{esc(title)}</h3><p class="tf-relation">{esc(relation)}</p><p class="tf-desc">{esc(desc)}</p></li>'
        )
    return (
        '<div class="transfer-story" data-transfer-story>'
        '<div class="tf-head"><div><span class="tf-kicker">客户端内部处理流程</span><strong>四步，一次本地下载</strong></div>'
        '<span class="tf-boundary">源站 ⇄ 你的设备 / 无文件中转</span></div>'
        '<ol class="tf-steps">' + ''.join(cards) + '</ol>'
        '<div class="tf-foot"><span>流程示意；非实时下载、非跑分。分片数与协议由实际任务决定。</span>'
        f'<a href="{esc(href("doc-engines"))}">阅读引擎工作方式</a></div>'
        '<p class="tf-announcement" data-transfer-status role="status" aria-live="polite"></p></div>'
    )
