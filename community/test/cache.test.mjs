import assert from 'node:assert/strict';
import test from 'node:test';

import {createHandler} from '../worker.mjs';
import {socialFixture} from './social-fixture.mjs';

function createMemoryCache() {
  const store = new Map();
  return {
    async match(request) {
      const entry = store.get(request.url);
      return entry ? entry.clone() : undefined;
    },
    async put(request, response) {
      store.set(request.url, response.clone());
    },
    async delete(request) {
      return store.delete(request.url);
    },
    size: () => store.size,
  };
}

function instrumentDb(DB) {
  let reads = 0;
  let writes = 0;
  const countSql = sql => {
    if (/^\s*SELECT\b/i.test(sql)) reads += 1;
    else writes += 1;
  };
  const wrappedDb = {
    prepare(sql) {
      const stmt = DB.prepare(sql);
      return {
        bind(...args) {
          stmt.bind(...args);
          return this;
        },
        async first() {
          countSql(sql);
          return stmt.first();
        },
        async all() {
          countSql(sql);
          return stmt.all();
        },
        async run() {
          countSql(sql);
          return stmt.run();
        },
        execute() {
          countSql(sql);
          return stmt.execute();
        },
      };
    },
    async batch(statements) {
      return DB.batch(statements);
    },
  };
  return {
    DB: wrappedDb,
    counts: () => ({reads, writes}),
    reset() { reads = 0; writes = 0; },
  };
}

test('GET /api/version-policy caches across requests, keeps no-store, and invalidates on admin changes', async () => {
  const fx = socialFixture();
  try {
    const cache = createMemoryCache();
    const metered = instrumentDb(fx.env.DB);
    const env = {...fx.env, DB: metered.DB, RESPONSE_CACHE: cache};
    const handle = createHandler({verifyAdmin: async req => req.headers.get('X-Test-Admin') === 'local-fixture' ? {developer: true} : null});

    const saveRes = await handle(new Request(env.PUBLIC_ORIGIN + '/admin/api/version-policies', {
      method: 'POST',
      headers: {Origin: env.PUBLIC_ORIGIN, 'X-Test-Admin': 'local-fixture', 'Content-Type': 'application/json'},
      body: JSON.stringify({id: 'pol-cache', enabled: true, platform: 'android', min_version: '2.0.0', max_version: '2.7.55', level: 'warn'}),
    }), env);
    assert.equal(saveRes.status, 201);
    metered.reset();

    const r1 = await handle(new Request(env.PUBLIC_ORIGIN + '/api/version-policy?platform=android&version=2.7.10'), env);
    assert.equal(r1.status, 200);
    assert.equal(r1.headers.get('Cache-Control'), 'no-store');
    assert.equal((await r1.json()).status, 'warn');
    assert.equal(metered.counts().reads, 2);

    metered.reset();
    const r2 = await handle(new Request(env.PUBLIC_ORIGIN + '/api/version-policy?platform=android&version=2.7.10'), env);
    assert.equal(r2.status, 200);
    assert.equal(r2.headers.get('Cache-Control'), 'no-store');
    assert.equal((await r2.json()).status, 'warn');
    assert.equal(metered.counts().reads, 0);

    // Kill switch invalidates both memory and edge caches immediately
    const killRes = await handle(new Request(env.PUBLIC_ORIGIN + '/admin/api/version-policies/kill-switch', {
      method: 'PATCH',
      headers: {Origin: env.PUBLIC_ORIGIN, 'X-Test-Admin': 'local-fixture', 'Content-Type': 'application/json'},
      body: JSON.stringify({enabled: true}),
    }), env);
    assert.equal(killRes.status, 200);

    metered.reset();
    const r3 = await handle(new Request(env.PUBLIC_ORIGIN + '/api/version-policy?platform=android&version=2.7.10'), env);
    assert.equal(r3.status, 200);
    assert.equal((await r3.json()).status, 'ok');
    assert.equal(metered.counts().reads, 2);
  } finally {
    fx.close();
  }
});

test('GET /api/announcements and anonymous /api/notifications/unread cache hits and invalidate on update', async () => {
  const fx = socialFixture();
  try {
    const cache = createMemoryCache();
    const metered = instrumentDb(fx.env.DB);
    const env = {...fx.env, DB: metered.DB, RESPONSE_CACHE: cache};
    const handle = createHandler({verifyAdmin: async req => req.headers.get('X-Test-Admin') === 'local-fixture' ? {developer: true} : null});

    const postAnn = (id, title) => handle(new Request(env.PUBLIC_ORIGIN + '/admin/api/announcements', {
      method: 'POST',
      headers: {Origin: env.PUBLIC_ORIGIN, 'X-Test-Admin': 'local-fixture', 'Content-Type': 'application/json'},
      body: JSON.stringify({id, title, body: '公告正文', published: true}),
    }), env);

    assert.equal((await postAnn('ann-1', '公告一')).status, 201);
    metered.reset();

    const a1 = await handle(new Request(env.PUBLIC_ORIGIN + '/api/announcements'), env);
    assert.equal(a1.status, 200);
    assert.equal(a1.headers.get('Cache-Control'), 'public,max-age=60');
    assert.equal((await a1.json()).items.length, 1);
    assert.equal(metered.counts().reads, 1);

    const u1 = await handle(new Request(env.PUBLIC_ORIGIN + '/api/notifications/unread'), env);
    assert.equal(u1.status, 200);
    assert.deepEqual(await u1.json(), {unread: 0, announcements: 1});
    assert.equal(metered.counts().reads, 2);

    metered.reset();
    const a2 = await handle(new Request(env.PUBLIC_ORIGIN + '/api/announcements'), env);
    const u2 = await handle(new Request(env.PUBLIC_ORIGIN + '/api/notifications/unread'), env);
    assert.equal((await a2.json()).items.length, 1);
    assert.deepEqual(await u2.json(), {unread: 0, announcements: 1});
    assert.equal(metered.counts().reads, 0);

    assert.equal((await postAnn('ann-2', '公告二')).status, 201);
    metered.reset();

    const a3 = await handle(new Request(env.PUBLIC_ORIGIN + '/api/announcements'), env);
    const u3 = await handle(new Request(env.PUBLIC_ORIGIN + '/api/notifications/unread'), env);
    assert.equal((await a3.json()).items.length, 2);
    assert.deepEqual(await u3.json(), {unread: 0, announcements: 2});
    assert.equal(metered.counts().reads, 2);
  } finally {
    fx.close();
  }
});

test('anonymous GET /api/posts caches and invalidates on post creation while authenticated requests bypass anonymous cache', async () => {
  const fx = socialFixture();
  try {
    const user = await fx.member('缓存测试用户');
    const cache = createMemoryCache();
    const metered = instrumentDb(fx.env.DB);
    const env = {...fx.env, DB: metered.DB, RESPONSE_CACHE: cache};
    const handle = createHandler({verifyAdmin: async () => null});

    const p1 = await fx.post(user, {body: '第一条公开动态'});
    assert.ok(p1);
    metered.reset();

    // First anonymous list hits DB
    const anon1 = await handle(new Request(env.PUBLIC_ORIGIN + '/api/posts?limit=30'), env);
    assert.equal(anon1.status, 200);
    assert.equal((await anon1.json()).items.length, 1);
    assert.ok(metered.counts().reads > 0);

    // Second anonymous list serves from edge cache with 0 DB reads
    metered.reset();
    const anon2 = await handle(new Request(env.PUBLIC_ORIGIN + '/api/posts?limit=30'), env);
    assert.equal(anon2.status, 200);
    const anon2Body = await anon2.json();
    assert.equal(anon2Body.items.length, 1);
    assert.equal(anon2Body.items[0].mine, false);
    assert.equal(metered.counts().reads, 0);

    // Authenticated request must NOT receive cached anonymous payload (mine must be true)
    const authRes = await handle(new Request(env.PUBLIC_ORIGIN + '/api/posts?limit=30', {
      headers: {Cookie: user.cookie},
    }), env);
    assert.equal(authRes.status, 200);
    const authBody = await authRes.json();
    assert.equal(authBody.items[0].mine, true);

    // Creating a new post purges anonymous feed cache
    const createRes = await handle(new Request(env.PUBLIC_ORIGIN + '/api/posts', {
      method: 'POST',
      headers: {
        Origin: env.PUBLIC_ORIGIN,
        Cookie: user.cookie,
        'CF-Connecting-IP': '192.0.2.42',
        'Content-Type': 'application/json',
        'Idempotency-Key': crypto.randomUUID(),
      },
      body: JSON.stringify({body: '第二条公开动态', category: 'discussion', challenge: await fx.proof('/api/posts')}),
    }), env);
    assert.equal(createRes.status, 201);

    const anon3 = await handle(new Request(env.PUBLIC_ORIGIN + '/api/posts?limit=30'), env);
    assert.equal(anon3.status, 200);
    assert.equal((await anon3.json()).items.length, 2);
  } finally {
    fx.close();
  }
});

test('POST /api/analytics with ANALYTICS_D1_ROLLUP=0 writes only to Analytics Engine with zero D1 touches', async () => {
  let d1Touches = 0;
  const points = [];
  const env = {
    PUBLIC_ORIGIN: 'https://community.example.com',
    COMMUNITY_VERIFICATION_SECRET: 'synthetic-test-secret',
    ANALYTICS_D1_ROLLUP: '0',
    DB: {
      prepare() { d1Touches += 1; throw new Error('D1 should not be called'); },
      batch() { d1Touches += 1; throw new Error('D1 should not be called'); },
    },
    ANALYTICS: {
      writeDataPoint(dp) { points.push(dp); },
    },
  };
  const handle = createHandler({verifyAdmin: async () => null});
  const res = await handle(new Request(env.PUBLIC_ORIGIN + '/api/analytics', {
    method: 'POST',
    headers: {'Content-Type': 'application/json', 'X-YunGet-Analytics': '1'},
    body: JSON.stringify({
      install_id: '10000000-0000-4000-8000-000000000099',
      events: [{event: 'app_open', app_version: '2.8.3', platform: 'android', properties: {occurrences: 3}}],
    }),
  }), env);
  assert.equal(res.status, 202);
  assert.equal(d1Touches, 0);
  assert.equal(points.length, 1);
});

test('GET /api/session skips session expiry DB write when more than 25 days remain', async () => {
  const fx = socialFixture();
  try {
    const user = await fx.member('会话节流测试');
    const metered = instrumentDb(fx.env.DB);
    const env = {...fx.env, DB: metered.DB};
    const handle = createHandler({verifyAdmin: async () => null});
    const now = Math.floor(Date.now() / 1000);

    // Set expires_at > 25 days from now -> should skip UPDATE sessions
    fx.sqlite.prepare('UPDATE sessions SET expires_at=? WHERE id_hash=?').run(now + 28 * 86400, user.id);
    metered.reset();
    const r1 = await handle(new Request(env.PUBLIC_ORIGIN + '/api/session', {headers: {Cookie: user.cookie}}), env);
    assert.equal(r1.status, 200);
    assert.equal(metered.counts().writes, 0);

    // Set expires_at < 25 days from now -> should run UPDATE sessions
    fx.sqlite.prepare('UPDATE sessions SET expires_at=? WHERE id_hash=?').run(now + 10 * 86400, user.id);
    metered.reset();
    const r2 = await handle(new Request(env.PUBLIC_ORIGIN + '/api/session', {headers: {Cookie: user.cookie}}), env);
    assert.equal(r2.status, 200);
    assert.equal(metered.counts().writes, 1);
  } finally {
    fx.close();
  }
});
