import assert from 'node:assert/strict';
import { test } from 'bun:test';
import {
  activityCost, activityDuration, activityModelSubtitle, activityResponseModel, activityRoutingReason,
  activityTimeParts, activityTokenLabel, activityTokenTooltip, activityTotalTokens,
  activityFirstOutputMs, activityGenerationTps, activityThroughputTps,
  activityAccountTooltip,
} from '../src/screens/Activity/activityRow.ts';
import { resolveActivityEndpoint } from '../src/screens/Activity/endpointClassifier.ts';
import { displayActivityEmail } from '../src/screens/Activity/displayPrivacy.ts';

const log = (patch = {}) => ({
  model_id: null, provider_name: null, model_identity_json: null, is_official_passthrough: false,
  total_tokens: null, input_tokens: null, output_tokens: null, reasoning_tokens: null,
  cache_read_tokens: null, cache_write_tokens: null, unattributed_tokens: null,
  extra_metadata_json: null, ...patch,
});

test('CMP list model title and upstream tag have distinct sources', () => {
  const item = log({
    is_official_passthrough: true, model_id: 'gemini-3',
    model_identity_json: JSON.stringify({ display_name: 'Gemini 3', response_model_id: 'gemini-3' }),
  });
  assert.equal(activityModelSubtitle(item, null), 'Gemini 3');
  assert.equal(activityResponseModel(item), 'gemini-3', 'same response ID is still shown');
  assert.equal(activityResponseModel({ ...item, model_identity_json: '{}' }), '', 'requested ID is not a response');
  assert.equal(activityModelSubtitle(log(), null), '');
  assert.equal(activityModelSubtitle(log({ is_official_passthrough: true }), null), '官方直连');
  assert.equal(activityModelSubtitle(log({ model_id: 'other-model' }), null), '未知服务商 / other-model');
  assert.equal(activityModelSubtitle(log({ model_identity_json: '{"requested_model_id":"requested-only"}' }), null), '未知服务商 / requested-only');
  assert.equal(activityModelSubtitle(log({ status_code: 0, model_id: 'Step-5-Preview' }), null), 'Step-5-Preview',
    'legacy pending rows have no resolved provider, not an unknown provider');
  assert.equal(activityModelSubtitle(log({ status_code: 0, model_id: 'Step-5-Preview', provider_name: 'Magpie' }), null), 'Magpie / Step-5-Preview');
  assert.equal(activityRoutingReason(log({ extra_metadata_json: '{"decision_reason":"quota exhausted"}' })), 'quota exhausted');
  assert.equal(activityRoutingReason(log({ extra_metadata_json: '{broken' })), '');
});

test('unknown metrics stay absent, known zero stays visible', () => {
  assert.equal(activityTotalTokens(log()), null);
  assert.equal(activityTotalTokens(log({ total_tokens: 0 })), 0);
  assert.equal(activityTotalTokens(log({ input_tokens: 1200, output_tokens: 35, cache_read_tokens: 400 })), 1635);
  assert.equal(activityTokenLabel(1200), '1.2k');
  const tooltip = activityTokenTooltip(log({ input_tokens: 100, cache_read_tokens: 100 }), 200);
  assert.match(tooltip, /输出: —/);
  assert.match(tooltip, /缓存命中率: 50%/);
  assert.match(tooltip, /总计: 200/);
  assert.equal(activityCost(log()), null);
  assert.equal(activityCost(log({ extra_metadata_json: '{"pricing_matched":true,"cost_usd":0}' })), null);
  assert.equal(activityCost(log({ extra_metadata_json: '{"pricing_matched":false,"cost_usd":42}' })), null);
  assert.equal(activityCost(log({ extra_metadata_json: '{"pricing_matched":true,"cost_usd":0.0004}' }))?.label, '<$0.001');
  assert.equal(activityCost(log({ extra_metadata_json: '{"pricing_matched":true,"cost_lower_bound":true,"cost_usd":1.2349}' }))?.label, '≥$1.234');
});

test('clock and duration formatting keep CMP list boundaries', () => {
  assert.deepEqual(activityTimeParts(0), { time: '-', millis: '' });
  assert.equal(activityTimeParts(123456789).millis, '.789');
  const instant = new Date(2026, 0, 2, 3, 4, 5, 6).getTime();
  assert.deepEqual(activityTimeParts(instant), { time: '03:04:05', millis: '.006' });
  assert.deepEqual(activityTimeParts(instant, true), { time: '2026-01-02 03:04:05', millis: '.006' });
  assert.deepEqual(activityTimeParts(0, true), { time: '-', millis: '' });
  assert.equal(activityDuration(0), '0 ms');
  assert.equal(activityDuration(999), '999 ms');
  assert.equal(activityDuration(1500), '1.50 s');
  assert.equal(activityDuration(60_001), '1m');
  assert.equal(activityDuration(70_000), '1m 10s');
});

test('BYOK message and response protocols stay AI chat requests', () => {
  assert.equal(resolveActivityEndpoint('/v1/messages').category, 'ai_chat');
  assert.equal(resolveActivityEndpoint('/v1/messages/count_tokens').category, 'ai_chat');
  assert.equal(resolveActivityEndpoint('/v1/responses').category, 'ai_chat');
  assert.equal(resolveActivityEndpoint('/v1internal:fetchAvailableModels').category, 'system');
});

test('email masking keeps the CMP prefix rule and hides addresses without a domain', () => {
  assert.equal(displayActivityEmail('ab@x.com', true, 'fallback'), 'a***@x.com');
  assert.equal(displayActivityEmail('abcd@x.com', true, 'fallback'), 'abc***@x.com');
  assert.equal(displayActivityEmail('nodomain', true, 'fallback'), '***');
  assert.equal(displayActivityEmail('abcd@x.com', false, 'fallback'), 'abcd@x.com');
  assert.equal(displayActivityEmail(null, true, 'fallback'), 'fallback');
});

test('TTFT falls back to first text and keeps the 0ms unknown sentinel', () => {
  assert.equal(activityFirstOutputMs({ first_token_ms: 320, first_text_ms: 900 }), 320);
  assert.equal(activityFirstOutputMs({ first_token_ms: 0, first_text_ms: 900 }), 900);
  assert.equal(activityFirstOutputMs({ first_token_ms: null, first_text_ms: 0 }), null);
  assert.equal(activityFirstOutputMs({ first_token_ms: null, first_text_ms: null }), null);
});

test('generation TPS only accepts validated version-5 samples', () => {
  const valid = { tokens_per_second: 70.8, speed_metrics_version: 5, speed_unmeasurable_reason: null };
  assert.equal(activityGenerationTps(valid), 70.8);
  assert.equal(activityGenerationTps({ ...valid, speed_metrics_version: 4 }), null, 'legacy E2E speed is not generation TPS');
  assert.equal(activityGenerationTps({ ...valid, speed_unmeasurable_reason: 'buffered_burst' }), null);
  assert.equal(activityGenerationTps({ tokens_per_second: 0, speed_metrics_version: 5 }), null);
});

test('end-to-end throughput uses output tokens over total duration', () => {
  assert.equal(activityThroughputTps({ output_tokens: 120, duration_ms: 2000 }), 60);
  assert.equal(activityThroughputTps({ output_tokens: 0, duration_ms: 2000 }), null);
  assert.equal(activityThroughputTps({ output_tokens: 120, duration_ms: 0 }), null);
  assert.equal(activityThroughputTps({ output_tokens: null, duration_ms: 2000 }), null);
});

test('activityAccountTooltip formats relayed and direct dispatches 1:1 with overview topology ticker', () => {
  const relayedLog = log({
    host_account_email: 'demo028@lab.test',
    routed_account_email: 'long.account.demo@lab.test',
    extra_metadata_json: JSON.stringify({ decision_reason: 'Selected by earliest weekly reset priority' }),
  });
  const relayedTipZh = activityAccountTooltip(relayedLog, '重置优先', false);
  assert.equal(
    relayedTipZh,
    [
      '【代跑调度】',
      '宿主账号: demo028@lab.test',
      '承接账号: long.account.demo@lab.test',
      '调度策略: 重置优先',
      '选号原因: 按周额度刷新时间，分配给 long.account.demo@lab.test',
    ].join('\n'),
  );

  const relayedTipEn = activityAccountTooltip(relayedLog, 'Reset First', true);
  assert.equal(
    relayedTipEn,
    [
      '【Relayed Dispatch】',
      'Host Account: demo028@lab.test',
      'Serving Account: long.account.demo@lab.test',
      'Strategy: Reset First',
      'Reason: Assigned to long.account.demo@lab.test by weekly reset order',
    ].join('\n'),
  );

  const directLog = log({
    host_account_email: 'long.account.demo@lab.test',
    routed_account_email: 'long.account.demo@lab.test',
    extra_metadata_json: JSON.stringify({ decision_reason: 'Reused sticky session binding' }),
  });
  const directTipZh = activityAccountTooltip(directLog, '粘性会话', false);
  assert.equal(
    directTipZh,
    [
      '承接账号: long.account.demo@lab.test',
      '调度策略: 粘性会话',
      '选号原因: 沿用当前绑定的账号：long.account.demo@lab.test',
    ].join('\n'),
  );

  const privacyTip = activityAccountTooltip(
    relayedLog,
    '重置优先',
    false,
    (email) => displayActivityEmail(email, true),
    true,
  );
  assert.match(privacyTip, /宿主账号: yuz\*\*\dem***@lab\.test/);
  assert.match(privacyTip, /承接账号: zhi\*\*\dem***@lab\.test/);
  assert.match(privacyTip, /选号原因: 按周额度刷新时间，分配给 zhi\*\*\dem***@lab\.test/);
});

