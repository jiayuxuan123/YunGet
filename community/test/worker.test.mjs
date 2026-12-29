import assert from 'node:assert/strict';
import test from 'node:test';

import {createHandler} from '../worker.mjs';

const env = {
  DB:{},
  PUBLIC_ORIGIN:'https://community.example.com',
  COMMUNITY_VERIFICATION_SECRET:'local-unit-test-secret-only-01234567890123',
};

test('serves the community shell and static assets with restrictive headers', async () => {
  const handle = createHandler({verifyAdmin:async()=>null});
  const page = await handle(new Request('https://community.example.com/'), env);
  assert.equal(page.status, 200);
  assert.match(page.headers.get('Content-Type'), /text\/html/);
  assert.match(await page.text(), /云取社区/);
  assert.match(page.headers.get('Content-Security-Policy'), /frame-ancestors 'none'/);
  assert.equal(page.headers.get('X-Frame-Options'), 'DENY');

  const script = await handle(new Request('https://community.example.com/app.js'), env);
  assert.equal(script.status, 200);
  assert.match(script.headers.get('Content-Type'), /text\/javascript/);
});

test('requires developer authorization before admin APIs', async () => {
  const handle = createHandler({verifyAdmin:async()=>null});
  const response = await handle(new Request('https://community.example.com/admin/api/feedback'), env);
  assert.equal(response.status, 401);
  assert.deepEqual(await response.json(), {error:'请先登录开发者账号'});
});

test('rejects cross-origin writes before parsing or using the database', async () => {
  const handle = createHandler({verifyAdmin:async()=>null});
  const response = await handle(new Request('https://community.example.com/api/feedback', {
    method:'POST',
    headers:{Origin:'https://attacker.example', 'Content-Type':'application/json'},
    body:'{}',
  }), env);
  assert.equal(response.status, 403);
  assert.deepEqual(await response.json(), {error:'请在社区页面内操作'});
});

test('exposes only same-origin verification configuration', async () => {
  const handle = createHandler({verifyAdmin:async()=>null});
  const response = await handle(new Request('https://community.example.com/api/config'), env);
  assert.equal(response.status, 200);
  const config=await response.json();
  assert.equal(config.verification.provider,'altcha');
  assert.equal(config.verification.challengeUrl,'/api/verification/challenge');
  assert.equal(config.verification.script,'/verification/sdk-3.5.0.mjs');
  assert.equal('COMMUNITY_VERIFICATION_SECRET' in config,false);
  assert.equal('sitekey' in config,false);
});

test('analytics dashboard is protected by developer auth and served as a separate page', async () => {
  const denied = createHandler({verifyAdmin:async()=>null});
  const deniedResponse = await denied(new Request('https://community.example.com/admin/analytics'), env);
  assert.equal(deniedResponse.status, 401);

  const handle = createHandler({verifyAdmin:async()=>({email:'developer@example.com'})});
  const page = await handle(new Request('https://community.example.com/admin/analytics'), env);
  assert.equal(page.status, 200);
  assert.match(await page.text(), /云取匿名统计/);
});

test('analytics ingestion requires the dedicated app header before using the database', async () => {
  const handle = createHandler({verifyAdmin:async()=>null});
  const response = await handle(new Request('https://community.example.com/api/analytics', {
    method:'POST',
    headers:{'Content-Type':'application/json'},
    body:'{}',
  }), env);
  assert.equal(response.status, 403);
  assert.deepEqual(await response.json(), {error:'统计请求来源无效'});
});

test('analytics endpoint accepts batches into Analytics Engine without touching D1', async () => {
  const points = [];
  const database = {
    prepare(){throw new Error('D1 must never be touched by analytics ingestion');},
  };
  const handle = createHandler({verifyAdmin:async()=>null});
  const response = await handle(new Request('https://community.example.com/api/analytics', {
    method:'POST',
    headers:{'Content-Type':'application/json','X-YunGet-Analytics':'1'},
    body:JSON.stringify({
      install_id:'10000000-0000-4000-8000-000000000001',
      events:Array.from({length:21},(_,index)=>({
        event_id:`20000000-0000-4000-8000-${String(index).padStart(12,'0')}`,
        event:'app_open',
        product:'yunget',
      })),
    }),
  }), {...env, DB:database, ANALYTICS:{writeDataPoint(dp){points.push(dp);}}});
  assert.equal(response.status, 202);
  assert.deepEqual(await response.json(), {accepted:21,provider:'cloudflare-analytics-engine'});
  assert.equal(points.length, 1);
  assert.equal(points[0].doubles[0], 21);
});

test('analytics endpoint never touches D1 or rate-limit cache even under bursts', async () => {
  let d1Prepares = 0;
  const database = {prepare(){d1Prepares++; throw new Error('D1 should not be used for rate limiting');}};
  const handle = createHandler({verifyAdmin:async()=>null});
  const request = () => new Request('https://community.example.com/api/analytics', {
    method:'POST',
    headers:{'Content-Type':'application/json','X-YunGet-Analytics':'1'},
    body:JSON.stringify({install_id:'10000000-0000-4000-8000-000000000001', events:[]}),
  });
  for (let index = 0; index < 60; index++) {
    const response = await handle(request(), {...env, DB:database});
    assert.equal(response.status, 202);
  }
  assert.equal(d1Prepares, 0);
});

test('thread visibility is available to moderators and never exposes owner ids', async () => {
  const id='10000000-0000-4000-8000-000000000001';
  const row={id,author_id:'private-owner-id',nickname:'local-user',hidden:1,private:0,status:'new'};
  const database={prepare:()=>({bind(){return this;},async first(){return row;},async all(){return {results:[]};}})};
  const handle=createHandler({verifyAdmin:async()=>({email:'developer@example.com'})});
  const response=await handle(new Request('https://community.example.com/admin/api/feedback/'+id),{...env,DB:database});
  assert.equal(response.status,200);
  const payload=await response.json();
  assert.equal(payload.item.hidden,true);
  assert.equal('author_id' in payload.item,false);

  const publicHandle=createHandler({verifyAdmin:async()=>null});
  const publicResponse=await publicHandle(new Request('https://community.example.com/api/feedback/'+id),{...env,DB:database});
  assert.equal(publicResponse.status,404);
});

test('api/config returns env.LATEST_VERSION or default CalVer', async () => {
  const handle = createHandler({verifyAdmin:async()=>null});
  const defRes = await handle(new Request('https://community.example.com/api/config'), env);
  assert.equal((await defRes.json()).version, '26.12.29');

  const ovRes = await handle(new Request('https://community.example.com/api/config'), {...env, LATEST_VERSION:'26.12.30'});
  assert.equal((await ovRes.json()).version, '26.12.30');
});

test('plugins-mirror supports OPTIONS, HEAD, Range 206, 304, CORS on errors, and jsDelivr fallback', async () => {
  const seen = [];
  const fetchRemote = async (url, init) => {
    seen.push({url, headers: init?.headers || {}});
    if (url.startsWith('https://raw.githubusercontent.com/')) {
      return new Response('upstream error', {status: 503});
    }
    if (init?.headers?.['If-None-Match'] === '"abc"') {
      return new Response(null, {status: 304, headers: {ETag: '"abc"', 'Cache-Control': 'public, max-age=300'}});
    }
    if (init?.headers?.Range === 'bytes=0-3') {
      return new Response('1234', {
        status: 206,
        headers: {ETag: '"abc"', 'Content-Length': '4', 'Content-Range': 'bytes 0-3/10', 'Accept-Ranges': 'bytes'},
      });
    }
    return new Response('{"plugins":[]}', {
      status: 200,
      headers: {ETag: '"abc"', 'Content-Length': '14', 'Accept-Ranges': 'bytes'},
    });
  };
  const handle = createHandler({fetchRemote, verifyAdmin:async()=>null});

  const opt = await handle(new Request('https://community.example.com/plugins-mirror/plugins.json', {method:'OPTIONS'}), env);
  assert.equal(opt.status, 204);
  assert.equal(opt.headers.get('Access-Control-Allow-Origin'), '*');
  assert.match(opt.headers.get('Access-Control-Allow-Methods'), /HEAD/);
  assert.match(opt.headers.get('Access-Control-Allow-Headers'), /Range/);

  const bad = await handle(new Request('https://community.example.com/plugins-mirror/plugins/a..b/c.js'), env);
  assert.equal(bad.status, 404);
  assert.equal(bad.headers.get('Access-Control-Allow-Origin'), '*');
  assert.equal(bad.headers.get('Cache-Control'), 'public, max-age=60');

  const badExt = await handle(new Request('https://community.example.com/plugins-mirror/secret.exe'), env);
  assert.equal(badExt.status, 404);
  assert.equal(badExt.headers.get('Access-Control-Allow-Origin'), '*');

  const part = await handle(new Request('https://community.example.com/plugins-mirror/plugins.json', {
    headers: {Range: 'bytes=0-3'},
  }), env);
  assert.equal(part.status, 206);
  assert.equal(part.headers.get('Access-Control-Allow-Origin'), '*');
  assert.equal(part.headers.get('Content-Range'), 'bytes 0-3/10');
  assert.equal(part.headers.get('ETag'), '"abc"');
  assert.equal(part.headers.get('X-YunGet-Mirror-Upstream'), 'jsdelivr');
  assert.equal(await part.text(), '1234');
  assert.ok(seen.some(x => x.url.includes('raw.githubusercontent.com')));
  assert.ok(seen.some(x => x.url.includes('cdn.jsdelivr.net')));

  const notMod = await handle(new Request('https://community.example.com/plugins-mirror/plugins.json', {
    headers: {'If-None-Match': '"abc"'},
  }), env);
  assert.equal(notMod.status, 304);
  assert.equal(notMod.headers.get('Access-Control-Allow-Origin'), '*');
  assert.equal(notMod.headers.get('ETag'), '"abc"');

  const head = await handle(new Request('https://community.example.com/plugins-mirror/plugins.json', {method:'HEAD'}), env);
  assert.equal(head.status, 200);
  assert.equal(head.headers.get('Content-Length'), '14');
  assert.equal(await head.text(), '');
});

test('analytics endpoint rate-limits bursts past per-IP limit without touching D1', async () => {
  let d1Prepares = 0;
  const database = {prepare(){d1Prepares++; throw new Error('D1 should not be used');}};
  const handle = createHandler({verifyAdmin:async()=>null});
  const makeReq = (ip) => new Request('https://community.example.com/api/analytics', {
    method:'POST',
    headers:{'Content-Type':'application/json','X-YunGet-Analytics':'1','CF-Connecting-IP':ip},
    body:JSON.stringify({install_id:'10000000-0000-4000-8000-000000000001', events:[]}),
  });
  for (let i = 0; i < 60; i++) {
    const res = await handle(makeReq('203.0.113.9'), {...env, DB:database});
    assert.equal(res.status, 202);
  }
  const blocked = await handle(makeReq('203.0.113.9'), {...env, DB:database});
  assert.equal(blocked.status, 429);
  const otherIp = await handle(makeReq('203.0.113.10'), {...env, DB:database});
  assert.equal(otherIp.status, 202);
  assert.equal(d1Prepares, 0);
});

test('feedback endpoint caps page and limit to protect D1 from deep scans', async () => {
  const captured = [];
  const database = {
    prepare(sql){
      return {
        bind(...args){ captured.push({sql, args}); return this; },
        async all(){ return {results: []}; },
      };
    },
  };
  const handle = createHandler({verifyAdmin:async()=>null});
  const res = await handle(new Request('https://community.example.com/api/feedback?page=9999&limit=500'), {...env, DB:database});
  assert.equal(res.status, 200);
  const last = captured.at(-1);
  // limit=500 clamped to 50 -> SQL LIMIT = 51; page=9999 clamped to 100 -> OFFSET = 100 * 50 = 5000
  assert.equal(last.args.at(-2), 51);
  assert.equal(last.args.at(-1), 5000);
});

test('admin analytics accepts CalVer and underscore/hyphen prerelease suffixes', async () => {
  const handle = createHandler({verifyAdmin:async()=>({email:'dev@example.com'})});
  for (const ver of ['26.12.29', '26.12.29-rc_1', '3.0.0-mygo.1', '26.12']) {
    const res = await handle(new Request(`https://community.example.com/admin/api/analytics?days=7&version=${encodeURIComponent(ver)}`), env);
    assert.equal(res.status, 200, `expected 200 for ${ver}`);
  }
  const bad = await handle(new Request('https://community.example.com/admin/api/analytics?days=7&version=bad;drop'), env);
  assert.equal(bad.status, 422);
});

test('media 404 returns short negative cache header', async () => {
  const database = {
    prepare(){
      return {
        bind(){ return this; },
        async first(){ return null; },
      };
    },
  };
  const handle = createHandler({verifyAdmin:async()=>null});
  const res = await handle(new Request('https://community.example.com/media/m_0123456789abcdef0123456789abcdef'), {...env, DB:database});
  assert.equal(res.status, 404);
  assert.equal(res.headers.get('Cache-Control'), 'public, max-age=60');
});
