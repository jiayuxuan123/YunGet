from sitekit import esc


def workflow_demo(facts, href):
    blocks = ''.join('<span data-wf-block="{}" data-filled="{}">{:02d}</span>'.format(i, 'yes' if i < 3 else 'no', i + 1) for i in range(8))
    return f'''<section id="workflow-demo" class="workflow-demo" data-workflow-demo aria-labelledby="wf-title"><div class="wrap wf-layout">
<div class="wf-intro"><p class="wf-kicker">动手试一试 / 断点续传</p><h2 id="wf-title">断开之后，从哪里继续？</h2><p>假设文件已经收到 3 片。试着中断一次，看看恢复时还需要哪几片。</p><p class="wf-links"><a href="{esc(href('doc-guide'))}">阅读使用说明</a><a href="{esc(href('download'))}">下载客户端</a></p></div>
<div class="wf-console"><div class="wf-file"><strong>分片样本</strong><span>8 KiB / 8 片</span></div><div class="wf-scene" aria-hidden="true"><div class="wf-file-map">{blocks}</div><div class="wf-key"><span class="wf-key-full">已收到</span><span class="wf-key-gap">待补齐</span><span>每片 1 KiB</span></div></div>
<p class="wf-count"><strong data-wf-count>3 / 8</strong> 片已收到</p><p class="wf-status" role="status" aria-atomic="true" data-wf-status>已收到前 3 片；还有 5 片等待读取。</p>
<button type="button" class="wf-action" data-wf-action hidden>模拟中断</button>
<noscript><p>中断时保留前 3 片。恢复时只读取其余 5 片，不从头开始。</p></noscript>
<p class="wf-note">浏览器内存中的示例。不会读取你的文件或发起下载，也不测量引擎性能。动画仅说明分片落位，不代表下载速度或已写入磁盘。刷新网页将重置样本。</p></div></div></section>'''
