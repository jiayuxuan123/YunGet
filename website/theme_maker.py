from pathlib import Path
import json,re
from sitekit import esc


def theme_maker(facts,href):
    guide=href('doc-custom-ui')+'#一-打开-yunui-专业工作室'
    try:
        text=(Path(__file__).resolve().parent.parent/'docs'/'CUSTOM_UI.md').read_text(encoding='utf-8')
        spec=json.loads(text.split('## 二、YunUI Theme Spec v2 结构',1)[1].split('```json',1)[1].split('```',1)[0])
        if spec['version']!=2 or not isinstance(spec['style'],dict): raise ValueError('Spec')
        for mode in ('light','dark'):
            if not all(re.fullmatch(r'#[0-9a-fA-F]{6}',spec['palettes'][mode][k]) for k in ('canvas','surface','surfaceRaised','ink','border','accent','accentHover','accentSoft','onAccent','secondary')): raise ValueError('Palette')
    except (OSError,ValueError,KeyError,IndexError,TypeError,AssertionError):
        return f'<div class="yunui-card"><h3>主题工作室</h3><p>未取得官方 Spec v2 示例，不导出未知格式。</p><a href="{esc(guide)}">完整指南 →</a></div>'
    data=json.dumps(spec,ensure_ascii=False,separators=(',',':')).replace('<','\\u003c')
    return ('<div class="yunui-card theme-maker" data-theme-maker><div class="yunui-card-head"><h3>做一套自己的主题</h3><span class="small muted">官方 Spec v2</span></div>'
        '<p>修改色彩与形体参数，预览并导出主题 JSON；其余字段保留官方示例。</p><script type="application/json" data-tm-spec>'+data+'</script>'
        '<div data-tm-controls hidden><div class="tm-controls"><label>编辑色板<select data-tm-mode><option value="light">浅色</option><option value="dark">深色</option></select></label><label>强调色<input type="color" data-tm-color></label>'
        '<label>卡片圆角 <output data-tm-card-value></output><input type="range" min="0" max="28" data-tm-card></label><label>按钮圆角 <output data-tm-button-value></output><input type="range" min="0" max="24" data-tm-button></label>'
        '<label>进度条<select data-tm-progress><option value="wave">波浪</option><option value="linear">直线</option><option value="segmented">分段</option></select></label><label>导航<select data-tm-nav><option value="pill">胶囊</option><option value="indicator">指示条</option><option value="minimal">极简</option></select></label></div>'
        '<div class="tm-preview" data-tm-preview aria-label="组件样式示例"><div class="tm-preview-nav"><strong>下载</strong><span>设置</span></div><div class="tm-preview-card"><small>样式示意 · 非下载状态</small><strong>sample.bin</strong><div class="tm-preview-progress"><i></i></div><span class="tm-preview-button">操作按钮样式</span></div></div>'
        '<p class="small" data-tm-contrast></p><div class="tm-actions"><button type="button" class="button button-primary" data-tm-export>导出 JSON</button><button type="button" class="button" data-tm-copy>复制</button><button type="button" class="button" data-tm-reset>恢复示例</button></div><details data-tm-details><summary>查看配置</summary><textarea class="mono tm-json" data-tm-json rows="8" readonly aria-label="Theme Spec v2 JSON"></textarea></details><p role="status" aria-live="polite" data-tm-status></p></div>'
        '<p class="small muted" data-tm-fallback>网页预览需要 JavaScript；仍可查阅完整指南。</p><p class="small muted">这是官方示例上的完整主题，导入可能替换当前主题或首页布局，请先备份。本页未进行实体设备导入验证；预览不会改动本机应用。</p>'
        f'<a href="{esc(guide)}">查看 Android / Windows 官方导入路径 →</a></div>')
