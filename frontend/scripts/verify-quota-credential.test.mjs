import assert from 'node:assert/strict';
import { test } from 'node:test';
import { isSnapshotCredentialExpired } from '../src/domain/quota/poolQuotaAggregator.ts';
import {
  isConfiguredPoolAccount,
  relayCandidateSelectionState,
  shouldShowPoolFilterOption,
} from '../src/domain/quota/accountPoolRelayLogic.ts';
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

test('forbidden 403 snapshots fallback to region and no_license from errorMessage or ineligibleReason', () => {
  const baseAccount = {
    id: 'acc-loc',
    email: 'demo079@lab.test',
    name: 'loc',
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

  const legacyRegionJson = JSON.stringify({
    error: {
      code: 403,
      message: 'Your current account is not eligible for Gemini Code Assist for individuals because it is not currently available in your location.',
      status: 'PERMISSION_DENIED',
      details: [{ reason: 'UNSUPPORTED_LOCATION' }],
    },
  });
  const regionAnomaly = resolveAccountAnomaly(
    baseAccount,
    { isForbidden: true, errorMessage: legacyRegionJson },
    ZH_ACCOUNTS,
  );
  assert.equal(regionAnomaly?.kind, 'region');
  assert.equal(regionAnomaly?.title, ZH_ACCOUNTS.accountsAnomalyRegionTitle);

  const noLicenseAnomaly = resolveAccountAnomaly(
    baseAccount,
    { isForbidden: true, ineligibleReason: 'SUBSCRIPTION_REQUIRED', errorMessage: 'HTTP 403 Forbidden' },
    ZH_ACCOUNTS,
  );
  assert.equal(noLicenseAnomaly?.kind, 'no_license');
});

test('pool filter option appears only when relay is active with a partial subset of eligible accounts', () => {
  const usable = (id) => ({
    id,
    status: 'ACTIVE',
    has_usable_credential: true,
    profile: { email: `${id}@example.com`, tier: 'PRO' },
  });
  const forbidden = {
    id: 'banned',
    status: 'ERROR',
    has_usable_credential: true,
    profile: { email: 'banned@example.com', tier: 'PRO' },
  };
  const accounts = [usable('a1'), usable('a2'), usable('a3'), forbidden];
  const quotas = {
    a1: { isForbidden: false, isError: false },
    a2: { isForbidden: false, isError: false },
    a3: { isForbidden: false, isError: false },
    banned: { isForbidden: true, isError: false },
  };

  // 部分排除（2/3 可用账号入池）：显示账号池筛选项，且仅匹配 a1、a2
  const partialExcluded = new Set(['a3']);
  const partialSelection = relayCandidateSelectionState(accounts, quotas, partialExcluded);
  assert.equal(partialSelection.selectedCount, 2);
  assert.equal(partialSelection.allSelected, false);
  assert.equal(shouldShowPoolFilterOption(true, null, partialSelection), true);
  assert.deepEqual(
    accounts.filter((acc) => isConfiguredPoolAccount(acc, quotas[acc.id], partialExcluded)).map((acc) => acc.id),
    ['a1', 'a2'],
  );

  // 停用账号池或存在禁用原因时不显示
  assert.equal(shouldShowPoolFilterOption(false, null, partialSelection), false);
  assert.equal(shouldShowPoolFilterOption(true, 'empty_pool', partialSelection), false);

  // 全选所有可用账号（即使存在不可用账号 banned）时视为全部，不单独显示账号池选项
  const noneExcluded = new Set();
  const fullSelection = relayCandidateSelectionState(accounts, quotas, noneExcluded);
  assert.equal(fullSelection.selectedCount, 3);
  assert.equal(fullSelection.allSelected, true);
  assert.equal(shouldShowPoolFilterOption(true, null, fullSelection), false);
});
