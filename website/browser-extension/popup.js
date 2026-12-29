"use strict";

const EXT_PROTOCOL_VERSION = "2.3";

const DEFAULT_SETTINGS = {
  relayPort: 17890,
  interceptEnabled: true,
  minSizeMb: 1,
  sniffEnabled: true,
  domainPrefs: {}
};

const providerRules = [
  ["夸克网盘", ["pan.quark.cn"]],
  ["UC 网盘", ["drive.uc.cn"]],
  ["迅雷网盘", ["pan.xunlei.com"]],
  ["百度网盘", ["pan.baidu.com"]],
  ["139 网盘", ["caiyun.139.com", "yun.139.com"]],
  ["123 云盘", ["123pan.com", "123684.com", "123865.com"]],
  ["115 网盘", ["115.com", "115cdn.com"]],
  ["蓝奏云", ["woozooo.com", "ilanzou.com"]],
  ["光鸭盘", ["guangyapan.com"]],
  ["小飞机网盘", ["feijipan.com", "feijix.com"]],
  ["城通网盘", ["ctfile.com"]],
  ["阿里云盘", ["alipan.com", "aliyundrive.com"]],
  ["天翼云盘", ["cloud.189.cn"]],
  ["腾讯微云", ["weiyun.com"]],
  ["联通沃盘", ["pan.wo.cn"]],
  ["PikPak", ["mypikpak.com", "pikpak.com"]],
  ["GitHub", ["github.com"]],
  ["Bilibili", ["bilibili.com"]],
  ["抖音", ["douyin.com"]],
  ["快手", ["kuaishou.com"]],
  ["小红书", ["xiaohongshu.com"]]
];

const pcStateNode = document.getElementById("pc-state");
const interceptToggle = document.getElementById("intercept-toggle");
const minSizeSelect = document.getElementById("min-size");
const sniffToggle = document.getElementById("sniff-toggle");
const portInput = document.getElementById("port");
const sniffCountNode = document.getElementById("sniff-count");
const sniffListNode = document.getElementById("sniff-list");
const batchBarNode = document.getElementById("batch-bar");
const selectAllSniffChk = document.getElementById("select-all-sniff");
const sendBatchBtn = document.getElementById("send-batch-btn");
const rescanSniffBtn = document.getElementById("rescan-sniff");
const clearSniffBtn = document.getElementById("clear-sniff");
const providerNode = document.getElementById("provider");
const urlNode = document.getElementById("url");
const prefAlwaysBtn = document.getElementById("pref-always");
const prefNeverBtn = document.getElementById("pref-never");
const sendPcButton = document.getElementById("send-pc");
const copyButton = document.getElementById("copy");
const handBackBtn = document.getElementById("handback-btn");
const statusNode = document.getElementById("status");

let currentTab = null;
let currentDomain = "";
let currentDomainPref = "ask";
let currentSniffItems = [];
let selectedUrls = new Set();
let lastHandBackItem = null;

function hostMatches(host, base) {
  return host === base || host.endsWith(`.${base}`);
}

const LANZOU_HOST_RE = /(?:^|\.)(?:lan[zs]o[ux][a-z0-9]*|lanzn|ilanzou|woozooo)\.(?:com|cn|net|org|vip|pro)$/i;
const DESKTOP_TIMEOUT_MS = 1500;

function providerFor(rawUrl) {
  try {
    const host = new URL(rawUrl).hostname.toLowerCase();
    for (const [name, hosts] of providerRules) {
      if (hosts.some((base) => hostMatches(host, base))) {
        return `${name} · ${host}`;
      }
    }
    if (LANZOU_HOST_RE.test(host)) {
      return `蓝奏云 · ${host}`;
    }
    return `普通网页 · ${host}`;
  } catch {
    return "当前页面没有可发送的网址";
  }
}

function formatSize(bytes) {
  if (!bytes || bytes <= 0) return "大小未知";
  if (bytes < 1024) return `${bytes} B`;
  const kb = bytes / 1024;
  if (kb < 1024) return `${kb.toFixed(1)} KB`;
  const mb = kb / 1024;
  if (mb < 1024) return `${mb.toFixed(1)} MB`;
  return `${(mb / 1024).toFixed(2)} GB`;
}

function getPort() {
  const n = Number(portInput.value);
  return Number.isInteger(n) && n >= 1024 && n <= 65535 ? n : DEFAULT_SETTINGS.relayPort;
}

async function writeClipboard(text) {
  try {
    await navigator.clipboard.writeText(text);
    return;
  } catch {
    const area = document.createElement("textarea");
    area.value = text;
    area.setAttribute("readonly", "");
    document.body.appendChild(area);
    area.select();
    const copied = document.execCommand("copy");
    area.remove();
    if (!copied) throw new Error("copy failed");
  }
}

function getDomainFromUrl(rawUrl) {
  try {
    const u = new URL(rawUrl);
    if (u.protocol !== "http:" && u.protocol !== "https:") return "";
    return (u.hostname || "").toLowerCase();
  } catch {
    return "";
  }
}

function updateDomainPrefButtons() {
  const disabled = !currentDomain;
  prefAlwaysBtn.disabled = disabled;
  prefNeverBtn.disabled = disabled;
  prefAlwaysBtn.className = currentDomainPref === "always" ? "active" : "";
  prefNeverBtn.className = currentDomainPref === "never" ? "active-never" : "";
}

function updateBatchBar() {
  const total = currentSniffItems.length;
  batchBarNode.hidden = total === 0;
  const count = selectedUrls.size;
  sendBatchBtn.textContent = `批量发送到云取 (${count})`;
  sendBatchBtn.disabled = count === 0;
  selectAllSniffChk.checked = total > 0 && count === total;
  selectAllSniffChk.indeterminate = count > 0 && count < total;
}

function showHandBackCandidate(item) {
  if (!item?.url || !/^https?:\/\//i.test(item.url)) {
    lastHandBackItem = null;
    handBackBtn.hidden = true;
    return;
  }
  lastHandBackItem = item;
  handBackBtn.hidden = false;
}

async function fetchWithTimeout(url, options = {}, timeoutMs = DESKTOP_TIMEOUT_MS) {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  try {
    return await fetch(url, { ...options, signal: controller.signal });
  } finally {
    clearTimeout(timer);
  }
}

async function checkPcOnline() {
  const port = getPort();
  try {
    const resp = await fetchWithTimeout(`http://127.0.0.1:${port}/ping`, {
      method: "GET",
      headers: { "X-YunGet-Ext-Version": EXT_PROTOCOL_VERSION }
    }, DESKTOP_TIMEOUT_MS);
    if (resp.ok) {
      pcStateNode.textContent = "桌面端已在线";
      pcStateNode.className = "badge-status online";
      return true;
    }
    pcStateNode.textContent = `桌面端异常 (HTTP ${resp.status})`;
    pcStateNode.className = "badge-status offline";
    return false;
  } catch (err) {
    pcStateNode.textContent = err?.name === "AbortError" ? "桌面端连接超时" : "桌面端未连接";
    pcStateNode.className = "badge-status offline";
    return false;
  }
}

async function sendViaBackground(payload) {
  const resp = await chrome.runtime.sendMessage({ type: "SEND_TO_PC", ...payload });
  if (!resp?.ok) {
    const err = new Error(resp?.error || "发送失败");
    err.status = resp?.status || 0;
    err.isHttpError = Boolean(resp?.isHttpError);
    throw err;
  }
}

function formatDesktopError(err) {
  if (!err?.isHttpError) return "";
  if (err.status === 401) {
    return `桌面端鉴权失败（401 Token 错误）：${err.message}`;
  }
  if (err.status === 403) {
    return `桌面端拒绝请求（403 权限或来源受限）：${err.message}`;
  }
  if (err.status === 400) {
    return `桌面端参数错误（400）：${err.message}`;
  }
  return `桌面端返回错误（${err.message}）`;
}

// 在当前标签页 DOM 中主动扫描可下载直链、音视频元素、磁力链接与网盘分享链接
function scanPageDomResources() {
  const DOWNLOAD_EXTS = {
    apk: "安装包", msi: "安装包", exe: "安装包", dmg: "安装包", pkg: "安装包", deb: "安装包", rpm: "安装包", appimage: "安装包",
    zip: "压缩包", rar: "压缩包", "7z": "压缩包", tar: "压缩包", gz: "压缩包", xz: "压缩包", bz2: "压缩包", zst: "压缩包",
    iso: "镜像", img: "镜像",
    m3u8: "HLS", m3u: "HLS", mpd: "DASH",
    mp4: "视频", mkv: "视频", webm: "视频", flv: "视频", mov: "视频", m4v: "视频", avi: "视频",
    mp3: "音频", m4a: "音频", flac: "音频", wav: "音频", aac: "音频", ogg: "音频",
    torrent: "种子", pdf: "文档", epub: "文档"
  };
  const CLOUD_HOSTS = [
    "pan.quark.cn", "drive.uc.cn", "pan.xunlei.com", "pan.baidu.com",
    "caiyun.139.com", "yun.139.com", "123pan.com", "123684.com", "123865.com",
    "115.com", "115cdn.com", "guangyapan.com",
    "feijipan.com", "feijix.com", "ctfile.com",
    "alipan.com", "aliyundrive.com", "cloud.189.cn", "weiyun.com", "pan.wo.cn",
    "mypikpak.com", "pikpak.com", "drive.google.com", "mega.nz", "1drv.ms"
  ];
  const DOM_LANZOU_HOST_RE = /(?:^|\.)(?:lan[zs]o[ux][a-z0-9]*|lanzn|ilanzou|woozooo)\.(?:com|cn|net|org|vip|pro)$/i;
  const seen = new Set();
  const found = [];
  const pageUrl = location.href;

  function extOf(u) {
    try {
      const p = new URL(u, pageUrl).pathname;
      const base = p.split("/").pop() || "";
      const dot = base.lastIndexOf(".");
      return dot > 0 && dot < base.length - 1 ? base.slice(dot + 1).toLowerCase() : "";
    } catch { return ""; }
  }

  function nameOf(u, downloadAttr, labelText) {
    if (downloadAttr && downloadAttr.trim()) return downloadAttr.trim();
    try {
      const seg = decodeURIComponent(new URL(u, pageUrl).pathname.split("/").pop() || "").trim();
      if (seg && seg.includes(".")) return seg;
    } catch {}
    const txt = (labelText || "").replace(/\s+/g, " ").trim();
    return txt ? txt.slice(0, 60) : u;
  }

  function pushItem(url, name, kind, mode) {
    if (!url || seen.has(url)) return;
    if (/^(javascript:|mailto:|tel:|#)/i.test(url)) return;
    seen.add(url);
    found.push({
      url,
      name: name || url,
      kind,
      size: 0,
      mode: mode || "download",
      headers: { Referer: pageUrl },
      fromDom: true
    });
  }

  // 1. <video> / <audio> / <source>
  for (const el of document.querySelectorAll("video, audio")) {
    const src = el.currentSrc || el.getAttribute("src") || "";
    if (src && /^https?:\/\//i.test(src)) {
      const ext = extOf(src);
      const kind = DOWNLOAD_EXTS[ext] || (el.tagName === "AUDIO" ? "音频" : "视频");
      pushItem(src, nameOf(src, "", document.title), kind, "download");
    }
    for (const s of el.querySelectorAll("source[src]")) {
      const sUrl = s.src || "";
      if (sUrl && /^https?:\/\//i.test(sUrl)) {
        const ext = extOf(sUrl);
        const kind = DOWNLOAD_EXTS[ext] || (el.tagName === "AUDIO" ? "音频" : "视频");
        pushItem(sUrl, nameOf(sUrl, "", document.title), kind, "download");
      }
    }
  }

  // 2. <a href="..."> 可下载文件、磁力链、网盘分享链接
  for (const a of document.querySelectorAll("a[href]")) {
    const rawHref = (a.getAttribute("href") || "").trim();
    if (!rawHref || rawHref.startsWith("#") || /^javascript:/i.test(rawHref)) continue;
    const href = a.href || rawHref;
    if (/^magnet:\?/i.test(href)) {
      const dnMatch = /[?&]dn=([^&]+)/i.exec(href);
      let dn = "磁力链接";
      if (dnMatch) { try { dn = decodeURIComponent(dnMatch[1]); } catch {} }
      pushItem(href, dn, "磁力", "download");
      continue;
    }
    if (!/^https?:\/\//i.test(href)) continue;

    let host = "";
    try { host = new URL(href).hostname.toLowerCase(); } catch { continue; }
    const ext = extOf(href);
    const hasDownloadAttr = a.hasAttribute("download");
    const isReleaseAsset = /\/releases\/download\//i.test(href);

    if (ext && DOWNLOAD_EXTS[ext]) {
      pushItem(href, nameOf(href, a.getAttribute("download"), a.textContent), DOWNLOAD_EXTS[ext], "download");
    } else if (hasDownloadAttr || isReleaseAsset) {
      pushItem(href, nameOf(href, a.getAttribute("download"), a.textContent), "直链", "download");
    } else if (CLOUD_HOSTS.some((base) => host === base || host.endsWith(`.${base}`)) || DOM_LANZOU_HOST_RE.test(host)) {
      // 跳过首页/登录页，保留分享链接或带路径的资源链接
      try {
        const p = new URL(href).pathname;
        if (p && p !== "/" && !/\/(login|signin|sign\/in)/i.test(p)) {
          pushItem(href, nameOf(href, "", a.textContent || host), "网盘", "resolve");
        }
      } catch {}
    }
    if (found.length >= 60) break;
  }

  return found;
}

async function scanAndRenderSniffed() {
  if (currentTab?.id == null) {
    renderSniffed([]);
    return;
  }
  const netResp = await chrome.runtime.sendMessage({ type: "GET_SNIFFED", tabId: currentTab.id }).catch(() => null);
  const netItems = Array.isArray(netResp?.items) ? netResp.items : [];

  let domItems = [];
  if (currentTab.url && /^https?:\/\//i.test(currentTab.url)) {
    try {
      const results = await chrome.scripting.executeScript({
        target: { tabId: currentTab.id, allFrames: true },
        func: scanPageDomResources
      });
      if (Array.isArray(results)) {
        for (const frameRes of results) {
          if (Array.isArray(frameRes?.result)) {
            domItems.push(...frameRes.result);
          }
        }
      }
    } catch {}
  }

  // 合并去重：网络实时嗅探优先（含真实大小与捕获头），页面扫描补充静态直链/网盘链接
  const seen = new Set();
  const merged = [];
  for (const item of [...netItems, ...domItems]) {
    if (!item?.url || seen.has(item.url)) continue;
    seen.add(item.url);
    merged.push(item);
  }
  renderSniffed(merged);
}

function renderSniffed(items) {
  currentSniffItems = items;
  selectedUrls = new Set(items.filter((it) => selectedUrls.has(it.url)).map((it) => it.url));
  sniffCountNode.textContent = String(items.length);
  sniffListNode.replaceChildren();
  if (!items.length) {
    const empty = document.createElement("li");
    empty.className = "empty";
    empty.textContent = "未发现候选链接；点击「采集当前页候选链接」刷新。";
    sniffListNode.appendChild(empty);
    updateBatchBar();
    return;
  }
  for (const item of items) {
    const li = document.createElement("li");
    li.className = "sniff-item";

    const chk = document.createElement("input");
    chk.type = "checkbox";
    chk.className = "sniff-chk";
    chk.checked = selectedUrls.has(item.url);
    chk.addEventListener("change", () => {
      if (chk.checked) selectedUrls.add(item.url);
      else selectedUrls.delete(item.url);
      updateBatchBar();
    });

    const meta = document.createElement("div");
    meta.className = "sniff-meta";

    const top = document.createElement("div");
    top.className = "sniff-top";
    const tag = document.createElement("span");
    tag.className = "tag";
    tag.textContent = item.kind || "资源";
    const name = document.createElement("span");
    name.className = "sniff-name";
    name.textContent = item.name || item.url;
    name.title = item.name || item.url;
    top.append(tag, name);

    const sub = document.createElement("div");
    sub.className = "sniff-sub";
    const sizePrefix = item.size > 0 ? `${formatSize(item.size)} · ` : (item.fromDom ? "页面直链 · " : "");
    sub.textContent = `${sizePrefix}${item.url}`;
    sub.title = item.url;

    meta.append(top, sub);

    const btns = document.createElement("div");
    btns.className = "sniff-btns";

    const isResolve = item.mode === "resolve";
    const dlBtn = document.createElement("button");
    dlBtn.type = "button";
    dlBtn.className = "primary mini-btn";
    dlBtn.textContent = isResolve ? "解析" : "下载";
    dlBtn.addEventListener("click", async () => {
      dlBtn.disabled = true;
      try {
        await sendViaBackground({
          url: item.url,
          fileName: item.name,
          headers: item.headers || {},
          mode: isResolve ? "resolve" : "download"
        });
        statusNode.textContent = isResolve
          ? `已发送到云取 PC 解析：${item.name}`
          : `已交给云取 PC 下载：${item.name}`;
        if (!isResolve) {
          showHandBackCandidate({ url: item.url, fileName: item.name });
        }
      } catch (err) {
        const httpMsg = formatDesktopError(err);
        if (httpMsg) {
          statusNode.textContent = httpMsg;
        } else {
          await writeClipboard(item.url);
          statusNode.textContent = "未连接到云取 PC，已自动复制该资源链接。";
        }
      } finally {
        dlBtn.disabled = false;
      }
    });

    const cpBtn = document.createElement("button");
    cpBtn.type = "button";
    cpBtn.className = "mini-btn";
    cpBtn.textContent = "复制";
    cpBtn.addEventListener("click", async () => {
      await writeClipboard(item.url);
      statusNode.textContent = `已复制链接：${item.name}`;
    });

    btns.append(dlBtn, cpBtn);
    li.append(chk, meta, btns);
    sniffListNode.appendChild(li);
  }
  updateBatchBar();
}

async function init() {
  [currentTab] = await chrome.tabs.query({ active: true, currentWindow: true });
  const url = currentTab?.url || "";
  currentDomain = getDomainFromUrl(url);
  urlNode.textContent = url || "当前页面没有可发送的网址。";
  providerNode.textContent = providerFor(url);
  copyButton.disabled = !url;
  sendPcButton.disabled = !url;

  const stored = await chrome.storage.local.get(Object.keys(DEFAULT_SETTINGS));
  const settings = { ...DEFAULT_SETTINGS, ...stored };
  portInput.value = String(settings.relayPort);
  interceptToggle.checked = Boolean(settings.interceptEnabled);
  minSizeSelect.value = String(settings.minSizeMb);
  sniffToggle.checked = Boolean(settings.sniffEnabled);

  if (currentDomain) {
    const prefResp = await chrome.runtime.sendMessage({
      type: "GET_DOMAIN_PREF",
      domain: currentDomain
    }).catch(() => null);
    currentDomainPref = prefResp?.pref || "ask";
  }
  updateDomainPrefButtons();

  const lastResp = await chrome.runtime.sendMessage({ type: "GET_LAST_INTERCEPTED" }).catch(() => null);
  if (lastResp?.item?.url) {
    showHandBackCandidate(lastResp.item);
  }

  checkPcOnline();
  await scanAndRenderSniffed();

  async function toggleDomainPref(targetPref) {
    if (!currentDomain) return;
    const nextPref = currentDomainPref === targetPref ? "ask" : targetPref;
    const resp = await chrome.runtime.sendMessage({
      type: "SET_DOMAIN_PREF",
      domain: currentDomain,
      pref: nextPref
    }).catch(() => null);
    if (resp?.ok) {
      currentDomainPref = resp.pref;
      updateDomainPrefButtons();
      const label = currentDomainPref === "always"
        ? `已设为：总是接管 ${currentDomain}`
        : currentDomainPref === "never"
          ? `已设为：不接管 ${currentDomain}`
          : `已恢复默认规则：${currentDomain}`;
      statusNode.textContent = label;
    }
  }

  prefAlwaysBtn.addEventListener("click", () => toggleDomainPref("always"));
  prefNeverBtn.addEventListener("click", () => toggleDomainPref("never"));

  selectAllSniffChk.addEventListener("change", () => {
    if (selectAllSniffChk.checked) {
      selectedUrls = new Set(currentSniffItems.map((it) => it.url));
    } else {
      selectedUrls.clear();
    }
    renderSniffed(currentSniffItems);
  });

  sendBatchBtn.addEventListener("click", async () => {
    const items = currentSniffItems.filter((it) => selectedUrls.has(it.url));
    if (!items.length) return;
    sendBatchBtn.disabled = true;
    statusNode.textContent = `正在批量发送 ${items.length} 项到云取…`;
    try {
      const resp = await chrome.runtime.sendMessage({
        type: "SEND_BATCH_TO_PC",
        items: items.map((it) => ({
          url: it.url,
          fileName: it.name,
          headers: it.headers || {},
          mode: it.mode === "resolve" ? "resolve" : "download"
        }))
      });
      if (resp?.succeeded > 0) {
        statusNode.textContent = resp.failed > 0
          ? `批量发送完成：成功 ${resp.succeeded}，失败 ${resp.failed}`
          : `已批量发送 ${resp.succeeded} 项到云取 PC`;
      } else {
        statusNode.textContent = `批量发送失败（${resp?.errors?.[0] || "未连接到云取 PC"}）`;
      }
    } catch {
      statusNode.textContent = "未连接到云取 PC";
    } finally {
      updateBatchBar();
    }
  });

  handBackBtn.addEventListener("click", async () => {
    if (!lastHandBackItem?.url) return;
    handBackBtn.disabled = true;
    try {
      const resp = await chrome.runtime.sendMessage({
        type: "HAND_BACK_DOWNLOAD",
        url: lastHandBackItem.url,
        fileName: lastHandBackItem.fileName || ""
      });
      if (resp?.ok) {
        statusNode.textContent = "已取消接管并交回浏览器下载";
        handBackBtn.hidden = true;
      } else {
        statusNode.textContent = `交回浏览器失败：${resp?.error || "未知错误"}`;
      }
    } catch {
      statusNode.textContent = "交回浏览器下载失败";
    } finally {
      handBackBtn.disabled = false;
    }
  });

  rescanSniffBtn.addEventListener("click", async () => {
    statusNode.textContent = "正在采集当前页候选链接…";
    await scanAndRenderSniffed();
    statusNode.textContent = `已采集 ${currentSniffItems.length} 项候选链接`;
  });

  interceptToggle.addEventListener("change", async () => {
    await chrome.storage.local.set({ interceptEnabled: interceptToggle.checked });
    statusNode.textContent = interceptToggle.checked ? "已开启自动拦截浏览器下载" : "已暂停拦截，改由浏览器默认下载";
  });

  minSizeSelect.addEventListener("change", async () => {
    await chrome.storage.local.set({ minSizeMb: Number(minSizeSelect.value) });
    statusNode.textContent = `拦截阈值已设为：${minSizeSelect.selectedOptions[0].textContent}`;
  });

  sniffToggle.addEventListener("change", async () => {
    await chrome.storage.local.set({ sniffEnabled: sniffToggle.checked });
    statusNode.textContent = sniffToggle.checked ? "已开启网页资源嗅探" : "已关闭网页资源嗅探";
  });

  portInput.addEventListener("change", async () => {
    const nextPort = getPort();
    portInput.value = String(nextPort);
    await chrome.storage.local.set({ relayPort: nextPort });
    checkPcOnline();
  });

  clearSniffBtn.addEventListener("click", async () => {
    if (currentTab?.id == null) return;
    await chrome.runtime.sendMessage({ type: "CLEAR_SNIFFED", tabId: currentTab.id });
    renderSniffed([]);
    statusNode.textContent = "已清空本页嗅探列表。";
  });

  sendPcButton.addEventListener("click", async () => {
    if (!currentTab?.url) return;
    try {
      await sendViaBackground({ url: currentTab.url, mode: "resolve" });
      statusNode.textContent = "已发送到云取 PC 解析。";
    } catch (err) {
      const httpMsg = formatDesktopError(err);
      if (httpMsg) {
        statusNode.textContent = httpMsg;
      } else {
        await writeClipboard(currentTab.url);
        statusNode.textContent = "未连接到云取 PC，已自动复制链接。";
      }
    }
  });

  copyButton.addEventListener("click", async () => {
    if (!currentTab?.url) return;
    await writeClipboard(currentTab.url);
    statusNode.textContent = "链接已复制。";
  });
}

init().catch(() => {
  providerNode.textContent = "无法读取当前页面";
  statusNode.textContent = "请确认扩展已正确加载。";
});
