import {createAdminVerifier} from './auth.mjs';
import {
  clearMemoryPolicy,
  getMemoryPolicy,
  purgeCachedKeys,
  readCachedJson,
  setMemoryPolicy,
  writeCachedJson,
} from './cache.mjs';
import {html, style, script} from './web.mjs';
import {analyticsHtml, analyticsScript, analyticsStyle} from './analytics.mjs';
import {ANALYTICS_MAX_DAYS, pruneAnalyticsRollup, queryAnalyticsEngine, readAnalyticsRollup, recordAnalyticsRollup, writeAnalyticsBatch} from './analytics-data.mjs';
import {consumeVerification, issueVerification, scopeForPath, verificationConfig, VerificationError} from './verification.mjs';
import {createAccounts} from './accounts.mjs';
import {createSocial} from './social.mjs';
import {
  createExamSession,
  FAQ_EXAM_SIZE,
  FAQ_PASS_SCORE,
  FAQ_PREPOST_HIGHLIGHTS,
  FAQ_QUESTION_BANK,
  gradeExamSubmission,
} from './faq-quiz.mjs';
import {
  compareParsedSemver,
  ensurePolicyTables,
  evaluateVersionPolicy,
  evaluateVersionPolicyMatch,
  loadPolicyState,
  normalizePlatform,
  parseSemver,
  PolicyValidationError,
  serializeAdminPolicy,
  validatePolicyId,
  validatePolicyInput,
} from './version-policy.mjs';

const statuses = new Set(['new', 'planned', 'working', 'resolved', 'closed']);
const categories = new Set(['bug', 'idea', 'question', 'other']);
const products = new Set(['yunget', 'turbodl']);
const cookieName = '__Host-' + 'yunget-community';
const sessionLife = 30 * 86400;

class HttpError extends Error {
  constructor(status, message) { super(message); this.status = status; }
}

function fail(status, message) { throw new HttpError(status, message); }
function text(value, max, min = 1) {
  if (typeof value !== 'string') fail(422, '请填写完整内容');
  const clean = value.trim().replace(/\r\n/g, '\n');
  if (clean.length < min || clean.length > max || /[\u0000-\u0008\u000b\u000c\u000e-\u001f]/.test(clean)) fail(422, `内容长度应为 ${min}–${max} 字`);
  return clean;
}
function enumValue(value, allowed) { if (!allowed.has(value)) fail(422, '选项无效'); return value; }
function flag(value, fallback = false) {
  if (value === undefined) return Number(fallback);
  if (typeof value !== 'boolean') fail(422, '开关值无效');
  return Number(value);
}
function uniqueKey(request) { return text(request.headers.get('Idempotency-Key'), 80, 12); }
function stamp() { return Math.floor(Date.now() / 1000); }
async function hash(value) {
  const bytes = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(value));
  return [...new Uint8Array(bytes)].map(byte => byte.toString(16).padStart(2, '0')).join('');
}
async function hmacHash(value, secret) {
  const key = await crypto.subtle.importKey(
    'raw',
    new TextEncoder().encode(secret),
    {name: 'HMAC', hash: 'SHA-256'},
    false,
    ['sign'],
  );
  const bytes = await crypto.subtle.sign('HMAC', key, new TextEncoder().encode(value));
  return [...new Uint8Array(bytes)].map(byte => byte.toString(16).padStart(2, '0')).join('');
}
async function readJson(request) {
  if (!request.headers.get('Content-Type')?.startsWith('application/json')) fail(415, '请使用 JSON 提交');
  const reader = request.body?.getReader();
  if (!reader) fail(400, '请求内容为空');
  const chunks = [];
  let total = 0;
  while (true) {
    const {done, value} = await reader.read();
    if (done) break;
    total += value.byteLength;
    if (total > 32768) { await reader.cancel(); fail(413, '提交内容过大'); }
    chunks.push(value);
  }
  try {
    const bytes = new Uint8Array(total);
    let offset = 0;
    for (const chunk of chunks) { bytes.set(chunk, offset); offset += chunk.length; }
    const value = JSON.parse(new TextDecoder().decode(bytes));
    if (!value || Array.isArray(value) || typeof value !== 'object') fail(400, '请求格式无效');
    return value;
  } catch { fail(400, '请求格式无效'); }
}
function secureResponse(body, status = 200, extra = {}) {
  const headers = new Headers({
    'Content-Type': 'application/json; charset=utf-8', 'Cache-Control': 'no-store',
    'X-Content-Type-Options': 'nosniff', 'Referrer-Policy': 'same-origin',
    'Strict-Transport-Security': 'max-age=31536000', 'X-Frame-Options': 'DENY',
    'Content-Security-Policy': "default-src 'self'; script-src 'self'; style-src 'self'; worker-src 'self'; frame-src 'none'; connect-src 'self'; img-src 'self' data: blob:; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'",
    ...extra,
  });
  return new Response(typeof body === 'string' ? body : JSON.stringify(body), {status, headers});
}
const accounts = createAccounts({fail, text, hash, stamp, secureResponse});
const session = accounts.session;
async function rate(request, env, action, limit, seconds) {
  const now = stamp();
  const identifier = await hash(`${new URL(env.PUBLIC_ORIGIN).host}:${request.headers.get('CF-Connecting-IP') || 'unknown'}:${Math.floor(now / 86400)}`);
  const key = `${action}:${identifier}:${Math.floor(now / seconds)}`;
  const cache = env.RATE_CACHE || globalThis.caches?.default;
  if (cache && typeof cache.match === 'function' && typeof cache.put === 'function') {
    const cacheRequest = new Request(`https://${new URL(env.PUBLIC_ORIGIN).host}/__rate/${encodeURIComponent(key)}`, {method: 'GET'});
    const cached = await cache.match(cacheRequest);
    const hits = Number(cached ? await cached.text() : 0) + 1;
    if (hits > limit) fail(429, '提交过于频繁，请稍后再试');
    await cache.put(cacheRequest, new Response(String(hits), {
      headers: {'Content-Type': 'text/plain', 'Cache-Control': `max-age=${seconds}, immutable`},
    }));
    return;
  }
  const row = await env.DB.prepare('INSERT INTO rate_limits(bucket,hits,expires_at) VALUES(?,1,?) ON CONFLICT(bucket) DO UPDATE SET hits=hits+1 RETURNING hits')
    .bind(key, now + seconds * 2).first();
  if (row.hits > limit) fail(429, '提交过于频繁，请稍后再试');
}
function isNativeApp(request, env) {
  return request.headers.get('X-YunGet-Native') === '1' &&
    request.headers.get('Origin') === env.PUBLIC_ORIGIN &&
    /^YunGet\/\d+\.\d+/.test(request.headers.get('User-Agent') || '');
}
async function botCheck(request, env, body) {
  if (isNativeApp(request, env)) return;
  try { await consumeVerification(request, env, body.challenge, scopeForPath(new URL(request.url).pathname)); }
  catch (error) { if (error instanceof VerificationError) fail(error.status, error.message); throw error; }
}
const feedbackFields = 'id,nickname,product,category,title,body,app_version,status,private,created_at,updated_at';
function publicFeedback(row, owner) {
  const {author_id, hidden, ...output} = row;
  return {...output, mine: Boolean(owner && author_id === owner.id_hash), private: Boolean(row.private)};
}
const social = createSocial({fail, text, readJson, secureResponse, stamp, rate, botCheck, uniqueKey});

function gatedPolicyLevel(method, path) {
  if (method !== 'POST') return null;
  if (path === '/api/posts' || /^\/api\/posts\/p_[a-f0-9]{32}\/vote$/.test(path)) return 'restrict';
  if (
    /^\/api\/posts\/p_[a-f0-9]{32}\/(?:comments|like)$/.test(path) ||
    path === '/api/media' ||
    path === '/api/chat'
  ) {
    return 'retire';
  }
  return null;
}

const FEEDBACK_CACHE_KEYS = [
  'feedback-list?p=0&s=',
  'feedback-list?p=0&s=new',
  'feedback-list?p=0&s=planned',
  'feedback-list?p=0&s=working',
  'feedback-list?p=0&s=resolved',
  'feedback-list?p=0&s=closed',
];

async function loadCachedPolicyState(env) {
  const mem = getMemoryPolicy(env.DB);
  if (mem) return mem;
  const cached = await readCachedJson(env, 'version-policy-enabled');
  if (cached && Array.isArray(cached.rules)) {
    setMemoryPolicy(env.DB, cached, 60_000);
    return cached;
  }
  const state = await loadPolicyState(env.DB, {onlyEnabled: true, createIfMissing: false});
  if (!state.degraded) {
    setMemoryPolicy(env.DB, state, 60_000);
    await writeCachedJson(env, 'version-policy-enabled', state, 300);
  }
  return state;
}

const MIN_NATIVE_COMMUNITY_VERSION = parseSemver('2.8.10');

function extractNativeClientVersion(request) {
  const headerVer = request.headers.get('X-YunGet-Version')?.trim();
  if (headerVer) return headerVer;
  const ua = request.headers.get('User-Agent') || '';
  const match = /^YunGet\/([0-9]+(?:\.[0-9]+){1,3}(?:-[A-Za-z0-9.-]+)?)/.exec(ua);
  if (!match) return '';
  const raw = match[1];
  return /^\d+\.\d+$/.test(raw) ? `${raw}.0` : raw;
}

function isLegacyNativeCommunityPath(path) {
  return path === '/api/posts' ||
    path.startsWith('/api/posts/') ||
    path === '/api/feedback' ||
    path.startsWith('/api/feedback/') ||
    path === '/api/chat' ||
    path === '/api/media';
}

function enforceLegacyNativeCommunityGate(request, env, path, isAdmin) {
  if (isAdmin || !isNativeApp(request, env) || !isLegacyNativeCommunityPath(path)) return null;
  const parsed = parseSemver(extractNativeClientVersion(request));
  if (parsed && compareParsedSemver(parsed, MIN_NATIVE_COMMUNITY_VERSION) >= 0) return null;
  return secureResponse({
    error: `当前版本过旧，未包含常见问题提示弹窗与答题认证功能，旧版原生社区已关闭。请升级至云取 v2.8.10 及以上版本，或改用网页版社区（${env.PUBLIC_ORIGIN}/）。`,
    status: 'restrict',
    title: '旧版原生社区已停用',
    targetVersion: '2.8.10',
    downloadUrl: 'https://yunget.yunl.us.ci/download/',
    allowBackupExport: true,
  }, 426, {'Cache-Control': 'no-store'});
}

async function enforceClientVersionPolicy(request, env, path, isAdmin) {
  if (isAdmin) return null;
  const gate = gatedPolicyLevel(request.method, path);
  if (!gate) return null;
  const version = request.headers.get('X-YunGet-Version')?.trim();
  if (!version) return null;
  const state = await loadCachedPolicyState(env);
  const verdict = evaluateVersionPolicy(state.rules, {
    globalKillSwitch: state.globalKillSwitch,
    platform: request.headers.get('X-YunGet-Platform') || 'all',
    version,
    seed: request.headers.get('X-YunGet-Seed') || '',
  });
  const blocked = verdict.status === 'retire' || (gate === 'restrict' && verdict.status === 'restrict');
  if (!blocked) return null;
  return secureResponse({
    error: verdict.message,
    status: verdict.status,
    title: verdict.title,
    targetVersion: verdict.targetVersion,
    downloadUrl: verdict.downloadUrl,
    allowBackupExport: true,
  }, 426, {'Cache-Control': 'no-store'});
}

export function createHandler({fetchRemote = fetch, verifyAdmin = createAdminVerifier()} = {}) {
  return async function handle(request, env, ctx = null) {
    const url = new URL(request.url);
    const path = url.pathname.replace(/\/$/, '') || '/';
    const isAdmin = path === '/admin' || path.startsWith('/admin/');
    try {
      if (!env.PUBLIC_ORIGIN || !env.DB) fail(503, '服务正在配置');
      if (request.method !== 'GET' && request.method !== 'HEAD') {
        const analyticsPost = path === '/api/analytics' && request.method === 'POST';
        if (analyticsPost) {
          if (request.headers.get('X-YunGet-Analytics') !== '1') fail(403, '统计请求来源无效');
        } else if (request.headers.get('Origin') !== env.PUBLIC_ORIGIN) {
          fail(403, '请在社区页面内操作');
        }
        if (!['POST', 'PATCH', 'DELETE'].includes(request.method)) fail(405, '请求方法不支持');
      }
      const admin = isAdmin ? await verifyAdmin(request, env) : null;
      if (isAdmin && !admin) fail(401, '请先登录开发者账号');
      const policyBlock = await enforceClientVersionPolicy(request, env, path, Boolean(admin));
      if (policyBlock) return policyBlock;
      const legacyNativeBlock = enforceLegacyNativeCommunityGate(request, env, path, Boolean(admin));
      if (legacyNativeBlock) return legacyNativeBlock;
      if (request.method === 'GET' && ['/', '/admin', '/chat', '/notifications', '/feed', '/profile'].includes(path)) return secureResponse(html, 200, {'Content-Type': 'text/html; charset=utf-8'});
      if (request.method === 'GET' && path === '/admin/analytics') return secureResponse(analyticsHtml, 200, {'Content-Type': 'text/html; charset=utf-8'});
      if (request.method === 'GET' && path === '/app.css') return secureResponse(style, 200, {'Content-Type': 'text/css; charset=utf-8', 'Cache-Control': 'public,max-age=3600'});
      if (request.method === 'GET' && path === '/app.js') return secureResponse(script, 200, {'Content-Type': 'text/javascript; charset=utf-8', 'Cache-Control': 'public,max-age=3600'});
      if (request.method === 'GET' && path === '/analytics.css') return secureResponse(analyticsStyle, 200, {'Content-Type': 'text/css; charset=utf-8', 'Cache-Control': 'public,max-age=3600'});
      if (request.method === 'GET' && path === '/analytics.js') return secureResponse(analyticsScript, 200, {'Content-Type': 'text/javascript; charset=utf-8', 'Cache-Control': 'public,max-age=3600'});
      if (request.method === 'GET' && path.startsWith('/plugins-mirror/')) {
        // 0 D1 消耗、Cloudflare Edge 缓存的官方插件与整合包国内镜像分发通道（校验由客户端本地 Ed25519+SHA-256 强制执行）
        const rel = path.slice('/plugins-mirror/'.length);
        const allowed =
          rel === 'plugins.json' ||
          /^keys\/[A-Za-z0-9._-]+\.pub$/.test(rel) ||
          /^packs\/[A-Za-z0-9._-]+\.ygpack$/.test(rel) ||
          /^plugins\/[A-Za-z0-9._-]+\/[A-Za-z0-9._-]+\.(?:js|json)$/.test(rel);
        if (!allowed || rel.includes('..')) fail(404, '未找到镜像资源');
        const upstream = `https://raw.githubusercontent.com/jiayuxuan123/YunGet-Plugins/main/${rel}`;
        const res = await fetch(upstream, {
          headers: {'User-Agent': 'YunGet-Plugins-Mirror/3.0'},
          cf: {cacheTtlByStatus: {'200-299': 300, '404': 5, '500-599': 0}, cacheEverything: true},
        });
        if (!res.ok) return secureResponse({error: `上游插件仓返回 HTTP ${res.status}`}, res.status, {'Cache-Control': 'no-store'});
        const contentType = rel.endsWith('.json')
          ? 'application/json; charset=utf-8'
          : rel.endsWith('.js')
            ? 'application/javascript; charset=utf-8'
            : rel.endsWith('.ygpack')
              ? 'application/zip'
              : 'text/plain; charset=utf-8';
        return new Response(res.body, {
          status: 200,
          headers: {
            'Content-Type': contentType,
            'Cache-Control': 'public, max-age=300, s-maxage=300',
            'Access-Control-Allow-Origin': '*',
            'X-YunGet-Mirror': 'cloudflare-edge',
          },
        });
      }
      if (request.method === 'GET' && path === '/api/config') return secureResponse({verification: verificationConfig, version: '2.7.52', nativeApi: true}, 200, {'Cache-Control': 'public,max-age=3600'});
      if (request.method === 'GET' && path.startsWith('/verification/')) {
        if (!env.ASSETS) fail(503, '验证资源暂不可用');
        const resource = await env.ASSETS.fetch(request);
        const headers = secureResponse('', resource.status, {'Content-Type': resource.headers.get('Content-Type') || 'text/plain', 'Cache-Control':resource.ok?'public,max-age=31536000,immutable':'no-store'}).headers;
        return new Response(resource.body, {status:resource.status, headers});
      }
      if (request.method === 'GET' && path === '/api/verification/challenge') {
        if (request.headers.get('Sec-Fetch-Site') === 'cross-site' || (request.headers.get('Origin') && request.headers.get('Origin') !== env.PUBLIC_ORIGIN)) fail(403, '请在社区页面内操作');
        await rate(request, env, 'verification-challenge', 30, 60);
        try { return secureResponse(await issueVerification(request, env, url.searchParams.get('scope'))); }
        catch (error) { if (error instanceof VerificationError) fail(error.status, error.message); throw error; }
      }
      if (request.method === 'GET' && path === '/api/announcements') {
        const cached = await readCachedJson(env, 'announcements-public');
        if (cached) return secureResponse(cached, 200, {'Cache-Control': 'public,max-age=300'});
        const {results} = await env.DB.prepare('SELECT id,title,body,date,pinned,important FROM announcements WHERE published=1 ORDER BY pinned DESC,date DESC,updated_at DESC LIMIT 40').all();
        const payload = {items: results.map(row => ({...row, pinned: Boolean(row.pinned), important: Boolean(row.important)}))};
        await writeCachedJson(env, 'announcements-public', payload, 300);
        return secureResponse(payload, 200, {'Cache-Control': 'public,max-age=300'});
      }
      if (request.method === 'GET' && path === '/api/version-policy') {
        const platform = url.searchParams.get('platform') || request.headers.get('X-YunGet-Platform') || 'all';
        const version = url.searchParams.get('version') || request.headers.get('X-YunGet-Version') || '';
        const seed = url.searchParams.get('seed') || request.headers.get('X-YunGet-Seed') || '';
        const state = await loadCachedPolicyState(env);
        const verdict = evaluateVersionPolicy(state.rules, {
          globalKillSwitch: state.globalKillSwitch,
          platform,
          version,
          seed,
        });
        return secureResponse(verdict, 200, {'Cache-Control': 'no-store'});
      }
      if (request.method === 'POST' && path === '/api/analytics') {
        const body = await readJson(request);
        const installId = typeof body?.install_id === 'string' ? body.install_id.trim() : '';
        if (!installId || installId.length > 128) fail(422, '安装标识无效');
        const installHash = (await hash(`analytics:${env.COMMUNITY_VERIFICATION_SECRET || env.PUBLIC_ORIGIN}:${installId}`)).slice(0, 24);
        const accepted = await writeAnalyticsBatch(env.ANALYTICS, installHash, body?.events, {ctx, env});
        const hasAeToken = Boolean(env.CF_ACCOUNT_ID && env.CF_AE_TOKEN);
        if (!hasAeToken && env.ANALYTICS_D1_ROLLUP === '1') {
          try { await recordAnalyticsRollup(env.DB, installHash, body?.events, stamp(), {ctx, env}); } catch {}
        }
        return secureResponse({accepted, provider: 'cloudflare-analytics-engine'}, 202);
      }
      if (request.method === 'GET' && path === '/admin/api/session') return secureResponse({developer: true});
      if (request.method === 'GET' && path === '/admin/api/version-policies') {
        const state = await loadPolicyState(env.DB, {onlyEnabled: false, createIfMissing: true});
        return secureResponse({
          globalKillSwitch: state.globalKillSwitch,
          items: state.rules.map(serializeAdminPolicy),
        });
      }
      if (request.method === 'POST' && path === '/admin/api/version-policies') {
        const body = await readJson(request);
        const rule = validatePolicyInput(body, Date.now());
        await ensurePolicyTables(env.DB);
        await env.DB.batch([
          env.DB.prepare(`INSERT INTO version_policies(
            id,enabled,platform,min_version,max_version,level,effective_at,rollout_percent,withdraw_assets,target_version,title,message,download_url,internal_note,priority,updated_at
          ) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
          ON CONFLICT(id) DO UPDATE SET
            enabled=excluded.enabled,
            platform=excluded.platform,
            min_version=excluded.min_version,
            max_version=excluded.max_version,
            level=excluded.level,
            effective_at=excluded.effective_at,
            rollout_percent=excluded.rollout_percent,
            withdraw_assets=excluded.withdraw_assets,
            target_version=excluded.target_version,
            title=excluded.title,
            message=excluded.message,
            download_url=excluded.download_url,
            internal_note=excluded.internal_note,
            priority=excluded.priority,
            updated_at=excluded.updated_at`).bind(
            rule.id, rule.enabled, rule.platform, rule.min_version, rule.max_version, rule.level,
            rule.effective_at, rule.rollout_percent, rule.withdraw_assets, rule.target_version,
            rule.title, rule.message, rule.download_url, rule.internal_note, rule.priority, rule.updated_at,
          ),
          env.DB.prepare('INSERT INTO moderation_log(action,target_id,created_at) VALUES(?,?,?)')
            .bind('version_policy:save', rule.id, stamp()),
        ]);
        clearMemoryPolicy(env.DB);
        await purgeCachedKeys(env, ['version-policy-enabled']);
        return secureResponse({id: rule.id, ok: true}, 201);
      }
      if (request.method === 'PATCH' && path === '/admin/api/version-policies/kill-switch') {
        const body = await readJson(request);
        if (typeof body.enabled !== 'boolean') fail(422, '开关值无效');
        await ensurePolicyTables(env.DB);
        const nowMs = Date.now();
        await env.DB.batch([
          env.DB.prepare("INSERT INTO policy_settings(key,value,updated_at) VALUES('global_kill_switch',?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value,updated_at=excluded.updated_at")
            .bind(body.enabled ? '1' : '0', nowMs),
          env.DB.prepare('INSERT INTO moderation_log(action,target_id,created_at) VALUES(?,?,?)')
            .bind(body.enabled ? 'version_policy:kill_switch_on' : 'version_policy:kill_switch_off', 'global_kill_switch', stamp()),
        ]);
        clearMemoryPolicy(env.DB);
        await purgeCachedKeys(env, ['version-policy-enabled']);
        return secureResponse({globalKillSwitch: body.enabled, ok: true});
      }
      if (request.method === 'POST' && path === '/admin/api/version-policies/simulate') {
        const body = await readJson(request);
        const platform = normalizePlatform(body.platform || 'all');
        if (!['all', 'android', 'windows'].includes(platform)) fail(422, '平台选项无效');
        const version = typeof body.version === 'string' ? body.version.trim() : '';
        if (!parseSemver(version)) fail(422, '版本号 SemVer 格式无效');
        const seed = typeof body.seed === 'string' ? body.seed.trim() : '';
        const state = await loadPolicyState(env.DB, {onlyEnabled: false, createIfMissing: true});
        return secureResponse(evaluateVersionPolicyMatch(state.rules, {
          globalKillSwitch: state.globalKillSwitch,
          platform,
          version,
          seed,
          now: Date.now(),
        }));
      }
      const policyDeleteMatch = path.match(/^\/admin\/api\/version-policies\/([A-Za-z0-9_-]{1,64})$/);
      if (request.method === 'DELETE' && policyDeleteMatch) {
        const policyId = validatePolicyId(policyDeleteMatch[1]);
        await ensurePolicyTables(env.DB);
        const existing = await env.DB.prepare('SELECT id FROM version_policies WHERE id=?').bind(policyId).first();
        if (!existing) fail(404, '策略不存在');
        await env.DB.batch([
          env.DB.prepare('DELETE FROM version_policies WHERE id=?').bind(policyId),
          env.DB.prepare('INSERT INTO moderation_log(action,target_id,created_at) VALUES(?,?,?)')
            .bind('version_policy:delete', policyId, stamp()),
        ]);
        clearMemoryPolicy(env.DB);
        await purgeCachedKeys(env, ['version-policy-enabled']);
        return secureResponse({ok: true});
      }
      if (request.method === 'GET' && path === '/admin/api/analytics') {
        const rawDays = Number(url.searchParams.get('days') || 7);
        if (!Number.isInteger(rawDays) || rawDays < 1 || rawDays > ANALYTICS_MAX_DAYS) fail(422, '统计周期无效');
        const version = url.searchParams.get('version') || undefined;
        if (version && !/^\d+(?:\.\d+){2,3}(?:-[A-Za-z0-9.]+)?$/.test(version)) fail(422, '版本筛选无效');
        const includeNoise = url.searchParams.get('include_noise') === '1';
        const cacheKey = `admin-analytics?d=${rawDays}&v=${encodeURIComponent(version || '')}&n=${includeNoise ? '1' : '0'}`;
        const cached = await readCachedJson(env, cacheKey);
        if (cached) return secureResponse(cached);
        const hasAeToken = Boolean(env.CF_ACCOUNT_ID && env.CF_AE_TOKEN);
        const payload = (!hasAeToken && env.ANALYTICS_D1_ROLLUP === '1')
          ? await readAnalyticsRollup(env.DB, {days: rawDays, version, includeNoise})
          : await queryAnalyticsEngine(env, fetchRemote, {days: rawDays, version, includeNoise});
        await writeCachedJson(env, cacheKey, payload, 60);
        return secureResponse(payload);
      }
      const owner = await session(request, env);
      if (request.method === 'GET' && path === '/api/session') return await accounts.who(request, env, owner);
      if (request.method === 'GET' && path === '/api/faq-quiz/highlights') {
        return secureResponse({
          highlights: FAQ_PREPOST_HIGHLIGHTS,
          examSize: FAQ_EXAM_SIZE,
          passScore: FAQ_PASS_SCORE,
          bankSize: FAQ_QUESTION_BANK.length,
        }, 200, {'Cache-Control': 'public,max-age=3600'});
      }
      if (request.method === 'GET' && path === '/api/faq-quiz/start') {
        const exam = await createExamSession({
          secret: env.COMMUNITY_VERIFICATION_SECRET,
          uid: owner?.uid || '',
        });
        return secureResponse(exam);
      }
      if (request.method === 'POST' && path === '/api/faq-quiz/submit') {
        await rate(request, env, 'faq_quiz', 20, 600);
        const body = await readJson(request);
        const graded = await gradeExamSubmission({
          secret: env.COMMUNITY_VERIFICATION_SECRET,
          examToken: body.examToken,
          answers: body.answers,
          expectedUid: owner?.uid || '',
        });
        if (!graded.ok) fail(graded.status || 400, graded.error || '答题提交无效');
        let savedToAccount = false;
        if (graded.passed && owner) {
          savedToAccount = await accounts.markFaqQuizPassed(env, owner);
        }
        return secureResponse({
          passed: graded.passed,
          score: graded.score,
          total: graded.total,
          passScore: graded.passScore,
          savedToAccount,
          wrongItems: graded.wrongItems,
        });
      }
      if (request.method === 'POST' && path === '/api/session') {
        await rate(request, env, 'session', 10, 600);
        const body = await readJson(request);
        await botCheck(request, env, body, fetchRemote);
        return await accounts.register(env, owner, body.nickname, {includeToken: isNativeApp(request, env)});
      }
      if (path.startsWith('/api/account/') && request.method === 'POST') {
        if (path === '/api/account/logout') return await accounts.logout(env, owner);
        if (!['/api/account/recover', '/api/account/recovery'].includes(path)) fail(404, '接口不存在');
        await rate(request, env, 'account', 10, 600);
        const body = await readJson(request);
        await botCheck(request, env, body);
        if (path === '/api/account/recover') return await accounts.recover(env, body, {includeToken: isNativeApp(request, env)});
        if (!owner) fail(401, '请先建立社区身份');
        return await accounts.newRecovery(env, owner);
      }
      const socialResponse = await social.handle(request, env, {owner, admin});
      if (socialResponse) return socialResponse;
      if (request.method === 'GET' && (path === '/api/feedback' || path === '/admin/api/feedback')) {
        const page = Math.max(0, Math.min(10000, Number(url.searchParams.get('page')) || 0));
        const status = url.searchParams.get('status');
        if (status && !statuses.has(status)) fail(422, '状态无效');
        const mine = url.searchParams.get('mine') === '1';
        if (mine && !owner && !admin) fail(401, '请先设置昵称');
        const feedbackCacheKey = (!owner && !admin && !mine)
          ? `feedback-list?p=${page}&s=${status || ''}`
          : null;
        if (feedbackCacheKey) {
          const cached = await readCachedJson(env, feedbackCacheKey);
          if (cached) return secureResponse(cached);
        }
        const conditions = admin ? ['1=1'] : ['hidden=0', '(private=0 OR author_id=?)'];
        const params = admin ? [] : [owner?.id_hash || ''];
        if (mine) {conditions.push('author_id=?'); params.push(owner?.id_hash || '');}
        if (status) {conditions.push('status=?'); params.push(status);}
        const {results} = await env.DB.prepare(`SELECT ${feedbackFields},author_id,hidden FROM feedback WHERE ${conditions.join(' AND ')} ORDER BY updated_at DESC,id DESC LIMIT 31 OFFSET ?`).bind(...params, page * 30).all();
        const payload = {items: results.slice(0, 30).map(row => ({...publicFeedback(row, owner), ...(admin ? {hidden: Boolean(row.hidden)} : {})})), more: results.length > 30};
        if (feedbackCacheKey) await writeCachedJson(env, feedbackCacheKey, payload, 30);
        return secureResponse(payload);
      }
      if (request.method === 'POST' && path === '/api/feedback') {
        if (!owner) fail(401, '请先设置昵称');
        await rate(request, env, 'feedback', 3, 600);
        const body = await readJson(request);
        await botCheck(request, env, body, fetchRemote);
        const dedupe = uniqueKey(request);
        const id = crypto.randomUUID();
        const now = stamp();
        await env.DB.prepare('INSERT INTO feedback(id,author_id,nickname,product,category,title,body,app_version,private,dedupe_key,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(author_id,dedupe_key) DO NOTHING')
          .bind(id, owner.id_hash, owner.nickname, enumValue(body.product, products), enumValue(body.category, categories), text(body.title, 100, 3), text(body.body, 6000, 5), text(body.app_version || '', 32, 0), flag(body.private), dedupe, now, now).run();
        const row = await env.DB.prepare('SELECT id FROM feedback WHERE author_id=? AND dedupe_key=?').bind(owner.id_hash, dedupe).first();
        await purgeCachedKeys(env, FEEDBACK_CACHE_KEYS);
        return secureResponse({id: row.id}, 201);
      }
      const threadMatch = path.match(/^\/(?:admin\/)?api\/feedback\/([a-f0-9-]{36})(\/replies)?$/);
      if (threadMatch) {
        const id = threadMatch[1];
        const row = await env.DB.prepare(`SELECT ${feedbackFields},author_id,hidden FROM feedback WHERE id=?`).bind(id).first();
        if (!row || (!admin && (row.hidden || (row.private && row.author_id !== owner?.id_hash)))) fail(404, '反馈不存在或不可见');
        if (request.method === 'GET' && !threadMatch[2]) {
          const {results} = await env.DB.prepare('SELECT id,nickname,developer,body,created_at FROM replies WHERE feedback_id=? AND hidden=0 ORDER BY created_at,id LIMIT 200').bind(id).all();
          return secureResponse({item: {...publicFeedback(row, owner), ...(admin ? {hidden: Boolean(row.hidden)} : {})}, replies: results.map(reply => ({...reply, developer: Boolean(reply.developer)}))});
        }
        if (request.method === 'POST' && threadMatch[2]) {
          if (!owner && !admin) fail(401, '请先设置昵称');
          const body = await readJson(request);
          if (!admin) {await rate(request, env, 'reply', 12, 600); await botCheck(request, env, body, fetchRemote);}
          const replyId = crypto.randomUUID();
          const now = stamp();
          const author = admin ? 'developer' : owner.id_hash;
          const dedupe = uniqueKey(request);
          await env.DB.batch([
            env.DB.prepare('INSERT INTO replies(id,feedback_id,author_id,nickname,developer,body,dedupe_key,created_at) VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(author_id,dedupe_key) DO NOTHING').bind(replyId, id, author, admin ? '开发者' : owner.nickname, Number(Boolean(admin)), text(body.body, 3000), dedupe, now),
            env.DB.prepare('UPDATE feedback SET updated_at=? WHERE id=?').bind(now, id),
          ]);
          await purgeCachedKeys(env, FEEDBACK_CACHE_KEYS);
          return secureResponse({ok: true}, 201);
        }
        if (request.method === 'PATCH' && admin && !threadMatch[2]) {
          const body = await readJson(request);
          const status = body.status === undefined ? row.status : enumValue(body.status, statuses);
          const hidden = body.hidden === undefined ? row.hidden : flag(body.hidden);
          await env.DB.batch([
            env.DB.prepare('UPDATE feedback SET status=?,hidden=?,updated_at=? WHERE id=?').bind(status, hidden, stamp(), id),
            env.DB.prepare('INSERT INTO moderation_log(action,target_id,created_at) VALUES(?,?,?)').bind(`feedback:${status}:${hidden}`, id, stamp()),
          ]);
          await purgeCachedKeys(env, FEEDBACK_CACHE_KEYS);
          return secureResponse({ok: true});
        }
        if (request.method === 'DELETE' && !admin && row.author_id === owner?.id_hash) {
          await env.DB.prepare('UPDATE feedback SET hidden=1 WHERE id=?').bind(id).run();
          await purgeCachedKeys(env, FEEDBACK_CACHE_KEYS);
          return secureResponse({ok: true});
        }
        fail(405, '请求方法不支持');
      }
      if (request.method === 'GET' && path === '/api/chat') {
        const since = Math.max(0, Number(url.searchParams.get('after')) || 0);
        if (since === 0) {
          const cached = await readCachedJson(env, 'chat-latest');
          if (cached) return secureResponse(cached);
        }
        const {results} = await env.DB.prepare('SELECT id,nickname,body,created_at FROM (SELECT id,nickname,body,created_at FROM messages WHERE hidden=0 AND id>? AND created_at>? ORDER BY id DESC LIMIT 60) ORDER BY id').bind(since, stamp() - 30 * 86400).all();
        const payload = {items: results};
        if (since === 0) await writeCachedJson(env, 'chat-latest', payload, 15);
        return secureResponse(payload);
      }
      if (request.method === 'POST' && path === '/api/chat') {
        if (!owner) fail(401, '请先设置昵称');
        await rate(request, env, 'chat', 10, 60);
        const body = await readJson(request);
        await botCheck(request, env, body, fetchRemote);
        await env.DB.prepare('INSERT INTO messages(author_id,nickname,body,dedupe_key,created_at) VALUES(?,?,?,?,?) ON CONFLICT(author_id,dedupe_key) DO NOTHING').bind(owner.id_hash, owner.nickname, text(body.body, 500), uniqueKey(request), stamp()).run();
        await purgeCachedKeys(env, ['chat-latest']);
        return secureResponse({ok: true}, 201);
      }
      if (request.method === 'GET' && path === '/admin/api/announcements') return secureResponse({items: (await env.DB.prepare('SELECT * FROM announcements ORDER BY updated_at DESC LIMIT 100').all()).results});
      if (request.method === 'POST' && path === '/admin/api/announcements') {
        const body = await readJson(request);
        const id = body.id ? text(body.id, 100) : crypto.randomUUID();
        const date = text(body.date || new Date().toISOString().slice(0, 10), 10, 10);
        if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) fail(422, '日期格式无效');
        await env.DB.batch([
          env.DB.prepare('INSERT INTO announcements(id,title,body,date,pinned,important,published,updated_at) VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET title=excluded.title,body=excluded.body,date=excluded.date,pinned=excluded.pinned,important=excluded.important,published=excluded.published,updated_at=excluded.updated_at').bind(id, text(body.title, 120), text(body.body, 10000), date, flag(body.pinned), flag(body.important), flag(body.published, true), stamp()),
          env.DB.prepare('INSERT INTO moderation_log(action,target_id,created_at) VALUES(?,?,?)').bind('announcement:save', id, stamp()),
        ]);
        await purgeCachedKeys(env, ['announcements-public', 'announcements-unread-anon']);
        return secureResponse({id}, 201);
      }
      if (request.method === 'GET' && path === '/admin/api/chat') return secureResponse({items: (await env.DB.prepare('SELECT id,nickname,body,hidden,created_at FROM messages ORDER BY id DESC LIMIT 100').all()).results});
      if (request.method === 'PATCH' && path.match(/^\/admin\/api\/(?:messages|replies)\/[\w-]+$/)) {
        const parts = path.split('/');
        const table = parts.at(-2);
        const id = parts.at(-1);
        const body = await readJson(request);
        await env.DB.batch([
          env.DB.prepare(`UPDATE ${table} SET hidden=? WHERE id=?`).bind(flag(body.hidden), id),
          env.DB.prepare('INSERT INTO moderation_log(action,target_id,created_at) VALUES(?,?,?)').bind(`${table}:visibility`, id, stamp()),
        ]);
        if (table === 'messages') await purgeCachedKeys(env, ['chat-latest']);
        return secureResponse({ok: true});
      }
      fail(404, '页面不存在');
    } catch (error) {
      if (error instanceof HttpError || error instanceof PolicyValidationError) return secureResponse({error: error.message}, error.status);
      console.error(JSON.stringify({event: 'community_request_failed', path, requestId: crypto.randomUUID()}));
      return secureResponse({error: '服务暂时不可用，请稍后重试'}, 503);
    }
  };
}

export default {fetch: createHandler(), async scheduled(_controller, env) {
  const now = stamp();
  await env.DB.batch([
    env.DB.prepare('DELETE FROM sessions WHERE expires_at<?').bind(now),
    env.DB.prepare('DELETE FROM rate_limits WHERE expires_at<?').bind(now),
    env.DB.prepare('DELETE FROM used_verifications WHERE expires_at<?').bind(now),
    env.DB.prepare('DELETE FROM messages WHERE created_at<?').bind(now - 30 * 86400),
  ]);
  const hasAeToken = Boolean(env.CF_ACCOUNT_ID && env.CF_AE_TOKEN);
  if (!hasAeToken && env.ANALYTICS_D1_ROLLUP === '1') {
    try {
      await pruneAnalyticsRollup(env.DB, now);
    } catch {}
  }
}};
