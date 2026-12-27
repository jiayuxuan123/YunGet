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
        var nextSrc = dark ? img.getAttribute("data-dark-src") : img.getAttribute("data-light-src");
        if (nextSrc && img.getAttribute("src") !== nextSrc) {
          img.setAttribute("src", nextSrc);
        }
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
      button.setAttribute("aria-label", dark ? "切换到浅色主题" : "切换到深色主题");
    });
    skinSelects.forEach(function (sel) {
      if (sel.value !== skin) sel.value = skin;
    });
    var value = dark ? "#111620" : "#F6F8FC";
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
      if (moveFocus) target.focus();
    }
    tabs.forEach(function (tab, i) {
      tab.setAttribute("tabindex", tab.getAttribute("aria-selected") === "true" ? "0" : "-1");
      tab.addEventListener("click", function () { activate(tab, false); });
      tab.addEventListener("keydown", function (event) {
        var next = -1;
        if (event.key === "ArrowRight") next = (i + 1) % tabs.length;
        else if (event.key === "ArrowLeft") next = (i - 1 + tabs.length) % tabs.length;
        else if (event.key === "Home") next = 0;
        else if (event.key === "End") next = tabs.length - 1;
        if (next >= 0) {
          event.preventDefault();
          activate(tabs[next], true);
        }
      });
    });
  });

  /* ----------------------------------------------------------- mobile nav */

  function setNav(open, restoreFocus) {
    if (!head || !navToggle) return;
    head.toggleAttribute("data-nav-open", open);
    navToggle.setAttribute("aria-expanded", open ? "true" : "false");
    navToggle.setAttribute("aria-label", open ? "关闭菜单" : "打开菜单");
    if (open && mainNav) {
      var firstLink = mainNav.querySelector("a");
      if (firstLink) firstLink.focus();
    } else if (restoreFocus) {
      navToggle.focus();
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
    mainNav.addEventListener("click", function (event) {
      if (event.target.closest("a")) setNav(false, false);
    });
    window.addEventListener("resize", function () {
      if (window.innerWidth > 900 && head.hasAttribute("data-nav-open")) setNav(false, false);
    });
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

  if (form && input) {
    form.addEventListener("submit", function (event) {
      event.preventDefault();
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
        "已识别：" + platform.name + "（" + host + "）" + (code ? " · 提取码 " + code : "") + " · 复制到云取客户端即可直接解析下载。"
      );
    });
    input.addEventListener("input", function () {
      if (!input.value.trim()) {
        setStatus("resolver-idle", "支持检测以上全部 17 个网盘链接；实际目录浏览与高速下载在云取客户端本地完成。");
      }
    });
  }

  /* ------------------------------------------------------------ docs TOC */

  var docDetails = Array.prototype.slice.call(document.querySelectorAll(".doc-aside details"));
  var docsWide = window.matchMedia("(min-width: 901px)");
  if (docDetails.length) {
    var syncDocs = function () {
      docDetails.forEach(function (d) { d.open = docsWide.matches; });
    };
    syncDocs();
    if (docsWide.addEventListener) docsWide.addEventListener("change", syncDocs);
  }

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
      editor.addEventListener("input", renderOutlineSource);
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
    var button = document.createElement("button");
    button.type = "button";
    button.className = "copy";
    button.textContent = "复制";
    button.setAttribute("aria-label", "复制代码");
    button.addEventListener("click", function () {
      var code = pre.querySelector("code");
      var text = code ? code.textContent : pre.textContent;
      var done = function (msg) {
        button.textContent = msg;
        window.setTimeout(function () { button.textContent = "复制"; }, 1400);
      };
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(text).then(function () { done("已复制"); }, function () { done("失败"); });
      }
    });
    var box = pre.parentElement;
    var cap = box && box.classList && box.classList.contains("code") ? box.querySelector(".code-cap") : null;
    if (cap) {
      cap.appendChild(button);
    } else {
      pre.style.paddingRight = "4.2rem";
      pre.appendChild(button);
    }
  });
})();
