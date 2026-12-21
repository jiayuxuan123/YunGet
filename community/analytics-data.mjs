export const analyticsEvents = new Set([
  'app_open', 'resolve_start', 'resolve_success', 'resolve_fail',
  'download_queued', 'download_started', 'download_resumed', 'download_completed',
  'download_failed', 'download_cancelled', 'save_failed', 'processing_failed',
  'qr_scan_success', 'theme_changed',
  'app_crash', 'ui_freeze', 'task_anomaly', 'http_anomaly',
]);

export const BLACKBOX_ERROR_EVENTS = new Set([
  'resolve_fail', 'download_failed', 'save_failed', 'processing_failed',
  'app_crash', 'ui_freeze', 'task_anomaly', 'http_anomaly',
]);

const words = values => new Set(values.split(' '));
const properties = {
  source: words('unknown other direct quark uc xunlei baidu pan123 c139 pan115 guangya ilanzou lanzou feijipan ctfile aliyun tianyi weiyun wopan pikpak github douyin weibo xiaohongshu xhs bilibili kuaishou acfun pixiv magnet community update webdav plugin'),
  engine: words('turbodl turbodl-native mygo-fallback legacy aria2 gopeed other unknown'),
  error: words('unknown auth gone rate_limited checksum storage timeout cancelled network other tls range short_read html permission processing dns eof reset enospc policy_302 stuck_99 zero_progress retry_loop verifying_stall saving_stall anr_freeze oom crash_npe crash_other slow_http http_401 http_403 http_404 http_405 http_407 http_410 http_429 http_502 http_503 http_5xx'),
  kind: words('unknown share command github direct video magnet other'),
  result: words('success failed cancelled unknown'),
  abi: new Set(['arm64-v8a', 'armeabi-v7a', 'x86', 'x86_64', 'amd64', 'arm64', '386', 'unknown']),
  size_bucket: words('unknown <1MiB 1-10MiB 10-50MiB 50-100MiB 100-512MiB 512MiB-1GiB >=1GiB'),
  duration_bucket: words('unknown <5s 5-30s 30-120s 2-10m 10-60m >=1h'),
  connections_bucket: words('unknown 1 2-4 5-8 9-16 17-32 33-64 65-128 129-256 257-512'),
  ui_style: words('classic modern'),
  theme: words('light dark system'),
  file_kind: words('apk video audio image archive other unknown'),
  stage: words('unknown queued probing transferring verifying finalizing network processing saving save_failed saved watchdog startup ui http_wire'),
};

export const ANALYTICS_PLATFORMS = words('android windows darwin linux unknown');
export const ANALYTICS_DATASET = 'yunget_analytics';
export const ANALYTICS_MAX_DAYS = 90;

export function analyticsProperties(value) {
  if (value === undefined) return '{}';
  if (!value || typeof value !== 'object' || Array.isArray(value)) throw new Error('统计属性无效');
  const entries = Object.entries(value);
  if (entries.length > 20) throw new Error('统计属性过多');
  const clean = Object.create(null);
  for (const [key, raw] of entries) {
    if (key === 'api' && Number.isInteger(raw) && raw >= 24 && raw <= 100) clean[key] = raw;
    else if (key === 'schema_version' && raw === 2) clean[key] = raw;
    else if (key === 'http_status' && Number.isInteger(raw) && raw >= 400 && raw <= 699) clean[key] = raw;
    else if (key === 'occurrences' && Number.isInteger(raw) && raw >= 1 && raw <= 1000) clean[key] = raw;
    else if (key === 'is_guest' && typeof raw === 'boolean') clean[key] = raw;
    else if (key === 'error' && typeof raw === 'string' && (properties.error.has(raw) || /^http_[45]\d{2}$/.test(raw))) clean[key] = raw;
    else if (Object.hasOwn(properties, key) && typeof raw === 'string' && properties[key].has(raw)) clean[key] = raw;
    else if (Object.hasOwn(properties, key) && typeof raw === 'string') clean[key] = 'other';
    else throw new Error('统计属性值无效');
  }
  return JSON.stringify(clean);
}

export async function readAnalytics(db, {days = 7, version, now = Math.floor(Date.now() / 1000)} = {}) {
  const offset = 8 * 3600;
  const since = Math.floor((now + offset) / 86400) * 86400 - offset - (days - 1) * 86400;
  const weight = "COALESCE(json_extract(properties,'$.occurrences'),1)";
  const clause = 'created_at>=? AND created_at<=?' + (version ? ' AND app_version=?' : '');
  const params = version ? [since, now, version] : [since, now];
  const all = async sql => (await db.prepare(sql).bind(...params).all()).results;
  const [summaryRow, sparseDays, versions, events, errors, engines, sources] = await Promise.all([
    db.prepare(`SELECT COALESCE(SUM(${weight}),0) AS events,COUNT(DISTINCT install_hash) AS installs,
      COALESCE(SUM(CASE WHEN event='app_open' THEN ${weight} ELSE 0 END),0) AS app_opens,
      COALESCE(SUM(CASE WHEN event='resolve_start' THEN ${weight} ELSE 0 END),0) AS resolve_starts,
      COALESCE(SUM(CASE WHEN event='resolve_success' THEN ${weight} ELSE 0 END),0) AS resolve_successes,
      COALESCE(SUM(CASE WHEN event='resolve_fail' THEN ${weight} ELSE 0 END),0) AS resolve_failures,
      COALESCE(SUM(CASE WHEN event='download_started' THEN ${weight} ELSE 0 END),0) AS download_starts,
      COALESCE(SUM(CASE WHEN event='download_resumed' THEN ${weight} ELSE 0 END),0) AS download_resumes,
      COALESCE(SUM(CASE WHEN event='download_completed' THEN ${weight} ELSE 0 END),0) AS download_successes,
      COALESCE(SUM(CASE WHEN event='download_failed' AND COALESCE(json_extract(properties,'$.error'),'')<>'cancelled' THEN ${weight} ELSE 0 END),0) AS download_failures,
      COALESCE(SUM(CASE WHEN event='download_cancelled' OR (event='download_failed' AND json_extract(properties,'$.error')='cancelled') THEN ${weight} ELSE 0 END),0) AS cancellations,
      COALESCE(SUM(CASE WHEN event='save_failed' THEN ${weight} ELSE 0 END),0) AS save_failures,
      COALESCE(SUM(CASE WHEN event='processing_failed' THEN ${weight} ELSE 0 END),0) AS processing_failures,
      COALESCE(SUM(CASE WHEN json_extract(properties,'$.schema_version')=2 THEN ${weight} ELSE 0 END),0) AS v2_events
      FROM analytics_events WHERE ${clause}`).bind(...params).first(),
    all(`SELECT date(created_at,'unixepoch','+8 hours') AS day, COUNT(DISTINCT install_hash) AS installs,SUM(${weight}) AS count
      FROM analytics_events WHERE ${clause} GROUP BY day ORDER BY day`),
    all(`SELECT app_version,COUNT(DISTINCT install_hash) AS installs,SUM(${weight}) AS count
      FROM analytics_events WHERE ${clause} GROUP BY app_version ORDER BY installs DESC LIMIT 20`),
    all(`SELECT event,SUM(${weight}) AS count FROM analytics_events WHERE ${clause} GROUP BY event ORDER BY count DESC`),
    all(`SELECT event,COALESCE(json_extract(properties,'$.source'),'unknown') AS source,
      COALESCE(json_extract(properties,'$.engine'),'unknown') AS engine,
      COALESCE(json_extract(properties,'$.error'),'unknown') AS error,
      json_extract(properties,'$.http_status') AS http_status,
      COALESCE(json_extract(properties,'$.stage'),'unknown') AS stage,
      SUM(${weight}) AS count,COUNT(DISTINCT install_hash) AS installs
      FROM analytics_events WHERE ${clause} AND event IN ('resolve_fail','download_failed','save_failed','processing_failed')
      AND COALESCE(json_extract(properties,'$.error'),'')<>'cancelled'
      GROUP BY event,source,engine,error,http_status,stage ORDER BY count DESC LIMIT 60`),
    all(`SELECT COALESCE(json_extract(properties,'$.engine'),'unknown') AS engine,SUM(${weight}) AS count,
      COUNT(DISTINCT install_hash) AS installs FROM analytics_events WHERE ${clause}
      AND event IN ('download_queued','download_started','download_resumed')
      AND json_extract(properties,'$.engine') IS NOT NULL GROUP BY engine ORDER BY installs DESC LIMIT 12`),
    all(`SELECT COALESCE(json_extract(properties,'$.source'),'unknown') AS source,event,
      SUM(${weight}) AS count,COUNT(DISTINCT install_hash) AS installs FROM analytics_events WHERE ${clause}
      AND event IN ('download_completed','download_failed','resolve_fail','save_failed','processing_failed')
      GROUP BY source,event ORDER BY count DESC LIMIT 60`),
  ]);
  const summary = Object.fromEntries(Object.entries(summaryRow || {}).map(([key, value]) => [key, Number(value || 0)]));
  summary.download_outcomes = summary.download_successes + summary.download_failures;
  summary.download_completion_share = summary.download_outcomes > 0 ? summary.download_successes / summary.download_outcomes : null;
  const dayMap = new Map(sparseDays.map(row => [row.day, row]));
  const daily = Array.from({length: days}, (_, i) => {
    const day = new Date((since + i * 86400 + offset) * 1000).toISOString().slice(0, 10);
    return dayMap.get(day) || {day, installs: 0, count: 0};
  });
  return {
    days, version: version || null, timezone: 'Asia/Shanghai', summary, daily, versions, events, errors, engines, sources,
    methodology: '完成占比按已上报的完成/失败结果计算，排除取消；它不是文件下载成功率。相邻且属性相同的匿名事件会合并为计数，原始匿名事件仅保留最近 7 天，统计按接收时间归日。2.7.31 缺少来源及精确错误码，未知项不补造。',
  };
}

/**
 * 将客户端批量事件写入 Cloudflare Workers Analytics Engine（零 D1 写入、免费 10 万点/天、保留 90 天）。
 *
 * 字段映射（blob1..blob10, double1..double2）：
 * - index1: install_hash（匿名安装哈希）
 * - blob1: event | blob2: app_version | blob3: platform | blob4: source
 * - blob5: engine | blob6: error | blob7: stage | blob8: abi
 * - blob9: install_hash（供 SQL API 统计独立安装数）| blob10: ui_style
 * - double1: occurrences（客户端合并计数权重 1..1000）| double2: http_status（0 或 400..699）
 */
export function parseAnalyticsBatch(rawEvents) {
  if (!Array.isArray(rawEvents) || rawEvents.length === 0) return [];
  const maxBatch = Math.min(rawEvents.length, 50);
  const parsed = [];
  for (let i = 0; i < maxBatch; i++) {
    const item = rawEvents[i];
    if (!item || typeof item !== 'object') continue;
    const eventName = typeof item.event === 'string' ? item.event.trim() : '';
    if (!analyticsEvents.has(eventName)) continue;
    const rawVer = typeof item.app_version === 'string' ? item.app_version.trim() : '';
    const appVersion = /^[0-9A-Za-z._-]{1,32}$/.test(rawVer) ? rawVer : 'unknown';
    const rawPlat = typeof item.platform === 'string' ? item.platform.trim().toLowerCase() : 'unknown';
    const platform = ANALYTICS_PLATFORMS.has(rawPlat) ? rawPlat : 'unknown';
    let cleanProps = {};
    try {
      cleanProps = JSON.parse(analyticsProperties(item.properties));
    } catch {
      continue;
    }
    const occurrences = Number.isInteger(cleanProps.occurrences) ? cleanProps.occurrences : 1;
    const httpStatus = Number.isInteger(cleanProps.http_status) ? cleanProps.http_status : 0;
    parsed.push({
      event: eventName,
      appVersion,
      platform,
      source: String(cleanProps.source || 'unknown'),
      engine: String(cleanProps.engine || 'unknown'),
      error: String(cleanProps.error || ''),
      stage: String(cleanProps.stage || 'unknown'),
      abi: String(cleanProps.abi || 'unknown'),
      uiStyle: String(cleanProps.ui_style || 'modern'),
      occurrences,
      httpStatus,
    });
  }
  return parsed;
}

const AE_AGG_INSTALL_HASH = '__agg__';
const AE_FLUSH_WINDOW_MS = 12000;
const AE_MAX_PENDING_KEYS = 80;
const AE_DEDUPE_MAX_ENTRIES = 12000;
const aeStates = new WeakMap();

function getAeState(binding, day) {
  let state = aeStates.get(binding);
  if (!state) {
    state = {
      day,
      seenInstalls: new Set(),
      pendingAgg: new Map(),
      flushPromise: null,
    };
    aeStates.set(binding, state);
  }
  if (state.day !== day) {
    state.day = day;
    state.seenInstalls.clear();
  }
  return state;
}

function emitAePoint(analyticsBinding, hashKey, item) {
  analyticsBinding.writeDataPoint({
    indexes: [hashKey],
    blobs: [
      item.event,
      item.appVersion,
      item.platform,
      item.source,
      item.engine,
      item.error,
      item.stage,
      item.abi,
      hashKey,
      item.uiStyle,
    ],
    doubles: [item.occurrences, item.httpStatus],
  });
}

function coalesceAnalyticsItems(items) {
  if (items.length <= 1) return items;
  const merged = new Map();
  for (const item of items) {
    const key = `${item.event}\0${item.appVersion}\0${item.platform}\0${item.source}\0${item.engine}\0${item.error}\0${item.stage}\0${item.abi}\0${item.uiStyle}\0${item.httpStatus}`;
    const prev = merged.get(key);
    if (prev) prev.occurrences += item.occurrences;
    else merged.set(key, {...item});
  }
  return [...merged.values()];
}

export function flushAnalyticsEngine(analyticsBinding) {
  const state = aeStates.get(analyticsBinding);
  if (!state || !analyticsBinding || typeof analyticsBinding.writeDataPoint !== 'function') return 0;
  const pending = [...state.pendingAgg.values()];
  state.pendingAgg.clear();
  for (const item of pending) {
    emitAePoint(analyticsBinding, AE_AGG_INSTALL_HASH, item);
  }
  return pending.length;
}

export async function writeAnalyticsBatch(
  analyticsBinding,
  installHash,
  rawEvents,
  {ctx = null, env = null, nowSec = Math.floor(Date.now() / 1000), flushWindowMs = AE_FLUSH_WINDOW_MS} = {},
) {
  const items = parseAnalyticsBatch(rawEvents);
  if (items.length === 0) return 0;
  if (!analyticsBinding || typeof analyticsBinding.writeDataPoint !== 'function') return 0;
  const coalesced = coalesceAnalyticsItems(items);
  const hashKey = String(installHash).slice(0, 32);

  // 无 ctx（单测或需即时落盘）时按批次内去重直接写入，保留完整每条记录语义
  if (!ctx || typeof ctx.waitUntil !== 'function' || flushWindowMs <= 0) {
    for (const item of coalesced) {
      emitAePoint(analyticsBinding, hashKey, item);
    }
    return items.length;
  }

  const day = shanghaiDay(nowSec);
  const state = getAeState(analyticsBinding, day);
  const cache = getEdgeCache(env);

  for (const item of coalesced) {
    if (BLACKBOX_ERROR_EVENTS.has(item.event)) {
      emitAePoint(analyticsBinding, hashKey, item);
      continue;
    }
    const instPath = `ae-inst/${day}/${encodeURIComponent(item.appVersion)}/${item.platform}/${hashKey}`;
    if (!(await isDedupeHit(cache, state.seenInstalls, instPath))) {
      await markDedupeSeen(cache, state.seenInstalls, instPath);
      emitAePoint(analyticsBinding, hashKey, item);
      continue;
    }
    const aggKey = `${item.event}\0${item.appVersion}\0${item.platform}\0${item.source}\0${item.engine}\0${item.error}\0${item.stage}\0${item.abi}\0${item.uiStyle}\0${item.httpStatus}`;
    const prev = state.pendingAgg.get(aggKey);
    if (prev) prev.occurrences += item.occurrences;
    else state.pendingAgg.set(aggKey, {...item});
  }

  if (state.pendingAgg.size >= AE_MAX_PENDING_KEYS) {
    flushAnalyticsEngine(analyticsBinding);
  } else if (state.pendingAgg.size > 0 && !state.flushPromise) {
    const run = new Promise(resolve => setTimeout(resolve, flushWindowMs))
      .then(() => { flushAnalyticsEngine(analyticsBinding); })
      .catch(() => {})
      .finally(() => {
        if (state.flushPromise === run) state.flushPromise = null;
      });
    state.flushPromise = run;
    ctx.waitUntil(run);
  }
  return items.length;
}

function shanghaiDay(nowSec = Math.floor(Date.now() / 1000)) {
  return new Date((nowSec + 8 * 3600) * 1000).toISOString().slice(0, 10);
}

const rollupStates = new WeakMap();
const ROLLUP_FLUSH_WINDOW_MS = 8000;
const ROLLUP_MAX_PENDING_KEYS = 40;
const ROLLUP_DEDUPE_MAX_ENTRIES = 10000;

function getRollupState(db, day) {
  let state = rollupStates.get(db);
  if (!state) {
    state = {
      day,
      seenInstalls: new Set(),
      seenErrorInstalls: new Set(),
      pendingInstalls: new Map(),
      pendingDaily: new Map(),
      pendingErrors: new Map(),
      pendingErrorInstalls: new Map(),
      flushPromise: null,
    };
    rollupStates.set(db, state);
  }
  if (state.day !== day) {
    state.day = day;
    state.seenInstalls.clear();
    state.seenErrorInstalls.clear();
  }
  return state;
}

function getEdgeCache(env) {
  if (env?.CACHE_DISABLED === '1') return null;
  if (typeof caches === 'undefined' || !caches?.default) return null;
  return caches.default;
}

async function isDedupeHit(cache, memSet, cachePath) {
  if (memSet.has(cachePath)) return true;
  if (cache) {
    try {
      const hit = await cache.match(new Request(`https://cache.yunget.internal/an-dedupe/${cachePath}`));
      if (hit) {
        if (memSet.size >= ROLLUP_DEDUPE_MAX_ENTRIES) memSet.clear();
        memSet.add(cachePath);
        return true;
      }
    } catch {}
  }
  return false;
}

async function markDedupeSeen(cache, memSet, cachePath) {
  if (memSet.size >= ROLLUP_DEDUPE_MAX_ENTRIES) memSet.clear();
  memSet.add(cachePath);
  if (cache) {
    try {
      await cache.put(
        new Request(`https://cache.yunget.internal/an-dedupe/${cachePath}`),
        new Response('1', {headers: {'Cache-Control': 'public,max-age=86400'}}),
      );
    } catch {}
  }
}

export async function flushAnalyticsRollup(db) {
  const state = rollupStates.get(db);
  if (!state || !db || typeof db.batch !== 'function') return 0;
  const installs = [...state.pendingInstalls.values()];
  const daily = [...state.pendingDaily.values()];
  const errors = [...state.pendingErrors.values()];
  const errorInstalls = [...state.pendingErrorInstalls.values()];
  state.pendingInstalls.clear();
  state.pendingDaily.clear();
  state.pendingErrors.clear();
  state.pendingErrorInstalls.clear();

  const statements = [];
  for (const inst of installs) {
    statements.push(
      db.prepare('INSERT OR IGNORE INTO analytics_rollup_installs(day,app_version,platform,install_hash) VALUES(?,?,?,?)')
        .bind(inst.day, inst.appVersion, inst.platform, inst.hashKey),
    );
  }
  for (const d of daily) {
    statements.push(
      db.prepare(`INSERT INTO analytics_rollup_daily(day,app_version,platform,event,source,engine,count)
        VALUES(?,?,?,?,?,?,?)
        ON CONFLICT(day,app_version,platform,event,source,engine) DO UPDATE SET count=count+excluded.count`)
        .bind(d.day, d.appVersion, d.platform, d.event, d.source, d.engine, d.count),
    );
  }
  for (const e of errors) {
    statements.push(
      db.prepare(`INSERT INTO analytics_rollup_errors(day,app_version,platform,event,source,engine,error,http_status,stage,count)
        VALUES(?,?,?,?,?,?,?,?,?,?)
        ON CONFLICT(day,app_version,platform,event,source,engine,error,http_status,stage) DO UPDATE SET count=count+excluded.count`)
        .bind(e.day, e.appVersion, e.platform, e.event, e.source, e.engine, e.errCode, e.httpStatus, e.stage, e.count),
    );
  }
  for (const ei of errorInstalls) {
    statements.push(
      db.prepare(`INSERT OR IGNORE INTO analytics_rollup_error_installs(day,app_version,event,source,engine,error,http_status,stage,install_hash)
        VALUES(?,?,?,?,?,?,?,?,?)`)
        .bind(ei.day, ei.appVersion, ei.event, ei.source, ei.engine, ei.errCode, ei.httpStatus, ei.stage, ei.hashKey),
    );
  }
  if (statements.length === 0) return 0;
  // Cloudflare D1 单次 batch 保持较小分片，避免超限。
  for (let i = 0; i < statements.length; i += 50) {
    await db.batch(statements.slice(i, i + 50));
  }
  return statements.length;
}

/**
 * 轻量按日聚合落盘：
 * 1. 对 installs / error_installs 做内存 + Cloudflare 边缘缓存 24h 双层去重，避免同一用户每发一次事件就触发 D1 写入；
 * 2. 在生产 Worker（带 ctx.waitUntil）中按 8 秒窗口合并多请求的计数增量，把高频写入压缩一个数量级以上；
 * 3. 未传 ctx（如单测或需立即落盘）或待刷键数达到阈值时立即刷盘。
 */
export async function recordAnalyticsRollup(db, installHash, rawEvents, nowSec = Math.floor(Date.now() / 1000), {ctx = null, env = null, flushWindowMs = ROLLUP_FLUSH_WINDOW_MS} = {}) {
  const items = parseAnalyticsBatch(rawEvents);
  if (items.length === 0 || !db || typeof db.batch !== 'function') return 0;
  const day = shanghaiDay(nowSec);
  const hashKey = String(installHash).slice(0, 32);
  const state = getRollupState(db, day);
  const cache = getEdgeCache(env);

  const installsBatch = new Set();
  const errorInstallsBatch = new Map();

  for (const item of items) {
    installsBatch.add(`${item.appVersion}\0${item.platform}`);
    const dKey = `${day}\0${item.appVersion}\0${item.platform}\0${item.event}\0${item.source}\0${item.engine}`;
    const prevD = state.pendingDaily.get(dKey);
    if (prevD) prevD.count += item.occurrences;
    else state.pendingDaily.set(dKey, {
      day, appVersion: item.appVersion, platform: item.platform, event: item.event,
      source: item.source, engine: item.engine, count: item.occurrences,
    });

    if (BLACKBOX_ERROR_EVENTS.has(item.event) && item.error !== 'cancelled') {
      const errCode = item.error || 'unknown';
      const eKey = `${day}\0${item.appVersion}\0${item.platform}\0${item.event}\0${item.source}\0${item.engine}\0${errCode}\0${item.httpStatus}\0${item.stage}`;
      const prevE = state.pendingErrors.get(eKey);
      if (prevE) prevE.count += item.occurrences;
      else state.pendingErrors.set(eKey, {
        day, appVersion: item.appVersion, platform: item.platform, event: item.event,
        source: item.source, engine: item.engine, errCode, httpStatus: item.httpStatus,
        stage: item.stage, count: item.occurrences,
      });

      if (!(item.event === 'http_anomaly' && errCode === 'slow_http')) {
        const eiKey = `${day}\0${item.appVersion}\0${item.event}\0${item.source}\0${item.engine}\0${errCode}\0${item.httpStatus}\0${item.stage}\0${hashKey}`;
        if (!errorInstallsBatch.has(eiKey)) {
          errorInstallsBatch.set(eiKey, {
            day, appVersion: item.appVersion, event: item.event, source: item.source,
            engine: item.engine, errCode, httpStatus: item.httpStatus, stage: item.stage, hashKey,
          });
        }
      }
    }
  }

  for (const key of installsBatch) {
    const [appVersion, platform] = key.split('\0');
    const dedupePath = `inst/${day}/${encodeURIComponent(appVersion)}/${platform}/${hashKey}`;
    if (await isDedupeHit(cache, state.seenInstalls, dedupePath)) continue;
    await markDedupeSeen(cache, state.seenInstalls, dedupePath);
    state.pendingInstalls.set(`${day}\0${appVersion}\0${platform}\0${hashKey}`, {day, appVersion, platform, hashKey});
  }

  let eiAdded = 0;
  for (const [eiKey, ei] of errorInstallsBatch.entries()) {
    if (++eiAdded > 20) break;
    const dedupePath = `einst/${day}/${encodeURIComponent(ei.appVersion)}/${ei.event}/${ei.source}/${ei.engine}/${encodeURIComponent(ei.errCode)}/${ei.httpStatus}/${ei.stage}/${hashKey}`;
    if (await isDedupeHit(cache, state.seenErrorInstalls, dedupePath)) continue;
    await markDedupeSeen(cache, state.seenErrorInstalls, dedupePath);
    state.pendingErrorInstalls.set(eiKey, ei);
  }

  const totalPending = state.pendingInstalls.size + state.pendingDaily.size + state.pendingErrors.size + state.pendingErrorInstalls.size;
  if (!ctx || typeof ctx.waitUntil !== 'function' || totalPending >= ROLLUP_MAX_PENDING_KEYS || flushWindowMs <= 0) {
    await flushAnalyticsRollup(db);
    return items.length;
  }
  if (!state.flushPromise) {
    const run = new Promise(resolve => setTimeout(resolve, flushWindowMs))
      .then(() => flushAnalyticsRollup(db))
      .catch(() => {})
      .finally(() => {
        if (state.flushPromise === run) state.flushPromise = null;
      });
    state.flushPromise = run;
    ctx.waitUntil(run);
  }
  return items.length;
}

/**
 * 定时滚动清理与单日错误桶上限熔断，保障 D1 体积永久有界、不会被日志或异常风暴撑爆。
 */
export async function pruneAnalyticsRollup(db, nowSec = Math.floor(Date.now() / 1000)) {
  if (!db || typeof db.batch !== 'function') return;
  const dayAgo = days => shanghaiDay(nowSec - days * 86400);
  const cutoff90 = dayAgo(90);
  const cutoff35 = dayAgo(35);
  const cutoff30 = dayAgo(30);
  const today = shanghaiDay(nowSec);
  const yesterday = dayAgo(1);
  await db.batch([
    db.prepare('DELETE FROM analytics_rollup_daily WHERE day<?').bind(cutoff90),
    db.prepare('DELETE FROM analytics_rollup_errors WHERE day<?').bind(cutoff90),
    db.prepare('DELETE FROM analytics_rollup_installs WHERE day<?').bind(cutoff35),
    db.prepare('DELETE FROM analytics_rollup_error_installs WHERE day<?').bind(cutoff30),
    db.prepare('DELETE FROM analytics_events WHERE created_at<?').bind(nowSec - 7 * 86400),
    db.prepare(`DELETE FROM analytics_rollup_errors WHERE day=? AND rowid NOT IN (
      SELECT rowid FROM analytics_rollup_errors WHERE day=? ORDER BY count DESC LIMIT 200
    )`).bind(today, today),
    db.prepare(`DELETE FROM analytics_rollup_errors WHERE day=? AND rowid NOT IN (
      SELECT rowid FROM analytics_rollup_errors WHERE day=? ORDER BY count DESC LIMIT 200
    )`).bind(yesterday, yesterday),
  ]);
}

export async function readAnalyticsRollup(db, {days = 7, version, includeNoise = false, now = Math.floor(Date.now() / 1000)} = {}) {
  const offset = 8 * 3600;
  const sinceSec = Math.floor((now + offset) / 86400) * 86400 - offset - (days - 1) * 86400;
  const sinceDay = new Date((sinceSec + offset) * 1000).toISOString().slice(0, 10);
  const clause = 'day>=?' + (version ? ' AND app_version=?' : '');
  const params = version ? [sinceDay, version] : [sinceDay];
  const all = async (sql, bindings = params) => (await db.prepare(sql).bind(...bindings).all()).results || [];
  const [summaryRow, installRow, dayInstalls, dayCounts, versions, platforms, events, errors, engines, sources] = await Promise.all([
    db.prepare(`SELECT
      COALESCE(SUM(count),0) AS events,
      COALESCE(SUM(CASE WHEN event='app_open' THEN count ELSE 0 END),0) AS app_opens,
      COALESCE(SUM(CASE WHEN event='resolve_start' THEN count ELSE 0 END),0) AS resolve_starts,
      COALESCE(SUM(CASE WHEN event='resolve_success' THEN count ELSE 0 END),0) AS resolve_successes,
      COALESCE(SUM(CASE WHEN event='resolve_fail' THEN count ELSE 0 END),0) AS resolve_failures,
      COALESCE(SUM(CASE WHEN event='download_started' THEN count ELSE 0 END),0) AS download_starts,
      COALESCE(SUM(CASE WHEN event='download_resumed' THEN count ELSE 0 END),0) AS download_resumes,
      COALESCE(SUM(CASE WHEN event='download_completed' THEN count ELSE 0 END),0) AS download_successes,
      COALESCE(SUM(CASE WHEN event='download_failed' THEN count ELSE 0 END),0) AS download_failures,
      COALESCE(SUM(CASE WHEN event='download_cancelled' THEN count ELSE 0 END),0) AS cancellations,
      COALESCE(SUM(CASE WHEN event='save_failed' THEN count ELSE 0 END),0) AS save_failures,
      COALESCE(SUM(CASE WHEN event='processing_failed' THEN count ELSE 0 END),0) AS processing_failures
      FROM analytics_rollup_daily WHERE ${clause}`).bind(...params).first(),
    db.prepare(`SELECT COUNT(DISTINCT install_hash) AS installs FROM analytics_rollup_installs WHERE ${clause}`).bind(...params).first(),
    all(`SELECT day, COUNT(DISTINCT install_hash) AS installs FROM analytics_rollup_installs WHERE ${clause} GROUP BY day ORDER BY day`),
    all(`SELECT day, SUM(count) AS count FROM analytics_rollup_daily WHERE ${clause} GROUP BY day ORDER BY day`),
    all(`SELECT app_version, COUNT(DISTINCT install_hash) AS installs FROM analytics_rollup_installs WHERE ${clause} GROUP BY app_version ORDER BY installs DESC LIMIT 100`),
    all(`SELECT platform, COUNT(DISTINCT install_hash) AS installs FROM analytics_rollup_installs WHERE ${clause} GROUP BY platform ORDER BY installs DESC LIMIT 10`),
    all(`SELECT event, SUM(count) AS count FROM analytics_rollup_daily WHERE ${clause} GROUP BY event ORDER BY count DESC`),
    all(`SELECT e.event, e.source, e.engine, e.error, MAX(e.http_status) AS http_status, e.stage, SUM(e.count) AS count,
      (SELECT COUNT(DISTINCT i.install_hash) FROM analytics_rollup_error_installs i
       WHERE i.day>=?${version ? ' AND i.app_version=?' : ''} AND i.event=e.event AND i.source=e.source AND i.engine=e.engine AND i.error=e.error AND i.stage=e.stage) AS installs
      FROM analytics_rollup_errors e WHERE ${clause}
      GROUP BY e.event, e.source, e.engine, e.error, e.stage ORDER BY installs DESC, count DESC LIMIT 120`, [...params, ...params]).catch(async () =>
      all(`SELECT event, source, engine, error, MAX(http_status) AS http_status, stage, SUM(count) AS count, 0 AS installs
        FROM analytics_rollup_errors WHERE ${clause} GROUP BY event, source, engine, error, stage ORDER BY count DESC LIMIT 120`),
    ),
    all(`SELECT engine, SUM(count) AS count FROM analytics_rollup_daily WHERE ${clause}
      AND event IN ('download_queued','download_started','download_resumed','download_completed','download_failed') AND engine<>'unknown'
      GROUP BY engine ORDER BY count DESC LIMIT 12`),
    all(`SELECT source, event, SUM(count) AS count FROM analytics_rollup_daily WHERE ${clause}
      AND event IN ('download_completed','download_failed','resolve_success','resolve_fail','save_failed','processing_failed')
      GROUP BY source, event ORDER BY count DESC LIMIT 60`),
  ]);
  const num = v => Math.round(Number(v || 0));
  const summary = {
    events: num(summaryRow?.events),
    installs: num(installRow?.installs),
    app_opens: num(summaryRow?.app_opens),
    resolve_starts: num(summaryRow?.resolve_starts),
    resolve_successes: num(summaryRow?.resolve_successes),
    resolve_failures: num(summaryRow?.resolve_failures),
    download_starts: num(summaryRow?.download_starts),
    download_resumes: num(summaryRow?.download_resumes),
    download_successes: num(summaryRow?.download_successes),
    download_failures: num(summaryRow?.download_failures),
    cancellations: num(summaryRow?.cancellations),
    save_failures: num(summaryRow?.save_failures),
    processing_failures: num(summaryRow?.processing_failures),
  };
  summary.download_outcomes = summary.download_successes + summary.download_failures;
  summary.download_completion_share = summary.download_outcomes > 0 ? summary.download_successes / summary.download_outcomes : null;
  const instByDay = new Map(dayInstalls.map(r => [r.day, num(r.installs)]));
  const cntByDay = new Map(dayCounts.map(r => [r.day, num(r.count)]));
  const daily = Array.from({length: days}, (_, i) => {
    const day = new Date((sinceSec + i * 86400 + offset) * 1000).toISOString().slice(0, 10);
    return {day, installs: instByDay.get(day) || 0, count: cntByDay.get(day) || 0};
  });
  const mappedErrors = errors.map(r => ({
    event: r.event, source: r.source, engine: r.engine, error: r.error || 'unknown',
    http_status: num(r.http_status) > 0 ? num(r.http_status) : null,
    stage: r.stage, count: num(r.count), installs: num(r.installs),
  }));
  const partitioned = partitionAnalyticsErrors(mappedErrors);
  enrichSummaryWithPools(summary, partitioned);
  return {
    days,
    version: version || null,
    include_noise: Boolean(includeNoise),
    timezone: 'Asia/Shanghai',
    provider: 'd1-daily-rollup',
    summary,
    daily,
    versions: sortVersionRowsDesc(versions.map(r => ({app_version: r.app_version, installs: num(r.installs), count: num(r.installs)}))),
    platforms: platforms.map(r => ({platform: r.platform, installs: num(r.installs)})),
    events: events.map(r => ({event: r.event, count: num(r.count)})),
    errors: (includeNoise ? partitioned.all : partitioned.defaultVisible).slice(0, 60),
    error_pools: {
      stability: partitioned.stability.slice(0, 30),
      engine_network: partitioned.engineNetwork.slice(0, 40),
      drive_risk: partitioned.driveRisk.slice(0, 40),
    },
    pool_summary: partitioned.poolSummary,
    noise_errors: partitioned.noise.slice(0, 40),
    noise_summary: {rows: partitioned.noise.length, events: partitioned.noiseEvents},
    engines: engines.map(r => ({engine: r.engine, count: num(r.count), installs: 0})),
    sources: sources.map(r => ({source: r.source, event: r.event, count: num(r.count), installs: 0})),
    methodology: '按日聚合匿名统计（三池隔离：P0 稳定性 / P1 引擎网络 / P2 网盘风控；主指标按受影响设备数排序，有效完成率已剔除 401/403/412 鉴权与环境噪声）。',
  };
}

function sqlLiteral(s) {
  return `'${String(s).replace(/'/g, "''")}'`;
}

const ENVIRONMENTAL_NOISE_ERRORS = new Set([
  'cancelled', 'enospc', 'gone', 'dns', 'slow_http', 'timeout', 'reset', 'eof', 'rate_limited',
]);

const STABILITY_ERRORS = new Set([
  'anr_freeze', 'oom', 'crash_npe', 'crash_other',
]);

const DRIVE_RISK_ERRORS = new Set([
  'auth', 'http_401', 'http_403', 'http_412',
]);

const DRIVE_RISK_HTTP = new Set([401, 403, 412]);

export function isDriveRiskRow(row) {
  if (!row) return false;
  if (DRIVE_RISK_ERRORS.has(row.error)) return true;
  if (DRIVE_RISK_HTTP.has(Number(row.http_status || 0))) return true;
  return false;
}

/**
 * 判定一条聚合报错的所属池子：
 * - stability（P0 必看）：app_crash / ui_freeze / anr_freeze / oom / crash_*
 * - noise（环境噪声）：磁盘满 / 失效链接 / 断网 DNS / 限流 / 慢请求 / 底层 http_anomaly / 无效口令文本
 * - drive_risk（P2 网盘风控）：auth / HTTP 401 / 403 / 412（不计入 App 健康度扣分）
 * - engine_network（P1 排查）：其余真实传输/解析/保存/处理故障
 */
export function classifyAnalyticsErrorPool(row) {
  if (!row) return 'noise';
  if (row.event === 'app_crash' || row.event === 'ui_freeze' || STABILITY_ERRORS.has(row.error)) {
    return 'stability';
  }
  if (row.event === 'save_failed' || row.event === 'processing_failed') {
    return ENVIRONMENTAL_NOISE_ERRORS.has(row.error) ? 'noise' : 'engine_network';
  }
  if (ENVIRONMENTAL_NOISE_ERRORS.has(row.error)) return 'noise';
  if (row.event === 'http_anomaly') return 'noise';
  if (row.event === 'resolve_fail' && (row.source === 'unknown' || row.source === 'other') && row.error === 'other') {
    return 'noise';
  }
  if (isDriveRiskRow(row)) return 'drive_risk';
  return 'engine_network';
}

export function isAnalyticsNoiseRow(row) {
  return classifyAnalyticsErrorPool(row) === 'noise';
}

function summarizePool(list) {
  let events = 0;
  let maxInstalls = 0;
  for (const r of list) {
    events += r.count || 0;
    if ((r.installs || 0) > maxInstalls) maxInstalls = r.installs || 0;
  }
  return {rows: list.length, events, max_installs: maxInstalls};
}

function partitionAnalyticsErrors(rows) {
  const stability = [];
  const engineNetwork = [];
  const driveRisk = [];
  const noise = [];
  let noiseEvents = 0;
  for (const raw of rows) {
    const pool = classifyAnalyticsErrorPool(raw);
    const row = {...raw, pool};
    if (pool === 'stability') stability.push(row);
    else if (pool === 'drive_risk') driveRisk.push(row);
    else if (pool === 'noise') {
      noise.push(row);
      noiseEvents += row.count || 0;
    } else {
      engineNetwork.push(row);
    }
  }
  const byImpact = (a, b) => (b.installs - a.installs) || (b.count - a.count);
  stability.sort(byImpact);
  engineNetwork.sort(byImpact);
  driveRisk.sort(byImpact);
  noise.sort(byImpact);
  // 默认视图：P0 稳定性置顶，其次 P1 引擎网络；P2 网盘风控与环境噪声独立隔离
  const defaultVisible = [...stability, ...engineNetwork];
  const all = [...stability, ...engineNetwork, ...driveRisk, ...noise];
  return {
    stability,
    engineNetwork,
    driveRisk,
    noise,
    noiseEvents,
    defaultVisible,
    all,
    poolSummary: {
      stability: summarizePool(stability),
      engine_network: summarizePool(engineNetwork),
      drive_risk: summarizePool(driveRisk),
      noise: summarizePool(noise),
    },
  };
}

function enrichSummaryWithPools(summary, partitioned) {
  let dlRisk = 0;
  let dlNoise = 0;
  let resRisk = 0;
  let resNoise = 0;
  for (const r of partitioned.driveRisk) {
    if (r.event === 'download_failed') dlRisk += r.count || 0;
    else if (r.event === 'resolve_fail') resRisk += r.count || 0;
  }
  for (const r of partitioned.noise) {
    if (r.event === 'download_failed') dlNoise += r.count || 0;
    else if (r.event === 'resolve_fail') resNoise += r.count || 0;
  }
  if (summary.download_risk_failures === undefined) summary.download_risk_failures = dlRisk;
  if (summary.download_noise_failures === undefined) summary.download_noise_failures = dlNoise;
  if (summary.download_effective_failures === undefined) {
    summary.download_effective_failures = Math.max(0, summary.download_failures - dlRisk - dlNoise);
  }
  if (summary.resolve_risk_failures === undefined) summary.resolve_risk_failures = resRisk;
  if (summary.resolve_effective_failures === undefined) {
    summary.resolve_effective_failures = Math.max(0, summary.resolve_failures - resRisk - resNoise);
  }
  summary.download_outcomes = summary.download_successes + summary.download_failures;
  summary.download_raw_completion_share = summary.download_outcomes > 0 ? summary.download_successes / summary.download_outcomes : null;
  const effDlOutcomes = summary.download_successes + summary.download_effective_failures;
  summary.download_effective_outcomes = effDlOutcomes;
  summary.download_effective_completion_share = effDlOutcomes > 0 ? summary.download_successes / effDlOutcomes : null;
  summary.download_completion_share = summary.download_effective_completion_share;
  summary.download_risk_share = summary.download_outcomes > 0 ? summary.download_risk_failures / summary.download_outcomes : null;

  const rawResOutcomes = summary.resolve_successes + summary.resolve_failures;
  summary.resolve_raw_completion_share = rawResOutcomes > 0 ? summary.resolve_successes / rawResOutcomes : null;
  const effResOutcomes = summary.resolve_successes + summary.resolve_effective_failures;
  summary.resolve_effective_completion_share = effResOutcomes > 0 ? summary.resolve_successes / effResOutcomes : null;
  summary.stability_events = partitioned.poolSummary.stability.events;
  summary.stability_max_installs = partitioned.poolSummary.stability.max_installs;
}

function parseSemverKey(raw) {
  const m = String(raw || '').trim().match(/^v?(\d+)(?:\.(\d+))?(?:\.(\d+))?(?:\.(\d+))?(?:-(.+))?$/i);
  if (!m) return null;
  return {
    parts: [Number(m[1]), Number(m[2] || 0), Number(m[3] || 0), Number(m[4] || 0)],
    prerelease: m[5] || '',
  };
}

function sortVersionRowsDesc(rows) {
  return [...rows].sort((a, b) => {
    const va = parseSemverKey(a.app_version);
    const vb = parseSemverKey(b.app_version);
    if (va && vb) {
      for (let i = 0; i < 4; i++) {
        if (va.parts[i] !== vb.parts[i]) return vb.parts[i] - va.parts[i];
      }
      if (va.prerelease !== vb.prerelease) {
        if (!va.prerelease) return -1;
        if (!vb.prerelease) return 1;
        return vb.prerelease.localeCompare(va.prerelease, 'en', {numeric: true});
      }
      return (b.installs || 0) - (a.installs || 0);
    }
    if (va) return -1;
    if (vb) return 1;
    return (b.installs || 0) - (a.installs || 0);
  });
}

function emptyAnalyticsPayload(days, version, methodology) {
  const offset = 8 * 3600;
  const now = Math.floor(Date.now() / 1000);
  const since = Math.floor((now + offset) / 86400) * 86400 - offset - (days - 1) * 86400;
  const daily = Array.from({length: days}, (_, i) => ({
    day: new Date((since + i * 86400 + offset) * 1000).toISOString().slice(0, 10),
    installs: 0,
    count: 0,
  }));
  return {
    days,
    version: version || null,
    timezone: 'Asia/Shanghai',
    provider: 'cloudflare-analytics-engine',
    summary: {
      events: 0, installs: 0, app_opens: 0,
      resolve_starts: 0, resolve_successes: 0, resolve_failures: 0,
      download_starts: 0, download_resumes: 0, download_successes: 0,
      download_failures: 0, cancellations: 0, save_failures: 0,
      processing_failures: 0, download_outcomes: 0, download_completion_share: null,
    },
    daily, versions: [], platforms: [], events: [], errors: [], engines: [], sources: [],
    methodology,
  };
}

/**
 * 通过 Cloudflare Analytics Engine SQL API 查询近 N 天统计（零 D1 读写）。
 */
export async function queryAnalyticsEngine(env, fetchRemote, {days = 7, version, includeNoise = false, now = Math.floor(Date.now() / 1000)} = {}) {
  const dataset = (env && env.ANALYTICS_DATASET) || ANALYTICS_DATASET;
  const accountId = env && env.CF_ACCOUNT_ID ? String(env.CF_ACCOUNT_ID).trim() : '';
  const token = env && env.CF_AE_TOKEN ? String(env.CF_AE_TOKEN).trim() : '';
  if (!accountId || !token) {
    return emptyAnalyticsPayload(
      days,
      version,
      'Cloudflare Workers Analytics Engine 写入已启用（零 D1 消耗、90 天保留）。如需在开发者后台实时查看聚合看板，请为 Worker 配置 CF_ACCOUNT_ID 与只读 CF_AE_TOKEN（Account Analytics Read 权限）。',
    );
  }
  const sqlEndpoint = `https://api.cloudflare.com/client/v4/accounts/${encodeURIComponent(accountId)}/analytics_engine/sql`;
  const runSql = async query => {
    const resp = await fetchRemote(sqlEndpoint, {
      method: 'POST',
      headers: {Authorization: `Bearer ${token}`, 'Content-Type': 'text/plain; charset=utf-8'},
      body: query,
    });
    if (!resp.ok) throw new Error(`Analytics Engine SQL 返回 HTTP ${resp.status}`);
    const payload = await resp.json();
    return Array.isArray(payload.data) ? payload.data : [];
  };
  const where = `timestamp >= NOW() - INTERVAL '${days}' DAY` + (version ? ` AND blob2 = ${sqlLiteral(version)}` : '');
  const w = `SUM(_sample_interval * double1)`;
  const distinctInstalls = `COUNT(DISTINCT blob9) - MAX(IF(blob9 = '${AE_AGG_INSTALL_HASH}', 1, 0))`;
  const riskCond = `(blob6 IN ('auth','http_401','http_403','http_412') OR double2 = 401 OR double2 = 403 OR double2 = 412)`;
  const nonRiskCond = `blob6 != 'auth' AND blob6 != 'http_401' AND blob6 != 'http_403' AND blob6 != 'http_412' AND double2 != 401 AND double2 != 403 AND double2 != 412`;
  const noiseCond = `blob6 IN ('enospc','gone','dns','slow_http','timeout','reset','eof','rate_limited')`;
  const nonNoiseCond = `blob6 != 'enospc' AND blob6 != 'gone' AND blob6 != 'dns' AND blob6 != 'slow_http' AND blob6 != 'timeout' AND blob6 != 'reset' AND blob6 != 'eof' AND blob6 != 'rate_limited'`;
  const [summaryRows, dayRows, versionRows, platformRows, eventRows, errorRows, engineRows, sourceRows] = await Promise.all([
    runSql(`SELECT
      ${w} AS events,
      ${distinctInstalls} AS installs,
      SUM(IF(blob1 = 'app_open', _sample_interval * double1, 0.0)) AS app_opens,
      SUM(IF(blob1 = 'resolve_start', _sample_interval * double1, 0.0)) AS resolve_starts,
      SUM(IF(blob1 = 'resolve_success', _sample_interval * double1, 0.0)) AS resolve_successes,
      SUM(IF(blob1 = 'resolve_fail', _sample_interval * double1, 0.0)) AS resolve_failures,
      SUM(IF(blob1 = 'resolve_fail' AND ${riskCond}, _sample_interval * double1, 0.0)) AS resolve_risk_failures,
      SUM(IF(blob1 = 'resolve_fail' AND ${nonRiskCond} AND ${nonNoiseCond} AND (blob6 != 'other' OR (blob4 != 'unknown' AND blob4 != 'other')), _sample_interval * double1, 0.0)) AS resolve_effective_failures,
      SUM(IF(blob1 = 'download_started', _sample_interval * double1, 0.0)) AS download_starts,
      SUM(IF(blob1 = 'download_resumed', _sample_interval * double1, 0.0)) AS download_resumes,
      SUM(IF(blob1 = 'download_completed', _sample_interval * double1, 0.0)) AS download_successes,
      SUM(IF(blob1 = 'download_failed' AND blob6 != 'cancelled', _sample_interval * double1, 0.0)) AS download_failures,
      SUM(IF(blob1 = 'download_failed' AND blob6 != 'cancelled' AND ${riskCond}, _sample_interval * double1, 0.0)) AS download_risk_failures,
      SUM(IF(blob1 = 'download_failed' AND blob6 != 'cancelled' AND ${nonRiskCond} AND ${noiseCond}, _sample_interval * double1, 0.0)) AS download_noise_failures,
      SUM(IF(blob1 = 'download_failed' AND blob6 != 'cancelled' AND ${nonRiskCond} AND ${nonNoiseCond}, _sample_interval * double1, 0.0)) AS download_effective_failures,
      SUM(IF(blob1 = 'download_cancelled' OR (blob1 = 'download_failed' AND blob6 = 'cancelled'), _sample_interval * double1, 0.0)) AS cancellations,
      SUM(IF(blob1 = 'save_failed', _sample_interval * double1, 0.0)) AS save_failures,
      SUM(IF(blob1 = 'processing_failed', _sample_interval * double1, 0.0)) AS processing_failures
      FROM ${dataset} WHERE ${where} FORMAT JSON`),
    runSql(`SELECT toStartOfInterval(timestamp + INTERVAL '8' HOUR, INTERVAL '1' DAY) AS day, ${distinctInstalls} AS installs, ${w} AS count
      FROM ${dataset} WHERE ${where} GROUP BY day ORDER BY day FORMAT JSON`),
    runSql(`SELECT blob2 AS app_version, ${distinctInstalls} AS installs, ${w} AS count
      FROM ${dataset} WHERE ${where} GROUP BY app_version ORDER BY installs DESC LIMIT 100 FORMAT JSON`),
    runSql(`SELECT blob3 AS platform, ${distinctInstalls} AS installs
      FROM ${dataset} WHERE ${where} GROUP BY platform ORDER BY installs DESC LIMIT 10 FORMAT JSON`),
    runSql(`SELECT blob1 AS event, ${w} AS count
      FROM ${dataset} WHERE ${where} GROUP BY event ORDER BY count DESC FORMAT JSON`),
    runSql(`SELECT blob1 AS event, blob4 AS source, blob5 AS engine, blob6 AS error, MAX(double2) AS http_status, blob7 AS stage,
      ${w} AS count, ${distinctInstalls} AS installs
      FROM ${dataset} WHERE ${where} AND blob1 IN ('resolve_fail','download_failed','save_failed','processing_failed','app_crash','ui_freeze','task_anomaly','http_anomaly') AND blob6 != 'cancelled'
      GROUP BY event, source, engine, error, stage ORDER BY installs DESC, count DESC LIMIT 120 FORMAT JSON`),
    runSql(`SELECT blob5 AS engine, ${w} AS count, ${distinctInstalls} AS installs
      FROM ${dataset} WHERE ${where} AND blob1 IN ('download_queued','download_started','download_resumed')
      GROUP BY engine ORDER BY installs DESC LIMIT 12 FORMAT JSON`),
    runSql(`SELECT blob4 AS source, blob1 AS event, ${w} AS count, ${distinctInstalls} AS installs
      FROM ${dataset} WHERE ${where} AND blob1 IN ('download_completed','download_failed','resolve_fail','save_failed','processing_failed')
      GROUP BY source, event ORDER BY count DESC LIMIT 60 FORMAT JSON`),
  ]);

  const rawSummary = summaryRows[0] || {};
  const num = v => Math.round(Number(v || 0));
  const summary = {
    events: num(rawSummary.events),
    installs: num(rawSummary.installs),
    app_opens: num(rawSummary.app_opens),
    resolve_starts: num(rawSummary.resolve_starts),
    resolve_successes: num(rawSummary.resolve_successes),
    resolve_failures: num(rawSummary.resolve_failures),
    download_starts: num(rawSummary.download_starts),
    download_resumes: num(rawSummary.download_resumes),
    download_successes: num(rawSummary.download_successes),
    download_failures: num(rawSummary.download_failures),
    download_success_installs: num(rawSummary.download_success_installs),
    download_effective_fail_installs: num(rawSummary.download_effective_fail_installs),
    cancellations: num(rawSummary.cancellations),
    save_failures: num(rawSummary.save_failures),
    processing_failures: num(rawSummary.processing_failures),
  };
  if (rawSummary.download_risk_failures !== undefined) summary.download_risk_failures = num(rawSummary.download_risk_failures);
  if (rawSummary.download_noise_failures !== undefined) summary.download_noise_failures = num(rawSummary.download_noise_failures);
  if (rawSummary.download_effective_failures !== undefined) summary.download_effective_failures = num(rawSummary.download_effective_failures);
  if (rawSummary.resolve_risk_failures !== undefined) summary.resolve_risk_failures = num(rawSummary.resolve_risk_failures);
  if (rawSummary.resolve_effective_failures !== undefined) summary.resolve_effective_failures = num(rawSummary.resolve_effective_failures);

  const offset = 8 * 3600;
  const since = Math.floor((now + offset) / 86400) * 86400 - offset - (days - 1) * 86400;
  const dayMap = new Map(dayRows.map(r => [String(r.day).slice(0, 10), {day: String(r.day).slice(0, 10), installs: num(r.installs), count: num(r.count)}]));
  const daily = Array.from({length: days}, (_, i) => {
    const day = new Date((since + i * 86400 + offset) * 1000).toISOString().slice(0, 10);
    return dayMap.get(day) || {day, installs: 0, count: 0};
  });

  const mappedErrors = errorRows.map(r => ({
    event: r.event, source: r.source, engine: r.engine, error: r.error || 'unknown',
    http_status: num(r.http_status) > 0 ? num(r.http_status) : null,
    stage: r.stage, count: num(r.count), installs: num(r.installs),
  }));
  const partitioned = partitionAnalyticsErrors(mappedErrors);
  enrichSummaryWithPools(summary, partitioned);
  return {
    days,
    version: version || null,
    include_noise: Boolean(includeNoise),
    timezone: 'Asia/Shanghai',
    provider: 'cloudflare-analytics-engine',
    summary,
    daily,
    versions: sortVersionRowsDesc(versionRows.map(r => ({app_version: r.app_version, installs: num(r.installs), count: num(r.count)}))),
    platforms: platformRows.map(r => ({platform: r.platform, installs: num(r.installs)})),
    events: eventRows.map(r => ({event: r.event, count: num(r.count)})),
    errors: (includeNoise ? partitioned.all : partitioned.defaultVisible).slice(0, 60),
    error_pools: {
      stability: partitioned.stability.slice(0, 30),
      engine_network: partitioned.engineNetwork.slice(0, 40),
      drive_risk: partitioned.driveRisk.slice(0, 40),
    },
    pool_summary: partitioned.poolSummary,
    noise_errors: partitioned.noise.slice(0, 40),
    noise_summary: {rows: partitioned.noise.length, events: partitioned.noiseEvents},
    engines: engineRows.map(r => ({engine: r.engine, count: num(r.count), installs: num(r.installs)})),
    sources: sourceRows.map(r => ({source: r.source, event: r.event, count: num(r.count), installs: num(r.installs)})),
    methodology: '由 Cloudflare Workers Analytics Engine 驱动（三池隔离：P0 稳定性 / P1 引擎网络 / P2 网盘风控；按影响设备数排序，有效完成率已剔除 401/403/412 鉴权风控与环境噪声）。',
  };
}
