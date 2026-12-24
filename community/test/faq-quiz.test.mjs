import assert from 'node:assert/strict';
import test from 'node:test';
import {
  createExamSession,
  drawFaqExam,
  FAQ_EXAM_SIZE,
  FAQ_MAX_PER_TOPIC,
  FAQ_MIN_TIMELY,
  FAQ_PASS_SCORE,
  FAQ_QUESTION_BANK,
  gradeExamSubmission,
} from '../faq-quiz.mjs';
import {socialFixture} from './social-fixture.mjs';

test('FAQ question bank has 220 unique well-formed questions across 30 topics with 75+ timely items', () => {
  assert.ok(FAQ_QUESTION_BANK.length >= 220, `Expected >= 220 questions, got ${FAQ_QUESTION_BANK.length}`);
  assert.equal(FAQ_QUESTION_BANK.length, 220);
  const ids = new Set();
  const topics = new Set();
  let timelyCount = 0;
  for (const q of FAQ_QUESTION_BANK) {
    assert.ok(!ids.has(q.id), `Duplicate question id: ${q.id}`);
    ids.add(q.id);
    topics.add(q.topic);
    assert.ok(q.prompt.length >= 8, `Short prompt on ${q.id}`);
    assert.equal(q.options.length, 4, `Expected 4 options on ${q.id}`);
    assert.ok(Number.isInteger(q.answerIndex) && q.answerIndex >= 0 && q.answerIndex < 4);
    assert.ok(q.explanation.length >= 8, `Short explanation on ${q.id}`);
    if (q.timely) timelyCount++;
  }
  assert.ok(topics.size >= 30, `Expected >= 30 similarity topics, got ${topics.size}`);
  assert.ok(timelyCount >= 75, `Expected >= 75 version-timely questions, got ${timelyCount}`);
});

test('drawFaqExam always draws 18 unique questions, <= 2 per similarity topic, >= 6 version-timely', () => {
  for (let run = 0; run < 300; run++) {
    const exam = drawFaqExam();
    assert.equal(exam.length, FAQ_EXAM_SIZE);
    const seenIds = new Set();
    const topicCounts = new Map();
    let timely = 0;
    for (const item of exam) {
      assert.ok(!seenIds.has(item.id), `Duplicate question in run ${run}: ${item.id}`);
      seenIds.add(item.id);
      const count = (topicCounts.get(item.topic) || 0) + 1;
      topicCounts.set(item.topic, count);
      assert.ok(count <= FAQ_MAX_PER_TOPIC, `Topic ${item.topic} exceeded max ${FAQ_MAX_PER_TOPIC} in run ${run}`);
      assert.equal(item.options.length, 4);
      assert.deepEqual([...item.perm].sort(), [0, 1, 2, 3]);
      if (item.timely) timely++;
    }
    assert.ok(timely >= FAQ_MIN_TIMELY, `Timely count ${timely} < ${FAQ_MIN_TIMELY}`);
  }
});

test('createExamSession and gradeExamSubmission validate HMAC, expiry, scoring and wrong explanations', async () => {
  const secret = 'unit-test-secret-faq-quiz-123456';
  const session = await createExamSession({secret, uid: 'abcdef012345', nowSec: 1000});
  assert.equal(session.questions.length, FAQ_EXAM_SIZE);
  assert.equal(session.passScore, FAQ_PASS_SCORE);
  assert.equal(session.bankSize, FAQ_QUESTION_BANK.length);

  // Tampered token must be rejected
  const tampered = await gradeExamSubmission({
    secret,
    examToken: session.examToken.slice(0, -2) + '00',
    answers: {},
    expectedUid: 'abcdef012345',
    nowSec: 1005,
  });
  assert.equal(tampered.ok, false);

  // Expired token must be rejected
  const expired = await gradeExamSubmission({
    secret,
    examToken: session.examToken,
    answers: {},
    expectedUid: 'abcdef012345',
    nowSec: session.expiresAt + 10,
  });
  assert.equal(expired.ok, false);

  // Build exact answers from the bank to verify 18/18 passes
  const bankById = new Map(FAQ_QUESTION_BANK.map(q => [q.id, q]));
  const allCorrect = {};
  for (const q of session.questions) {
    const orig = bankById.get(q.id);
    const correctText = orig.options[orig.answerIndex];
    allCorrect[q.id] = q.options.indexOf(correctText);
  }
  const perfect = await gradeExamSubmission({
    secret,
    examToken: session.examToken,
    answers: allCorrect,
    expectedUid: 'abcdef012345',
    nowSec: 1010,
  });
  assert.equal(perfect.ok, true);
  assert.equal(perfect.passed, true);
  assert.equal(perfect.score, FAQ_EXAM_SIZE);
  assert.equal(perfect.wrongItems.length, 0);

  // Empty answers fail with 18 wrong explanations
  const failed = await gradeExamSubmission({
    secret,
    examToken: session.examToken,
    answers: {},
    expectedUid: 'abcdef012345',
    nowSec: 1010,
  });
  assert.equal(failed.ok, true);
  assert.equal(failed.passed, false);
  assert.equal(failed.score, 0);
  assert.equal(failed.wrongItems.length, FAQ_EXAM_SIZE);
});

test('Worker FAQ quiz endpoints persist faqQuizPassed onto community_accounts and expose it via /api/session', async () => {
  const f = socialFixture();
  try {
    const user = await f.member('答题测试员');
    const before = await (await f.request('/api/session', {cookie: user.cookie})).json();
    assert.equal(before.faqQuizPassed, false);

    const hlRes = await f.request('/api/faq-quiz/highlights');
    assert.equal(hlRes.status, 200);
    const hl = await hlRes.json();
    assert.equal(hl.bankSize, FAQ_QUESTION_BANK.length);
    assert.equal(hl.examSize, FAQ_EXAM_SIZE);

    const startRes = await f.request('/api/faq-quiz/start', {cookie: user.cookie});
    assert.equal(startRes.status, 200);
    const exam = await startRes.json();
    assert.equal(exam.questions.length, FAQ_EXAM_SIZE);

    const bankById = new Map(FAQ_QUESTION_BANK.map(q => [q.id, q]));
    const answers = {};
    for (const q of exam.questions) {
      const orig = bankById.get(q.id);
      answers[q.id] = q.options.indexOf(orig.options[orig.answerIndex]);
    }
    const submitRes = await f.request('/api/faq-quiz/submit', {
      method: 'POST',
      cookie: user.cookie,
      body: {examToken: exam.examToken, answers},
    });
    assert.equal(submitRes.status, 200);
    const graded = await submitRes.json();
    assert.equal(graded.passed, true);
    assert.equal(graded.savedToAccount, true);
    assert.equal(graded.score, FAQ_EXAM_SIZE);

    const after = await (await f.request('/api/session', {cookie: user.cookie})).json();
    assert.equal(after.faqQuizPassed, true);
  } finally {
    f.sqlite.close();
  }
});

test('Quiz radio CSS does not inherit full-width text input styling', async () => {
  const f = socialFixture();
  try {
    const css = await (await f.request('/app.css')).text();
    assert.match(css, /input:not\(\[type=checkbox\]\):not\(\[type=radio\]\)/);
    assert.match(css, /\.faq-quiz-opt input\[type=radio\]\s*\{[^}]*width:\s*18px/);
  } finally {
    f.sqlite.close();
  }
});

test('Legacy native clients (< 2.8.10) are blocked from native community while announcements and >= 2.8.10 stay open', async () => {
  const f = socialFixture();
  try {
    const legacyHeaders = {
      'X-YunGet-Native': '1',
      'User-Agent': 'YunGet/2.8.9 (Android)',
      'Origin': f.env.PUBLIC_ORIGIN,
    };
    const oldPostsGet = await f.request('/api/posts', {headers: legacyHeaders});
    assert.equal(oldPostsGet.status, 426);
    const oldPostsBody = await oldPostsGet.json();
    assert.match(oldPostsBody.error, /2\.8\.10/);

    const oldFeedbackPost = await f.request('/api/feedback', {
      method: 'POST',
      headers: legacyHeaders,
      body: {product: 'yunget', category: 'bug', title: '旧版发反馈', body: '绕过答题测试'},
    });
    assert.equal(oldFeedbackPost.status, 426);

    const oldChatGet = await f.request('/api/chat', {headers: legacyHeaders});
    assert.equal(oldChatGet.status, 426);

    // Announcements and version-policy remain accessible so legacy users still see upgrade notices
    const oldAnn = await f.request('/api/announcements', {headers: legacyHeaders});
    assert.equal(oldAnn.status, 200);
    const oldPolicy = await f.request('/api/version-policy', {headers: legacyHeaders});
    assert.equal(oldPolicy.status, 200);

    // >= 2.8.10 (including 2.8.11-beta.1) native clients stay allowed
    const v2810Headers = {
      'X-YunGet-Native': '1',
      'X-YunGet-Version': '2.8.10',
      'User-Agent': 'YunGet/2.8.10 (Android)',
      'Origin': f.env.PUBLIC_ORIGIN,
    };
    assert.equal((await f.request('/api/posts', {headers: v2810Headers})).status, 200);

    const betaHeaders = {
      'X-YunGet-Native': '1',
      'X-YunGet-Version': '2.8.11-beta.1',
      'User-Agent': 'YunGet/2.8.11-beta.1 (Android)',
      'Origin': f.env.PUBLIC_ORIGIN,
    };
    assert.equal((await f.request('/api/posts', {headers: betaHeaders})).status, 200);
  } finally {
    f.sqlite.close();
  }
});
