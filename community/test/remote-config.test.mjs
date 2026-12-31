import test from 'node:test';
import assert from 'node:assert/strict';
import {
  DEFAULT_REMOTE_CONFIG,
  evaluateRemoteConfig,
  RemoteConfigValidationError,
  validatePublicHttpsUrl,
  validateRemoteConfigInput,
} from '../remote-config.mjs';

const VALID_SHA = 'a'.repeat(64);

test('validatePublicHttpsUrl rejects http, loopback, private and reserved hosts', () => {
  assert.equal(validatePublicHttpsUrl('https://yunget.yunl.us.ci/patch.ygdp', '补丁'), 'https://yunget.yunl.us.ci/patch.ygdp');
  assert.equal(validatePublicHttpsUrl('', '补丁'), '');
  for (const bad of [
    'http://yunget.yunl.us.ci/patch.ygdp',
    'https://localhost/patch.ygdp',
    'https://127.0.0.1/patch.ygdp',
    'https://10.0.0.5/patch.ygdp',
    'https://172.16.0.1/patch.ygdp',
    'https://192.168.1.10/patch.ygdp',
    'https://169.254.169.254/latest/meta-data',
    'https://[::1]/patch.ygdp',
    'https://[fc00::1]/patch.ygdp',
    'https://[fe80::1]/patch.ygdp',
    'https://user:pass@yunget.yunl.us.ci/p',
    'https://intranet/patch.ygdp',
  ]) {
    assert.throws(() => validatePublicHttpsUrl(bad, '测试URL'), RemoteConfigValidationError, `should reject ${bad}`);
  }
});

test('validateRemoteConfigInput enforces hotfix integrity and theme JSON objects', () => {
  assert.throws(() => validateRemoteConfigInput({
    ...DEFAULT_REMOTE_CONFIG,
    otaHotfix: {
      enabled: true,
      id: 'hf_bad',
      windows: {
        baseVersion: '27.01.01',
        targetVersion: '27.01.01',
        deltaUrl: 'https://github.com/jiayuxuan123/YunGet/releases/download/v27.01.02/a.ygdp',
        deltaSha256: VALID_SHA,
        deltaSize: 1234,
      },
    },
  }), RemoteConfigValidationError);

  assert.throws(() => validateRemoteConfigInput({
    ...DEFAULT_REMOTE_CONFIG,
    cloudTheme: {enabled: true, lightJson: '[1,2,3]', darkJson: ''},
  }), RemoteConfigValidationError);

  const ok = validateRemoteConfigInput({
    killSwitch: false,
    ttlSeconds: 900,
    festiveSkin: {mode: 'force_newyear_day', startYmd: 20261231, endYmd: 20270103, badgeText: '2027 元旦'},
    banner: {
      enabled: true,
      id: 'bn_2027',
      tone: 'festive',
      title: '2027 元旦快乐',
      message: '限定主题已开启',
      actionLabel: '看看',
      actionUrl: 'https://yunget.yunl.us.ci/',
      dismissible: true,
      platforms: ['windows'],
    },
    otaHotfix: {
      enabled: true,
      id: 'hf_270101_a',
      title: '修复小问题',
      notes: '快速热修',
      rolloutPercent: 100,
      silentCheck: true,
      windows: {
        baseVersion: '27.01.01',
        targetVersion: '27.01.02',
        deltaUrl: 'https://github.com/jiayuxuan123/YunGet/releases/download/v27.01.02/win.ygdp',
        deltaSha256: VALID_SHA,
        deltaSize: 4096,
        targetSha256: VALID_SHA,
        targetSize: 102400,
      },
    },
    mirrors: {githubPrefixes: ['https://ghfast.top'], pluginIndexMirror: 'https://community.yunget.yunl.us.ci/plugins-mirror/plugins.json'},
    providerTuning: {defaultThreads: 16, retryMax: 3, disabledProviders: ['provider.bad']},
    cloudTheme: {enabled: true, lightJson: '{"accent":"#1D4ED8"}', darkJson: ''},
  });
  assert.equal(ok.mirrors.githubPrefixes[0], 'https://ghfast.top/');
  assert.equal(ok.festiveSkin.mode, 'force_newyear_day');
});

test('evaluateRemoteConfig respects killSwitch, platform filtering, version targeting and rollout', () => {
  const cfg = validateRemoteConfigInput({
    killSwitch: false,
    ttlSeconds: 1200,
    festiveSkin: {mode: 'force_newyear_day', badgeText: '2027 元旦'},
    banner: {
      enabled: true,
      id: 'bn_win',
      tone: 'festive',
      title: '元旦快乐',
      message: 'Windows 专属',
      platforms: ['windows'],
    },
    otaHotfix: {
      enabled: true,
      id: 'hf_1',
      title: '热修 27.01.02',
      rolloutPercent: 100,
      windows: {
        baseVersion: '27.01.01',
        targetVersion: '27.01.02',
        deltaUrl: 'https://github.com/jiayuxuan123/YunGet/releases/download/v27.01.02/win.ygdp',
        deltaSha256: VALID_SHA,
        deltaSize: 2048,
      },
      android: {
        baseVersion: '27.01.01',
        targetVersion: '27.01.02',
        deltaUrl: 'https://github.com/jiayuxuan123/YunGet/releases/download/v27.01.02/app.ygdp',
        deltaSha256: VALID_SHA,
        deltaSize: 1024,
      },
    },
  });

  const winHit = evaluateRemoteConfig({revision: 3, updatedAt: 100, config: cfg}, {platform: 'windows', version: '27.01.01', seed: 'abc'});
  assert.equal(winHit.festiveSkin.mode, 'force_newyear_day');
  assert.equal(winHit.banner?.id, 'bn_win');
  assert.equal(winHit.activeHotfix?.platform, 'windows');
  assert.equal(winHit.activeHotfix?.targetVersion, '27.01.02');

  const andMissBanner = evaluateRemoteConfig({revision: 3, updatedAt: 100, config: cfg}, {platform: 'android', version: '27.01.01', seed: 'abc'});
  assert.equal(andMissBanner.banner, null);
  assert.equal(andMissBanner.activeHotfix?.platform, 'android');

  const wrongBase = evaluateRemoteConfig({revision: 3, updatedAt: 100, config: cfg}, {platform: 'windows', version: '27.01.02', seed: 'abc'});
  assert.equal(wrongBase.activeHotfix, null);

  const killed = evaluateRemoteConfig({revision: 4, updatedAt: 200, config: {...cfg, killSwitch: true}}, {platform: 'windows', version: '27.01.01', seed: 'abc'});
  assert.equal(killed.killSwitch, true);
  assert.equal(killed.banner, null);
  assert.equal(killed.activeHotfix, null);
  assert.equal(killed.ttlSeconds, 300);
});
