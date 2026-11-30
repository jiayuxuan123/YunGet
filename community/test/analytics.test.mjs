import assert from 'node:assert/strict';
import test from 'node:test';
import {createHandler} from '../worker.mjs';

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
      return new Response(JSON.stringify({data: [{events: 42, installs: 9, app_opens: 15, download_successes: 12, download_failures: 3}]}), {status: 200});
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
  assert.equal(body.summary.download_outcomes, 15);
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