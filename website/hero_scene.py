def hero_scene(facts, href):
    return '''<section class="hero-scene yg-scene" data-hero-scene aria-label="下载路径交互示意">
<div class="hs-meta"><span class="hs-display-title"><span class="hs-byte-mark" aria-hidden="true"><i></i><i></i><i></i><i></i><i></i><i></i></span><strong>本地传输展台</strong><span class="hs-meta-sub">LOCAL TRANSFER</span></span><button type="button" class="hs-meta-tag hs-play" data-hs-play aria-pressed="false" hidden>暂停演示</button></div>
<div class="hs-stage" data-hs-stage><canvas data-hs-canvas aria-hidden="true" hidden></canvas><ol class="hs-fallback" data-hs-fallback><li><strong>分享来源</strong><span>客户端识别链接、浏览目录。</span></li><li><strong>本机 TurboDL</strong><span>客户端向源端请求文件；支持 Range 时分段接收。</span></li><li><strong>本地文件</strong><span>写入目标位置并核验完整性。</span></li></ol></div>
<div class="hs-control-rail"><div class="hs-controls" role="group" aria-label="查看下载步骤" data-hs-controls hidden>
<button type="button" data-hs-step="0" aria-pressed="true"><span>01</span><strong>解析</strong></button><button type="button" data-hs-step="1" aria-pressed="false"><span>02</span><strong>传输</strong></button><button type="button" data-hs-step="2" aria-pressed="false"><span>03</span><strong>保存</strong></button></div>
<div class="hs-timeline" data-hs-timeline hidden><label for="hs-scrub">流程时间轴</label><input id="hs-scrub" data-hs-scrub type="range" min="0" max="2799" step="1" value="150" aria-label="查看传输示意的任意时刻"><output data-hs-time aria-hidden="true">0.2 / 2.8 s</output></div>
<p class="hs-status" role="status" aria-atomic="true" data-hs-status>解析：客户端在本机识别分享并向网盘取得文件直链。</p>
<p class="hs-note">流程示意，自动播放可暂停；不联网、不测网速。</p></div>
</section>'''
