import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import test from 'node:test';

import {createHandler} from '../worker.mjs';
import {
  compareSemver,
  DEFAULT_DOWNLOAD_URL,
  DEFAULT_MESSAGES,
  DEFAULT_TITLE,
  deterministicBucket,
  evaluateVersionPolicy,
  evaluateVersionPolicyMatch,
} from '../version-policy.mjs';
import {database, socialFixture} from './social-fixture.mjs';

test('compareSemver handles v prefix, 3-4 segments, and prereleases', () => {
  assert.equal(compareSemver('v2.8.0', '2.8.0'), 0);
  assert.equal(compareSemver('V2.8.0', '2.8.0.0'), 0);
  assert.equal(compareSemver('0.2.4.0', '0.2.3'), 1);
  assert.equal(compareSemver('2.8.0-rc1', '2.8.0'), -1);
  assert.equal(compareSemver('2.8.0-beta.2', '2.8.0'), -1);
  assert.equal(compareSemver('2.8.0-dev12', '2.8.0'), -1);
  assert.equal(compareSemver('2.8.0-dev9', '2.8.0-dev12'), -1);
  assert.equal(compareSemver('2.8.0-rc1', '2.8.0-rc2'), -1);
  assert.equal(compareSemver('2.8.0-beta.1', '2.8.0-rc.1'), -1);
});

test('evaluateVersionPolicy enforces closed bounds, platform, schedule, priority, severity and rollout', () => {
  const now = 1_700_000_000_000;
  const rules = [
    {
      id: 'rule-disabled',
      enabled: 0,
      platform: 'all',
      min_version: '1.0.0',
      max_version: '9.9.9',
      level: 'retire',
      effective_at: 0,
      rollout_percent: 100,
      priority: 999,
      updated_at: now,
    },
    {
      id: 'rule-future',
      enabled: 1,
      platform: 'all',
      min_version: '2.0.0',
      max_version: '2.7.55',
      level: 'retire',
      effective_at: now + 60_000,
      rollout_percent: 100,
      priority: 500,
      updated_at: now,
    },
    {
      id: 'rule-windows-only',
      enabled: 1,
      platform: 'windows',
      min_version: '2.0.0',
      max_version: '2.7.55',
      level: 'block',
      effective_at: 0,
      rollout_percent: 100,
      priority: 300,
      updated_at: now,
    },
    {
      id: 'rule-warn',
      enabled: 1,
      platform: 'android',
      min_version: '2.7.0',
      max_version: '2.7.55',
      level: 'warn',
      effective_at: now - 1000,
      rollout_percent: 100,
      target_version: '2.8.0',
      internal_note: 'SECRET_INTERNAL_NOTE',
      withdraw_assets: 1,
      priority: 100,
      updated_at: now - 5000,
    },
    {
      id: 'rule-restrict-same-prio',
      enabled: 1,
      platform: 'android',
      min_version: '2.7.0',
      max_version: '2.7.55',
      level: 'restrict',
      effective_at: now - 1000,
      rollout_percent: 100,
      target_version: '2.8.0',
      internal_note: 'ANOTHER_SECRET_NOTE',
      priority: 100,
      updated_at: now - 10000,
    },
  ];

  // Closed interval boundary check & severity tie-breaker at equal priority
  const matchLow = evaluateVersionPolicyMatch(rules, {platform: 'android', version: '2.7.0', now});
  assert.equal(matchLow.matchedRuleId, 'rule-restrict-same-prio');
  assert.equal(matchLow.verdict.status, 'restrict');
  assert.equal(matchLow.verdict.title, DEFAULT_TITLE);
  assert.equal(matchLow.verdict.message, DEFAULT_MESSAGES.restrict);
  assert.equal(matchLow.verdict.downloadUrl, DEFAULT_DOWNLOAD_URL);
  assert.equal(matchLow.verdict.ttlSeconds, 1800);

  const matchHigh = evaluateVersionPolicyMatch(rules, {platform: 'android', version: 'v2.7.55', now});
  assert.equal(matchHigh.matchedRuleId, 'rule-restrict-same-prio');

  // Out of range -> ok
  const outOfRange = evaluateVersionPolicy(rules, {platform: 'android', version: '2.8.0', now});
  assert.deepEqual(outOfRange, {status: 'ok', allowBackupExport: true, ttlSeconds: 1800});

  // Higher priority beats higher severity
  const prioRules = [
    {id: 'low-prio-retire', enabled: 1, platform: 'all', min_version: '2.0.0', max_version: '2.7.55', level: 'retire', effective_at: 0, rollout_percent: 100, priority: 50, updated_at: now},
    {id: 'high-prio-warn', enabled: 1, platform: 'all', min_version: '2.0.0', max_version: '2.7.55', level: 'warn', effective_at: 0, rollout_percent: 100, priority: 200, updated_at: now - 1000},
  ];
  assert.equal(evaluateVersionPolicyMatch(prioRules, {platform: 'android', version: '2.7.10', now}).matchedRuleId, 'high-prio-warn');

  // Equal priority and severity -> newer updated_at wins
  const recencyRules = [
    {id: 'older-warn', enabled: 1, platform: 'all', min_version: '2.0.0', max_version: '2.7.55', level: 'warn', effective_at: 0, rollout_percent: 100, priority: 100, updated_at: now - 1000, title: 'old'},
    {id: 'newer-warn', enabled: 1, platform: 'all', min_version: '2.0.0', max_version: '2.7.55', level: 'warn', effective_at: 0, rollout_percent: 100, priority: 100, updated_at: now, title: 'new'},
  ];
  assert.equal(evaluateVersionPolicyMatch(recencyRules, {platform: 'android', version: '2.7.10', now}).matchedRuleId, 'newer-warn');

  // Global kill switch overrides everything with ttlSeconds=300
  const killVerdict = evaluateVersionPolicy(rules, {globalKillSwitch: true, platform: 'windows', version: '2.7.50', now});
  assert.deepEqual(killVerdict, {status: 'ok', allowBackupExport: true, ttlSeconds: 300});
});

test('deterministicBucket and rollout_percent produce stable non-PII rollout', () => {
  const b1 = deterministicBucket('device-abc-123', 'pol-rollout');
  const b2 = deterministicBucket('device-abc-123', 'pol-rollout');
  assert.equal(b1, b2);
  assert.ok(b1 >= 0 && b1 < 100);

  const rule = {
    id: 'pol-rollout',
    enabled: 1,
    platform: 'all',
    min_version: '2.0.0',
    max_version: '2.7.55',
    level: 'block',
    effective_at: 0,
    rollout_percent: 25,
    priority: 100,
    updated_at: 1,
  };
  let hits = 0;
  for (let i = 0; i < 400; i++) {
    const verdict = evaluateVersionPolicy([rule], {platform: 'android', version: '2.7.1', seed: `seed-${i}`});
    const bucket = deterministicBucket(`seed-${i}`, 'pol-rollout');
    assert.equal(verdict.status, bucket < 25 ? 'block' : 'ok');
    if (verdict.status === 'block') hits++;
  }
  assert.ok(hits > 60 && hits < 140, `unexpected rollout hits: ${hits}`);

  assert.equal(evaluateVersionPolicy([{...rule, rollout_percent: 0}], {platform: 'android', version: '2.7.1', seed: 'seed-0'}).status, 'ok');
});

test('public /api/version-policy returns minimal verdict with zero internal leakage and no-store', async () => {
  const fx = socialFixture();
  try {
    const createRes = await fx.request('/admin/api/version-policies', {
      method: 'POST',
      admin: true,
      body: {
        id: 'pol-leak-check',
        enabled: true,
        platform: 'android',
        min_version: '2.0.0',
        max_version: '2.7.55',
        level: 'block',
        effective_at: 0,
        rollout_percent: 100,
        withdraw_assets: true,
        target_version: '2.8.0',
        internal_note: 'DO_NOT_LEAK_THIS_NOTE',
        priority: 200,
      },
    });
    assert.equal(createRes.status, 201);

    const res = await fx.request('/api/version-policy?platform=android&version=2.7.50');
    assert.equal(res.status, 200);
    assert.equal(res.headers.get('Cache-Control'), 'no-store');
    const bodyText = await res.text();
    const verdict = JSON.parse(bodyText);

    assert.deepEqual(Object.keys(verdict).sort(), [
      'allowBackupExport',
      'downloadUrl',
      'message',
      'status',
      'targetVersion',
      'title',
      'ttlSeconds',
    ]);
    assert.equal(verdict.status, 'block');
    assert.equal(verdict.ttlSeconds, 300);
    assert.equal(verdict.allowBackupExport, true);
    assert.equal(verdict.targetVersion, '2.8.0');
    for (const forbidden of ['internal_note', 'DO_NOT_LEAK_THIS_NOTE', 'min_version', 'max_version', 'withdraw_assets', 'rollout_percent', 'pol-leak-check']) {
      assert.equal(bodyText.includes(forbidden), false, `public response leaked ${forbidden}`);
    }

    // Header fallback compatibility
    const headerRes = await fx.request('/api/version-policy', {
      headers: {'X-YunGet-Platform': 'android', 'X-YunGet-Version': '2.7.10'},
    });
    assert.equal(headerRes.status, 200);
    assert.equal((await headerRes.json()).status, 'block');
  } finally {
    fx.close();
  }
});

test('public /api/version-policy degrades gracefully when migration tables are absent', async () => {
  const schemaWithoutPolicies = readFileSync(new URL('../schema.sql', import.meta.url), 'utf8')
    .replace(/CREATE TABLE IF NOT EXISTS version_policies[\s\S]*$/m, '');
  const {DB, sqlite} = database(schemaWithoutPolicies);
  const brokenReadDb = {
    prepare(sql) {
      if (/CREATE TABLE|CREATE INDEX/i.test(sql)) {
        return {bind() { return this; }, async run() { throw new Error('read-only'); }};
      }
      return DB.prepare(sql);
    },
  };
  try {
    const handle = createHandler({verifyAdmin: async () => null});
    const res = await handle(new Request('https://community.example.com/api/version-policy?platform=android&version=2.7.0'), {
      DB: brokenReadDb,
      PUBLIC_ORIGIN: 'https://community.example.com',
    });
    assert.equal(res.status, 200);
    assert.deepEqual(await res.json(), {status: 'ok', allowBackupExport: true, ttlSeconds: 1800});
  } finally {
    sqlite.close();
  }
});

test('admin version-policy endpoints enforce auth, validate input, log moderation, simulate and delete', async () => {
  const fx = socialFixture();
  try {
    for (const [method, path, body] of [
      ['GET', '/admin/api/version-policies', undefined],
      ['POST', '/admin/api/version-policies', {enabled: true}],
      ['PATCH', '/admin/api/version-policies/kill-switch', {enabled: true}],
      ['POST', '/admin/api/version-policies/simulate', {platform: 'android', version: '2.7.0'}],
      ['DELETE', '/admin/api/version-policies/pol-1', undefined],
    ]) {
      const denied = await fx.request(path, {method, body});
      assert.equal(denied.status, 401);
    }

    const save = await fx.request('/admin/api/version-policies', {
      method: 'POST',
      admin: true,
      body: {
        id: 'pol-admin-test',
        enabled: true,
        platform: 'windows',
        min_version: '2.0.0',
        max_version: '2.7.55',
        level: 'warn',
        rollout_percent: 100,
        withdraw_assets: true,
        target_version: '2.8.0',
        internal_note: '仅内部可见',
        priority: 150,
      },
    });
    assert.equal(save.status, 201);

    const list = await (await fx.request('/admin/api/version-policies', {admin: true})).json();
    assert.equal(list.globalKillSwitch, false);
    assert.equal(list.items.length, 1);
    assert.equal(list.items[0].internal_note, '仅内部可见');
    assert.equal(list.items[0].withdraw_assets, true);

    const sim = await (await fx.request('/admin/api/version-policies/simulate', {
      method: 'POST',
      admin: true,
      body: {platform: 'windows', version: '2.7.50'},
    })).json();
    assert.equal(sim.matchedRuleId, 'pol-admin-test');
    assert.equal(sim.verdict.status, 'warn');

    const killOn = await fx.request('/admin/api/version-policies/kill-switch', {
      method: 'PATCH',
      admin: true,
      body: {enabled: true},
    });
    assert.equal(killOn.status, 200);
    assert.deepEqual(await killOn.json(), {globalKillSwitch: true, ok: true});

    const simKilled = await (await fx.request('/admin/api/version-policies/simulate', {
      method: 'POST',
      admin: true,
      body: {platform: 'windows', version: '2.7.50'},
    })).json();
    assert.equal(simKilled.matchedRuleId, null);
    assert.equal(simKilled.verdict.status, 'ok');
    assert.equal(simKilled.verdict.ttlSeconds, 300);

    const del = await fx.request('/admin/api/version-policies/pol-admin-test', {
      method: 'DELETE',
      admin: true,
    });
    assert.equal(del.status, 200);

    const badRange = await fx.request('/admin/api/version-policies', {
      method: 'POST',
      admin: true,
      body: {min_version: '2.8.0', max_version: '2.7.0', level: 'warn'},
    });
    assert.equal(badRange.status, 422);

    const badUrl = await fx.request('/admin/api/version-policies', {
      method: 'POST',
      admin: true,
      body: {download_url: 'http://insecure.example.com/'},
    });
    assert.equal(badUrl.status, 422);

    const logs = fx.sqlite.prepare('SELECT action, target_id FROM moderation_log ORDER BY id').all()
      .map(row => ({...row}));
    assert.deepEqual(logs, [
      {action: 'version_policy:save', target_id: 'pol-admin-test'},
      {action: 'version_policy:kill_switch_on', target_id: 'global_kill_switch'},
      {action: 'version_policy:delete', target_id: 'pol-admin-test'},
    ]);
  } finally {
    fx.close();
  }
});

test('server-side 426 gating enforces retire and restrict while keeping feedback and announcements accessible', async () => {
  const fx = socialFixture();
  try {
    const user = await fx.member('测试客户端');
    const pollPostId = await fx.post(user, {
      body: '投票测试',
      poll: {options: ['选项A', '选项B'], durationHours: 24},
    });
    const optionId = fx.sqlite.prepare('SELECT id FROM community_poll_options WHERE post_id=? ORDER BY position').get(pollPostId).id;

    // Seed an announcement
    await fx.request('/admin/api/announcements', {
      method: 'POST',
      admin: true,
      body: {id: 'ann-1', title: '安全公告', body: '请升级至最新版', published: true},
    });

    // Configure restrict for 2.7.0 - 2.7.20 and retire for 1.0.0 - 2.6.9
    await fx.request('/admin/api/version-policies', {
      method: 'POST',
      admin: true,
      body: {
        id: 'pol-restrict',
        enabled: true,
        platform: 'android',
        min_version: '2.7.0',
        max_version: '2.7.20',
        level: 'restrict',
        target_version: '2.8.0',
      },
    });
    await fx.request('/admin/api/version-policies', {
      method: 'POST',
      admin: true,
      body: {
        id: 'pol-retire',
        enabled: true,
        platform: 'android',
        min_version: '1.0.0',
        max_version: '2.6.9',
        level: 'retire',
        target_version: '2.8.0',
      },
    });

    const restrictHeaders = {'X-YunGet-Platform': 'android', 'X-YunGet-Version': '2.7.10'};
    // restrict blocks POST /api/posts and POST /api/posts/:id/vote with 426
    const rPost = await fx.request('/api/posts', {
      method: 'POST',
      cookie: user.cookie,
      key: crypto.randomUUID(),
      headers: restrictHeaders,
      body: {body: '被限制发帖', category: 'discussion', challenge: await fx.proof('/api/posts')},
    });
    assert.equal(rPost.status, 426);
    assert.equal((await rPost.json()).status, 'restrict');

    const rVote = await fx.request(`/api/posts/${pollPostId}/vote`, {
      method: 'POST',
      cookie: user.cookie,
      headers: restrictHeaders,
      body: {optionId},
    });
    assert.equal(rVote.status, 426);

    // restrict still allows comments, chat, feedback, announcements, version-policy
    const rComment = await fx.request(`/api/posts/${pollPostId}/comments`, {
      method: 'POST',
      cookie: user.cookie,
      key: crypto.randomUUID(),
      headers: restrictHeaders,
      body: {body: '受限版本仍可评论', challenge: await fx.proof(`/api/posts/${pollPostId}/comments`)},
    });
    assert.equal(rComment.status, 201);

    const retireHeaders = {'X-YunGet-Platform': 'android', 'X-YunGet-Version': '2.6.5'};
    // retire blocks posts, vote, comments, and chat with 426
    for (const [path, body] of [
      ['/api/posts', {body: '已停服发帖', category: 'discussion'}],
      [`/api/posts/${pollPostId}/vote`, {optionId}],
      [`/api/posts/${pollPostId}/comments`, {body: '已停服评论'}],
      ['/api/chat', {body: '已停服闲聊'}],
    ]) {
      const blocked = await fx.request(path, {
        method: 'POST',
        cookie: user.cookie,
        key: crypto.randomUUID(),
        headers: retireHeaders,
        body,
      });
      assert.equal(blocked.status, 426, `expected 426 for ${path}`);
      const payload = await blocked.json();
      assert.equal(payload.status, 'retire');
      assert.equal(payload.allowBackupExport, true);
    }

    // Feedback, announcements, and version-policy remain open even under retire!
    assert.equal((await fx.request('/api/announcements', {headers: retireHeaders})).status, 200);
    assert.equal((await fx.request('/api/version-policy', {headers: retireHeaders})).status, 200);
    const fbRes = await fx.request('/api/feedback', {
      method: 'POST',
      cookie: user.cookie,
      key: crypto.randomUUID(),
      headers: retireHeaders,
      body: {
        product: 'yunget',
        category: 'bug',
        title: '旧版本迁移反馈',
        body: '备份导出与迁移咨询，即使版本已停服也能提交反馈。',
        app_version: '2.6.5',
        challenge: await fx.proof('/api/feedback'),
      },
    });
    assert.equal(fbRes.status, 201);

    // Turning on global kill switch immediately lifts 426 gating
    await fx.request('/admin/api/version-policies/kill-switch', {
      method: 'PATCH',
      admin: true,
      body: {enabled: true},
    });
    const unblockedChat = await fx.request('/api/chat', {
      method: 'POST',
      cookie: user.cookie,
      key: crypto.randomUUID(),
      headers: retireHeaders,
      body: {body: '紧急回滚放行后可发消息', challenge: await fx.proof('/api/chat')},
    });
    assert.equal(unblockedChat.status, 201);
  } finally {
    fx.close();
  }
});
