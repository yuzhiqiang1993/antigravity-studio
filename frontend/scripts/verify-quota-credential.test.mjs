import assert from 'node:assert/strict';
import { test } from 'node:test';
import { isSnapshotCredentialExpired } from '../src/domain/quota/poolQuotaAggregator.ts';
import { extractVerificationUrl, resolveAccountAnomaly } from '../src/domain/quota/accountAnomaly.ts';
import { resolveTierGroup } from '../src/domain/quota/tierResolver.ts';
import { ZH_ACCOUNTS } from '../src/i18n/locales/zh-CN/accounts.ts';
import { EN_ACCOUNTS } from '../src/i18n/locales/en-US/accounts.ts';

test('quota badge and tier filter agree on refresh errors even with cached paid tier evidence', () => {
  for (const [errorMessage, expired] of [
    ['Access Token 续签失败: INVALID GRANT', true],
    ['账号暂无可用凭据', true],
    ['access TOKEN 已失效', true],
    ['HTTP 403 Forbidden', false],
    ['HTTP 503: upstream timed out', false],
    ['permission revoked', false], // Not evidence that the token was revoked.
    [null, false],
  ]) {
    const snapshot = { paidTierId: 'g1-pro-tier', errorMessage };
    assert.equal(isSnapshotCredentialExpired(snapshot), expired, errorMessage);
    assert.equal(resolveTierGroup(snapshot), expired ? 'UNAVAILABLE' : 'PRO', errorMessage);
  }
});

test('verification anomaly resolves structured validationUrl and host guidance across both url states', () => {
  const baseAccount = {
    id: 'acc-1',
    email: 'demo027@lab.test',
    name: 'test',
    tier: 'FREE',
    claudeStatus: 'AVAILABLE',
    tags: [],
    lastUpdated: 0,
    weight: 0,
    geminiStatus: 'AVAILABLE',
    status: 'ACTIVE',
    has_usable_credential: true,
    proChannelTier: 'FREE',
  };
  const rawPlainError =
    'Your current account is not eligible for Antigravity. Verify your account to continue.\n\nAlternatively, try signing in with another personal Google account.';

  // 1. 快照携带结构化 validationUrl（即便 errorMessage 为纯文本）
  const url = 'https://accounts.google.com/signin/continue?foo=1&bar=2';
  const withUrlZh = resolveAccountAnomaly(
    baseAccount,
    { isForbidden: true, validationUrl: url, errorMessage: rawPlainError },
    ZH_ACCOUNTS,
  );
  assert.equal(withUrlZh?.kind, 'verification');
  assert.equal(withUrlZh?.verificationUrl, url);
  assert.equal(withUrlZh?.suggestion, ZH_ACCOUNTS.accountsAnomalyRestrictedSuggestion);
  assert.ok(withUrlZh?.suggestion.includes('Antigravity'));
  assert.ok(withUrlZh?.suggestion.includes('复制'));

  // 2. 无链接时切换无链接引导文案，不再提示“打开或复制下方链接”
  const withoutUrlZh = resolveAccountAnomaly(
    baseAccount,
    { isForbidden: true, errorMessage: rawPlainError },
    ZH_ACCOUNTS,
  );
  assert.equal(withoutUrlZh?.kind, 'verification');
  assert.equal(withoutUrlZh?.verificationUrl, null);
  assert.equal(withoutUrlZh?.suggestion, ZH_ACCOUNTS.accountsAnomalyRestrictedNoUrlSuggestion);
  assert.ok(!withoutUrlZh?.suggestion.includes('下方链接'));
  assert.ok(withoutUrlZh?.suggestion.includes('Antigravity'));

  const withoutUrlEn = resolveAccountAnomaly(
    baseAccount,
    { isForbidden: true, errorMessage: rawPlainError },
    EN_ACCOUNTS,
  );
  assert.equal(withoutUrlEn?.suggestion, EN_ACCOUNTS.accountsAnomalyRestrictedNoUrlSuggestion);
  assert.ok(withoutUrlEn?.suggestion.includes('Antigravity'));
});

test('extractVerificationUrl supports prefixed 403 json, filters learn-more links, and rejects non-http schemes', () => {
  const prefixedJson = `HTTP 403 Forbidden: ${JSON.stringify({
    error: {
      code: 403,
      details: [
        {
          links: [
            { description: 'Learn more', url: 'https://support.google.com/accounts?p=al_alert' },
            { description: 'Verify your account', url: 'https://accounts.google.com/v3/signin/continue?a=1\\u0026b=2' },
          ],
        },
      ],
    },
  })}`;
  assert.equal(
    extractVerificationUrl(prefixedJson),
    'https://accounts.google.com/v3/signin/continue?a=1&b=2',
  );

  const verificationFieldJson = JSON.stringify({
    validationLearnMoreUrl: 'https://support.google.com/accounts?p=al_alert',
    verificationUrl: 'https://accounts.google.com/signin/v2/challenge',
  });
  assert.equal(
    extractVerificationUrl(verificationFieldJson),
    'https://accounts.google.com/signin/v2/challenge',
  );

  const unsafeScheme = JSON.stringify({ validationUrl: 'javascript:alert(1)' });
  assert.equal(extractVerificationUrl(unsafeScheme), null);
});
