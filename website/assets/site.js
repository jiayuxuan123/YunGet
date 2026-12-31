/* 云取 YunGet 官网交互脚本（零依赖） */
(function () {
  "use strict";

  var root = document.documentElement;
  var head = document.querySelector("[data-site-head]");
  var navToggle = document.querySelector(".nav-toggle");
  var mainNav = document.getElementById("site-nav");
  var systemDark = window.matchMedia("(prefers-color-scheme: dark)");
  var themeButtons = Array.prototype.slice.call(document.querySelectorAll("[data-theme-toggle]"));
  var skinSelects = Array.prototype.slice.call(document.querySelectorAll("[data-yun-skin-select]"));
  var validSkins = ["yunget-3", "yunget-blue", "rune-obsidian", "editorial-ink", "yunget-paper"];

  function currentSkin() {
    var attr = root.getAttribute("data-yun-theme");
    return validSkins.indexOf(attr) >= 0 ? attr : "yunget-3";
  }

  function effectiveDark() {
    var chosen = root.getAttribute("data-theme");
    if (chosen === "dark") return true;
    if (chosen === "light") return false;
    return systemDark.matches;
  }

  function syncThemeMedia(dark) {
    Array.prototype.forEach.call(
      document.querySelectorAll("img[data-dark-src][data-light-src]"),
      function (img) {
        var prefix=dark?"data-dark-":"data-light-";["width","height"].forEach(key=>{const dim=img.getAttribute(prefix+key);if(dim&&/^\d+$/.test(dim)&&Number(dim)>0)img.setAttribute(key,dim);});
        var nextSrc = dark ? img.getAttribute("data-dark-src") : img.getAttribute("data-light-src");
        if (nextSrc && img.getAttribute("src") !== nextSrc) {
          img.setAttribute("src", nextSrc);
        }
        var previewLink = img.closest("a[data-full-preview]");
        if (previewLink && nextSrc) previewLink.setAttribute("href", nextSrc);
      }
    );
  }

  function syncEmbeddedYunUI(skin, dark) {
    var appearance = dark ? "dark" : "light";
    var targets = document.querySelectorAll(".yu-embed-host, [data-yunui-outline-host]");
    Array.prototype.forEach.call(targets, function (el) {
      if (window.YunUI && typeof window.YunUI.applyTheme === "function" && typeof window.YunUI.getThemeById === "function") {
        window.YunUI.applyTheme(el, window.YunUI.getThemeById(skin), appearance);
      } else {
        el.setAttribute("data-yun-theme", skin);
        el.setAttribute("data-yun-appearance", appearance);
      }
    });
  }

  function syncTheme() {
    var dark = effectiveDark();
    var skin = currentSkin();
    root.setAttribute("data-yun-theme", skin);
    root.setAttribute("data-yun-appearance", dark ? "dark" : "light");
    themeButtons.forEach(function (button) {
      button.setAttribute("aria-pressed", dark ? "true" : "false");
      button.setAttribute("aria-label","深色主题");button.title=dark?"切换到浅色主题":"切换到深色主题";
    });
    skinSelects.forEach(function (sel) {
      if (sel.value !== skin) sel.value = skin;
    });
    var canvas=getComputedStyle(root).getPropertyValue("--yu-canvas").trim();var value=/^#[0-9a-f]{6}$/i.test(canvas)?canvas:(dark?"#111620":"#F6F8FC");
    Array.prototype.forEach.call(
      document.querySelectorAll('meta[name="theme-color"]'),
      function (meta) {
        meta.setAttribute("content", value);
      }
    );
    syncThemeMedia(dark);
    syncEmbeddedYunUI(skin, dark);
  }

  themeButtons.forEach(function (button) {
    button.addEventListener("click", function () {
      var next = effectiveDark() ? "light" : "dark";
      root.classList.add("theme-switching");
      root.setAttribute("data-theme", next);
      try {
        localStorage.setItem("theme", next);
      } catch (_) {}
      syncTheme();
      void root.offsetHeight;
      window.requestAnimationFrame(function () {
        root.classList.remove("theme-switching");
      });
    });
  });

  skinSelects.forEach(function (sel) {
    sel.addEventListener("change", function () {
      var nextSkin = validSkins.indexOf(sel.value) >= 0 ? sel.value : "yunget-3";
      root.setAttribute("data-yun-theme", nextSkin);
      try {
        localStorage.setItem("yunui_skin", nextSkin);
      } catch (_) {}
      syncTheme();
    });
  });

  if (systemDark.addEventListener) {
    systemDark.addEventListener("change", function () {
      var chosen = root.getAttribute("data-theme");
      if (chosen !== "light" && chosen !== "dark") syncTheme();
    });
  }
  syncTheme();
  window.addEventListener("DOMContentLoaded", function () {
    syncEmbeddedYunUI(currentSkin(), effectiveDark());
  });

  if (head) {
    var syncScroll = function () {
      head.toggleAttribute("data-scrolled", window.scrollY > 10);
    };
    window.addEventListener("scroll", syncScroll, { passive: true });
    syncScroll();
  }

  /* --------------------------------------------------- hero preview tabs */

  Array.prototype.forEach.call(document.querySelectorAll("[data-preview-root]"), function (box) {
    var tabs = Array.prototype.slice.call(box.querySelectorAll("[data-preview-tab]"));
    var panels = Array.prototype.slice.call(box.querySelectorAll("[data-preview-panel]"));
    function activate(target, moveFocus) {
      var idx = target.getAttribute("data-preview-tab");
      tabs.forEach(function (t) {
        var on = t.getAttribute("data-preview-tab") === idx;
        t.setAttribute("aria-selected", on ? "true" : "false");
        t.setAttribute("tabindex", on ? "0" : "-1");
      });
      panels.forEach(function (p) {
        p.hidden = p.getAttribute("data-preview-panel") !== idx;
      });
      box.dispatchEvent(new Event("studio-task-change"));
      if (moveFocus) target.focus();
    }
    tabs.forEach(function (tab, i) {
      tab.setAttribute("tabindex", tab.getAttribute("aria-selected") === "true" ? "0" : "-1");
      tab.addEventListener("click", function () { activate(tab, false); });
      tab.addEventListener("keydown", function (event) {
        var next = -1;
        if (event.key === "ArrowRight" || event.key === "ArrowDown") next = (i + 1) % tabs.length;
        else if (event.key === "ArrowLeft" || event.key === "ArrowUp") next = (i - 1 + tabs.length) % tabs.length;
        else if (event.key === "Home") next = 0;
        else if (event.key === "End") next = tabs.length - 1;
        if (next >= 0) {
          event.preventDefault();
          activate(tabs[next], true);
        }
      });
    });
    var tablist = box.querySelector("[role=tablist]");
    if (tablist && tabs.length) tablist.hidden = false;
    function followHash(){
      var match=location.hash.match(/^#preview-(?:tab|panel)-(\d+)$/);
      if(!match)return;
      var tab=tabs.find(function(t){return t.getAttribute("data-preview-tab")===match[1];});
      if(tab)activate(tab,false);
    }
    followHash();window.addEventListener("hashchange",followHash);
  });

  /* ----------------------------------------------------------- mobile nav */

  function setNav(open, restoreFocus) {
    if (!head || !navToggle) return;
    head.toggleAttribute("data-nav-open", open);
    navToggle.setAttribute("aria-expanded", open ? "true" : "false");
    navToggle.setAttribute("aria-label", open ? "关闭菜单" : "打开菜单");
    if (open && mainNav) {
      var firstLink = mainNav.querySelector("a");
      if (firstLink) { try { firstLink.focus({preventScroll:true}); } catch (_) { firstLink.focus(); } }
    } else if (restoreFocus) {
      try { navToggle.focus({preventScroll:true}); } catch (_) { navToggle.focus(); }
    }
  }

  if (navToggle && head && mainNav) {
    navToggle.addEventListener("click", function () {
      setNav(!head.hasAttribute("data-nav-open"), false);
    });
    head.addEventListener("keydown", function (event) {
      if (event.key === "Escape" && head.hasAttribute("data-nav-open")) setNav(false, true);
    });
    document.addEventListener("click", function (event) {
      if (head.hasAttribute("data-nav-open") && !head.contains(event.target)) setNav(false, false);
    });
    document.addEventListener("focusin", function(event) { if(head.hasAttribute("data-nav-open")&&!head.contains(event.target))setNav(false,false); });
    mainNav.addEventListener("click", function (event) {
      if (event.target.closest("a")) setNav(false, false);
    });
    window.addEventListener("resize", function () {
      if (window.innerWidth > 900 && head.hasAttribute("data-nav-open")) setNav(false, false);
    });
    head.setAttribute("data-nav-ready", "");
  }

  /* ----------------------------------------------------- local recognizer */

  var platforms = [
    { name: "夸克网盘", hosts: ["pan.quark.cn"] },
    { name: "UC 网盘", hosts: ["drive.uc.cn"] },
    { name: "迅雷网盘", hosts: ["pan.xunlei.com"] },
    { name: "百度网盘", hosts: ["pan.baidu.com", "yun.baidu.com"] },
    { name: "阿里云盘", hosts: ["alipan.com", "aliyundrive.com"] },
    { name: "123 云盘", hosts: ["123pan.com", "123pan.cn", "123684.com", "123865.com", "123912.com"] },
    { name: "139 网盘（和彩云）", hosts: ["caiyun.139.com", "yun.139.com"] },
    { name: "115 网盘", hosts: ["115.com", "115cdn.com", "anxia.com"] },
    { name: "天翼云盘", hosts: ["cloud.189.cn"] },
    { name: "腾讯微云", hosts: ["share.weiyun.com", "weiyun.com"] },
    { name: "联通沃盘", hosts: ["pan.wo.cn"] },
    { name: "PikPak", hosts: ["mypikpak.com", "pikpak.me"] },
    { name: "小飞机盘", hosts: ["feijix.com", "share.feijipan.com", "feijipan.com"] },
    { name: "城通网盘", hosts: ["ctfile.com", "ctdisk.com", "474b.com", "545c.com", "72k.us"] },
    { name: "光鸭云盘", hosts: ["guangya.com"] },
    { name: "蓝奏云", hosts: ["lanzou.com", "lanzoui.com", "lanzoux.com", "lanzouv.com", "lanzouw.com", "lanzouy.com", "lanzouj.com", "lanzouq.com", "lanzoum.com"] },
    { name: "蓝奏云优享版", hosts: ["ilanzou.com"] }
  ];

  var details={};try{details=JSON.parse(document.querySelector("[data-resolver-platforms]")?.textContent||"{}")}catch(_){}
  var form = document.querySelector("[data-resolver]");
  var input = document.getElementById("share-input");
  var result = document.querySelector("[data-resolver-result]");

  function ownHost(host, base) {
    return host === base || host.slice(-(base.length + 1)) === "." + base;
  }

  function platformFor(host) {
    for (var i = 0; i < platforms.length; i += 1) {
      for (var j = 0; j < platforms[i].hosts.length; j += 1) {
        if (ownHost(host, platforms[i].hosts[j])) return platforms[i];
      }
    }
    return null;
  }

  function extractLink(text) {
    var match = String(text || "").match(/https?:\/\/[^\s，,、<>"']+/i);
    return match ? match[0].replace(/[)）\]】]+$/, "") : null;
  }

  function extractCode(text) {
    var match = String(text || "").match(/(?:提取码|密码|访问码|code|pwd)\s*[:：=]?\s*([a-zA-Z0-9]{4,8})/i);
    if (match) return match[1];
    match = String(text || "").match(/[（(]\s*([a-zA-Z0-9]{4})\s*[)）]/);
    return match ? match[1] : "";
  }

  function setStatus(cls, text) {
    if (!result) return;
    result.replaceChildren();
    var p = document.createElement("p");
    p.className = cls;
    p.textContent = text;
    result.appendChild(p);
  }

  var identify = form && form.querySelector("[data-identify]");
  var fallback = document.querySelector("[data-resolver-fallback]");
  if (form && input && result && identify) {
    function identifyShare() {
      var text = input.value.trim();
      var link = extractLink(text);
      if (!link) {
        setStatus("resolver-warn", "未检测到 http/https 链接，请粘贴完整分享链接或文案。");
        return;
      }
      var host = "";
      try {
        host = new URL(link).hostname.toLowerCase();
      } catch (_) {
        setStatus("resolver-warn", "链接格式无法解析，请检查是否粘贴完整。");
        return;
      }
      var platform = platformFor(host);
      if (!platform) {
        setStatus("resolver-warn", "域名 " + host + " 暂不在快捷识别表中，仍可粘贴到云取客户端或通过插件尝试解析。");
        return;
      }
      var code = extractCode(text);
      setStatus(
        "resolver-ok",
        "域名匹配：" + platform.name + "（" + host + "）" + (code ? " · 已检测到提取码" : "") + " · 未验证文件或直链，请在云取客户端尝试解析。"
      );
      const detail=details[platform.name];if(detail){const meta=document.createElement('p');meta.className='resolver-meta';meta.textContent='登录方式：'+detail.login+'；客户端能力：'+detail.capabilities;result.append(meta);}
    }
    form.querySelector('[data-resolver-clear]')?.addEventListener('click',()=>{input.value='';setStatus("resolver-idle","仅在本页识别；目录浏览与下载请使用云取客户端。");input.focus()});
    identify.addEventListener("click", identifyShare);
    input.addEventListener("keydown", function (event) {
      if (event.key === "Enter" && !event.isComposing && event.keyCode !== 229) { event.preventDefault(); identifyShare(); }
    });
    input.addEventListener("input", function () {
      if (!input.value.trim()) {
        setStatus("resolver-idle", "仅在本页识别；目录浏览与下载请使用云取客户端。");
      } else {setStatus("resolver-idle", "链接已更新，点击识别平台。");}
    });
    const providerButtons=Array.from(document.querySelectorAll('[data-provider-choice]'));for(const b of providerButtons){b.disabled=false;b.addEventListener('click',()=>{const name=b.dataset.providerChoice,d=details[name];if(!d)return;providerButtons.forEach(x=>x.setAttribute('aria-pressed',String(x===b)));setStatus('resolver-idle',name+' · 客户端登录方式：'+d.login+'。能力：'+d.capabilities+'。仅为文档声明，未请求该网盘。')})}
    input.addEventListener('input',()=>providerButtons.forEach(x=>x.setAttribute('aria-pressed','false')));
    form.hidden = false;
    if (fallback) fallback.hidden = true;
  }

  /* ------------------------------------------------------------ docs TOC */

  Array.from(document.querySelectorAll('.doc-aside details')).forEach(function(d){var m=window.matchMedia(d.closest('.doc-page-toc')?'(min-width:1240px)':'(min-width:961px)');var sync=function(){d.open=m.matches};sync();if(m.addEventListener)m.addEventListener('change',sync);else if(m.addListener)m.addListener(sync);});
  var tocLinks = Array.prototype.slice.call(document.querySelectorAll('.toc a[href^="#"]'));
  var tocMap = {};
  tocLinks.forEach(function (link) {
    var id = decodeURIComponent(link.getAttribute("href").slice(1));
    if (document.getElementById(id)) tocMap[id] = link;
  });
  if (tocLinks.length) {
    var tocFrame = 0;
    var updateToc = function () {
      tocFrame = 0;
      var active = "";
      Object.keys(tocMap).forEach(function (id) {
        var h = document.getElementById(id);
        if (h && h.getBoundingClientRect().top <= 120) active = id;
      });
      tocLinks.forEach(function (l) { l.removeAttribute("aria-current"); });
      if (active && tocMap[active]) tocMap[active].setAttribute("aria-current", "location");
    };
    var queueToc = function () {
      if (!tocFrame) tocFrame = window.requestAnimationFrame(updateToc);
    };
    window.addEventListener("scroll", queueToc, { passive: true });
    window.addEventListener("resize", queueToc);
    updateToc();
  }

  /* --------------------------------------------------- YunUI Outline Lab */

  var outlinePresets = {
    download: [
      "box TurboDL 任务策略",
      "  field [field=save_dir] 保存目录",
      "  slider [field=conns] 并发连接: 1..512=64 · 路",
      "  toggle [field=adaptive] {on} 启用自适应并发",
      "  toggle [field=sha256] {on} 下载后校验 SHA-256",
      "  button [action=engine.apply] {primary} 应用引擎参数"
    ].join("\n"),
    card: [
      "box 自定义首页快捷卡片",
      "  field [field=title] 卡片标题",
      "  toggle [field=show_speed] {on} 显示实时速度曲线",
      "  slider [field=radius] 圆角半径: 4..24=14 · px",
      "  button [action=theme.preview] {primary} 预览卡片布局"
    ].join("\n"),
    ai: [
      "box 任务调度面板",
      "  field [field=prompt] 目标文件或分享链接",
      "  toggle [field=auto_extract] {on} 自动解压归档",
      "  slider [field=priority] 队列优先级: 1..10=8",
      "  button [action=ai.dispatch] {primary} 生成执行计划"
    ].join("\n")
  };

  var playground = document.querySelector("[data-yunui-playground]");
  if(playground&&window.YunUI&&typeof window.YunUI.mountOutline==="function"){playground.hidden=false;document.querySelector("[data-yunui-fallback]")?.setAttribute("hidden","")}
  if (playground) {
    var editor = playground.querySelector("[data-outline-input]");
    var host = playground.querySelector("[data-yunui-outline-host]");
    var logEl = playground.querySelector("[data-outline-log]");
    var presetBtns = Array.prototype.slice.call(playground.querySelectorAll("[data-outline-preset]"));
    var fieldState = {};

    var renderOutlineSource = function () {
      if (!editor || !host || !window.YunUI || typeof window.YunUI.mountOutline !== "function") return;
      var skin = currentSkin();
      var appearance = effectiveDark() ? "dark" : "light";
      try {
        window.YunUI.mountOutline(host, editor.value, {
          theme: skin,
          appearance: appearance,
          onFieldChange: function (id, value) {
            fieldState[id] = value;
            if (logEl) logEl.textContent = "onFieldChange → " + id + " = " + JSON.stringify(value);
          },
          onActionId: function (id) {
            if (logEl) logEl.textContent = "onActionId → " + id + " · 当前状态 " + JSON.stringify(fieldState);
          }
        });
      } catch (err) {
        if (logEl) logEl.textContent = "Outline 渲染异常：" + (err && err.message ? err.message : String(err));
      }
    };

    if (editor) {
      editor.value = outlinePresets.download;
      let outlineTimer=0;editor.addEventListener("input", e=>{if(e.isComposing)return;clearTimeout(outlineTimer);outlineTimer=setTimeout(renderOutlineSource,90);});editor.addEventListener("compositionend",()=>{clearTimeout(outlineTimer);outlineTimer=setTimeout(renderOutlineSource,90)});
    }
    presetBtns.forEach(function (btn) {
      btn.addEventListener("click", function () {
        var key = btn.getAttribute("data-outline-preset");
        if (!outlinePresets[key] || !editor) return;
        presetBtns.forEach(function (b) {
          b.setAttribute("aria-pressed", b === btn ? "true" : "false");
        });
        fieldState = {};
        editor.value = outlinePresets[key];
        renderOutlineSource();
        if (logEl) logEl.textContent = "已切换预设：" + btn.textContent;
      });
    });

    if (document.readyState === "loading") {
      document.addEventListener("DOMContentLoaded", renderOutlineSource, { once: true });
    } else {
      renderOutlineSource();
    }
  }

  /* ----------------------------------------------------------- code copy */

  Array.prototype.forEach.call(document.querySelectorAll("pre"), function (pre) {
    var rawText = pre.querySelector("code")?.textContent || pre.textContent;
    var button = document.createElement("button");
    button.type = "button";
    button.className = "copy";
    button.textContent = "复制";
    button.setAttribute("aria-label", "复制代码");
    var resetCopy=0,copySeq=0;
    button.setAttribute('aria-live','polite');
    button.addEventListener('click',function(){
      var seq=++copySeq;window.clearTimeout(resetCopy);
      var done=function(msg,state){
        if(seq!==copySeq)return;
        button.textContent=msg;button.dataset.copyState=state;button.setAttribute('aria-label','复制代码：'+msg);
        resetCopy=window.setTimeout(function(){button.textContent='复制';delete button.dataset.copyState;button.setAttribute('aria-label','复制代码');},1700);
      };
      if(navigator.clipboard&&navigator.clipboard.writeText)navigator.clipboard.writeText(rawText).then(function(){done('已复制','ok');},function(){done('未复制','error');});
      else done('未复制','error');
    });
    var box = pre.parentElement;
    var cap = box && box.classList && box.classList.contains("code") ? box.querySelector(".code-cap") : null;
    if (cap) {
      cap.appendChild(button);
    } else {
      pre.style.paddingRight = "5.4rem";
      pre.appendChild(button);
    }
  });
})();

(function () {
  'use strict';
  function mount(root) {
    if (root.hasAttribute('data-wf-mounted')) return;
    var button = root.querySelector('[data-wf-action]'), count = root.querySelector('[data-wf-count]'), status = root.querySelector('[data-wf-status]');
    var cells = Array.from(root.querySelectorAll('[data-wf-block]'));
    if (!button || !count || !status || cells.length !== 8) return;
    var unit = 1024, size = cells.length * unit, source = new Uint8Array(size), target = new Uint8Array(size), filled = new Uint8Array(cells.length), phase = 0;
    for (var i = 0; i < size; i++) source[i] = (i * 17 + Math.floor(i / unit) * 7 + 11) % 251;
    function fill(k) {
      if (filled[k]) return;
      var start = k * unit;
      target.set(source.subarray(start, start + unit), start);
      filled[k] = 1;
    }
    function clearArrival(){ cells.forEach(function(c){ delete c.dataset.wfArrival; }); }
    function start(){ phase=0; clearArrival(); target.fill(0); filled.fill(0); for(var k=0;k<3;k++)fill(k); root.dataset.wfPhase="ready"; }
    function paint(message, label) {
      cells.forEach(function (c, k) { c.dataset.filled = filled[k] ? 'yes' : 'no'; });
      count.textContent = String(filled.reduce(function (n, v) { return n + v; }, 0)) + ' / 8';
      button.textContent = label;
      status.textContent = message;
    }
    function haltMotion(){root.removeAttribute('data-wf-animate');clearArrival();}
    var scene=root.querySelector('.wf-scene')||root,sceneVisible=false;if(window.IntersectionObserver)new IntersectionObserver(function(entries){sceneVisible=entries[entries.length-1].isIntersecting;if(!sceneVisible)haltMotion();},{threshold:[0,.01]}).observe(scene);window.addEventListener('pagehide',haltMotion);document.addEventListener('yunget:dialogchange',haltMotion);
    document.addEventListener('visibilitychange',function(){if(document.hidden)haltMotion();});
    var reduce = window.matchMedia && matchMedia('(prefers-reduced-motion: reduce)');
    if(reduce && reduce.addEventListener)reduce.addEventListener('change',function(){if(reduce.matches)haltMotion();});
    cells.forEach(function(cell){cell.addEventListener('animationend',function(){delete cell.dataset.wfArrival;if(cells.every(c=>!c.dataset.wfArrival))root.removeAttribute('data-wf-animate');});});
    button.addEventListener('click',function(){
      clearArrival();
      if(sceneVisible&&!document.hidden&&!(reduce&&reduce.matches)&&!document.querySelector('dialog[open]'))root.setAttribute('data-wf-animate','');else root.removeAttribute('data-wf-animate');
      if(phase===0){
        phase=1; root.dataset.wfPhase='paused';
        paint('已中断。前 3 片保留在内存中；待补第 4 至 8 片。','从断点继续');
      }else if(phase===1){
        var fresh=[];
        filled.forEach(function(v,k){if(v===0){fill(k);if(filled[k])fresh.push(k);}});
        phase=2;
        var ok=target.every(function(v,j){return v===source[j];});
        if(ok)fresh.forEach(function(k){cells[k].dataset.wfArrival='yes';});
        root.dataset.wfPhase=ok?'complete':'error';
        paint(ok?'本次只补 '+fresh.length+' 片，8,192 字节已与原样本逐一核对。':'样本比对失败。可重置示例后再试。','重新体验');
      }else{start();paint('已收到前 3 片；还有 5 片等待读取。','模拟中断');}
    });
    start(); button.hidden = false; root.setAttribute('data-wf-mounted', '');
  }
  function init() { document.querySelectorAll('[data-workflow-demo]').forEach(mount); }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init, { once: true }); else init();
}());

;(function () {
  'use strict';
  const reduce = matchMedia('(prefers-reduced-motion: reduce)');
  const home = document.querySelector('.page-canvas[data-page="home"]');
  const head = document.querySelector('[data-site-head]');
  const canvas=document.querySelector('.page-canvas');const headingGroups=canvas?Array.from(canvas.querySelectorAll('.section > .wrap > .section-head, .closing-copy, .dl-chapter-head, .doc-catalog-group>header')):[];
  const running = new Map(), seen = new WeakSet();
  let observer;
  function stop(group) {
    const effects = running.get(group);
    running.delete(group);
    if (effects) effects.forEach(effect => effect.cancel());
    group.removeAttribute('data-yg-revealing');
    if (observer && seen.has(group)) observer.unobserve(group);
  }
  function stopAll() { Array.from(running.keys()).forEach(stop); }
  const easing = 'cubic-bezier(.16,1,.3,1)';
  function reveal(group) {
    if (reduce.matches || document.hidden || seen.has(group) || (document.activeElement && group.contains(document.activeElement))) return;
    seen.add(group);
    const nodes = Array.from(group.querySelectorAll(':scope > h2, :scope > p')).slice(0,2);
    const effects = [];
    group.setAttribute('data-yg-revealing','');
    nodes.forEach((node,i) => {
      const effect = node.animate([{transform:`translateY(${i ? 7 : 13}px)`},{transform:'none'}],
        {duration:i ? 520 : 650,delay:i * 65,easing,fill:'backwards'});
      effects.push(effect);
    });
    if (!effects.length) { stop(group);return; }
    running.set(group,effects);
    effects[0].onfinish = () => { if (running.get(group) === effects) stop(group); };
  }
  if (window.IntersectionObserver && Element.prototype.animate) {
    observer = new IntersectionObserver(entries => {
      entries.forEach(entry => {
        if (!entry.isIntersecting) {if(running.has(entry.target))stop(entry.target);return;}
        if(entry.intersectionRatio >= .12) reveal(entry.target);
      });
    },{threshold:[0,.12]});
    headingGroups.forEach(group => {group.addEventListener('focusin',()=>stop(group));observer.observe(group);});
  }
  let iconEffect;
  document.addEventListener('click', event => {
    const button = event.target.closest && event.target.closest('[data-theme-toggle]');
    if (!button || reduce.matches || document.hidden || !Element.prototype.animate) return;
    const icon = button.querySelector(button.getAttribute('aria-pressed') === 'true' ? '.theme-sun' : '.theme-moon');
    if (!icon || !icon.getClientRects().length) return;
    if(iconEffect)iconEffect.cancel();
    iconEffect = icon.animate([{transform:'rotate(-30deg) scale(.82)'},{transform:'rotate(7deg) scale(1.08)',offset:.72},{transform:'none'}],{duration:370,easing});
  });
  function cancelMotion(){stopAll();if(iconEffect) {iconEffect.cancel();iconEffect=null;}}
  const motionChange=()=>{if(reduce.matches)cancelMotion();};
  if(reduce.addEventListener)reduce.addEventListener('change',motionChange);else if(reduce.addListener)reduce.addListener(motionChange);
  const chapterLinks=canvas?Array.from(canvas.querySelectorAll('.home-index a[href^="#"],.route-map a[href^="#"],.plugin-manifold a[href^="#"],.catalog-nav a[href^="#"],.docs-index a[href^="#"]')):[];
  const sections=canvas?Array.from(canvas.querySelectorAll('[id]')).filter(section=>chapterLinks.some(link=>link.getAttribute('href')==='#'+section.id)):[];
  let frame=0, lastId=null, lastProgress=-1;
  const withProgress=!!head&&!!canvas;
  function refresh(){
    frame=0;if(document.hidden)return;
    let progress=lastProgress,id=lastId;
    if(withProgress){
      const doc=document.scrollingElement || document.documentElement;
      const max=Math.max(0,doc.scrollHeight-doc.clientHeight);
      progress=max?Math.round(Math.min(1,Math.max(0,doc.scrollTop/max))*1000)/1000:0;
    }
    if(chapterLinks.length){
      const edge=(head?head.getBoundingClientRect().height:0)+22;
      id=null;
      sections.forEach(section=>{if(section.getClientRects().length&&section.getBoundingClientRect().top<=edge)id=section.id;});
    }
    if(withProgress && progress!==lastProgress){head.style.setProperty('--yg-read-progress',String(progress));head.setAttribute('data-yg-progress','');lastProgress=progress;}
    if(chapterLinks.length && id!==lastId){chapterLinks.forEach(link=>{if(link.getAttribute('href')==='#'+id)link.setAttribute('aria-current','location');else link.removeAttribute('aria-current');});lastId=id;}
  }
  function queue(){if(!frame&&!document.hidden)frame=requestAnimationFrame(refresh);}
  if(withProgress||chapterLinks.length){addEventListener('scroll',queue,{passive:true});addEventListener('resize',queue,{passive:true}); if(window.ResizeObserver)new ResizeObserver(queue).observe(document.body);queue();}
  document.addEventListener('visibilitychange',()=>{if(document.hidden){cancelMotion();if(frame)cancelAnimationFrame(frame);frame=0;}else queue();});
}());

(function(){
 'use strict';
 function mount(root){
  if(root.hasAttribute('data-transfer-mounted'))return;
  var cards=Array.from(root.querySelectorAll('[data-transfer-step]'));
  var buttons=cards.map(function(c){return c.querySelector('[data-transfer-select]');});
  var status=root.querySelector('[data-transfer-status]');
  if(cards.length!==4||buttons.some(function(b){return !b;})||!status)return;
  function select(i){
   cards.forEach(function(c,j){c.classList.toggle('is-active',j===i);buttons[j].setAttribute('aria-pressed',String(j===i));});
   status.textContent='当前聚焦第'+(i+1)+'步：'+cards[i].querySelector('h3').textContent;
  }
  buttons.forEach(function(b,i){b.addEventListener('click',function(){select(i);});b.hidden=false;});
  root.setAttribute('data-transfer-mounted','');
  var entered=false, timer=0, media=window.matchMedia && matchMedia('(prefers-reduced-motion:no-preference) and (forced-colors:none)');
  function stop(){if(timer)clearTimeout(timer);timer=0;root.removeAttribute('data-tf-enter');}
  if(window.IntersectionObserver && media){
    new IntersectionObserver(function(entries){
      var seen=entries.some(function(e){return e.isIntersecting;});
      if(!seen || document.hidden || !media.matches){stop();return;}
      if(!entered){entered=true;root.setAttribute('data-tf-enter','');timer=setTimeout(stop,800);}
    },{threshold:.12}).observe(root);
    document.addEventListener('visibilitychange',function(){if(document.hidden)stop();});
    if(media.addEventListener)media.addEventListener('change',stop);else if(media.addListener)media.addListener(stop);
    root.addEventListener('focusin',stop);
  }
 }
 function init(){document.querySelectorAll('[data-transfer-story]').forEach(mount);}
 if(document.readyState==='loading')document.addEventListener('DOMContentLoaded',init,{once:true});else init();
}());


(function(){
 'use strict';
 const studio=document.querySelector('.studio-workbench'), chooser=studio?.querySelector('.studio-device-switch');if(!studio||!chooser)return;
 const picks=Array.from(chooser.querySelectorAll('[data-studio-choice]')),mobile=matchMedia('(max-width:760px)');let selected=mobile.matches?'android':'windows',touched=false;
 function show(){const panel=studio.querySelector('[data-preview-panel]:not([hidden])');if(!panel)return;const available=['windows','android'].filter(key=>panel.querySelector('[data-studio-platform="'+key+'"]'));if(!available.includes(selected))selected=available[0]||'android';studio.dataset.studioDevice=selected;picks.forEach(b=>{b.disabled=!available.includes(b.dataset.studioChoice);b.setAttribute('aria-pressed',String(b.dataset.studioChoice===selected));});}
 picks.forEach(b=>b.addEventListener('click',()=>{selected=b.dataset.studioChoice;touched=true;show();}));studio.addEventListener('studio-task-change',show);const mediaChange=()=>{if(!touched)selected=mobile.matches?'android':'windows';show();};if(mobile.addEventListener)mobile.addEventListener('change',mediaChange);else if(mobile.addListener)mobile.addListener(mediaChange);show();chooser.hidden=false;
 let fxTimer=0;const reduce=matchMedia('(prefers-reduced-motion:reduce)');const stopFx=()=>{clearTimeout(fxTimer);fxTimer=0;studio.removeAttribute('data-studio-motion')};const animateTask=()=>{const r=studio.getBoundingClientRect();if(reduce.matches||document.hidden||r.bottom<=0||r.top>=innerHeight)return;stopFx();studio.setAttribute('data-studio-motion','');fxTimer=setTimeout(stopFx,350)};studio.addEventListener('studio-task-change',animateTask);picks.forEach(b=>b.addEventListener('click',animateTask));if(window.IntersectionObserver)new IntersectionObserver(es=>{if(!es.some(e=>e.isIntersecting))stopFx()}).observe(studio);document.addEventListener('visibilitychange',()=>{if(document.hidden)stopFx()});if(reduce.addEventListener)reduce.addEventListener('change',stopFx);else if(reduce.addListener)reduce.addListener(stopFx);
 const dialog=studio.querySelector('[data-studio-lightbox]'),view=dialog?.querySelector('[data-studio-view]'),original=dialog?.querySelector('[data-studio-original]'),close=dialog?.querySelector('[data-studio-close]'),caption=dialog?.querySelector('#studio-lightbox-title');
 if(!dialog||!view||!original||!close||!caption||!dialog.showModal)return;
 let origin=null;const product=studio.closest('.product-studio'),scale=dialog.querySelector('[data-studio-scale]');const setScale=actual=>{dialog.dataset.studioScale=actual?'actual':'fit';if(scale){scale.textContent=actual?'适合宽度':'原尺寸';scale.setAttribute('aria-pressed',String(actual))}};scale?.addEventListener('click',()=>{setScale(dialog.dataset.studioScale!=='actual');view.scrollTop=0;view.scrollLeft=0});
 product.addEventListener('click',event=>{const a=event.target.closest?.('a[data-full-preview]');if(!a||event.button!==0||event.ctrlKey||event.metaKey||event.shiftKey||event.altKey)return;const src=a.getAttribute('href'),im=a.querySelector('img');if(!src||!im)return;const big=document.createElement('img');big.src=src;big.alt=im.alt;big.width=Number(im.getAttribute('width'))||1;big.height=Number(im.getAttribute('height'))||1;view.replaceChildren(big);setScale(false);original.setAttribute('href',src);caption.textContent=im.alt||'界面原图';origin=a;try{dialog.showModal();document.dispatchEvent(new Event('yunget:dialogchange'));event.preventDefault();view.scrollTop=0;close.focus({preventScroll:true});}catch(_){origin=null;}});
 close.addEventListener('click',()=>dialog.close());dialog.addEventListener('click',e=>{if(e.target===dialog)dialog.close();});dialog.addEventListener('close',()=>{view.replaceChildren();if(origin?.getClientRects().length)origin.focus({preventScroll:true});else studio.querySelector('[data-preview-tab][aria-selected=true]')?.focus();origin=null;});
}());

;(() => {
 'use strict';
 document.querySelectorAll('[data-catalog]').forEach(root=>{
  const box=root.querySelector('[data-catalog-search]'), input=box&&box.querySelector('input'),status=box&&box.querySelector('[data-catalog-status]');
  if(!box||!input||!status)return;
  const groups=[...root.querySelectorAll('[data-catalog-group]')],rows=[...root.querySelectorAll('.plugin-row')],platform=box.querySelector('[data-catalog-platform]'),clear=box.querySelector('[data-catalog-clear]'),empty=box.querySelector('[data-catalog-empty]');
  const norm=v=>String(v||'').normalize('NFKC').toLowerCase().trim(),index=rows.map(row=>({row,text:norm(row.textContent),platforms:(row.dataset.pluginPlatforms||'').split(/\s+/)}));
  const update=()=>{const terms=norm(input.value).split(/\s+/).filter(Boolean),p=platform?.value||'all';let count=0;for(const item of index){const passes=p==='all'||(p==='both'?item.platforms.includes('android')&&item.platforms.includes('windows'):item.platforms.includes(p));const show=passes&&terms.every(t=>item.text.includes(t));item.row.hidden=!show;if(show)count++}
    for(const group of groups){group.hidden=![...group.querySelectorAll('.plugin-row')].some(r=>!r.hidden);const link=[...root.querySelectorAll('.catalog-nav a')].find(a=>a.getAttribute('href')==='#'+group.id);if(link)link.hidden=group.hidden}
    status.textContent=count+' / '+rows.length+' 项';if(empty)empty.hidden=count>0;};
  input.addEventListener('input',update);platform?.addEventListener('change',update);clear?.addEventListener('click',()=>{input.value='';if(platform)platform.value='all';update();input.focus()});box.hidden=false;update();
  const showTarget=id=>{const target=document.getElementById(id);if(target&&root.contains(target)&&(target.hidden||target.closest('[hidden]'))){input.value='';if(platform)platform.value='all';update();return target}return null;};
  for(const a of document.querySelectorAll('.plugin-manifold a[href^="#"]'))a.addEventListener('click',()=>showTarget(a.hash.slice(1)));
  window.addEventListener('hashchange',()=>{const target=showTarget((function(){try{return decodeURIComponent(location.hash.slice(1))}catch{return ''}})());if(target)requestAnimationFrame(()=>target.scrollIntoView())});showTarget((function(){try{return decodeURIComponent(location.hash.slice(1))}catch{return ''}})());


 });
})();

;(() => {
 'use strict';
 const root=document.querySelector('[data-doc-finder]'), catalog=document.querySelector('.doc-catalog');
 if(!root||!catalog)return;
 const input=root.querySelector('[data-doc-find-input]'),clear=root.querySelector('[data-doc-find-clear]'),status=root.querySelector('[data-doc-find-status]'),list=root.querySelector('[data-doc-find-results]');
 if(!input||!clear||!status||!list)return;
 const normalize=s=>String(s||'').normalize('NFKC').toLowerCase().trim();
 const rows=Array.from(catalog.querySelectorAll('.doc-row>a')).map(a=>({href:a.getAttribute('href'),title:a.querySelector('.doc-row-title')?.textContent||a.textContent,blurb:a.querySelector('.doc-row-copy')?.textContent||'',index:normalize(a.textContent+' '+(a.getAttribute('href').includes('/faq/')||a.getAttribute('href').includes('/guide/')?'断点 续传 恢复':'') )}));
 const docCount=rows.length;const tpl=document.querySelector('[data-doc-topic-index]');if(tpl)for(const a of tpl.content.querySelectorAll('a'))rows.push({href:a.getAttribute('href'),title:a.textContent,blurb:a.dataset.docTitle,index:normalize(a.textContent+' '+a.dataset.docTitle)});
 function update(){const q=normalize(input.value),terms=q?q.split(/\s+/):[];list.replaceChildren();
  if(!terms.length){status.textContent='共 '+docCount+' 篇文档、'+(rows.length-docCount)+' 个小节。输入关键词查看匹配入口。';list.hidden=true;return;}
  const matches=rows.filter(row=>terms.every(x=>row.index.includes(x))).sort((a,b)=>{const score=r=>{const t=normalize(r.title);return(t===q?50:0)+(t.startsWith(q)?20:0)+terms.reduce((n,v)=>n+(t.includes(v)?4:0),0)};return score(b)-score(a)});const frag=document.createDocumentFragment();
  matches.slice(0,20).forEach(row=>{const li=document.createElement('li'),a=document.createElement('a'),name=document.createElement('strong'),desc=document.createElement('span');a.setAttribute('href',row.href);name.textContent=row.title;desc.textContent=row.blurb;a.append(name,desc);li.append(a);frag.append(li);});list.append(frag);list.hidden=!matches.length;status.textContent=matches.length?'匹配 '+matches.length+' 个入口'+(matches.length>20?'，显示前 20 项':''):'未找到匹配文档；可换关键词或浏览下面全部栏目。';
 }
 input.addEventListener('input',update);clear.addEventListener('click',()=>{input.value='';update();input.focus({preventScroll:true});});input.addEventListener('keydown',e=>{if(e.key==='Escape'&&input.value){e.preventDefault();input.value='';update();}});update();root.hidden=false;
})();

;(() => {
 const noMotion=matchMedia('(prefers-reduced-motion: reduce)'),fine=matchMedia('(hover:hover) and (pointer:fine)');
 if(!fine.matches||noMotion.matches)return;
 for(const panel of document.querySelectorAll('.page-visual')){
   const reset=()=>{panel.style.setProperty('--pv-rx','0deg');panel.style.setProperty('--pv-ry','0deg')};
   panel.addEventListener('pointermove',e=>{if(noMotion.matches||e.pointerType!=='mouse')return;const r=panel.getBoundingClientRect();if(!r.width||!r.height)return;panel.style.setProperty('--pv-rx',String((.5-(e.clientY-r.top)/r.height)*9)+'deg');panel.style.setProperty('--pv-ry',String(((e.clientX-r.left)/r.width-.5)*13)+'deg')});
   panel.addEventListener('pointerleave',reset);panel.addEventListener('pointercancel',reset);
 }
})();

;(()=>{'use strict';if(!window.IntersectionObserver)return;const pref=matchMedia('(prefers-reduced-motion:no-preference) and (forced-colors:none)'),seen=new WeakSet(),running=new Map();let io;const stop=target=>{const t=running.get(target);if(t)clearTimeout(t);running.delete(target);target.removeAttribute('data-fv-enter');if(seen.has(target))io.unobserve(target);};const stopAll=()=>Array.from(running.keys()).forEach(stop);io=new IntersectionObserver(entries=>entries.forEach(({target,isIntersecting,intersectionRatio})=>{if(!isIntersecting){if(running.has(target))stop(target);return;}if(intersectionRatio<.2||seen.has(target)||!pref.matches||document.hidden)return;seen.add(target);target.setAttribute('data-fv-enter','');running.set(target,setTimeout(()=>stop(target),2050));}),{threshold:[0,.2]});document.querySelectorAll('.feature-visual').forEach(el=>io.observe(el));if(pref.addEventListener)pref.addEventListener('change',stopAll);else if(pref.addListener)pref.addListener(stopAll);document.addEventListener('visibilitychange',()=>{if(document.hidden)stopAll()});})();
document.querySelectorAll('details.chapter-mobile').forEach(d=>d.addEventListener('click',e=>{if(e.target.closest?.('a[href^="#"]'))d.open=false;}));
;(function(){
 'use strict';
 const dialog=document.querySelector('[data-site-finder]'),open=document.querySelector('[data-site-find-open]');if(!dialog||!open||!dialog.showModal)return;
 const input=dialog.querySelector('[data-site-find-input]'),status=dialog.querySelector('[data-site-find-status]'),list=dialog.querySelector('[data-site-find-list]'),close=dialog.querySelector('[data-site-find-close]');if(!input||!status||!list||!close)return;
 const norm=s=>String(s||'').normalize('NFKC').trim().toLowerCase();
 const records=Array.from(list.querySelectorAll('[data-site-find-entry]')).map((el,order)=>({el,order,a:el.querySelector('a'),title:norm(el.querySelector('strong')?.textContent),text:norm(el.textContent),featured:el.dataset.siteFeatured==='yes'}));
 const cap=12;let lastFocus=null,navigating=false,topicState='idle';
 function loadTopics(){if(topicState!=='idle')return;const src=dialog.dataset.siteTopicSrc,home=dialog.dataset.siteRoot;if(!src||!home||!window.fetch){topicState='unavailable';update();return}topicState='loading';update();const base=new URL(home,location.href),root=new URL('.',base);const source=new URL(src,location.href);if(source.origin!==location.origin||!source.pathname.startsWith(root.pathname)){topicState='unavailable';return}
  fetch(source.href,{credentials:'omit',redirect:'error',cache:'no-cache'}).then(r=>{if(!r.ok)throw Error('index');return r.json()}).then(data=>{if(!Array.isArray(data)||data.length>1000)throw Error('index');for(const item of data){if(!item||typeof item.title!=='string'||typeof item.path!=='string'||typeof item.kind!=='string'||typeof item.desc!=='string')continue;const url=new URL(item.path,root);if(url.origin!==location.origin||!url.pathname.startsWith(root.pathname)||!url.hash)continue;const el=document.createElement('li'),a=document.createElement('a'),line=document.createElement('span'),title=document.createElement('strong'),kind=document.createElement('span'),desc=document.createElement('span');el.setAttribute('data-site-find-entry','');a.href=url.href;line.className='site-find-line';title.textContent=item.title;kind.textContent=item.kind;desc.className='site-find-desc';desc.textContent=item.desc;line.append(title,kind);a.append(line,desc);el.append(a);el.hidden=true;list.append(el);records.push({el,order:records.length,a,title:norm(item.title),text:norm(item.title+' '+item.desc+' '+item.kind),featured:false})}topicState='ready';if(dialog.open&&document.activeElement===input)update()}).catch(()=>{topicState='unavailable';if(dialog.open&&document.activeElement===input)update()})
 }

 function update(){const query=norm(input.value),terms=query?query.split(/\s+/):[];let matches=records.filter(r=>terms.length?terms.every(t=>r.text.includes(t)):r.featured);
   if(terms.length)matches=matches.sort((a,b)=>{const score=r=>(r.title===query?50:0)+(r.title.startsWith(query)?20:0)+terms.reduce((n,t)=>n+(r.title.includes(t)?4:0),0);return score(b)-score(a)||a.order-b.order;});
   const shown=matches.slice(0,cap);records.forEach(r=>{r.el.hidden=true});shown.forEach(r=>{r.el.hidden=false;list.append(r.el)});list.scrollTop=0;
   status.textContent=terms.length?(matches.length?'匹配 '+matches.length+' 项'+(matches.length>cap?'，显示前 '+cap+' 项；继续输入以缩小范围。':'。'):'没有匹配入口；可换关键词。'):'常用入口 · 搜索页面、插件及文档小节。';if(topicState==='loading')status.textContent+=' 正在载入本站详细索引。';else if(topicState==='unavailable')status.textContent+=' 详细索引暂不可用。';
 }
 function show(){if(dialog.open){input.focus();return;}lastFocus=document.activeElement;navigating=false;input.value='';update();try{dialog.showModal();document.dispatchEvent(new Event('yunget:dialogchange'));input.focus({preventScroll:true});loadTopics();}catch(_){lastFocus=null;}}
 open.addEventListener('click',show);close.addEventListener('click',()=>dialog.close());input.addEventListener('input',update);input.addEventListener('focus',()=>{if(topicState==='ready')update()});
 dialog.addEventListener('keydown',e=>{if(e.isComposing||e.keyCode===229)return;
   const ordered=Array.from(list.querySelectorAll('[data-site-find-entry]:not([hidden])>a'));if(!ordered.length)return;
   if(e.key==='Enter'&&document.activeElement===input){e.preventDefault();ordered[0].click();return;}
   if(e.key==='ArrowDown'||e.key==='ArrowUp'){const i=ordered.indexOf(document.activeElement);if(i<0&&document.activeElement!==input)return;e.preventDefault();const next=i<0?(e.key==='ArrowDown'?0:ordered.length-1):(i+(e.key==='ArrowDown'?1:-1)+ordered.length)%ordered.length;ordered[next].focus();}
 });
 list.addEventListener('click',e=>{const a=e.target.closest?.('a');if(!a||e.ctrlKey||e.metaKey||e.shiftKey||e.altKey||e.button!==0)return;navigating=true;dialog.close();});
 dialog.addEventListener('click',e=>{if(e.target===dialog)dialog.close();});dialog.addEventListener('close',()=>{if(!navigating&&lastFocus?.getClientRects().length)lastFocus.focus({preventScroll:true});lastFocus=null;navigating=false;});
 document.addEventListener('keydown',e=>{if(e.repeat||!((e.ctrlKey||e.metaKey)&&e.key.toLowerCase()==='k')||e.altKey)return;const el=e.target;if(!dialog.open&&el.closest?.('input,textarea,select,[contenteditable="true"],[role="textbox"]'))return;e.preventDefault();show();});
 update();open.hidden=false;
}());

;(()=>{'use strict';for(const d of document.querySelectorAll('details.footer-nav-group')){const m=matchMedia('(min-width:901px)'),sync=()=>{d.open=m.matches};sync();if(m.addEventListener)m.addEventListener('change',sync);else m.addListener?.(sync)}})();
;(()=>{'use strict';const root=document.querySelector('[data-file-verifier]');
if(!root||!window.crypto?.subtle||!window.Blob?.prototype?.arrayBuffer)return;
const asset=root.querySelector('#vf-asset'),file=root.querySelector('#vf-file'),run=root.querySelector('[data-vf-run]'),clear=root.querySelector('[data-vf-clear]'),status=root.querySelector('[data-vf-status]'),expect=root.querySelector('[data-vf-expected]'),out=root.querySelector('[data-vf-digest]');if(!asset||!file||!run||!clear||!status||!expect||!out)return;
let epoch=0,busy=false;const cap=64*1024*1024;
function info(){const opt=asset.selectedOptions[0];return {size:Number(opt?.dataset.size),sha:String(opt?.dataset.sha||'').toLowerCase()}}
function sync(){const {size,sha}=info(),f=file.files[0];run.disabled=busy||!f||!Number.isSafeInteger(size)||size>cap||f.size!==size||!/^[a-f0-9]{64}$/.test(sha)}
function reset(){epoch++;const {size,sha}=info();const name=root.querySelector('[data-vf-name]');if(name)name.textContent='当前附件：'+asset.value;expect.textContent='预期字节数：'+size.toLocaleString()+' · SHA-256：'+sha;out.textContent='';status.removeAttribute('data-vf-state');const f=file.files[0];sync();status.textContent=size>cap?'此附件超过浏览器 64 MiB 上限，请使用本机 SHA-256 工具。':!f?'请选择本地文件。':f.size!==size?'文件大小不符：实际 '+f.size.toLocaleString()+' 字节。未读取文件内容。':(busy?'上一校验正在结束，请稍候。':'大小匹配，点击计算校验。')}
async function verify(){const f=file.files[0],{size,sha}=info();if(!f||busy||!Number.isSafeInteger(size)||size<=0||size>cap||f.size!==size||!/^([0-9a-f]{64})$/.test(sha))return;const ticket=++epoch;busy=true;run.disabled=true;status.textContent='正在本机计算 SHA-256…';try{const bytes=await f.arrayBuffer();if(bytes.byteLength!==size)throw Error('size changed');const digest=Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256',bytes)),v=>v.toString(16).padStart(2,'0')).join('');if(ticket!==epoch)return;out.textContent='实际 SHA-256：'+digest;status.textContent=digest===sha?'摘要一致（与本页冻结发行记录相符）。':'摘要不一致，请勿安装。';status.dataset.vfState=digest===sha?'pass':'fail'}catch{if(ticket===epoch){status.textContent='无法读取或计算此文件，请使用本机校验工具。';status.dataset.vfState='fail'}}finally{busy=false;sync()}}
asset.addEventListener('change',reset);file.addEventListener('change',()=>{const f=file.files[0],m=f&&Array.from(asset.options).find(o=>o.value===f.name);if(m)asset.value=m.value;reset()});run.addEventListener('click',verify);clear.addEventListener('click',()=>{file.value='';reset()});root.hidden=false;document.querySelector('[data-vf-fallback]')?.setAttribute('hidden','');reset();
})();
;(()=>{'use strict';
 const HEX=x=>typeof x==='string'&&/^#[0-9a-f]{6}$/i.test(x),rgb=h=>[1,3,5].map(i=>parseInt(h.slice(i,i+2),16)),hex=a=>'#'+a.map(v=>Math.round(v).toString(16).padStart(2,'0')).join(''),mix=(a,b,t)=>hex(rgb(a).map((v,i)=>v*(1-t)+rgb(b)[i]*t));
 const lum=h=>rgb(h).map(v=>{v/=255;return v<=.04045?v/12.92:Math.pow((v+.055)/1.055,2.4)}).reduce((s,x,i)=>s+x*[.2126,.7152,.0722][i],0),ratio=(a,b)=>(Math.max(lum(a),lum(b))+.05)/(Math.min(lum(a),lum(b))+.05),bound=(v,max)=>Math.round(Math.max(0,Math.min(max,Number.isFinite(+v)?+v:0)));
 const clone=x=>JSON.parse(JSON.stringify(x)),ps=['wave','linear','segmented'],ns=['pill','indicator','minimal'];
 function mount(root){if(root.hasAttribute('data-tm-mounted'))return;const get=k=>root.querySelector('[data-tm-'+k+']'),keys=['spec','controls','fallback','mode','color','card','button','progress','nav','preview','json','status','contrast','card-value','button-value','export','copy','reset','details'],e=Object.fromEntries(keys.map(k=>[k,get(k)]));if(keys.some(k=>!e[k]))return;
  let original;try{original=JSON.parse(e.spec.textContent);if(original.version!==2||!original.style)throw Error('Spec');for(const m of ['light','dark'])for(const k of ['canvas','surface','surfaceRaised','ink','border','accent','accentHover','accentSoft','onAccent','secondary'])if(!HEX(original.palettes?.[m]?.[k]))throw Error('Palette')}catch(_){return}
  let spec=clone(original);const selected=()=>spec.palettes[e.mode.value==='dark'?'dark':'light'];
  function paint(){const p=selected(),s=spec.style;for(const k of ['canvas','surface','surfaceRaised','ink','border','accent','accentSoft','onAccent'])e.preview.style.setProperty('--tm-'+k,p[k]);e.preview.style.setProperty('--tm-card-radius',bound(s.cardRadius,28)+'px');e.preview.style.setProperty('--tm-button-radius',bound(s.buttonRadius,24)+'px');e.preview.dataset.progress=ps.includes(s.progressStyle)?s.progressStyle:'linear';e.preview.dataset.nav=ns.includes(s.navStyle)?s.navStyle:'pill';e.color.value=p.accent;e.card.value=bound(s.cardRadius,28);e.button.value=bound(s.buttonRadius,24);e['card-value'].textContent=e.card.value+' px';e['button-value'].textContent=e.button.value+' px';e.progress.value=e.preview.dataset.progress;e.nav.value=e.preview.dataset.nav;e.json.value=JSON.stringify(spec,null,2);e.contrast.textContent='当前按钮色对：'+ratio(p.accent,p.onAccent).toFixed(2)+':1（仅计算此色对）'+(ratio(p.accent,p.canvas)<3?' · 与背景接近，导航高亮可能不明显。':'')}
  e.mode.addEventListener('change',paint);e.color.addEventListener('input',()=>{const h=e.color.value;if(!HEX(h))return;const p=selected();p.accent=p.secondary=h;p.onAccent=ratio(h,'#000000')>=ratio(h,'#ffffff')?'#000000':'#ffffff';p.accentHover=mix(h,p.onAccent==='#000000'?'#ffffff':'#000000',.12);p.accentSoft=mix(p.surfaceRaised,h,.18);paint()});e.card.addEventListener('input',()=>{spec.style.cardRadius=bound(e.card.value,28);paint()});e.button.addEventListener('input',()=>{spec.style.buttonRadius=bound(e.button.value,24);paint()});e.progress.addEventListener('change',()=>{if(ps.includes(e.progress.value)){spec.style.progressStyle=e.progress.value;paint()}});e.nav.addEventListener('change',()=>{if(ns.includes(e.nav.value)){spec.style.navStyle=e.nav.value;paint()}});
  e.reset.addEventListener('click',()=>{spec=clone(original);e.mode.value='light';paint();e.status.textContent='已恢复官方示例。'});e.copy.addEventListener('click',async()=>{try{await navigator.clipboard.writeText(e.json.value);e.status.textContent='主题 JSON 已复制。'}catch(_){e.details.open=true;e.json.focus();e.json.select();e.status.textContent='请手动复制选中的 JSON。'}});
  e.export.addEventListener('click',()=>{try{const b=new Blob([e.json.value],{type:'application/json;charset=utf-8'}),u=URL.createObjectURL(b),a=document.createElement('a');a.href=u;a.download='yunget-custom-theme.json';document.body.appendChild(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(u),1500);e.status.textContent='已生成主题 JSON。请先备份旧主题，再按官方指南导入。'}catch(_){e.details.open=true;e.status.textContent='无法直接保存，请复制配置。'}});paint();e.controls.hidden=false;e.fallback.hidden=true;root.setAttribute('data-tm-mounted','');}
 function init(){document.querySelectorAll('[data-theme-maker]').forEach(mount)}if(document.readyState==='loading')document.addEventListener('DOMContentLoaded',init,{once:true});else init();
})();

;(()=>{'use strict';const root=document.querySelector('[data-release-history]'),controls=root?.querySelector('[data-release-filter]');if(!controls)return;const q=controls.querySelector('#release-q'),channel=controls.querySelector('[data-release-channel]'),reset=controls.querySelector('[data-release-reset]'),status=controls.querySelector('[data-release-status]'),rows=Array.from(root.querySelectorAll('.release-timeline-row'));const norm=v=>String(v||'').normalize('NFKC').toLowerCase().trim();const data=rows.map(el=>({el,channel:el.dataset.releaseChannel,text:norm(el.textContent)}));function update(){const terms=norm(q.value).split(/\s+/).filter(Boolean),mode=channel.value;let count=0;for(const row of data){const show=(mode==='all'||row.channel===mode)&&terms.every(t=>row.text.includes(t));row.el.hidden=!show;if(show)count++}status.textContent=count+' / '+rows.length+' 条历史记录'+(count?'':' · 未找到匹配版本。')}q.addEventListener('input',update);channel.addEventListener('change',update);reset.addEventListener('click',()=>{q.value='';channel.value='all';update();q.focus()});controls.hidden=false;update()})();
;(()=>{'use strict';const root=document.querySelector('[data-report-builder]');if(!root)return;const fields=Array.from(root.querySelectorAll('[data-report-field]')),preview=root.querySelector('[data-report-preview]'),copy=root.querySelector('[data-report-copy]'),reset=root.querySelector('[data-report-reset]'),status=root.querySelector('[data-report-status]');if(!preview||!copy||!reset||!status)return;
 const warning=()=>fields.some(e=>/https?:\/\/|(?:cookie|token|authorization|password|secret|提取码|密码)\s*[:：=]/i.test(e.value));function update(){preview.value=fields.map(e=>e.dataset.reportField+'：'+e.value.trim()).join('\n')+'\n已脱敏日志（如有）：';status.textContent=warning()?'可能含链接或凭证，请先检查并移除。复制按钮暂不可用。':'';copy.disabled=warning()}fields.forEach(e=>e.addEventListener('input',update));reset.addEventListener('click',()=>{fields.forEach(e=>e.value='');update();fields[0]?.focus()});copy.addEventListener('click',async()=>{if(warning())return;try{await navigator.clipboard.writeText(preview.value);status.textContent='已复制反馈文本；请自行确认脱敏后发布。'}catch{preview.focus();preview.select();status.textContent='请手动复制选中的文本。'}});root.hidden=false;update()})();
;(()=>{'use strict';function init(){document.querySelectorAll('[data-permission-lab]').forEach(el=>{if(el.dataset.plMounted)return;const b=[...el.querySelectorAll('[data-pl-gate]')],layers=[...el.querySelectorAll('[data-pl-layer]')],controls=el.querySelector('[data-pl-controls]'),out=el.querySelector('[data-pl-result]');if(b.length!==3||layers.length!==3||!controls||!out)return;const names=['脚本未声明','宿主不允许','用户尚未确认'],state=b.map(x=>x.getAttribute('aria-pressed')==='true');function paint(){b.forEach((x,i)=>{x.setAttribute('aria-pressed',String(state[i]));const mark=x.querySelector('[data-pl-state]');if(mark)mark.textContent=state[i]?'是':'否';layers[i].dataset.open=String(state[i])});const missing=names.filter((_,i)=>!state[i]);el.dataset.plGranted=String(!missing.length);out.textContent=missing.length?'示例未授予 fs：'+missing.join('、')+'。':'示例可授予 fs：条件均满足（仍限插件自身沙箱）。'}b.forEach((x,i)=>x.addEventListener('click',()=>{state[i]=!state[i];paint()}));paint();el.dataset.plMounted='yes';controls.hidden=false})}if(document.readyState==='loading')document.addEventListener('DOMContentLoaded',init,{once:true});else init()})();
