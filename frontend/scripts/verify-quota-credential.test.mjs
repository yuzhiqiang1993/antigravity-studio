import assert from 'node:assert/strict';
import { test } from 'node:test';
import { isSnapshotCredentialExpired } from '../src/domain/quota/poolQuotaAggregator.ts';
import {
  isConfiguredPoolAccount,
  relayCandidateSelectionState,
  shouldShowPoolFilterOption,
} from '../src/domain/quota/accountPoolRelayLogic.ts';
import {
  skipBatchQuotaRefresh,
  extractAppealUrl,
  extractVerificationUrl,
  resolveAccountAnomaly,
} from '../src/domain/quota/accountAnomaly.ts';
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

test('verification anomaly directs users to the host instead of offering quota or historical sign-in links', () => {
  const baseAccount = {
    id: 'acc-1',
    email: 'test@example.test',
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

  const url = 'https://accounts.google.com/signin/continue?foo=1&bar=2';
  for (const strings of [ZH_ACCOUNTS, EN_ACCOUNTS]) {
    for (const validationUrl of [url, undefined]) {
      const anomaly = resolveAccountAnomaly(
        { ...baseAccount, lastErrorMessage: JSON.stringify({ validation_url: url }) },
        { isForbidden: true, validationUrl, errorMessage: rawPlainError },
        strings,
      );
      assert.equal(anomaly?.kind, 'verification');
      assert.equal(anomaly?.verificationUrl, null);
      assert.equal(anomaly?.suggestion, strings.accountsAnomalyRestrictedSuggestion);
      assert.ok(anomaly?.suggestion.includes('Antigravity'));
    }
  }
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
    email: 'loc@example.test',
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
  const pending = {
    isForbidden: true, ineligibleReason: 'CONSUMER_TERMS_NOT_ACCEPTED',
    errorMessage: 'Please accept the Terms of Service',
  };
  assert.equal(resolveAccountAnomaly(baseAccount, pending, ZH_ACCOUNTS)?.kind, 'no_license');
  assert.equal(skipBatchQuotaRefresh(baseAccount, pending), false);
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

test('latest non-suspension 403 overrides stale ToS suspension and keeps verification/appeal url extraction separate', () => {
  const legacyAppealUrl = 'https://forms.gle/hGzM9MEUv2azZsrb9';
  const latestAppealUrl = 'https://antigravity.google.com/appeal';
  const validationUrl = 'https://accounts.google.com/v3/signin/continue?plt=abc&continue=https://developers.google.com/gemini-code-assist/auth/auth_success_gemini';

  const legacyTosError = JSON.stringify({
    error: {
      code: 403,
      message: 'This service has been disabled in this account for violation of Terms of Service. Please submit an appeal to continue using this product.',
      status: 'PERMISSION_DENIED',
      details: [{ reason: 'TOS_VIOLATION', metadata: { appeal_url: legacyAppealUrl } }],
    },
  });
  const latestTosError = JSON.stringify({
    error: {
      code: 403,
      message: 'This service has been disabled in this account for violation of Terms of Service.',
      status: 'PERMISSION_DENIED',
      details: [{ reason: 'TOS_VIOLATION', metadata: { appeal_url: latestAppealUrl } }],
    },
  });
  const validationErrorWithUrl = JSON.stringify({
    error: {
      code: 403,
      message: 'Verify your account to continue.',
      status: 'PERMISSION_DENIED',
      details: [{ reason: 'VALIDATION_REQUIRED', metadata: { validation_url: validationUrl } }],
    },
  });
  const validationErrorWithoutUrl = JSON.stringify({
    error: {
      code: 403,
      message: 'Verify your account to continue.',
      status: 'PERMISSION_DENIED',
      details: [{ reason: 'VALIDATION_REQUIRED' }],
    },
  });

  const suspendedAccount = {
    id: 'acc-mixed',
    email: 'mixed@example.test',
    name: 'mixed',
    tier: 'PRO',
    claudeStatus: 'AVAILABLE',
    tags: [],
    lastUpdated: 0,
    weight: 0,
    geminiStatus: 'AVAILABLE',
    status: 'ERROR',
    has_usable_credential: true,
    lastErrorMessage: legacyTosError,
    proChannelTier: 'COMMERCIAL_PAID',
  };

  // 1. 历史 ToS 封禁 + 最新快照为 VALIDATION_REQUIRED（含 validationUrl）
  const verificationWithUrl = resolveAccountAnomaly(
    suspendedAccount,
    {
      isForbidden: true,
      ineligibleReason: 'VALIDATION_REQUIRED',
      validationUrl,
      errorMessage: validationErrorWithUrl,
    },
    ZH_ACCOUNTS,
  );
  assert.equal(verificationWithUrl?.kind, 'verification');
  assert.equal(verificationWithUrl?.badgeLabel, ZH_ACCOUNTS.accountsBadgeRestricted);
  assert.equal(verificationWithUrl?.title, ZH_ACCOUNTS.accountsAnomalyRestrictedTitle);
  assert.equal(verificationWithUrl?.verificationUrl, null);
  assert.equal(verificationWithUrl?.rawError, validationErrorWithUrl);

  // 2. VALIDATION_REQUIRED 快照缺少 validationUrl 时，绝不误抽历史 appeal_url
  const verificationWithoutUrl = resolveAccountAnomaly(
    suspendedAccount,
    {
      isForbidden: true,
      ineligibleReason: 'VALIDATION_REQUIRED',
      errorMessage: validationErrorWithoutUrl,
    },
    ZH_ACCOUNTS,
  );
  assert.equal(verificationWithoutUrl?.kind, 'verification');
  assert.equal(verificationWithoutUrl?.verificationUrl, null);
  assert.equal(verificationWithoutUrl?.rawError, validationErrorWithoutUrl);

  // 3. 历史 ToS 封禁 + 网络超时/空 403/裸 403 快照，仍保留历史封禁展示与原始报错
  for (const snap of [
    { isError: true, errorMessage: 'HTTP 503: upstream timed out' },
    { isForbidden: true },
    { isForbidden: true, errorMessage: 'HTTP 403 Forbidden' },
  ]) {
    const kept = resolveAccountAnomaly(suspendedAccount, snap, ZH_ACCOUNTS);
    assert.equal(kept?.kind, 'suspended');
    assert.equal(kept?.rawError, legacyTosError);
    assert.equal(kept?.verificationUrl, legacyAppealUrl);
  }

  // 4. 最新快照明确返回 TOS_VIOLATION 时优先用最新快照原文与新 appeal_url
  const latestSuspended = resolveAccountAnomaly(
    suspendedAccount,
    { isForbidden: true, ineligibleReason: 'TOS_VIOLATION', errorMessage: latestTosError },
    ZH_ACCOUNTS,
  );
  assert.equal(latestSuspended?.kind, 'suspended');
  assert.equal(latestSuspended?.rawError, latestTosError);
  assert.equal(latestSuspended?.verificationUrl, latestAppealUrl);

  // 403 元数据中出现 401 数字片段，不能让封禁卡片变成登录过期。
  const withRequestId = JSON.stringify({ ...JSON.parse(latestTosError), requestId: 'req-40129' });
  const snapshot = { isForbidden: true, errorMessage: withRequestId };
  assert.equal(resolveAccountAnomaly({ ...suspendedAccount, lastErrorMessage: withRequestId }, snapshot, ZH_ACCOUNTS)?.kind, 'suspended');
  assert.equal(isSnapshotCredentialExpired(snapshot), false);
  const active = { status: 'ACTIVE' };
  assert.equal(skipBatchQuotaRefresh(active, { isForbidden: true }), true);
  assert.equal(skipBatchQuotaRefresh(active, { isForbidden: true, ineligibleReason: 'TOS_VIOLATION' }), true);
  assert.equal(skipBatchQuotaRefresh(active, { isForbidden: true, ineligibleReason: 'VALIDATION_REQUIRED' }), false);

  // 5. extractVerificationUrl 与 extractAppealUrl 各自隔离
  assert.equal(extractVerificationUrl(latestTosError), null);
  assert.equal(extractAppealUrl(latestTosError), latestAppealUrl);
  assert.equal(extractAppealUrl(validationErrorWithUrl), null);

  // 6. directVerifyUrl 仅从当前验证快照提取（含 g.co/verify），不泄漏历史 appeal_url；地区/年龄附带核对链接
  assert.equal(verificationWithUrl?.directVerifyUrl, validationUrl);
  assert.equal(verificationWithUrl?.reasonCode, 'VALIDATION_REQUIRED');
  assert.equal(verificationWithoutUrl?.directVerifyUrl, null);
  assert.equal(extractVerificationUrl('Open https://g.co/verify/8PDZP4mg.'), 'https://g.co/verify/8PDZP4mg');

  const regionAnomaly = resolveAccountAnomaly(
    suspendedAccount,
    { isForbidden: true, ineligibleReason: 'UNSUPPORTED_LOCATION', errorMessage: 'location is not supported' },
    ZH_ACCOUNTS,
  );
  assert.equal(regionAnomaly?.kind, 'region');
  assert.equal(regionAnomaly?.reasonCode, 'UNSUPPORTED_LOCATION');
  assert.equal(regionAnomaly?.checkLinks?.length, 2);

  const ageAnomaly = resolveAccountAnomaly(
    suspendedAccount,
    { isForbidden: true, ineligibleReason: 'AGE_VERIFICATION_REQUIRED', errorMessage: 'age verification required' },
    ZH_ACCOUNTS,
  );
  assert.equal(ageAnomaly?.kind, 'no_license');
  assert.equal(ageAnomaly?.reasonCode, 'AGE_VERIFICATION_REQUIRED');
  assert.equal(ageAnomaly?.checkLinks?.[0]?.url, 'https://myaccount.google.com/age-verification');
});
