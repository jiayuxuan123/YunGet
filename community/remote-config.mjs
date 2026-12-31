import {
  compareParsedSemver,
  deterministicBucket,
  normalizePlatform,
  parseSemver,
} from './version-policy.mjs';

export const REMOTE_CONFIG_KEY = 'active';
export const REMOTE_CONFIG_MAX_THEME_JSON = 16384;
export const REMOTE_CONFIG_MODES = new Set(['auto', 'force_off', 'force_newyear_day', 'force_newyear']);
export const REMOTE_BANNER_TONES = new Set(['info', 'festive', 'warn']);
export const REMOTE_PLATFORMS = new Set(['all', 'android', 'windows']);

const HEX64_RE = /^[a-f0-9]{64}$/;
const SAFE_ID_RE = /^[A-Za-z0-9._-]{1,64}$/;
const PROVIDER_ID_RE = /^[A-Za-z0-9._-]{1,64}$/;

export const REMOTE_CONFIG_DDL_STATEMENTS = Object.freeze([
  `CREATE TABLE IF NOT EXISTS remote_config (
    key TEXT PRIMARY KEY,
    payload TEXT NOT NULL,
    revision INTEGER NOT NULL DEFAULT 1,
    updated_at INTEGER NOT NULL,
    updated_by TEXT NOT NULL DEFAULT 'admin'
  )`,
  `CREATE TABLE IF NOT EXISTS remote_config_history (
    revision INTEGER PRIMARY KEY,
    payload TEXT NOT NULL,
    note TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    created_by TEXT NOT NULL DEFAULT 'admin'
  )`,
  `CREATE INDEX IF NOT EXISTS remote_config_history_created ON remote_config_history(created_at DESC)`,
]);

export const DEFAULT_REMOTE_CONFIG = Object.freeze({
  killSwitch: false,
  ttlSeconds: 1800,
  festiveSkin: {
    mode: 'auto',
    startYmd: 0,
    endYmd: 0,
    badgeText: '',
  },
  banner: {
    enabled: false,
    id: '',
    tone: 'info',
    title: '',
    message: '',
    actionLabel: '',
    actionUrl: '',
    dismissible: true,
    platforms: ['all'],
    minVersion: '',
    maxVersion: '',
  },
  otaHotfix: {
    enabled: false,
    id: '',
    title: '',
    notes: '',
    rolloutPercent: 100,
    silentCheck: true,
    windows: {
      baseVersion: '',
      targetVersion: '',
      deltaUrl: '',
      deltaSha256: '',
      deltaSize: 0,
      targetSha256: '',
      targetSize: 0,
      fullUrl: '',
    },
    android: {
      baseVersion: '',
      targetVersion: '',
      deltaUrl: '',
      deltaSha256: '',
      deltaSize: 0,
      targetSha256: '',
      targetSize: 0,
      fullUrl: '',
    },
  },
  mirrors: {
    githubPrefixes: [],
    pluginIndexMirror: '',
  },
  providerTuning: {
    defaultThreads: 0,
    retryMax: 0,
    disabledProviders: [],
  },
  cloudTheme: {
    enabled: false,
    lightJson: '',
    darkJson: '',
  },
});

export class RemoteConfigValidationError extends Error {
  constructor(message) {
    super(message);
    this.status = 422;
  }
}

function isMissingTableError(error) {
  return /no such table/i.test(String(error?.message || error || ''));
}

function cloneDefaultConfig() {
  return structuredClone(DEFAULT_REMOTE_CONFIG);
}

function cleanText(value, max, label) {
  if (value === undefined || value === null) return '';
  if (typeof value !== 'string') throw new RemoteConfigValidationError(`${label}格式无效`);
  const clean = value.trim().replace(/\r\n/g, '\n');
  if (clean.length > max || /[\u0000-\u0008\u000b\u000c\u000e-\u001f]/.test(clean)) {
    throw new RemoteConfigValidationError(`${label}长度不能超过 ${max} 字`);
  }
  return clean;
}

function cleanBool(value, fallback = false, label = '开关') {
  if (value === undefined || value === null) return fallback;
  if (typeof value !== 'boolean') throw new RemoteConfigValidationError(`${label}格式无效`);
  return value;
}

function cleanInt(value, fallback, min, max, label) {
  if (value === undefined || value === null || value === '') return fallback;
  const n = Number(value);
  if (!Number.isInteger(n) || n < min || n > max) {
    throw new RemoteConfigValidationError(`${label}应为 ${min}–${max} 的整数`);
  }
  return n;
}

function isPrivateOrLoopbackIPv4(hostname) {
  const m = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(hostname);
  if (!m) return false;
  const parts = m.slice(1).map(Number);
  if (parts.some(p => p < 0 || p > 255)) return true;
  const [a, b] = parts;
  if (a === 0 || a === 10 || a === 127) return true;
  if (a === 169 && b === 254) return true;
  if (a === 172 && b >= 16 && b <= 31) return true;
  if (a === 192 && b === 168) return true;
  if (a === 100 && b >= 64 && b <= 127) return true;
  if (a >= 224) return true;
  return false;
}

function isPrivateOrLoopbackIPv6(hostname) {
  const raw = hostname.replace(/^\[|\]$/g, '').toLowerCase();
  if (!raw.includes(':')) return false;
  if (raw === '::' || raw === '::1') return true;
  if (/^::ffff:(\d{1,3}\.){3}\d{1,3}$/.test(raw)) {
    return isPrivateOrLoopbackIPv4(raw.slice('::ffff:'.length));
  }
  if (raw.startsWith('fc') || raw.startsWith('fd')) return true;
  if (/^fe[89ab]/.test(raw)) return true;
  if (raw.startsWith('ff')) return true;
  return false;
}

export function validatePublicHttpsUrl(raw, label, {allowEmpty = true} = {}) {
  const clean = cleanText(raw, 500, label);
  if (!clean) {
    if (allowEmpty) return '';
    throw new RemoteConfigValidationError(`${label}不能为空`);
  }
  let parsed;
  try {
    parsed = new URL(clean);
  } catch {
    throw new RemoteConfigValidationError(`${label}格式无效`);
  }
  if (parsed.protocol !== 'https:') {
    throw new RemoteConfigValidationError(`${label}必须使用 https://`);
  }
  if (parsed.username || parsed.password) {
    throw new RemoteConfigValidationError(`${label}不得包含账号或密码`);
  }
  const host = (parsed.hostname || '').toLowerCase().replace(/\.$/, '');
  if (!host) throw new RemoteConfigValidationError(`${label}缺少主机名`);
  if (
    host === 'localhost' ||
    host.endsWith('.localhost') ||
    host.endsWith('.local') ||
    host.endsWith('.internal') ||
    host === 'metadata.google.internal' ||
    isPrivateOrLoopbackIPv4(host) ||
    isPrivateOrLoopbackIPv6(host)
  ) {
    throw new RemoteConfigValidationError(`${label}禁止指向本地、回环或私有地址`);
  }
  if (!host.includes('.') && !host.includes(':')) {
    throw new RemoteConfigValidationError(`${label}必须使用公网域名`);
  }
  return clean;
}

function validateYmd(value, label) {
  const n = cleanInt(value, 0, 0, 29991231, label);
  if (n === 0) return 0;
  const y = Math.floor(n / 10000);
  const m = Math.floor((n % 10000) / 100);
  const d = n % 100;
  if (y < 2025 || y > 2099 || m < 1 || m > 12 || d < 1 || d > 31) {
    throw new RemoteConfigValidationError(`${label}格式应为 YYYYMMDD`);
  }
  return n;
}

function validateHotfixPlatform(input, label) {
  const src = input && typeof input === 'object' && !Array.isArray(input) ? input : {};
  const baseVersion = cleanText(src.baseVersion ?? '', 32, `${label}基线版本`);
  const targetVersion = cleanText(src.targetVersion ?? '', 32, `${label}目标版本`);
  if (baseVersion && !parseSemver(baseVersion)) {
    throw new RemoteConfigValidationError(`${label}基线版本格式无效`);
  }
  if (targetVersion && !parseSemver(targetVersion)) {
    throw new RemoteConfigValidationError(`${label}目标版本格式无效`);
  }
  const deltaUrl = validatePublicHttpsUrl(src.deltaUrl ?? '', `${label}差分包地址`);
  const fullUrl = validatePublicHttpsUrl(src.fullUrl ?? '', `${label}全量包地址`);
  const deltaSha256 = cleanText(src.deltaSha256 ?? '', 64, `${label}差分包 SHA256`).toLowerCase();
  const targetSha256 = cleanText(src.targetSha256 ?? '', 64, `${label}目标文件 SHA256`).toLowerCase();
  if (deltaSha256 && !HEX64_RE.test(deltaSha256)) {
    throw new RemoteConfigValidationError(`${label}差分包 SHA256 必须为 64 位十六进制`);
  }
  if (targetSha256 && !HEX64_RE.test(targetSha256)) {
    throw new RemoteConfigValidationError(`${label}目标文件 SHA256 必须为 64 位十六进制`);
  }
  const deltaSize = cleanInt(src.deltaSize, 0, 0, 2_000_000_000, `${label}差分包大小`);
  const targetSize = cleanInt(src.targetSize, 0, 0, 2_000_000_000, `${label}目标文件大小`);

  if (deltaUrl) {
    if (!baseVersion || !targetVersion) {
      throw new RemoteConfigValidationError(`${label}配置差分包时必须填写基线版本和目标版本`);
    }
    if (compareParsedSemver(parseSemver(baseVersion), parseSemver(targetVersion)) >= 0) {
      throw new RemoteConfigValidationError(`${label}目标版本必须高于基线版本`);
    }
    if (!deltaSha256 || deltaSize <= 0) {
      throw new RemoteConfigValidationError(`${label}配置差分包时必须填写有效的 SHA256 与字节大小`);
    }
    if (targetSha256 && targetSize <= 0) {
      throw new RemoteConfigValidationError(`${label}填写目标 SHA256 时必须填写目标文件大小`);
    }
  }
  return {
    baseVersion,
    targetVersion,
    deltaUrl,
    deltaSha256,
    deltaSize,
    targetSha256,
    targetSize,
    fullUrl,
  };
}

function validateThemeJson(raw, label) {
  const clean = cleanText(raw ?? '', REMOTE_CONFIG_MAX_THEME_JSON, label);
  if (!clean) return '';
  let parsed;
  try {
    parsed = JSON.parse(clean);
  } catch {
    throw new RemoteConfigValidationError(`${label}必须是合法的 JSON 对象`);
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    throw new RemoteConfigValidationError(`${label}必须是 JSON 对象`);
  }
  return JSON.stringify(parsed);
}

export function validateRemoteConfigInput(body) {
  if (!body || typeof body !== 'object' || Array.isArray(body)) {
    throw new RemoteConfigValidationError('云控配置格式无效');
  }

  const killSwitch = cleanBool(body.killSwitch, false, '全局总闸');
  const ttlSeconds = cleanInt(body.ttlSeconds, 1800, 60, 86400, '缓存周期（秒）');

  const fSrc = body.festiveSkin && typeof body.festiveSkin === 'object' ? body.festiveSkin : {};
  const mode = String(fSrc.mode || 'auto').trim().toLowerCase();
  if (!REMOTE_CONFIG_MODES.has(mode)) {
    throw new RemoteConfigValidationError('节日装扮模式无效');
  }
  const startYmd = validateYmd(fSrc.startYmd, '节日开始日期');
  const endYmd = validateYmd(fSrc.endYmd, '节日结束日期');
  if (startYmd && endYmd && startYmd > endYmd) {
    throw new RemoteConfigValidationError('节日开始日期不能晚于结束日期');
  }
  const festiveSkin = {
    mode,
    startYmd,
    endYmd,
    badgeText: cleanText(fSrc.badgeText ?? '', 24, '节日徽章文案'),
  };

  const bSrc = body.banner && typeof body.banner === 'object' ? body.banner : {};
  const bannerTone = String(bSrc.tone || 'info').trim().toLowerCase();
  if (!REMOTE_BANNER_TONES.has(bannerTone)) {
    throw new RemoteConfigValidationError('横幅风格无效');
  }
  let platforms = Array.isArray(bSrc.platforms) ? bSrc.platforms : ['all'];
  platforms = [...new Set(platforms.map(p => normalizePlatform(String(p || ''))).filter(p => REMOTE_PLATFORMS.has(p)))];
  if (platforms.length === 0) platforms = ['all'];
  const minVersion = cleanText(bSrc.minVersion ?? '', 32, '横幅最低版本');
  const maxVersion = cleanText(bSrc.maxVersion ?? '', 32, '横幅最高版本');
  if (minVersion && !parseSemver(minVersion)) throw new RemoteConfigValidationError('横幅最低版本格式无效');
  if (maxVersion && !parseSemver(maxVersion)) throw new RemoteConfigValidationError('横幅最高版本格式无效');
  if (minVersion && maxVersion && compareParsedSemver(parseSemver(minVersion), parseSemver(maxVersion)) > 0) {
    throw new RemoteConfigValidationError('横幅最低版本不能高于最高版本');
  }
  const bannerEnabled = cleanBool(bSrc.enabled, false, '横幅开关');
  const bannerId = cleanText(bSrc.id ?? '', 64, '横幅 ID') || (bannerEnabled ? `bn_${Date.now().toString(36)}` : '');
  if (bannerId && !SAFE_ID_RE.test(bannerId)) {
    throw new RemoteConfigValidationError('横幅 ID 仅支持字母、数字、点、短横线和下划线');
  }
  const banner = {
    enabled: bannerEnabled,
    id: bannerId,
    tone: bannerTone,
    title: cleanText(bSrc.title ?? '', 80, '横幅标题'),
    message: cleanText(bSrc.message ?? '', 300, '横幅正文'),
    actionLabel: cleanText(bSrc.actionLabel ?? '', 24, '横幅按钮文字'),
    actionUrl: validatePublicHttpsUrl(bSrc.actionUrl ?? '', '横幅跳转地址'),
    dismissible: cleanBool(bSrc.dismissible, true, '横幅可关闭'),
    platforms,
    minVersion,
    maxVersion,
  };

  const hSrc = body.otaHotfix && typeof body.otaHotfix === 'object' ? body.otaHotfix : {};
  const hotfixEnabled = cleanBool(hSrc.enabled, false, 'OTA 热补丁开关');
  const hotfixId = cleanText(hSrc.id ?? '', 64, '热补丁 ID') || (hotfixEnabled ? `hf_${Date.now().toString(36)}` : '');
  if (hotfixId && !SAFE_ID_RE.test(hotfixId)) {
    throw new RemoteConfigValidationError('热补丁 ID 仅支持字母、数字、点、短横线和下划线');
  }
  const otaHotfix = {
    enabled: hotfixEnabled,
    id: hotfixId,
    title: cleanText(hSrc.title ?? '', 100, '热补丁标题'),
    notes: cleanText(hSrc.notes ?? '', 1000, '热补丁说明'),
    rolloutPercent: cleanInt(hSrc.rolloutPercent, 100, 0, 100, '热补丁灰度比例'),
    silentCheck: cleanBool(hSrc.silentCheck, true, '静默检查'),
    windows: validateHotfixPlatform(hSrc.windows, 'Windows '),
    android: validateHotfixPlatform(hSrc.android, 'Android '),
  };

  const mSrc = body.mirrors && typeof body.mirrors === 'object' ? body.mirrors : {};
  const rawPrefixes = Array.isArray(mSrc.githubPrefixes) ? mSrc.githubPrefixes : [];
  if (rawPrefixes.length > 10) {
    throw new RemoteConfigValidationError('GitHub 镜像前缀最多配置 10 个');
  }
  const githubPrefixes = [];
  for (const item of rawPrefixes) {
    const u = validatePublicHttpsUrl(String(item || ''), 'GitHub 镜像前缀');
    if (u) githubPrefixes.push(u.endsWith('/') ? u : `${u}/`);
  }
  const mirrors = {
    githubPrefixes: [...new Set(githubPrefixes)],
    pluginIndexMirror: validatePublicHttpsUrl(mSrc.pluginIndexMirror ?? '', '插件索引镜像地址'),
  };

  const pSrc = body.providerTuning && typeof body.providerTuning === 'object' ? body.providerTuning : {};
  const rawDisabled = Array.isArray(pSrc.disabledProviders) ? pSrc.disabledProviders : [];
  if (rawDisabled.length > 32) {
    throw new RemoteConfigValidationError('停用网盘列表最多 32 项');
  }
  const disabledProviders = [];
  for (const item of rawDisabled) {
    const id = cleanText(String(item || ''), 64, '网盘标识');
    if (!id) continue;
    if (!PROVIDER_ID_RE.test(id)) throw new RemoteConfigValidationError(`网盘标识无效：${id}`);
    disabledProviders.push(id);
  }
  const providerTuning = {
    defaultThreads: cleanInt(pSrc.defaultThreads, 0, 0, 64, '默认线程数'),
    retryMax: cleanInt(pSrc.retryMax, 0, 0, 10, '最大重试次数'),
    disabledProviders: [...new Set(disabledProviders)],
  };

  const tSrc = body.cloudTheme && typeof body.cloudTheme === 'object' ? body.cloudTheme : {};
  const cloudTheme = {
    enabled: cleanBool(tSrc.enabled, false, '云端主题覆写'),
    lightJson: validateThemeJson(tSrc.lightJson, '浅色主题 JSON'),
    darkJson: validateThemeJson(tSrc.darkJson, '深色主题 JSON'),
  };

  return {
    killSwitch,
    ttlSeconds,
    festiveSkin,
    banner,
    otaHotfix,
    mirrors,
    providerTuning,
    cloudTheme,
  };
}

function versionMatchesRange(parsedVer, minVersion, maxVersion) {
  if (!minVersion && !maxVersion) return true;
  if (!parsedVer) return false;
  if (minVersion) {
    const minP = parseSemver(minVersion);
    if (!minP || compareParsedSemver(parsedVer, minP) < 0) return false;
  }
  if (maxVersion) {
    const maxP = parseSemver(maxVersion);
    if (!maxP || compareParsedSemver(parsedVer, maxP) > 0) return false;
  }
  return true;
}

export function evaluateRemoteConfig(stateOrConfig, options = {}) {
  const revision = Number(stateOrConfig?.revision || 0);
  const updatedAt = Number(stateOrConfig?.updatedAt || 0);
  const cfg = stateOrConfig?.config && typeof stateOrConfig.config === 'object'
    ? stateOrConfig.config
    : (stateOrConfig && typeof stateOrConfig === 'object' ? stateOrConfig : cloneDefaultConfig());

  if (!cfg || cfg.killSwitch) {
    return {
      revision,
      updatedAt,
      killSwitch: true,
      ttlSeconds: 300,
      festiveSkin: {mode: 'auto', startYmd: 0, endYmd: 0, badgeText: ''},
      banner: null,
      activeHotfix: null,
      mirrors: {githubPrefixes: [], pluginIndexMirror: ''},
      providerTuning: {defaultThreads: 0, retryMax: 0, disabledProviders: []},
      cloudTheme: null,
    };
  }

  const reqPlatform = normalizePlatform(options.platform || 'all');
  const parsedVer = parseSemver(String(options.version || ''));
  const seed = String(options.seed || '');

  let banner = null;
  if (cfg.banner?.enabled && (cfg.banner.title || cfg.banner.message)) {
    const allowed = Array.isArray(cfg.banner.platforms) ? cfg.banner.platforms : ['all'];
    const platformMatch = allowed.includes('all') || allowed.includes(reqPlatform);
    const verMatch = versionMatchesRange(parsedVer, cfg.banner.minVersion, cfg.banner.maxVersion);
    if (platformMatch && verMatch) {
      banner = {
        id: cfg.banner.id || '',
        tone: cfg.banner.tone || 'info',
        title: cfg.banner.title || '',
        message: cfg.banner.message || '',
        actionLabel: cfg.banner.actionLabel || '',
        actionUrl: cfg.banner.actionUrl || '',
        dismissible: cfg.banner.dismissible !== false,
      };
    }
  }

  let activeHotfix = null;
  const hf = cfg.otaHotfix;
  if (hf?.enabled && (reqPlatform === 'windows' || reqPlatform === 'android')) {
    const pInfo = hf[reqPlatform];
    const rollout = Number(hf.rolloutPercent ?? 100);
    const inRollout = rollout >= 100 || (rollout > 0 && deterministicBucket(seed, hf.id || 'hotfix') < rollout);
    if (inRollout && pInfo && parsedVer && pInfo.baseVersion && pInfo.targetVersion) {
      const baseP = parseSemver(pInfo.baseVersion);
      const targetP = parseSemver(pInfo.targetVersion);
      const hasPackage = Boolean((pInfo.deltaUrl && pInfo.deltaSha256 && pInfo.deltaSize > 0) || pInfo.fullUrl);
      if (
        hasPackage &&
        baseP &&
        targetP &&
        compareParsedSemver(parsedVer, baseP) === 0 &&
        compareParsedSemver(parsedVer, targetP) < 0
      ) {
        activeHotfix = {
          id: hf.id || `hf_${pInfo.targetVersion}`,
          title: hf.title || `发现快速热修复 ${pInfo.targetVersion}`,
          notes: hf.notes || '',
          silentCheck: hf.silentCheck !== false,
          platform: reqPlatform,
          baseVersion: pInfo.baseVersion,
          targetVersion: pInfo.targetVersion,
          deltaUrl: pInfo.deltaUrl || '',
          deltaSha256: pInfo.deltaSha256 || '',
          deltaSize: Number(pInfo.deltaSize || 0),
          targetSha256: pInfo.targetSha256 || '',
          targetSize: Number(pInfo.targetSize || 0),
          fullUrl: pInfo.fullUrl || '',
        };
      }
    }
  }

  let cloudTheme = null;
  if (cfg.cloudTheme?.enabled && (cfg.cloudTheme.lightJson || cfg.cloudTheme.darkJson)) {
    cloudTheme = {
      enabled: true,
      lightJson: cfg.cloudTheme.lightJson || '',
      darkJson: cfg.cloudTheme.darkJson || '',
    };
  }

  return {
    revision,
    updatedAt,
    killSwitch: false,
    ttlSeconds: Number(cfg.ttlSeconds || 1800),
    festiveSkin: {
      mode: cfg.festiveSkin?.mode || 'auto',
      startYmd: Number(cfg.festiveSkin?.startYmd || 0),
      endYmd: Number(cfg.festiveSkin?.endYmd || 0),
      badgeText: cfg.festiveSkin?.badgeText || '',
    },
    banner,
    activeHotfix,
    mirrors: {
      githubPrefixes: Array.isArray(cfg.mirrors?.githubPrefixes) ? cfg.mirrors.githubPrefixes : [],
      pluginIndexMirror: cfg.mirrors?.pluginIndexMirror || '',
    },
    providerTuning: {
      defaultThreads: Number(cfg.providerTuning?.defaultThreads || 0),
      retryMax: Number(cfg.providerTuning?.retryMax || 0),
      disabledProviders: Array.isArray(cfg.providerTuning?.disabledProviders) ? cfg.providerTuning.disabledProviders : [],
    },
    cloudTheme,
  };
}

export async function ensureRemoteConfigTables(db) {
  if (!db || typeof db.prepare !== 'function') return false;
  for (const sql of REMOTE_CONFIG_DDL_STATEMENTS) {
    await db.prepare(sql).run();
  }
  return true;
}

function parseStoredPayload(raw) {
  try {
    const parsed = JSON.parse(raw);
    return validateRemoteConfigInput(parsed);
  } catch {
    return cloneDefaultConfig();
  }
}

export async function loadRemoteConfigState(db, {createIfMissing = false} = {}) {
  if (!db || typeof db.prepare !== 'function') {
    return {revision: 0, updatedAt: 0, updatedBy: '', config: cloneDefaultConfig(), degraded: true};
  }
  const read = async () => {
    const row = await db.prepare('SELECT payload,revision,updated_at,updated_by FROM remote_config WHERE key=?')
      .bind(REMOTE_CONFIG_KEY).first();
    if (!row) {
      return {revision: 0, updatedAt: 0, updatedBy: '', config: cloneDefaultConfig(), degraded: false};
    }
    return {
      revision: Number(row.revision || 0),
      updatedAt: Number(row.updated_at || 0),
      updatedBy: row.updated_by || 'admin',
      config: parseStoredPayload(row.payload),
      degraded: false,
    };
  };
  try {
    return await read();
  } catch (error) {
    if (isMissingTableError(error)) {
      if (createIfMissing) {
        await ensureRemoteConfigTables(db);
        return await read();
      }
      return {revision: 0, updatedAt: 0, updatedBy: '', config: cloneDefaultConfig(), degraded: true};
    }
    if (!createIfMissing) {
      return {revision: 0, updatedAt: 0, updatedBy: '', config: cloneDefaultConfig(), degraded: true};
    }
    throw error;
  }
}

export async function listRemoteConfigHistory(db, limit = 20) {
  if (!db || typeof db.prepare !== 'function') return [];
  const safeLimit = Math.max(1, Math.min(50, Number(limit) || 20));
  try {
    const res = await db.prepare(
      'SELECT revision,note,created_at,created_by,payload FROM remote_config_history ORDER BY revision DESC LIMIT ?'
    ).bind(safeLimit).all();
    return (Array.isArray(res?.results) ? res.results : []).map(r => {
      const cfg = parseStoredPayload(r.payload);
      return {
        revision: Number(r.revision || 0),
        note: r.note || '',
        createdAt: Number(r.created_at || 0),
        createdBy: r.created_by || 'admin',
        killSwitch: Boolean(cfg.killSwitch),
        festiveMode: cfg.festiveSkin?.mode || 'auto',
        bannerEnabled: Boolean(cfg.banner?.enabled),
        hotfixEnabled: Boolean(cfg.otaHotfix?.enabled),
        hotfixId: cfg.otaHotfix?.id || '',
      };
    });
  } catch (error) {
    if (isMissingTableError(error)) return [];
    throw error;
  }
}

export async function saveRemoteConfigState(db, config, {note = '', updatedBy = 'admin', nowMs = Date.now()} = {}) {
  await ensureRemoteConfigTables(db);
  const validated = validateRemoteConfigInput(config);
  const cleanNote = cleanText(note, 200, '变更备注');
  const maxRevRow = await db.prepare('SELECT MAX(revision) AS m FROM remote_config_history').first();
  const curRow = await db.prepare('SELECT revision FROM remote_config WHERE key=?').bind(REMOTE_CONFIG_KEY).first();
  const nextRevision = Math.max(Number(maxRevRow?.m || 0), Number(curRow?.revision || 0)) + 1;
  const serialized = JSON.stringify(validated);
  const stampSec = Math.floor(nowMs / 1000);
  await db.batch([
    db.prepare(`INSERT INTO remote_config(key,payload,revision,updated_at,updated_by)
      VALUES(?,?,?,?,?)
      ON CONFLICT(key) DO UPDATE SET
        payload=excluded.payload,
        revision=excluded.revision,
        updated_at=excluded.updated_at,
        updated_by=excluded.updated_by`)
      .bind(REMOTE_CONFIG_KEY, serialized, nextRevision, nowMs, updatedBy),
    db.prepare('INSERT INTO remote_config_history(revision,payload,note,created_at,created_by) VALUES(?,?,?,?,?)')
      .bind(nextRevision, serialized, cleanNote, nowMs, updatedBy),
    db.prepare('INSERT INTO moderation_log(action,target_id,created_at) VALUES(?,?,?)')
      .bind('remote_config:save', `rev_${nextRevision}`, stampSec),
  ]);
  return {
    revision: nextRevision,
    updatedAt: nowMs,
    updatedBy,
    config: validated,
  };
}

export async function rollbackRemoteConfigRevision(db, targetRevision, {updatedBy = 'admin', nowMs = Date.now()} = {}) {
  const rev = cleanInt(targetRevision, 0, 1, 1_000_000_000, '回滚版本号');
  await ensureRemoteConfigTables(db);
  const row = await db.prepare('SELECT payload,note FROM remote_config_history WHERE revision=?').bind(rev).first();
  if (!row) {
    const err = new RemoteConfigValidationError(`历史版本 rev #${rev} 不存在`);
    err.status = 404;
    throw err;
  }
  const restored = parseStoredPayload(row.payload);
  return saveRemoteConfigState(db, restored, {
    note: `回滚至 rev #${rev}`,
    updatedBy,
    nowMs,
  });
}
