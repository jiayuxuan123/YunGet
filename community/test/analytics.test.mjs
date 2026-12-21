import assert from 'node:assert/strict';
import test from 'node:test';
import {readFileSync} from 'node:fs';
import {createHandler} from '../worker.mjs';
import {flushAnalyticsEngine, readAnalyticsRollup, writeAnalyticsBatch} from '../analytics-data.mjs';
import {database} from './social-fixture.mjs';

function analyticsEngineEnv(extra = {}) {
  let d1Touches = 0;
  const points = [];
  return {
    env: {
      DB: {
        prepare() { d1Touches += 1; throw new Error('analytics endpoint must never touch D1'); },
        batch() { d1Touches += 1; throw new Error('analytics endpoint must never touch D1'); },
      },
      ANALYTICS: {
        writeDataPoint(dp) { points.push(dp); },
      },
      PUBLIC_ORIGIN: 'https://community.example.com',
      COMMUNITY_VERIFICATION_SECRET: 'synthetic-analytics-test-secret-not-used-in-production',
      ...extra,
    },
    touches: () => d1Touches,
    points: () => points,
  };
}

test('POST /api/analytics writes to Workers Analytics Engine with zero D1 touches', async () => {
  const setup = analyticsEngineEnv();
  const handle = createHandler({verifyAdmin: async () => ({developer: true})});
  const response = await handle(new Request('https://community.example.com/api/analytics', {
    method: 'POST',
    headers: {'Content-Type': 'application/json', 'X-YunGet-Analytics': '1'},
    body: JSON.stringify({
      install_id: '10000000-0000-4000-8000-000000000001',
      events: [
        {event: 'app_open', app_version: '3.0.0-mygo.1', platform: 'windows', properties: {abi: 'amd64', ui_style: 'modern', occurrences: 2}},
        {event: 'download_completed', app_version: '3.0.0-mygo.1', platform: 'android', properties: {source: 'quark', engine: 'turbodl', abi: 'arm64-v8a'}},
        {event: 'invalid_event_name', app_version: '3.0.0-mygo.1', platform: 'android', properties: {}},
      ],
    }),
  }), setup.env);
  assert.equal(response.status, 202);
  assert.deepEqual(await response.json(), {accepted: 2, provider: 'cloudflare-analytics-engine'});
  assert.equal(setup.touches(), 0);
  assert.equal(setup.points().length, 2);
  assert.equal(setup.points()[0].blobs[0], 'app_open');
  assert.equal(setup.points()[0].doubles[0], 2);
  assert.equal(setup.points()[1].blobs[3], 'quark');
});

test('GET /admin/api/analytics queries Analytics Engine SQL API without touching D1', async () => {
  const setup = analyticsEngineEnv({CF_ACCOUNT_ID: 'acc-demo', CF_AE_TOKEN: 'tok-demo'});
  let sqlCalls = 0;
  const mockFetch = async () => {
    sqlCalls += 1;
    if (sqlCalls === 1) {
      return new Response(JSON.stringify({data: [{
        events: 42, installs: 9, app_opens: 15,
        resolve_successes: 30, resolve_failures: 10, resolve_risk_failures: 8, resolve_effective_failures: 2,
        download_successes: 90, download_failures: 30, download_risk_failures: 20, download_noise_failures: 5, download_effective_failures: 5,
      }]}), {status: 200});
    }
    if (sqlCalls === 3) {
      return new Response(JSON.stringify({data: [
        {app_version: '2.8.3', installs: 2970, count: 120000},
        {app_version: '2.7.55', installs: 1188, count: 48000},
        {app_version: '2.8.4', installs: 20, count: 102},
        {app_version: '2.8.4-beta.1', installs: 5, count: 10},
        {app_version: 'unknown', installs: 3, count: 5},
      ]}), {status: 200});
    }
    if (sqlCalls === 6) {
      return new Response(JSON.stringify({data: [
        {event: 'download_failed', source: 'quark', engine: 'turbodl', error: 'enospc', http_status: 0, stage: 'probing', count: 500, installs: 2},
        {event: 'http_anomaly', source: 'xunlei', engine: 'unknown', error: 'http_400', http_status: 400, stage: 'http_wire', count: 300, installs: 50},
        {event: 'app_crash', source: 'unknown', engine: 'unknown', error: 'crash_npe', http_status: 0, stage: 'startup', count: 4, installs: 4},
        {event: 'download_failed', source: 'quark', engine: 'turbodl', error: 'network', http_status: 412, stage: 'transferring', count: 4474, installs: 393},
        {event: 'download_failed', source: 'baidu', engine: 'turbodl', error: 'auth', http_status: 403, stage: 'transferring', count: 20, installs: 15},
        {event: 'download_failed', source: 'direct', engine: 'turbodl', error: 'short_read', http_status: 206, stage: 'transferring', count: 9, installs: 7},
      ]}), {status: 200});
    }
    return new Response(JSON.stringify({data: []}), {status: 200});
  };
  const handle = createHandler({fetchRemote: mockFetch, verifyAdmin: async () => ({developer: true})});
  const response = await handle(new Request('https://community.example.com/admin/api/analytics?days=30'), setup.env);
  assert.equal(response.status, 200);
  const body = await response.json();
  assert.equal(body.provider, 'cloudflare-analytics-engine');
  assert.equal(body.days, 30);
  assert.equal(body.summary.events, 42);
  assert.equal(body.summary.installs, 9);
  assert.equal(body.summary.download_outcomes, 120);
  assert.equal(body.summary.download_effective_failures, 5);
  assert.equal(body.summary.download_risk_failures, 20);
  assert.ok(body.summary.download_effective_completion_share > 0.94);
  assert.ok(body.summary.download_raw_completion_share === 0.75);
  assert.deepEqual(body.versions.map(v => v.app_version), ['2.8.4', '2.8.4-beta.1', '2.8.3', '2.7.55', 'unknown']);
  // P0 稳定性置顶，P1 引擎网络在后，P2 网盘风控（403/412）不混入默认 errors
  assert.deepEqual(body.errors.map(e => `${e.event}:${e.error}`), ['app_crash:crash_npe', 'download_failed:short_read']);
  assert.deepEqual(body.error_pools.stability.map(e => e.error), ['crash_npe']);
  assert.deepEqual(body.error_pools.engine_network.map(e => e.error), ['short_read']);
  assert.deepEqual(body.error_pools.drive_risk.map(e => e.http_status), [412, 403]);
  assert.equal(body.noise_summary.rows, 2);
  assert.equal(body.noise_summary.events, 800);
  assert.equal(setup.touches(), 0);
});

test('GET /admin/api/analytics degrades gracefully when SQL token is not configured yet', async () => {
  const setup = analyticsEngineEnv();
  const handle = createHandler({verifyAdmin: async () => ({developer: true})});
  const response = await handle(new Request('https://community.example.com/admin/api/analytics?days=7'), setup.env);
  assert.equal(response.status, 200);
  const body = await response.json();
  assert.equal(body.provider, 'cloudflare-analytics-engine');
  assert.match(body.methodology, /CF_AE_TOKEN/);
  assert.equal(setup.touches(), 0);
});

test('D1 rollup counts failing installs with and without a version filter', async t => {
  const {sqlite, DB} = database(readFileSync(new URL('../migrations/0005_analytics_rollup.sql', import.meta.url), 'utf8'));
  t.after(() => sqlite.close());
  const failure = sqlite.prepare(`INSERT INTO analytics_rollup_errors
    (day, app_version, event, error, count) VALUES (?, ?, 'download_failed', 'network', ?)`);
  const install = sqlite.prepare(`INSERT INTO analytics_rollup_error_installs
    (day, app_version, event, error, install_hash) VALUES (?, ?, 'download_failed', 'network', ?)`);
  failure.run('2026-11-30', '2.8.1', 3);
  failure.run('2026-12-01', '2.8.2', 4);
  failure.run('2026-11-01', '2.8.2', 99);
  install.run('2026-11-30', '2.8.1', 'shared-install');
  install.run('2026-12-01', '2.8.2', 'shared-install');
  install.run('2026-12-01', '2.8.2', 'new-install');
  install.run('2026-11-01', '2.8.2', 'old-install');
  const now = Date.parse('2026-12-02T00:00:00Z') / 1000;
  const all = await readAnalyticsRollup(DB, {days: 7, now});
  const version = await readAnalyticsRollup(DB, {days: 7, now, version: '2.8.1'});
  assert.equal(all.errors[0].count, 7);
  assert.equal(all.errors[0].installs, 2);
  assert.equal(version.errors[0].count, 3);
  assert.equal(version.errors[0].installs, 1);
});

test('POST /api/analytics accepts http_407 and new cloud drive sources without dropping events', async () => {
  const setup = analyticsEngineEnv();
  const handle = createHandler({verifyAdmin: async () => ({developer: true})});
  const response = await handle(new Request('https://community.example.com/api/analytics', {
    method: 'POST',
    headers: {'Content-Type': 'application/json', 'X-YunGet-Analytics': '1'},
    body: JSON.stringify({
      install_id: '10000000-0000-4000-8000-000000000002',
      events: [
        {event: 'download_failed', app_version: '2.7.52', platform: 'android', properties: {source: 'aliyun', engine: 'turbodl', error: 'http_407', http_status: 407}},
        {event: 'resolve_success', app_version: '2.7.52', platform: 'windows', properties: {source: 'pikpak', abi: 'amd64'}},
      ],
    }),
  }), setup.env);
  assert.equal(response.status, 202);
  assert.deepEqual(await response.json(), {accepted: 2, provider: 'cloudflare-analytics-engine'});
  assert.equal(setup.points().length, 2);
  assert.equal(setup.points()[0].blobs[3], 'aliyun');
  assert.equal(setup.points()[0].blobs[5], 'http_407');
});

test('writeAnalyticsBatch coalesces duplicate tuples in-batch and aggregates repeat non-error events across requests', async () => {
  const points = [];
  const binding = {writeDataPoint(dp) { points.push(dp); }};
  const waited = [];
  const ctx = {waitUntil(p) { waited.push(p); }};
  const nowSec = Math.floor(Date.parse('2026-12-21T10:00:00Z') / 1000);

  // Batch 1 from user A: 3 identical download_started + 1 error -> first non-error keeps real installHash, error keeps real installHash
  const accepted1 = await writeAnalyticsBatch(binding, 'install-aaa', [
    {event: 'download_started', app_version: '2.8.16', platform: 'android', properties: {source: 'quark', engine: 'turbodl'}},
    {event: 'download_started', app_version: '2.8.16', platform: 'android', properties: {source: 'quark', engine: 'turbodl', occurrences: 2}},
    {event: 'download_completed', app_version: '2.8.16', platform: 'android', properties: {source: 'quark', engine: 'turbodl'}},
    {event: 'download_failed', app_version: '2.8.16', platform: 'android', properties: {source: 'quark', engine: 'turbodl', error: 'short_read'}},
  ], {ctx, env: {CACHE_DISABLED: '1'}, nowSec, flushWindowMs: 5000});
  assert.equal(accepted1, 4);
  // Immediately emitted: 1st download_started (summed occurrences=3, real installHash) + download_failed (real installHash)
  // Buffered into __agg__: download_completed (since install-aaa is already seen today)
  assert.equal(points.length, 2);
  assert.equal(points[0].blobs[0], 'download_started');
  assert.equal(points[0].blobs[8], 'install-aaa');
  assert.equal(points[0].doubles[0], 3);
  assert.equal(points[1].blobs[0], 'download_failed');
  assert.equal(points[1].blobs[8], 'install-aaa');

  // Batch 2 from same user A: another download_completed merges into the same pending aggregate key
  await writeAnalyticsBatch(binding, 'install-aaa', [
    {event: 'download_completed', app_version: '2.8.16', platform: 'android', properties: {source: 'quark', engine: 'turbodl', occurrences: 4}},
  ], {ctx, env: {CACHE_DISABLED: '1'}, nowSec, flushWindowMs: 5000});
  assert.equal(points.length, 2);

  // Explicit flush emits 1 single __agg__ point with occurrences=5 (1 + 4)
  const flushed = flushAnalyticsEngine(binding);
  assert.equal(flushed, 1);
  assert.equal(points.length, 3);
  assert.equal(points[2].blobs[0], 'download_completed');
  assert.equal(points[2].blobs[8], '__agg__');
  assert.equal(points[2].doubles[0], 5);
});