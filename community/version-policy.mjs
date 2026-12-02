export const DEFAULT_TITLE = '发现重要安全修复更新';
export const DEFAULT_DOWNLOAD_URL = 'https://yunget.yunl.us.ci/download/';

export const DEFAULT_MESSAGES = Object.freeze({
  optional: '发现新版本，建议更新以获得更好的使用体验。',
  warn: '当前版本存在已知安全与稳定性风险，建议尽快升级至最新版本。',
  restrict: '当前版本存在已知安全风险，部分在线功能已暂不可用，请尽快升级至最新版本。',
  block: '当前版本存在安全风险已停止支持，请先备份导出本地数据，再升级至最新版本后继续使用。',
  retire: '当前版本存在安全风险已停止支持，请先备份导出本地数据，再升级至最新版本后继续使用。',
});

export const POLICY_PLATFORMS = new Set(['all', 'android', 'windows']);
export const POLICY_LEVELS = new Set(['optional', 'warn', 'restrict', 'block', 'retire']);
export const LEVEL_SEVERITY = Object.freeze({
  optional: 1,
  warn: 2,
  restrict: 3,
  block: 4,
  retire: 5,
});

const SEMVER_RE = /^[vV]?(\d+(?:\.\d+){2,3})(?:-([A-Za-z0-9.-]+))?(?:\+[A-Za-z0-9.-]+)?$/;
const POLICY_ID_RE = /^[A-Za-z0-9_-]{1,64}$/;
const encoder = new TextEncoder();

export const POLICY_DDL_STATEMENTS = Object.freeze([
  `CREATE TABLE IF NOT EXISTS version_policies (
    id TEXT PRIMARY KEY,
    enabled INTEGER NOT NULL DEFAULT 0,
    platform TEXT NOT NULL DEFAULT 'all' CHECK(platform IN ('all','android','windows')),
    min_version TEXT NOT NULL DEFAULT '',
    max_version TEXT NOT NULL DEFAULT '',
    level TEXT NOT NULL DEFAULT 'optional' CHECK(level IN ('optional','warn','restrict','block','retire')),
    effective_at INTEGER NOT NULL DEFAULT 0,
    rollout_percent INTEGER NOT NULL DEFAULT 100 CHECK(rollout_percent >= 0 AND rollout_percent <= 100),
    withdraw_assets INTEGER NOT NULL DEFAULT 0,
    target_version TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL DEFAULT '',
    message TEXT NOT NULL DEFAULT '',
    download_url TEXT NOT NULL DEFAULT '',
    internal_note TEXT NOT NULL DEFAULT '',
    priority INTEGER NOT NULL DEFAULT 100,
    updated_at INTEGER NOT NULL
  )`,
  `CREATE INDEX IF NOT EXISTS version_policies_active ON version_policies(enabled, priority DESC, updated_at DESC)`,
  `CREATE TABLE IF NOT EXISTS policy_settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL,
    updated_at INTEGER NOT NULL
  )`,
]);

export class PolicyValidationError extends Error {
  constructor(message) {
    super(message);
    this.status = 422;
  }
}

function tokenizePrerelease(pre) {
  if (!pre) return [];
  const tokens = [];
  for (const part of pre.split(/[.-]+/)) {
    if (!part) continue;
    const matches = part.match(/\d+|[A-Za-z]+/g);
    if (!matches) {
      tokens.push({numeric: false, value: part.toLowerCase()});
      continue;
    }
    for (const chunk of matches) {
      if (/^\d+$/.test(chunk)) tokens.push({numeric: true, value: Number(chunk)});
      else tokens.push({numeric: false, value: chunk.toLowerCase()});
    }
  }
  return tokens;
}

export function parseSemver(input) {
  if (typeof input !== 'string') return null;
  const trimmed = input.trim();
  const match = SEMVER_RE.exec(trimmed);
  if (!match) return null;
  const nums = match[1].split('.').map(part => Number(part));
  if (nums.some(n => !Number.isSafeInteger(n) || n < 0)) return null;
  while (nums.length < 4) nums.push(0);
  return {
    base: nums,
    pre: tokenizePrerelease(match[2] || ''),
  };
}

export function compareParsedSemver(a, b) {
  for (let i = 0; i < 4; i++) {
    if (a.base[i] !== b.base[i]) return a.base[i] < b.base[i] ? -1 : 1;
  }
  const aPre = a.pre;
  const bPre = b.pre;
  if (aPre.length === 0 && bPre.length === 0) return 0;
  if (aPre.length === 0) return 1;
  if (bPre.length === 0) return -1;
  const len = Math.max(aPre.length, bPre.length);
  for (let i = 0; i < len; i++) {
    if (i >= aPre.length) return -1;
    if (i >= bPre.length) return 1;
    const tA = aPre[i];
    const tB = bPre[i];
    if (tA.numeric && tB.numeric) {
      if (tA.value !== tB.value) return tA.value < tB.value ? -1 : 1;
    } else if (tA.numeric !== tB.numeric) {
      return tA.numeric ? -1 : 1;
    } else if (tA.value !== tB.value) {
      return tA.value < tB.value ? -1 : 1;
    }
  }
  return 0;
}

export function compareSemver(a, b) {
  const parsedA = parseSemver(a);
  const parsedB = parseSemver(b);
  if (!parsedA || !parsedB) {
    throw new PolicyValidationError('版本号格式无效');
  }
  return compareParsedSemver(parsedA, parsedB);
}

export function deterministicBucket(seed, policyId) {
  const bytes = encoder.encode(`${policyId ?? ''}:${seed ?? ''}`);
  let hash = 0x811c9dc5;
  for (let i = 0; i < bytes.length; i++) {
    hash ^= bytes[i];
    hash = Math.imul(hash, 0x01000193);
  }
  return (hash >>> 0) % 100;
}

export function normalizePlatform(raw) {
  if (typeof raw !== 'string') return 'all';
  const clean = raw.trim().toLowerCase();
  if (!clean || clean === 'all') return 'all';
  if (clean === 'android') return 'android';
  if (clean === 'windows' || clean === 'win' || clean === 'win32' || clean === 'win64') return 'windows';
  return clean;
}

export function evaluateVersionPolicyMatch(rules, options = {}) {
  const {
    globalKillSwitch = false,
    platform = 'all',
    version = '',
    seed = '',
    now = Date.now(),
  } = options;

  if (globalKillSwitch) {
    return {
      matchedRuleId: null,
      verdict: {status: 'ok', allowBackupExport: true, ttlSeconds: 300},
    };
  }

  const parsedVersion = parseSemver(version);
  if (!parsedVersion || !Array.isArray(rules) || rules.length === 0) {
    return {
      matchedRuleId: null,
      verdict: {status: 'ok', allowBackupExport: true, ttlSeconds: 1800},
    };
  }

  const reqPlatform = normalizePlatform(platform);
  const nowMs = Number.isFinite(Number(now)) ? Number(now) : Date.now();
  const candidates = [];

  for (const rule of rules) {
    if (!rule || Number(rule.enabled) !== 1) continue;
    const rulePlatform = normalizePlatform(rule.platform || 'all');
    if (rulePlatform !== 'all' && rulePlatform !== reqPlatform) continue;
    const effectiveAt = Number(rule.effective_at || 0);
    if (effectiveAt > nowMs) continue;

    if (rule.min_version) {
      const minVer = parseSemver(String(rule.min_version));
      if (!minVer || compareParsedSemver(parsedVersion, minVer) < 0) continue;
    }
    if (rule.max_version) {
      const maxVer = parseSemver(String(rule.max_version));
      if (!maxVer || compareParsedSemver(parsedVersion, maxVer) > 0) continue;
    }

    const rollout = rule.rollout_percent === undefined || rule.rollout_percent === null
      ? 100
      : Number(rule.rollout_percent);
    if (!Number.isFinite(rollout) || rollout <= 0) continue;
    if (rollout < 100 && deterministicBucket(seed, rule.id) >= rollout) continue;

    candidates.push(rule);
  }

  if (candidates.length === 0) {
    return {
      matchedRuleId: null,
      verdict: {status: 'ok', allowBackupExport: true, ttlSeconds: 1800},
    };
  }

  candidates.sort((a, b) => {
    const prioDiff = Number(b.priority ?? 100) - Number(a.priority ?? 100);
    if (prioDiff !== 0) return prioDiff;
    const sevDiff = (LEVEL_SEVERITY[b.level] || 0) - (LEVEL_SEVERITY[a.level] || 0);
    if (sevDiff !== 0) return sevDiff;
    const timeDiff = Number(b.updated_at || 0) - Number(a.updated_at || 0);
    if (timeDiff !== 0) return timeDiff;
    return String(a.id || '').localeCompare(String(b.id || ''));
  });

  const matched = candidates[0];
  const level = POLICY_LEVELS.has(matched.level) ? matched.level : 'optional';
  return {
    matchedRuleId: matched.id || null,
    verdict: {
      status: level,
      title: matched.title || DEFAULT_TITLE,
      message: matched.message || DEFAULT_MESSAGES[level],
      targetVersion: matched.target_version || '',
      downloadUrl: matched.download_url || DEFAULT_DOWNLOAD_URL,
      allowBackupExport: true,
      ttlSeconds: level === 'block' || level === 'retire' ? 300 : 1800,
    },
  };
}

export function evaluateVersionPolicy(rules, options = {}) {
  return evaluateVersionPolicyMatch(rules, options).verdict;
}

function isMissingTableError(error) {
  return /no such table/i.test(String(error?.message || error || ''));
}

export async function ensurePolicyTables(db) {
  if (!db || typeof db.prepare !== 'function') return false;
  for (const sql of POLICY_DDL_STATEMENTS) {
    await db.prepare(sql).run();
  }
  return true;
}

export async function loadPolicyState(db, {onlyEnabled = false, createIfMissing = false} = {}) {
  if (!db || typeof db.prepare !== 'function') {
    return {globalKillSwitch: false, rules: [], degraded: true};
  }

  const read = async () => {
    const sql = onlyEnabled
      ? 'SELECT id,enabled,platform,min_version,max_version,level,effective_at,rollout_percent,withdraw_assets,target_version,title,message,download_url,internal_note,priority,updated_at FROM version_policies WHERE enabled=1 ORDER BY priority DESC,updated_at DESC'
      : 'SELECT id,enabled,platform,min_version,max_version,level,effective_at,rollout_percent,withdraw_assets,target_version,title,message,download_url,internal_note,priority,updated_at FROM version_policies ORDER BY priority DESC,updated_at DESC';
    const [rulesRes, settingRow] = await Promise.all([
      db.prepare(sql).all(),
      db.prepare("SELECT value FROM policy_settings WHERE key='global_kill_switch'").first(),
    ]);
    return {
      globalKillSwitch: settingRow?.value === '1' || settingRow?.value === 'true',
      rules: Array.isArray(rulesRes?.results) ? rulesRes.results : [],
      degraded: false,
    };
  };

  try {
    return await read();
  } catch (error) {
    if (isMissingTableError(error)) {
      if (createIfMissing) {
        await ensurePolicyTables(db);
        return await read();
      }
      try {
        await ensurePolicyTables(db);
        return await read();
      } catch {
        return {globalKillSwitch: false, rules: [], degraded: true};
      }
    }
    if (!createIfMissing) {
      return {globalKillSwitch: false, rules: [], degraded: true};
    }
    throw error;
  }
}

export function serializeAdminPolicy(row) {
  return {
    id: row.id,
    enabled: Boolean(row.enabled),
    platform: row.platform,
    min_version: row.min_version || '',
    max_version: row.max_version || '',
    level: row.level,
    effective_at: Number(row.effective_at || 0),
    rollout_percent: Number(row.rollout_percent ?? 100),
    withdraw_assets: Boolean(row.withdraw_assets),
    target_version: row.target_version || '',
    title: row.title || '',
    message: row.message || '',
    download_url: row.download_url || '',
    internal_note: row.internal_note || '',
    priority: Number(row.priority ?? 100),
    updated_at: Number(row.updated_at || 0),
  };
}

function cleanText(value, max, fieldLabel) {
  if (value === undefined || value === null) return '';
  if (typeof value !== 'string') throw new PolicyValidationError(`${fieldLabel}格式无效`);
  const clean = value.trim().replace(/\r\n/g, '\n');
  if (clean.length > max || /[\u0000-\u0008\u000b\u000c\u000e-\u001f]/.test(clean)) {
    throw new PolicyValidationError(`${fieldLabel}长度不能超过 ${max} 字`);
  }
  return clean;
}

export function validatePolicyInput(body, nowMs = Date.now()) {
  if (!body || typeof body !== 'object' || Array.isArray(body)) {
    throw new PolicyValidationError('策略参数无效');
  }
  let id = '';
  if (body.id !== undefined && body.id !== null && String(body.id).trim() !== '') {
    id = String(body.id).trim();
    if (!POLICY_ID_RE.test(id)) throw new PolicyValidationError('策略 ID 格式无效');
  } else {
    id = 'pol_' + crypto.randomUUID().replaceAll('-', '').slice(0, 16);
  }

  if (body.enabled !== undefined && typeof body.enabled !== 'boolean') {
    throw new PolicyValidationError('启用开关格式无效');
  }
  const enabled = body.enabled ? 1 : 0;

  const platform = body.platform === undefined ? 'all' : String(body.platform).trim().toLowerCase();
  if (!POLICY_PLATFORMS.has(platform)) throw new PolicyValidationError('平台选项无效');

  const level = body.level === undefined ? 'optional' : String(body.level).trim().toLowerCase();
  if (!POLICY_LEVELS.has(level)) throw new PolicyValidationError('策略等级无效');

  const minVersion = cleanText(body.min_version ?? '', 32, '最低版本');
  const maxVersion = cleanText(body.max_version ?? '', 32, '最高版本');
  if (minVersion && !parseSemver(minVersion)) throw new PolicyValidationError('最低版本 SemVer 格式无效');
  if (maxVersion && !parseSemver(maxVersion)) throw new PolicyValidationError('最高版本 SemVer 格式无效');
  if (minVersion && maxVersion && compareSemver(minVersion, maxVersion) > 0) {
    throw new PolicyValidationError('最低版本不能高于最高版本');
  }

  const effectiveAt = body.effective_at === undefined || body.effective_at === null || body.effective_at === ''
    ? 0
    : Number(body.effective_at);
  if (!Number.isSafeInteger(effectiveAt) || effectiveAt < 0) {
    throw new PolicyValidationError('生效时间无效');
  }

  const rolloutPercent = body.rollout_percent === undefined || body.rollout_percent === null || body.rollout_percent === ''
    ? 100
    : Number(body.rollout_percent);
  if (!Number.isInteger(rolloutPercent) || rolloutPercent < 0 || rolloutPercent > 100) {
    throw new PolicyValidationError('灰度比例应为 0–100 的整数');
  }

  if (body.withdraw_assets !== undefined && typeof body.withdraw_assets !== 'boolean') {
    throw new PolicyValidationError('撤包标记格式无效');
  }
  const withdrawAssets = body.withdraw_assets ? 1 : 0;

  const targetVersion = cleanText(body.target_version ?? '', 32, '目标版本');
  if (targetVersion && !parseSemver(targetVersion)) throw new PolicyValidationError('目标版本 SemVer 格式无效');

  const title = cleanText(body.title ?? '', 120, '提示标题');
  const message = cleanText(body.message ?? '', 1000, '提示正文');
  const downloadUrl = cleanText(body.download_url ?? '', 300, '下载地址');
  if (downloadUrl) {
    let parsedUrl;
    try {
      parsedUrl = new URL(downloadUrl);
    } catch {
      throw new PolicyValidationError('下载地址格式无效');
    }
    if (parsedUrl.protocol !== 'https:') {
      throw new PolicyValidationError('下载地址必须使用 https://');
    }
  }

  const internalNote = cleanText(body.internal_note ?? '', 1000, '内部备注');
  const priority = body.priority === undefined || body.priority === null || body.priority === ''
    ? 100
    : Number(body.priority);
  if (!Number.isInteger(priority) || priority < -10000 || priority > 10000) {
    throw new PolicyValidationError('优先级应为 -10000 到 10000 的整数');
  }

  return {
    id,
    enabled,
    platform,
    min_version: minVersion,
    max_version: maxVersion,
    level,
    effective_at: effectiveAt,
    rollout_percent: rolloutPercent,
    withdraw_assets: withdrawAssets,
    target_version: targetVersion,
    title,
    message,
    download_url: downloadUrl,
    internal_note: internalNote,
    priority,
    updated_at: nowMs,
  };
}

export function validatePolicyId(id) {
  if (typeof id !== 'string' || !POLICY_ID_RE.test(id)) {
    throw new PolicyValidationError('策略 ID 格式无效');
  }
  return id;
}
