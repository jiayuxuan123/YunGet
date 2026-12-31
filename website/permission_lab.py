from sitekit import esc

def permission_lab(facts,href):
    fields=[('脚本声明','脚本申请 fs',True),('宿主上限','宿主允许 fs',True),('用户确认','用户同意 fs',False)]
    cards=''.join(f'<span class="pl-layer" data-pl-layer="{i}" data-open="{str(on).lower()}"><b>0{i+1}</b> {label}</span>' for i,(label,_,on) in enumerate(fields))
    btns=''.join(f'<button type="button" data-pl-gate aria-pressed="{str(on).lower()}"><strong>{label}</strong><small>{detail}</small><b data-pl-state aria-hidden="true">{"是" if on else "否"}</b></button>' for label,detail,on in fields)
    return f'<section class="permission-lab" data-permission-lab aria-label="插件授权模型示意"><div><p class="pl-kicker">ABI v2 · 文档机制</p><h3>脚本不能替自己授权。</h3><p>假设插件申请敏感能力 <code>fs</code>。三个条件必须同时成立；点任一层，检查授权结果。</p><p><a href="{esc(href("doc-plugin-security"))}">安全模型</a> · <a href="{esc(href("doc-plugin-api"))}">API 参考</a></p></div><div class="pl-console"><div class="pl-scene" aria-hidden="true">{cards}</div><div class="pl-controls" role="group" aria-label="假设的授权条件" data-pl-controls hidden>{btns}</div><p class="pl-result" data-pl-result role="status" aria-atomic="true">示例未授予 fs：用户尚未确认。</p><p class="pl-note">仅计算布尔交集，不执行插件或读写文件。即使授予 fs，也仅限该插件沙箱目录；不代表操作系统容器隔离。</p></div></section>'
