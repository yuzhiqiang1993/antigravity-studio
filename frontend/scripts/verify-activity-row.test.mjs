import assert from 'node:assert/strict';
import { afterEach, spyOn, test } from 'bun:test';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { useActivityViewStore } from '../src/stores/useActivityViewStore.ts';
import { ActivityClusterList } from '../src/components/activity/ActivityClusterList.tsx';
import { ActivityMasterHeader } from '../src/screens/Activity/components/ActivityMasterHeader.tsx';
import {
  buildSessionCopyTooltip,
  resolveCompactActionTier,
  resolveCompactGridLayout,
  resolveCompactRouteLayout,
} from '../src/components/activity/ActivityStreamRow.tsx';
import { ZH_ACTIVITY } from '../src/i18n/locales/zh-CN/activity.ts';
import { EN_ACTIVITY } from '../src/i18n/locales/en-US/activity.ts';
import { EN_DICT, ZH_DICT } from '../src/i18n/lookup.ts';
import { ActivityDetailDialog } from '../src/components/activity/ActivityDetailDialog.tsx';
import * as studioTooltip from '../src/components/ui/StudioTooltip.tsx';
import * as dialogScaffold from '../src/components/ui/StudioDialogScaffold.tsx';
import { ActivityFilterDialog, EMPTY_FILTER, isFilterActive } from '../src/screens/Activity/dialogs/ActivityFilterDialog.tsx';
import {
  buildActivityTimingSegments,
  resolveSpeedReasonText,
  calculateActivityCacheHitRate,
  resolveActivityPurposeMeta,
  resolveActivityRouteMeta,
  resolveActivityTokenMetrics,
  resolveByokDiagnostics,
} from '../src/domain/activity/activityDetailHelpers.ts';
import { buildSanitizedActivityDiagnostics } from '../src/domain/activity/sanitizedDiagnostics.ts';
import { calculateModelLatencyStats, summarizeModelLatencyStats } from '../src/domain/model/latencyStats.ts';
import { formatLatencyDuration } from '../src/domain/model/latencyPresentation.ts';
import { useConfigStore } from '../src/stores/useConfigStore.ts';
import { useThemeStore } from '../src/stores/useThemeStore.ts';
import {
  activityCost, activityDuration, activityModelRoute, activityRoutingReason,
  activityTimeParts, activityTokenLabel, activityTokenTooltip, activityTotalTokens,
  activityFirstOutputMs, activityGenerationTps, activityThroughputTps, isActivitySpeedEstimated,
  activityAccountTooltip,
  parseActivityPurposeDetail,
  activityCompressionMetrics, activityCacheHitPercent,
} from '../src/domain/activity/activityRow.ts';
import {
  resolveActivityEndpoint,
  resolveEndpointPhaseLabel,
  buildCompressionFilterLabels,
} from '../src/domain/activity/endpointClassifier.ts';
import {
  buildStreamRowFromActivityLog,
} from '../src/domain/activity/streamRowBuilders.ts';
import { buildStreamRowFromTickerDispatch } from '../src/domain/activity/tickerStreamRow.ts';
import { normalizeTopologySessions } from '../src/domain/topology/types.ts';
import { buildTickerAttributions } from '../src/domain/topology/tickerAttribution.ts';
import { groupActivityStreamRows } from '../src/domain/activity/activityCluster.ts';
import {
  createListMotionTracker,
  resolveListMotionStep,
} from '../src/hooks/useSmoothListMotion.ts';
import { displayActivityEmail } from '../src/domain/activity/displayPrivacy.ts';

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
  assert.equal(activityModelRoute(item, null).response, 'gemini-3', 'same response ID is still shown');
  assert.equal(activityModelRoute({ ...item, model_identity_json: '{}' }, null).response, '', 'requested ID is not a response');
  assert.equal(activityRoutingReason(log({ extra_metadata_json: '{"decision_reason":"quota exhausted"}' })), 'quota exhausted');
  assert.equal(activityRoutingReason(log({ extra_metadata_json: '{broken' })), '');
});

test('activity route status keeps same-account, switched-account and unknown strategy results', () => {
  const route = (strategy, relayed = false, switched = false) => resolveActivityRouteMeta(log({
    routing_strategy: strategy,
    is_relayed: relayed,
    host_account_email: 'host@example.test',
    routed_account_email: switched ? 'pool@example.test' : 'host@example.test',
  }), null).routeStatusKey;
  assert.equal(route('RESET_FIRST'), 'activityDetailStatusDirect');
  assert.equal(route('RESET_FIRST', false, true), 'activityDetailStatusExpiring');
  assert.equal(route('FAILOVER_RELAY'), 'activityDetailStatusDirect');
  assert.equal(route('FAILOVER_RELAY', false, true), 'activityDetailStatusRelayed');
  assert.equal(route('SWRR'), 'activityDetailStatusRoundRobin');
  assert.equal(route('STICKY_SESSION', false, true), 'activityDetailStatusSticky');
  assert.equal(route('', true), 'activityDetailStatusDirect');
  assert.equal(route('', true, true), 'activityDetailStatusRelayed');
  assert.equal(route('UNKNOWN'), 'activityDetailStatusDirect');
  assert.equal(route(null), 'activityDetailStatusDirect');
});

test('activity purpose triggers and verdicts follow the active dictionary', () => {
  const request = log({
    compression_state: 'agent_monitoring',
    extra_metadata_json: JSON.stringify({ pending_tool: 'search', step_number: 2, severity: 8, confidence: 7 }),
  });
  const zh = resolveActivityPurposeMeta(request, '', 'zh-CN', ZH_DICT);
  assert.equal(zh.purposeTriggerReason, '主代理准备调用 search 前自动触发护栏评估 · 步 #2');
  assert.equal(zh.verdictText, '需确认 · 风险 8/10 · 置信度 7/10');
  const en = resolveActivityPurposeMeta({ ...request, compression_state: 'web_search' }, '', 'en-US', EN_DICT);
  assert.equal(en.purposeTriggerReason, 'Background search engine query for assistant');
});

test('model cells keep request, sent model and observed response distinct in both densities', () => {
  const tooltip = spyOn(studioTooltip, 'StudioTooltip').mockImplementation(({ children, text }) =>
    React.createElement('span', { title: text }, children));
  try {
    for (const response of ['reported-version', '', 'MODEL_PLACEHOLDER_M18']) {
      const request = log({
        id: 'route', timestamp: 1000, status_code: 200, duration_ms: 400, path: '/v1/responses',
        model_identity_json: JSON.stringify({ display_name: 'Model A', reasoning_profile: { level: 'high' },
          provider_model_id: 'configured-alias', response_model_id: response }),
        extra_metadata_json: JSON.stringify({ upstream_model_id: 'forwarded-alias' }),
      });
      const item = buildStreamRowFromActivityLog({ log: request, language: 'zh-CN', isPrivacyMode: false, modelConfig: null, officialCatalog: null });
      const observed = response === 'reported-version';
      for (const density of ['compact', 'detailed']) {
        const html = renderToStaticMarkup(React.createElement(ActivityClusterList, {
          entries: [{ key: item.id, item }], language: 'zh-CN', mode: 'timeline', density,
        }));
        assert.ok(html.includes(`调用模型：Model A (High)\n发给服务商：forwarded-alias\n实际响应模型：${observed ? response : '未记录'}`));
        assert.equal(html.includes('→ reported-version'), observed && density === 'detailed');
        assert.doesNotMatch(html, /configured-alias|MODEL_PLACEHOLDER_M18/);
      }
    }
    assert.deepEqual(activityModelRoute(log({ model_identity_json: '{"response_model_id":"returned-only","provider_model_id":"binding"}' }), null),
      { requested: '', upstream: '', response: 'returned-only' });
  } finally {
    tooltip.mockRestore();
  }
});

test('overview and activity render the same BYOK model, live metrics and subagent status', () => {
  const opts = { language: 'zh-CN', isPrivacyMode: false, modelConfig: null, officialCatalog: null };
  const rawPending = log({ id: 'live-byok', status_code: 0, duration_ms: 0, timestamp: 1000,
    path: '/v1/responses', session_id: 'parent::child' });
  const sessions = normalizeTopologySessions([{
    request_id: rawPending.id, session_id: rawPending.session_id, is_official: false, provider_name: 'Magpie',
    model_name: 'GPT-6.2-Astra (MAX)', flow_phase: 'STREAMING_BACK', action_kind: 'thinking',
    is_subagent: true, parent_session_id: 'parent', subagent_role_bucket: 'self',
    elapsed_seconds: 2, time_to_first_token_ms: 740, tokens_per_second: 27, context_tokens: 173900,
  }], () => rawPending.timestamp);
  const [dispatch] = buildTickerAttributions(sessions, [], 'zh-CN', false);
  const overviewRow = buildStreamRowFromTickerDispatch({ ...opts, dispatch });
  const activityRow = buildStreamRowFromTickerDispatch({ ...opts, dispatch, rawLog: rawPending });
  for (const row of [overviewRow, activityRow]) {
    assert.equal(row.displayModel, 'GPT-6.2-Astra (MAX)');
    assert.equal(row.providerName, 'Magpie');
    assert.equal(row.durationMs, 2000);
    assert.equal(row.firstTokenMs, 740);
    assert.equal(row.tokensPerSecond, 27);
    assert.equal(row.contextTokens, 173900);
    assert.equal(row.subagentRoleBucket, 'self');
    assert.equal(row.sessionId, rawPending.session_id);
    assert.equal(row.phaseLabel, '模型思考');
  }

  const rawCompleted = log({ ...rawPending, status_code: 200, duration_ms: 4250, provider_name: 'Magpie',
    extra_metadata_json: JSON.stringify({ display_name: 'GPT-6.2-Astra (MAX)', response_model_id: 'codex/gpt-6.2-astra' }) });
  const [completedDispatch] = buildTickerAttributions(sessions, [rawCompleted], 'zh-CN', false);
  const completed = buildStreamRowFromActivityLog({ ...opts, log: rawCompleted });
  assert.deepEqual(buildStreamRowFromTickerDispatch({ ...opts, dispatch: completedDispatch, rawLog: rawCompleted }), completed);
  assert.equal(completed.displayModel, 'GPT-6.2-Astra (MAX)');
  assert.equal(completed.providerName, 'Magpie');
  assert.equal(completed.modelRoute.response, 'codex/gpt-6.2-astra');
});

test('unknown metrics stay absent, known zero stays visible', () => {
  assert.equal(activityTotalTokens(log()), null);
  assert.equal(activityTotalTokens(log({ total_tokens: 0 })), 0);
  assert.equal(activityTotalTokens(log({ input_tokens: 1200, output_tokens: 35, cache_read_tokens: 400 })), 1635);
  assert.equal(activityTokenLabel(1200), '1.2k');
  const tooltip = activityTokenTooltip(log({ input_tokens: 100, cache_read_tokens: 100 }), 200, 'zh-CN');
  assert.match(tooltip, /输出: —/);
  assert.match(tooltip, /缓存命中率: 50%/);
  assert.match(tooltip, /总计: 200/);
  assert.equal(activityCost(log()), null);
  assert.equal(activityCost(log({ extra_metadata_json: '{"pricing_matched":true,"cost_usd":0}' })), null);
  assert.equal(activityCost(log({ extra_metadata_json: '{"pricing_matched":false,"cost_usd":42}' })), null);
  assert.equal(activityCost(log({ extra_metadata_json: '{"pricing_matched":true,"cost_usd":0.0004}' }))?.label, '<$0.001');
  assert.equal(activityCost(log({ extra_metadata_json: '{"pricing_matched":true,"cost_lower_bound":true,"cost_usd":1.2349}' }))?.label, '≥$1.234');
});

test('activity timing keeps missing, bounded and exact delivery boundaries', () => {
  const names = (segments) => segments.map((item) => [item.label, item.ms]);
  assert.deepEqual(names(buildActivityTimingSegments(0, 10, 10, ZH_DICT)), []);
  assert.deepEqual(names(buildActivityTimingSegments(100, null, 40, ZH_DICT)), [['端到端', 100]]);
  assert.deepEqual(names(buildActivityTimingSegments(100, 0, 40, ZH_DICT)), [['端到端', 100]]);
  assert.deepEqual(names(buildActivityTimingSegments(100, 100, 40, ZH_DICT)), [['端到端', 100]]);
  assert.deepEqual(names(buildActivityTimingSegments(100, 30, 70, ZH_DICT)), [['首批内容前', 30], ['内容交付', 70]]);
  assert.deepEqual(names(buildActivityTimingSegments(100, 30, 80, ZH_DICT)), [['首批内容前', 30], ['内容交付', 70]]);
  assert.deepEqual(names(buildActivityTimingSegments(100, 20, 50, EN_DICT)), [['Before first content', 20], ['Content delivery', 50], ['Completion', 30]]);
});

test('latency seconds keep two decimals and unknown speed reasons stay raw', () => {
  assert.equal(formatLatencyDuration(999), '999 ms');
  assert.equal(formatLatencyDuration(1550), '1.55s');
  assert.equal(formatLatencyDuration(65050), '65.05s');
  assert.equal(resolveSpeedReasonText('buffered_burst', ZH_DICT), ZH_DICT.activitySpeedReasonBufferedBurst);
  assert.equal(resolveSpeedReasonText('upstream_new_code', ZH_DICT), 'upstream_new_code');
  assert.equal(resolveSpeedReasonText('', ZH_DICT), '');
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

test('prompt optimization uses the same purpose, badge and session for official and BYOK calls', () => {
  for (const official of [true, false]) {
    const request = log({
      id: 'optimize', timestamp: 1000, status_code: 200, duration_ms: 1200,
      path: official ? '/studio/prompt-optimize' : '/v1/chat/completions',
      is_official_passthrough: official, provider_name: official ? null : 'BYOK Provider',
      model_id: 'optimize-model', routed_account_email: official ? 'account@example.test' : null,
      session_id: 'real-session', client_source: 'Antigravity CLI',
      compression_state: 'prompt_optimize',
      extra_metadata_json: JSON.stringify({ purpose_subtype: 'prompt_optimize', prompt_optimize_operation_id: ' op-1 ' }),
    });
    assert.equal(resolveActivityEndpoint(request.path).category, 'ai_chat');
    assert.equal(parseActivityPurposeDetail(request).promptOptimizeOperationId, 'op-1');
    assert.equal(parseActivityPurposeDetail(request).subtype, 'prompt_optimize');
    for (const [language, dict, expected] of [['zh-CN', ZH_DICT, '提示词优化'], ['en-US', EN_DICT, 'Prompt Optimization']]) {
      const rowParams = { language, isPrivacyMode: false, modelConfig: null, officialCatalog: null };
      const row = buildStreamRowFromActivityLog({ ...rowParams, log: request });
      assert.equal(row.phaseLabel, expected);
      assert.equal(row.visualCategory, 'prompt_optimize');
      assert.equal(row.sessionId, 'real-session');
      assert.equal(row.isOfficial, official);
      assert.equal(row.providerName, request.provider_name);
      assert.equal(row.routedAccount, request.routed_account_email);
      assert.equal(row.totalTokens, null);
      assert.equal(row.inputTokens, null);
      assert.equal(row.outputTokens, null);
      assert.match(row.tokenTooltip, language === 'en-US' ? /Total: —/ : /总计: —/);
      assert.equal(buildCompressionFilterLabels(language).prompt_optimize, expected);
      const purpose = resolveActivityPurposeMeta(request, '', language, dict);
      assert.equal(purpose.showPurposeSection, true);
      assert.equal(purpose.compressionText, dict.activityContextPromptOptimizeDesc);
      assert.match(purpose.compressionText, language === 'en-US' ? /Prompt optimization/i : /提示词优化/);
      assert.equal(purpose.sessionTitle, '');
      const titled = { ...request, session_title: '  当前会话  ' };
      assert.equal(resolveActivityPurposeMeta(titled, '父会话', language, dict).sessionTitle, '当前会话');
      const inherited = { ...request, session_title: ' ', extra_metadata_json: JSON.stringify({ parent_session_id: 'parent' }) };
      assert.equal(resolveActivityPurposeMeta(inherited, ' 父会话 ', language, dict).sessionTitle, '父会话');
      assert.equal(resolveActivityTokenMetrics(request, null, null, language).displayTotalTokens, null);
      assert.equal(buildStreamRowFromActivityLog({
        ...rowParams, log: { ...request, status_code: 0 },
        activeSession: { phase: 'THINKING', actionKind: 'thinking' },
      }).phaseLabel, expected);
      const failed = buildStreamRowFromActivityLog({ ...rowParams, log: { ...request, status_code: 502, error_message: 'upstream failed' } });
      assert.equal(failed.phaseLabel, expected);
      assert.equal(failed.statusTone, 'error');
      assert.equal(failed.errorMessage, 'upstream failed');

      const main = buildStreamRowFromActivityLog({ ...rowParams, log: {
        ...request, id: 'main', compression_state: null, extra_metadata_json: null, model_id: 'main-model',
      } });
      const entries = [{ key: 'optimize', item: row }, { key: 'main', item: main }];
      const groups = groupActivityStreamRows(entries);
      assert.equal(groups.length, 1);
      assert.equal(groups[0].headerItem.id, 'main', 'auxiliary model must not become the primary route');
      assert.equal(groups[0].entries.length, 2);
      assert.match(renderToStaticMarkup(React.createElement(ActivityClusterList, { entries, language })), new RegExp(expected));
    }
  }
  assert.equal(parseActivityPurposeDetail({ extra_metadata_json: '{invalid' }), null);
  assert.equal(parseActivityPurposeDetail({ extra_metadata_json: '{"purpose_subtype":"prompt_optimize","prompt_optimize_operation_id":123}' }).promptOptimizeOperationId, undefined);
});

test('下一句预测独立展示，保留会话归属但不占用会话主路由', () => {
  const params = { language: 'zh-CN', isPrivacyMode: false, modelConfig: null, officialCatalog: null };
  const main = log({ id: 'main', session_id: 'conversation', status_code: 200, model_id: 'main-model' });
  for (const path of ['/studio/prompt-prediction', '/v1/chat/completions']) {
    const prediction = { ...main, id: 'predict', path, compression_state: 'prompt_prediction', model_id: 'predict-model',
      is_official_passthrough: path.startsWith('/studio/'),
      extra_metadata_json: '{"purpose_subtype":"prompt_prediction","prompt_prediction_operation_id":" op-1 "}' };
    const entries = [prediction, main].map((log) => ({ item: buildStreamRowFromActivityLog({ ...params, log }) }));
    assert.equal(resolveActivityEndpoint(path).category, 'ai_chat');
    assert.equal(entries[0].item.visualCategory, 'prompt_prediction');
    assert.equal(entries[0].item.phaseLabel, '下一句预测');
    assert.equal(buildCompressionFilterLabels('zh-CN').prompt_prediction, '下一句预测');
    assert.equal(groupActivityStreamRows(entries)[0].headerItem.id, 'main');
    const detail = resolveActivityPurposeMeta(prediction, '', 'zh-CN', ZH_DICT);
    assert.equal(detail.showPurposeSection, true);
    assert.equal(detail.purpose.promptPredictionOperationId, 'op-1');
    assert.equal(detail.compressionText, ZH_DICT.activityContextPromptPredictionDesc);
  }
});

test('Studio 辅助请求不影响主会话耗时与生成速率', () => {
  const main = log({ model_id: 'main', status_code: 200, duration_ms: 10000, first_token_ms: 200,
    tokens_per_second: 25, speed_metrics_version: 5, stall_count: 0 });
  const auxiliary = [
    { ...main, compression_state: 'prompt_optimize', duration_ms: 10, tokens_per_second: 900 },
    { ...main, compression_state: 'prompt_prediction', duration_ms: 20, tokens_per_second: 800 },
    { ...main, path: '/studio/session-title', compression_state: 'title_generation',
      extra_metadata_json: '{"purpose_subtype":"studio_session_title","title_generation_operation_id":"title-op-1"}',
      duration_ms: 15, tokens_per_second: 850 },
  ];
  const [stat] = calculateModelLatencyStats([main, ...auxiliary]);
  assert.equal(stat.totalRequests, 4);
  assert.equal(stat.completedCount, 1);
  assert.equal(stat.averageDurationMs, 10000);
  assert.equal(stat.averageTps, 25);
  const summary = summarizeModelLatencyStats(null, [main, ...auxiliary]);
  assert.equal(summary.overallAvgDuration, 10000);
  assert.equal(summary.overallAvgTps, 25);
});

test('旧日志错误来源按当前语言展示，未识别的来源保留原始值', () => {
  const theme = useThemeStore.getInitialState();
  const previous = theme.language;
  const scaffold = spyOn(dialogScaffold, 'StudioDialogScaffold').mockImplementation(({ children }) => children);
  try {
    for (const [language, expected] of [['zh-CN', '请求超时'], ['en-US', 'Request timed out']]) {
      theme.language = language;
      const render = (source) => renderToStaticMarkup(React.createElement(ActivityDetailDialog, {
        log: log({ status_code: 500, error_source: source }),
        loadingPayload: false, isPrivacyMode: false, onClose() {},
      }));
      assert.ok(render('__proto__').includes('__proto__'));
      assert.ok(render('TIMEOUT').includes(expected));
    }
  } finally {
    scaffold.mockRestore();
    theme.language = previous;
  }
});

test('BYOK activity keeps the request-time window and only renders known diagnostic fields', () => {
  const theme = useThemeStore.getInitialState();
  const previous = theme.language;
  const request = log({
    id: 'byok', timestamp: 1000, status_code: 200, model_id: 'example', path: '/v1/responses',
    duration_ms: 100, input_tokens: 112000, reasoning_tokens: 0, retry_count: 1,
    extra_metadata_json: JSON.stringify({
      context_breakdown: { total_tokens: 112000, context_limit: 224000, compression_threshold: 200000,
        physical_context_limit: 256000, limit_kind: 'custom_compression' },
      byok_diagnostics: { post_attempts: 2, generations: 1, usage_reports: 1,
        retry_reasons: ['unsupported_parameters', 'secret-marker'],
        prefix: { matched: 2, compared: 3, tools_changed: true, reset_reason: 'secret-marker' } },
    }),
  });
  const config = { provider_model_bindings: [{ binding_id: 'b', provider_model_id: 'example', token_limits: { context_window: 512000 } }] };
  const row = buildStreamRowFromActivityLog({ log: request, language: 'zh-CN', isPrivacyMode: false, modelConfig: config });
  assert.equal(row.contextLimitProfile.workingLimit, 224000);
  const metrics = resolveActivityTokenMetrics(request, config, null, 'zh-CN');
  assert.equal(metrics.contextUsagePercent, 50);
  assert.equal(metrics.resolvedContextUsage.compressionThreshold, 200000);
  assert.equal(metrics.cacheHitRate, null);
  const scaffold = spyOn(dialogScaffold, 'StudioDialogScaffold').mockImplementation(({ children }) => children);
  try {
    for (const [language, dict] of [['zh-CN', ZH_ACTIVITY], ['en-US', EN_ACTIVITY]]) {
      theme.language = language;
      const html = renderToStaticMarkup(React.createElement(ActivityDetailDialog, {
        log: request, loadingPayload: false, isPrivacyMode: true, onClose() {},
      }));
      assert.ok(html.includes(dict.activityRetryParameters) && html.includes(dict.activityPrefixTools));
      assert.ok(html.includes(dict.activityCacheUnreported));
      assert.ok(html.includes('2/3') && html.includes('200,000'));
      assert.ok(!html.includes('secret-marker') && !html.includes('undefined'));
    }
  } finally {
    theme.language = previous;
    scaffold.mockRestore();
  }
});

test('prompt optimization details retain developer-only payloads and never claim the input was applied', () => {
  const configSnapshot = useConfigStore.getInitialState();
  const themeSnapshot = useThemeStore.getInitialState();
  const previousConfig = configSnapshot.config;
  const previousLanguage = themeSnapshot.language;
  // Keep the dialog contents testable without a browser portal or desktop runtime.
  const scaffold = spyOn(dialogScaffold, 'StudioDialogScaffold').mockImplementation(({ title, subtitle, children, actions }) =>
    React.createElement('section', null, title, subtitle, children, actions));
  try {
    for (const [language, dict] of [['zh-CN', ZH_ACTIVITY], ['en-US', EN_ACTIVITY]]) {
      themeSnapshot.language = language;
      for (const developerMode of [false, true]) {
        configSnapshot.config = { developer_mode: developerMode };
        const html = renderToStaticMarkup(React.createElement(ActivityDetailDialog, {
          log: log({ id: 'optimize', timestamp: 1000, status_code: 200, duration_ms: 1000,
            path: '/v1beta/models/byok-auto-test:generateContent', compression_state: 'prompt_optimize', session_id: 'real-session',
            model_identity_json: JSON.stringify({ display_name: 'Model A', requested_model_id: 'byok-auto-test',
              response_model_id: 'MODEL_PLACEHOLDER_TEST', reasoning_profile: { level: 'high' } }),
            extra_metadata_json: '{"purpose_subtype":"prompt_optimize","prompt_optimize_operation_id":"op-1"}' }),
          payload: { request_body: 'private-request-marker', response_body: 'private-response-marker' },
          loadingPayload: false, isPrivacyMode: false, onClose() {},
        }));
        assert.ok(html.includes(dict.activityPromptOptimizeResultHint));
        assert.ok(html.includes('op-1'));
        assert.ok(html.includes('Model A (High)'));
        assert.equal(html.includes('byok-auto-test'), developerMode);
        assert.equal(html.includes('MODEL_PLACEHOLDER_TEST'), developerMode);
        assert.equal(html.includes('private-request-marker'), developerMode);
        assert.equal(html.includes('private-response-marker'), developerMode);
        const prediction = renderToStaticMarkup(React.createElement(ActivityDetailDialog, {
          log: log({ id: 'prediction', status_code: 200, path: '/studio/prompt-prediction', compression_state: 'prompt_prediction',
            extra_metadata_json: '{"purpose_subtype":"prompt_prediction","prompt_prediction_operation_id":"op-predict"}' }),
          payload: { request_body: 'private-request-marker', response_body: 'private-response-marker' },
          loadingPayload: false, isPrivacyMode: false, onClose() {},
        }));
        assert.ok(prediction.includes(dict.activityPromptPredictionOperationId) && prediction.includes('op-predict'));
        assert.ok(!prediction.includes('private-') && !prediction.includes(dict.activityDetailCopyCurl));
      }
      const filter = { ...EMPTY_FILTER, compressionStates: ['prompt_optimize'] };
      assert.equal(isFilterActive(filter), true);
      const html = renderToStaticMarkup(React.createElement(ActivityFilterDialog, {
        open: true, filter, query: {}, totalCount: 2, matchingCount: 1,
        onChange() {}, onResetAll() {}, onDismiss() {},
      }));
      assert.ok(html.includes(dict.activityFilterPurpose));
      assert.ok(html.includes(language === 'en-US' ? 'Prompt Optimization' : '提示词优化'));
      assert.match(html, language === 'en-US' ? /1 selected/ : /已选 1 项/);
    }
  } finally {
    scaffold.mockRestore();
    configSnapshot.config = previousConfig;
    themeSnapshot.language = previousLanguage;
  }
});

test('email masking keeps the CMP prefix rule and hides addresses without a domain', () => {
  assert.equal(displayActivityEmail('ab@mask.test', true, 'fallback'), 'a***@mask.test');
  assert.equal(displayActivityEmail('abcd@mask.test', true, 'fallback'), 'abc***@mask.test');
  assert.equal(displayActivityEmail('nodomain', true, 'fallback'), '***');
  assert.equal(displayActivityEmail('abcd@mask.test', false, 'fallback'), 'abcd@mask.test');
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

test('end-to-end effective rate includes reasoning tokens and skips incomplete usage', () => {
  assert.equal(activityThroughputTps({ output_tokens: 120, duration_ms: 2000 }), 60);
  // 125 output + 120 reasoning over 6900ms = 35.5072... tok/s (matches CC Switch ~35 tok/s)
  const neonTurn = {
    output_tokens: 125,
    reasoning_tokens: 120,
    duration_ms: 6900,
    tokens_per_second: 403.3,
    speed_metrics_version: 5,
    first_chunk_performance_tokens: 12,
    generation_duration_ms: 580,
    is_official_passthrough: true,
    extra_metadata_json: '{"usage_complete":true,"speed_precision":"estimated"}',
  };
  assert.ok(Math.abs(activityThroughputTps(neonTurn) - 245000 / 6900) < 0.001);
  assert.equal(isActivitySpeedEstimated(neonTurn), true);
  assert.equal(
    isActivitySpeedEstimated({
      output_tokens: 80,
      reasoning_tokens: 0,
      first_chunk_performance_tokens: 1,
      extra_metadata_json: '{"usage_complete":true,"speed_precision":"exact"}',
    }),
    false,
  );
  assert.equal(
    activityThroughputTps({
      output_tokens: 120,
      duration_ms: 2000,
      extra_metadata_json: '{"usage_complete":false}',
    }),
    null,
  );
  assert.equal(activityThroughputTps({ output_tokens: 0, duration_ms: 2000 }), null);
  assert.equal(activityThroughputTps({ output_tokens: 120, duration_ms: 0 }), null);
  assert.equal(activityThroughputTps({ output_tokens: null, duration_ms: 2000 }), null);
});

test('activityAccountTooltip formats relayed and direct dispatches 1:1 with overview topology ticker', () => {
  const relayedLog = log({
    host_account_email: 'alice.host@example.com',
    routed_account_email: 'bob.serving@example.com',
    extra_metadata_json: JSON.stringify({ decision_reason: 'Selected by earliest weekly reset priority' }),
  });
  const relayedTipZh = activityAccountTooltip(relayedLog, '重置优先', 'zh-CN');
  assert.equal(
    relayedTipZh,
    [
      '【代跑调度】',
      '宿主账号: alice.host@example.com',
      '承接账号: bob.serving@example.com',
      '调度策略: 重置优先',
      '选号原因: 按周额度刷新时间，分配给 bob.serving@example.com',
    ].join('\n'),
  );

  const relayedTipEn = activityAccountTooltip(relayedLog, 'Reset First', 'en-US');
  assert.equal(
    relayedTipEn,
    [
      '【Relayed Dispatch】',
      'Host Account: alice.host@example.com',
      'Serving Account: bob.serving@example.com',
      'Strategy: Reset First',
      'Reason: Assigned to bob.serving@example.com by weekly reset order',
    ].join('\n'),
  );

  const directLog = log({
    host_account_email: 'bob.serving@example.com',
    routed_account_email: 'bob.serving@example.com',
    extra_metadata_json: JSON.stringify({ decision_reason: 'Reused sticky session binding' }),
  });
  const directTipZh = activityAccountTooltip(directLog, '粘性会话', 'zh-CN');
  assert.equal(
    directTipZh,
    [
      '承接账号: bob.serving@example.com',
      '调度策略: 粘性会话',
      '选号原因: 沿用当前绑定的账号：bob.serving@example.com',
    ].join('\n'),
  );

  const privacyTip = activityAccountTooltip(
    relayedLog,
    '重置优先',
    'zh-CN',
    (email) => displayActivityEmail(email, true),
    true,
  );
  assert.match(privacyTip, /宿主账号: ali\*\*\*@example\.com/);
  assert.match(privacyTip, /承接账号: bob\*\*\*@example\.com/);
  assert.match(privacyTip, /选号原因: 按周额度刷新时间，分配给 bob\*\*\*@example\.com/);
});

test('activity details present review verdicts, checkpoints and generated titles in both languages', () => {
  const monitoringLog = log({
    compression_state: 'agent_monitoring',
    extra_metadata_json: JSON.stringify({
      purpose_subtype: 'agent_monitoring',
      is_second_review: true,
      pending_tool: 'run_command',
      pending_target: 'git status',
      step_number: 1,
      severity: 0,
    }),
  });

  const parsed = parseActivityPurposeDetail(monitoringLog);
  assert.equal(parsed?.pendingTool, 'run_command');
  assert.equal(parsed?.pendingTarget, 'git status');
  assert.equal(parsed?.isSecondReview, true);
  assert.equal(parsed?.stepNumber, 1);
  assert.equal(parsed?.severity, 0);

  for (const [language, dict] of [['zh-CN', ZH_DICT], ['en-US', EN_DICT]]) {
    const review = resolveActivityPurposeMeta(monitoringLog, '', language, dict);
    assert.equal(review.compressionText, dict.activityContextAgentReviewDesc);
    assert.equal(review.inspectTargetText, 'run_command (git status)');
    assert.match(review.purposeTriggerReason, language === 'en-US' ? /Step #1/ : /步 #1/);
    assert.equal(review.verdictText, `${dict.activityVerdictPassed} · ${dict.activityVerdictRisk} 0/10`);
  }

  const compressionLog = log({
    compression_state: 'compression_task',
    checkpoint_index: 3,
    extra_metadata_json: JSON.stringify({
      purpose_subtype: 'compression_task',
      parent_session_id: 'c0de0001-0000-4000-8000-000000000001',
    }),
  });
  for (const [language, dict] of [['zh-CN', ZH_DICT], ['en-US', EN_DICT]]) {
    const summary = resolveActivityPurposeMeta(compressionLog, '', language, dict);
    assert.equal(summary.compressionText, `${dict.activityContextCompressionTaskDesc} [#3]`);
    assert.equal(summary.purpose.parentSessionId, 'c0de0001-0000-4000-8000-000000000001');
  }

  const titleLog = log({
    compression_state: 'title_generation',
    extra_metadata_json: JSON.stringify({
      purpose_subtype: 'conversation_title',
      generated_title: '排查 gemini 3.5 调度',
    }),
  });
  for (const [language, dict] of [['zh-CN', ZH_DICT], ['en-US', EN_DICT]]) {
    const title = resolveActivityPurposeMeta(titleLog, '', language, dict);
    assert.equal(title.compressionText, dict.activityContextTitleGenDesc);
    assert.equal(title.purpose.generatedTitle, '排查 gemini 3.5 调度');
  }
});

test('endpointClassifier recognizes agent_monitoring, second review, and chapter_title', () => {
  const firstReview = {
    compression_state: 'agent_monitoring',
    extra_metadata_json: JSON.stringify({ is_second_review: false }),
  };
  assert.equal(resolveEndpointPhaseLabel(firstReview, 'zh-CN'), '安全审查');
  assert.equal(resolveEndpointPhaseLabel(firstReview, 'en-US'), 'Safety Review');

  const secondReview = {
    compression_state: 'agent_monitoring',
    extra_metadata_json: JSON.stringify({ is_second_review: true }),
  };
  assert.equal(resolveEndpointPhaseLabel(secondReview, 'zh-CN'), '安全复审');
  assert.equal(resolveEndpointPhaseLabel(secondReview, 'en-US'), 'Safety Re-review');

  const chapterTitle = {
    compression_state: 'chapter_title',
  };
  assert.equal(resolveEndpointPhaseLabel(chapterTitle, 'zh-CN'), '章节标题');
  assert.equal(resolveEndpointPhaseLabel(chapterTitle, 'en-US'), 'Chapter Title');

  const zhFilters = buildCompressionFilterLabels('zh-CN');
  assert.equal(zhFilters.agent_monitoring, '安全审查');
  assert.equal(zhFilters.chapter_title, '章节标题');
  assert.equal(zhFilters.title_generation, '生成标题');
  assert.equal(zhFilters.terminal_classifier, '终端检测');
  assert.equal(zhFilters.compression_task, '上下文压缩');

  const enFilters = buildCompressionFilterLabels('en-US');
  assert.equal(enFilters.agent_monitoring, 'Safety Review');
  assert.equal(enFilters.chapter_title, 'Chapter Title');
  assert.equal(enFilters.title_generation, 'Session Title');
  assert.equal(enFilters.terminal_classifier, 'Terminal Check');
  assert.equal(enFilters.compression_task, 'Context Compression');
});

test('activityCompressionMetrics extracts before and after tokens with reduction percentage', () => {
  // 1. 刚完成的压缩任务，且已回填压缩后大小
  const taskLog = log({
    compression_state: 'compression_task',
    checkpoint_index: 2,
    output_tokens: 5121,
    extra_metadata_json: JSON.stringify({
      purpose_subtype: 'compression',
      parent_session_id: 'c0de0001-0000-4000-8000-000000000001',
      compression_before_tokens: 259073,
      compression_after_tokens: 33833,
      compression_saved_tokens: 225240,
      compression_summary_tokens: 5121,
    }),
  });

  const taskMetrics = activityCompressionMetrics(taskLog, 'zh-CN');
  assert.equal(taskMetrics?.beforeTokens, 259073);
  assert.equal(taskMetrics?.afterTokens, 33833);
  assert.equal(taskMetrics?.reductionPercent, 87);
  assert.equal(taskMetrics?.summaryTokens, 5121);
  assert.equal(taskMetrics?.summaryLabel, '259.1k → 33.8k (-87%)');
  assert.match(taskMetrics?.tooltip || '', /压缩前: 259,073 tokens/);
  assert.match(taskMetrics?.tooltip || '', /压缩后: 33,833 tokens/);
  assert.match(taskMetrics?.tooltip || '', /释放上下文: 225,240 tokens \(压缩率 87%\)/);
  assert.match(taskMetrics?.tooltip || '', /摘要输出: 5,121 tokens/);

  for (const [language, dict] of [['zh-CN', ZH_DICT], ['en-US', EN_DICT]]) {
    const task = resolveActivityPurposeMeta(taskLog, '', language, dict);
    assert.equal(task.compressionText, `${dict.activityContextCompressionTaskDesc} [#2]`);
    assert.equal(task.purpose.parentSessionId.slice(0, 8), 'c0de0001');
    assert.equal(task.compressionMetrics.summaryLabel, '259.1k → 33.8k (-87%)');
  }

  // 2. 存量历史日志中只有自身上下文的 compression_task（尚未回填 after）
  const legacyTaskLog = log({
    compression_state: 'compression_task',
    checkpoint_index: 1,
    input_tokens: 15000,
    cache_read_tokens: 245000,
    output_tokens: 4200,
    extra_metadata_json: JSON.stringify({
      purpose_subtype: 'compression',
      parent_session_id: 'c0de0001-0000-4000-8000-000000000001',
    }),
  });
  const legacyMetrics = activityCompressionMetrics(legacyTaskLog, 'zh-CN');
  assert.equal(legacyMetrics?.beforeTokens, 260000);
  assert.equal(legacyMetrics?.afterTokens, null);
  assert.equal(legacyMetrics?.summaryLabel, '压缩前 260k · 摘要 4.2k');

  // 3. 紧接压缩任务之后的主对话请求（刚刚压缩过）
  const resumedTurnLog = log({
    compression_state: 'compressed',
    input_tokens: 33833,
    extra_metadata_json: JSON.stringify({
      compression_just_happened: true,
      compression_before_tokens: 259073,
      compression_after_tokens: 33833,
      compression_saved_tokens: 225240,
      compression_task_log_id: 'req_compress_1',
    }),
  });
  const resumedMetrics = activityCompressionMetrics(resumedTurnLog, 'zh-CN');
  assert.equal(resumedMetrics?.justHappened, true);
  assert.equal(resumedMetrics?.beforeTokens, 259073);
  assert.equal(resumedMetrics?.afterTokens, 33833);
  assert.equal(resumedMetrics?.summaryLabel, '259.1k → 33.8k (-87%)');
  for (const [language, dict] of [['zh-CN', ZH_DICT], ['en-US', EN_DICT]]) {
    const resumed = resolveActivityPurposeMeta(resumedTurnLog, '', language, dict);
    assert.equal(resumed.compressionText, dict.activityContextCompressedDesc);
    assert.equal(resumed.compressionMetrics.summaryLabel, '259.1k → 33.8k (-87%)');
  }
});

test('parseActivityPurposeDetail extracts stepNumber for session steps', () => {
  const item = log({
    extra_metadata_json: JSON.stringify({
      step_number: 768,
    }),
  });
  const detail = parseActivityPurposeDetail(item);
  assert.equal(detail?.stepNumber, 768);
});

test('activityCacheHitPercent computes prompt cache ratio correctly', () => {
  assert.equal(Math.round(activityCacheHitPercent({ input_tokens: 2300, cache_read_tokens: 278200, cache_write_tokens: 0 })), 99);
  assert.equal(activityCacheHitPercent({ input_tokens: 1000, cache_read_tokens: 0 }), 0);
  assert.equal(activityCacheHitPercent({ input_tokens: 0, cache_read_tokens: null }), null);
  assert.equal(activityCacheHitPercent({ input_tokens: null, cache_read_tokens: 100 }), null);
});

const baseDispatch = {
    id: 'req-1',
    timestamp: 1000,
    isPending: true,
    statusText: '模型思考',
    statusTone: 'pending',
    official: true,
    source: 'Antigravity IDE',
    isSubagent: false,
    isRelayed: false,
    requestedModel: 'gemini-3-flash',
    runtimeModel: 'gemini-3-flash',
    displayModel: 'gemini-3-flash',
    upstreamModel: '',
    responseModel: '',
    account: 'a@lab.test',
    hostAccount: 'a@lab.test',
    provider: '',
    strategyLabel: '粘性会话',
    reason: '',
    reasonDetail: '',
    durationMs: 500,
    contextTokens: null,
    inputTokens: null,
    outputTokens: null,
    cacheReadTokens: null,
    cacheWriteTokens: null,
    totalTokens: null,
    tokensPerSecond: null,
    firstTokenMs: null,
    cacheHitPercent: null,
    timeStr: '10:00:00',
    phase: 'STREAMING_BACK',
    actionKind: 'thinking',
};

test('child session rows in both sources inherit the parent workspace without exposing its path in privacy mode', () => {
  const rawLog = log({
    id: baseDispatch.id,
    session_id: 'parent::child',
    session_title: 'Sensitive session',
    extra_metadata_json: JSON.stringify({
      step_number: 3,
      compression_before_tokens: 10000,
      compression_after_tokens: 5000,
    }),
  });
  const workspace = { name: 'private-project', path: '/private/project' };
  for (const isPrivacyMode of [false, true]) {
    const options = {
      isPrivacyMode, language: 'en-US', modelConfig: null, officialCatalog: null,
      sessionWorkspaceMap: new Map([['parent', workspace]]),
    };
    const rows = [
      buildStreamRowFromActivityLog({ ...options, log: rawLog }),
      buildStreamRowFromTickerDispatch({ ...options, rawLog, dispatch: baseDispatch }),
    ];
    for (const row of rows) {
      assert.equal(row.parentSessionId, 'parent');
      assert.equal(row.sessionStep, 3);
      assert.match(row.compressionSummary, /\(-50%\)$/);
      assert.equal(row.workspacePath, isPrivacyMode ? undefined : workspace.path);
      if (isPrivacyMode) {
        assert.match(row.workspaceName, /\*\*\*/);
        assert.match(row.sessionTitle, /\*\*\*/);
      } else {
        assert.equal(row.workspaceName, workspace.name);
        assert.equal(row.sessionTitle, rawLog.session_title);
      }
    }
  }
});

test('in-flight activity rows and ticker dispatches keep unified real-time action labels', () => {
  assert.equal(
    buildStreamRowFromTickerDispatch({
      dispatch: baseDispatch,
      language: 'zh-CN',
      modelConfig: null,
      officialCatalog: null,
    }).phaseLabel,
    '模型思考',
  );
  assert.equal(
    buildStreamRowFromTickerDispatch({
      dispatch: { ...baseDispatch, actionKind: 'responding' },
      language: 'zh-CN',
      modelConfig: null,
      officialCatalog: null,
    }).phaseLabel,
    '生成回复',
  );
  assert.equal(
    buildStreamRowFromTickerDispatch({
      dispatch: { ...baseDispatch, actionKind: 'local_tool', actionLabel: '等待确认', toolCallName: 'run_command' },
      language: 'zh-CN',
      modelConfig: null,
      officialCatalog: null,
    }).phaseLabel,
    '等待确认',
  );
  assert.equal(
    buildStreamRowFromTickerDispatch({
      dispatch: { ...baseDispatch, actionKind: 'background_task', backgroundTaskCount: 2, actionTarget: 'CI build' },
      language: 'zh-CN',
      modelConfig: null,
      officialCatalog: null,
    }).phaseLabel,
    '2 后台任务',
  );
  assert.equal(
    buildStreamRowFromTickerDispatch({
      dispatch: { ...baseDispatch, actionKind: 'background_task', backgroundTaskCount: 1, actionTarget: 'CI build' },
      language: 'en-US',
      modelConfig: null,
      officialCatalog: null,
    }).phaseLabel,
    'Background Task',
  );
  assert.equal(
    buildStreamRowFromTickerDispatch({
      dispatch: { ...baseDispatch, isPending: false, phase: 'COMPLETED', actionKind: 'responding' },
      language: 'zh-CN',
      modelConfig: null,
      officialCatalog: null,
    }).phaseLabel,
    '会话回复',
  );

  const pendingLogRow = buildStreamRowFromActivityLog({
    log: log({ id: 'req-1', path: '/v1internal/x:streamGenerateContent', status_code: 0, timestamp: 1000, duration_ms: 0 }),
    language: 'zh-CN',
    isPrivacyMode: false,
    modelConfig: null,
    officialCatalog: null,
    activeSession: { phase: 'THINKING', actionKind: 'thinking' },
  });
  assert.equal(pendingLogRow.phaseLabel, '模型思考');

  const doneLogRow = buildStreamRowFromActivityLog({
    log: log({ id: 'req-1', path: '/v1internal/x:streamGenerateContent', status_code: 200, timestamp: 1000, duration_ms: 1200 }),
    language: 'zh-CN',
    isPrivacyMode: false,
    modelConfig: null,
    officialCatalog: null,
  });
  assert.equal(doneLogRow.phaseLabel, '会话回复');
});

test('groupActivityStreamRows merges concurrent session rows across interruptions and prefers the completed primary row', () => {
  const row = (id, patch = {}) => ({
    key: id,
    item: {
      id,
      statusCode: 200,
      statusTone: 'success',
      statusText: '200',
      mainTime: '12:00:00',
      phaseLabel: '会话回复',
      visualCategory: 'chat',
      retryCount: 0,
      displayModel: 'gemini-4-argon',
      upstreamModel: 'models/gemini-4-argon',
      clientKind: 'antigravity_app',
      clientLabel: 'Antigravity App',
      isOfficial: true,
      routedAccount: 'a@example.test',
      durationMs: 1200,
      sessionId: 'sess-1',
      isSubagent: false,
      ...patch,
    },
  });

  const groups = groupActivityStreamRows([
    row('0', { statusCode: 0, statusTone: 'pending', displayModel: 'group/auto', upstreamModel: undefined }),
    row('1'),
    row('2', { upstreamModel: 'gemini-4-argon' }),
    row('4', { sessionId: undefined }),
    row('3', { routedAccount: 'b@example.test', displayModel: 'claude-4.5', upstreamModel: undefined }),
    row('5', { sessionId: undefined }),
    row('6', { isSubagent: true }),
    row('7'),
  ]);

  assert.equal(groups.length, 3);
  assert.equal(groups[0].kind, 'session');
  assert.equal(groups[0].headerItem.id, '1');
  assert.equal(groups[0].headerItem.isSubagent, false);
  assert.equal(groups[0].entries.length, 6);
  assert.deepEqual(
    groups[0].entries.map(({ key, item }) => [key, item.routedAccount, item.displayModel]),
    [
      ['0', 'a@example.test', 'group/auto'],
      ['1', 'a@example.test', 'gemini-4-argon'],
      ['2', 'a@example.test', 'gemini-4-argon'],
      ['3', 'b@example.test', 'claude-4.5'],
      ['6', 'a@example.test', 'gemini-4-argon'],
      ['7', 'a@example.test', 'gemini-4-argon'],
    ],
  );
  assert.equal(groups[1].kind, 'standalone');
  assert.equal(groups[2].kind, 'standalone');
});

const initialActivityViewState = useActivityViewStore.getState();
afterEach(() => {
  useActivityViewStore.setState(initialActivityViewState, true);
});

test('ActivityClusterList compact mode hides intermediate routing while preserving table headers and core outputs', () => {
  const sampleItem = {
    id: 'row-compact-1',
    statusCode: 200,
    statusTone: 'success',
    statusText: '200',
    mainTime: '22:31:17',
    phaseLabel: '执行命令',
    visualCategory: 'command_exec',
    retryCount: 0,
    sessionId: 'sess-ui-1',
    sessionTitle: '重构日志列表',
    workspaceName: 'integration-sample-repo',
    displayModel: 'Gemini 4 Hydrogen (High)',
    upstreamModel: 'MODEL_PLACEHOLDER_M18',
    clientKind: 'antigravity_app',
    clientLabel: 'Antigravity App',
    isOfficial: true,
    routingStrategy: 'STICKY_SESSION',
    strategyLabel: '粘性会话',
    isRelayed: true,
    hostAccount: 'host.origin@example.test',
    routedAccount: 'actual.worker@example.test',
    durationMs: 6530,
    firstTokenMs: 5850,
    inputTokens: 2300,
    outputTokens: 10400,
    cacheHitPct: 97,
    cacheReadTokens: 77600,
    contextTokens: 79900,
    tokensPerSecond: 152,
    costLabel: '≈$0.011',
  };
  const entries = [{ key: sampleItem.id, item: sampleItem, clickable: true }];

  const detailedHtml = renderToStaticMarkup(
    React.createElement(ActivityClusterList, {
      entries,
      language: 'zh-CN',
      mode: 'cluster',
      density: 'detailed',
    }),
  );
  assert.match(detailedHtml, /Gemini 4 Hydrogen \(High\)/);
  assert.doesNotMatch(detailedHtml, /MODEL_PLACEHOLDER/);
  assert.match(detailedHtml, /粘性会话/);
  assert.match(detailedHtml, /host\.origin@example\.test/);
  assert.match(detailedHtml, /actual\.worker@example\.test/);
  assert.match(detailedHtml, /5\.85s/);
  assert.match(detailedHtml, /≈\$0\.011/);

  const compactClusterHtml = renderToStaticMarkup(
    React.createElement(ActivityClusterList, {
      entries,
      language: 'zh-CN',
      mode: 'cluster',
      density: 'compact',
    }),
  );
  assert.match(compactClusterHtml, /dispatch-table-row/);
  assert.match(compactClusterHtml, /实际模型/);
  assert.match(compactClusterHtml, /实际账号/);
  assert.match(compactClusterHtml, /首字/);
  assert.match(compactClusterHtml, />缓存</);
  assert.match(compactClusterHtml, /97%/);
  assert.match(compactClusterHtml, /5\.85s/);
  assert.match(compactClusterHtml, /Gemini 4 Hydrogen \(High\)/);
  assert.match(compactClusterHtml, /actual\.worker@example\.test/);
  assert.doesNotMatch(compactClusterHtml, /MODEL_PLACEHOLDER/);
  assert.doesNotMatch(compactClusterHtml, /粘性会话/);
  assert.doesNotMatch(compactClusterHtml, /host\.origin@example\.test/);
  assert.doesNotMatch(compactClusterHtml, /≈\$0\.011/);

  const datedTimelineHtml = renderToStaticMarkup(
    React.createElement(ActivityClusterList, {
      entries: [
        {
          key: 'dated-1',
          item: {
            ...sampleItem,
            id: 'dated-1',
            mainTime: '2026-11-14 23:37:26',
          },
        },
      ],
      language: 'zh-CN',
      mode: 'timeline',
      density: 'compact',
    }),
  );
  assert.match(datedTimelineHtml, /11-14 23:37:26/);
  assert.match(datedTimelineHtml, /所属会话/);
  assert.match(datedTimelineHtml, /重构日志列表/);
  assert.match(datedTimelineHtml, /97%/);
  assert.doesNotMatch(datedTimelineHtml, /粘性会话/);

  const zeroCacheEntries = [
    {
      key: 'zero-cache',
      item: { ...sampleItem, id: 'zero-cache', cacheHitPct: 0, cacheReadTokens: 0 },
    },
  ];
  const nullCacheEntries = [
    {
      key: 'null-cache',
      item: { ...sampleItem, id: 'null-cache', cacheHitPct: null, cacheReadTokens: null },
    },
  ];
  const compactZeroHtml = renderToStaticMarkup(
    React.createElement(ActivityClusterList, { entries: zeroCacheEntries, language: 'zh-CN', mode: 'timeline', density: 'compact' }),
  );
  const detailedZeroHtml = renderToStaticMarkup(
    React.createElement(ActivityClusterList, { entries: zeroCacheEntries, language: 'zh-CN', mode: 'timeline', density: 'detailed' }),
  );
  const compactNullHtml = renderToStaticMarkup(
    React.createElement(ActivityClusterList, { entries: nullCacheEntries, language: 'zh-CN', mode: 'timeline', density: 'compact' }),
  );
  const detailedNullHtml = renderToStaticMarkup(
    React.createElement(ActivityClusterList, { entries: nullCacheEntries, language: 'zh-CN', mode: 'timeline', density: 'detailed' }),
  );
  assert.match(compactZeroHtml, />0%</);
  assert.match(detailedZeroHtml, />0%</);
  assert.doesNotMatch(compactNullHtml, />0%</);
  assert.doesNotMatch(detailedNullHtml, />0%</);
});

test('useActivityViewStore defaults to compact mode and switches density independently of list modes', () => {
  const store = useActivityViewStore.getState();
  assert.equal(store.density, 'compact');
  store.setDensity('detailed');
  store.setActivityListMode('timeline');
  assert.equal(useActivityViewStore.getState().density, 'detailed');
  assert.equal(useActivityViewStore.getState().activityListMode, 'timeline');
  assert.equal(useActivityViewStore.getState().overviewListMode, 'cluster');
});

test('ActivityMasterHeader consolidates view controls into a single menu, disables zero errors, and surfaces non-first-page auto-scroll state', () => {
  const emptyFilter = {
    clients: [],
    endpoints: [],
    routes: [],
    statuses: [],
    compressionStates: [],
    models: [],
    sessions: [],
    onlyAiChat: false,
  };
  const renderHeader = (patch = {}) =>
    renderToStaticMarkup(
      React.createElement(ActivityMasterHeader, {
        timeRange: 'today',
        customRange: null,
        onTimeRangeChange: () => {},
        searchTerm: '',
        onSearchTermChange: () => {},
        filter: emptyFilter,
        onOpenFilterDialog: () => {},
        autoScroll: true,
        canAutoScroll: true,
        isFirstPage: true,
        onToggleAutoScroll: () => {},
        stats: { total_count: 109, failed_count: 0 },
        setFilter: () => {},
        density: 'compact',
        onDensityChange: () => {},
        listMode: 'cluster',
        onListModeChange: () => {},
        s: { ...ZH_ACTIVITY, usagePresetToday: '今天', usagePreset1Day: '1 天', usagePreset7Days: '7 天', usagePreset14Days: '14 天', usagePreset30Days: '30 天', usageTimeRangeCustom: '日期选择', usageSupportDateAndTime: '自定义' },
        ...patch,
      }),
    );

  const defaultHtml = renderHeader();
  assert.match(defaultHtml, /aria-haspopup="menu"/);
  assert.match(defaultHtml, /视图：.*精简 · 按会话/);
  assert.match(defaultHtml, /disabled=""[^>]*title="当前筛选范围暂无异常记录"|title="当前筛选范围暂无异常记录"[^>]*disabled=""/);
  assert.match(defaultHtml, />筛选</);
  assert.match(defaultHtml, /aria-pressed="true"/);
  assert.doesNotMatch(defaultHtml, /开启隐私模式|清空日志/);

  const page2Html = renderHeader({ isFirstPage: false });
  assert.match(page2Html, /回第 1 页跟随/);
  assert.match(page2Html, /aria-pressed="false"/);

  const pausedHtml = renderHeader({ autoScroll: false });
  assert.match(pausedHtml, /已暂停滚动/);
});

test('compact layout adapts action width by content tier, scales for wide viewports, and includes full title in hover tooltip', () => {
  const compactTierLayout = resolveCompactGridLayout(false, false, 'compact');
  assert.equal(compactTierLayout.gridStyle['--act-sm'], '102px');
  assert.equal(compactTierLayout.gridStyle['--act-md'], '108px');
  assert.match(compactTierLayout.gridClass, /var\(--act-sm\)/);
  assert.match(compactTierLayout.gridClass, /@\[1340px\]:grid-cols-/);
  assert.match(compactTierLayout.gridClass, /@\[1560px\]:grid-cols-/);

  const statusTierLayout = resolveCompactGridLayout(false, false, 'status');
  assert.equal(statusTierLayout.gridStyle['--act-sm'], '120px');
  assert.equal(statusTierLayout.gridStyle['--act-md'], '128px');

  assert.equal(
    resolveCompactActionTier([
      { statusCode: 200, statusTone: 'success', retryCount: 0, isSubagent: false },
      { statusCode: 0, statusTone: 'pending', retryCount: 0, isSubagent: false },
    ], true),
    'compact',
  );
  assert.equal(
    resolveCompactActionTier([
      { statusCode: 499, statusTone: 'error', retryCount: 0, isSubagent: false },
    ], false),
    'status',
  );
  assert.equal(
    resolveCompactActionTier([
      { statusCode: 200, statusTone: 'success', retryCount: 0, isSubagent: true },
    ], true),
    'subagent',
  );

  const tooltip = buildSessionCopyTooltip(
    'sess-abcdef123456',
    'zh-CN',
    false,
    false,
    '为宿主注入上下文，实时显示当前模型和调度明细',
    'integration-sample-repo',
  );
  assert.match(tooltip, /^为宿主注入上下文，实时显示当前模型和调度明细\n项目: integration-sample-repo\n点击复制会话 ID\nID: sess-abcdef123456$/);

  assert.equal(
    buildSessionCopyTooltip('sess-abcdef123456', 'zh-CN', true, false, '为宿主注入上下文'),
    '已复制',
  );
});

test('Option B: subagents with distinct child IDs merge into parent card and display row-level subagent badges', () => {
  const sessionTitleMap = new Map([['parent-sess-1', '项目可维护性重构与优化']]);
  const sessionWorkspaceMap = new Map([
    ['parent-sess-1', { name: 'integration-sample-repo', path: '/repo/integration-sample-repo' }],
  ]);

  const parentRow = buildStreamRowFromActivityLog({
    log: log({
      id: 'parent-1',
      status_code: 200,
      duration_ms: 4200,
      session_id: 'parent-sess-1',
      session_title: '项目可维护性重构与优化',
      is_subagent: false,
      client_source: 'Antigravity App',
      model_id: 'gemini-4-flash',
      routed_account_email: 'worker@example.test',
    }),
    language: 'zh-CN',
    isPrivacyMode: false,
    modelConfig: null,
    officialCatalog: null,
    sessionTitleMap,
    sessionWorkspaceMap,
  });

  const sub1Row = buildStreamRowFromActivityLog({
    log: log({
      id: 'sub-1',
      status_code: 0,
      duration_ms: 0,
      session_id: 'child-conv-aaa',
      is_subagent: true,
      client_source: 'Antigravity App',
      model_id: 'gemini-4-flash',
      routed_account_email: 'worker@example.test',
      extra_metadata_json: JSON.stringify({
        parent_session_id: 'parent-sess-1',
        subagent_task: '审查聚类逻辑与边界条件',
      }),
    }),
    language: 'zh-CN',
    isPrivacyMode: false,
    modelConfig: null,
    officialCatalog: null,
    sessionTitleMap,
    sessionWorkspaceMap,
  });

  const sub2Row = buildStreamRowFromActivityLog({
    log: log({
      id: 'sub-2',
      status_code: 200,
      duration_ms: 1900,
      session_id: 'parent-sess-1::child-compound',
      is_subagent: true,
      client_source: 'Antigravity App',
      model_id: 'gemini-4-flash',
      routed_account_email: 'worker@example.test',
    }),
    language: 'zh-CN',
    isPrivacyMode: false,
    modelConfig: null,
    officialCatalog: null,
    sessionTitleMap,
    sessionWorkspaceMap,
  });

  // sub1Row 即使没有直接传 session_title/workspace，也能通过 parentSessionId 继承父会话元数据
  assert.equal(sub1Row.parentSessionId, 'parent-sess-1');
  assert.equal(sub1Row.sessionTitle, '项目可维护性重构与优化');
  assert.equal(sub1Row.workspaceName, 'integration-sample-repo');
  assert.equal(sub2Row.parentSessionId, 'parent-sess-1');

  // 即使 sub-2 在前、parent 在后，三者仍并入同一组，且 group.headerItem 保持为主会话
  const entries = [
    { key: sub1Row.id, item: sub1Row },
    { key: sub2Row.id, item: sub2Row },
    { key: parentRow.id, item: parentRow },
  ];
  const groups = groupActivityStreamRows(entries, 'cluster');
  assert.equal(groups.length, 1);
  assert.equal(groups[0].entries.length, 3);
  assert.equal(groups[0].headerItem.id, 'parent-1');
  assert.equal(groups[0].headerItem.isSubagent, false);

  const detailedHtml = renderToStaticMarkup(
    React.createElement(ActivityClusterList, {
      entries,
      language: 'zh-CN',
      mode: 'cluster',
      density: 'detailed',
    }),
  );
  // 卡片 Header 不应误贴子代理，只在两条子代理行展示 [子代理]
  const [headerPart, bodyPart] = detailedHtml.split('</header>');
  assert.doesNotMatch(headerPart, /子代理/);
  assert.match(headerPart, /integration-sample-repo/);
  assert.match(headerPart, /3 条/);
  assert.equal(bodyPart.match(/>子代理</g)?.length, 2);

  // 精简模式下含子代理聚落卡片自动启用 156px / 166px 动作列档位且附带 1280px+ / 1520px+ 大窗自适应，仍完整保留行级 [子代理] 徽章
  const compactLayout = resolveCompactGridLayout(true, false, 'subagent');
  assert.equal(compactLayout.gridStyle['--act-sm'], '156px');
  assert.equal(compactLayout.gridStyle['--act-md'], '166px');
  assert.match(compactLayout.gridClass, /@\[1280px\]:grid-cols-/);
  assert.match(compactLayout.gridClass, /@\[1520px\]:grid-cols-/);
  const compactHtml = renderToStaticMarkup(
    React.createElement(ActivityClusterList, {
      entries,
      language: 'zh-CN',
      mode: 'cluster',
      density: 'compact',
    }),
  );
  const [, compactBody] = compactHtml.split('</header>');
  assert.equal(compactBody.match(/>子代理</g)?.length, 2);
  assert.doesNotMatch(compactBody, /studio-dot-ripple/);
  assert.doesNotMatch(bodyPart, /studio-dot-ripple/);
  assert.equal(compactBody.match(/role="status"/g)?.length, 1);
  assert.equal(bodyPart.match(/role="status"/g)?.length, 1);
  for (const density of ['compact', 'detailed']) {
    const timeline = renderToStaticMarkup(React.createElement(ActivityClusterList, {
      entries, language: 'zh-CN', mode: 'timeline', density,
    }));
    assert.equal(timeline.match(/studio-dot-ripple/g)?.length, 1);
    assert.equal(timeline.match(/role="status"/g)?.length, 1);
  }
  assert.match(compactBody, /aria-label="请求中"/);
  assert.doesNotMatch(compactBody, />请求中</);
});

test('flicker-free refresh: stable cluster group key + useSmoothListMotion prevents whole-table replay', () => {
  const mk = (id, ts) => ({
    key: id,
    item: {
      id,
      statusCode: 200,
      statusTone: 'success',
      statusText: '200',
      mainTime: '17:47:00',
      phaseLabel: '查看文件',
      visualCategory: 'file_read',
      retryCount: 0,
      displayModel: 'gemini-4-hydrogen',
      clientKind: 'antigravity_app',
      clientLabel: 'Antigravity App',
      isOfficial: true,
      routedAccount: 'worker@example.test',
      durationMs: 900,
      sessionId: 'sess-stable',
      timestamp: ts,
    },
  });

  // 顶部插入新条后，同一会话聚落 group.key 必须保持恒定，避免卡片卸载重建与状态丢失
  const before = groupActivityStreamRows([mk('a', 100)], 'cluster');
  const after = groupActivityStreamRows([mk('b', 200), mk('a', 100)], 'cluster');
  assert.equal(before[0].key, after[0].key);

  const html = renderToStaticMarkup(
    React.createElement(ActivityClusterList, {
      entries: [mk('b', 200), mk('a', 100)],
      language: 'zh-CN',
      mode: 'timeline',
      density: 'compact',
    }),
  );
  assert.match(html, /data-motion-key="b"/);
  assert.match(html, /data-motion-key="a"/);

  // 1) 首次挂载已有缓存数据直接稳态呈现，不闪烁
  const cachedTracker = createListMotionTracker('all:compact');
  assert.deepEqual(
    resolveListMotionStep(cachedTracker, { itemKeys: ['2', '1'], viewKey: 'all:compact', isLoading: false }),
    { kind: 'none' },
  );
  // 2) 同视图实时顶部新增 1 条：仅入场新行 '3'，已有行不重播
  assert.deepEqual(
    resolveListMotionStep(cachedTracker, { itemKeys: ['3', '2', '1'], viewKey: 'all:compact', isLoading: false }),
    { kind: 'enter-new', keys: ['3'] },
  );
  // 3) 已有条目就地更新 / 轮询无新增：完全静止不闪
  assert.deepEqual(
    resolveListMotionStep(cachedTracker, { itemKeys: ['3', '2', '1'], viewKey: 'all:compact', isLoading: false }),
    { kind: 'none' },
  );
  // 4) 异步视图切换：查询中保持静止，结果到达后只淡入一次
  assert.deepEqual(
    resolveListMotionStep(cachedTracker, { itemKeys: ['3', '2', '1'], viewKey: '7d:compact', isLoading: true }),
    { kind: 'none' },
  );
  assert.deepEqual(
    resolveListMotionStep(cachedTracker, { itemKeys: ['9', '8'], viewKey: '7d:compact', isLoading: false }),
    { kind: 'container-fade', fromOpacity: 0.78, duration: 0.16 },
  );
  // 5) 初次加载由空骨架屏转数据时柔和过渡
  const loadingTracker = createListMotionTracker('today:cluster');
  assert.deepEqual(
    resolveListMotionStep(loadingTracker, { itemKeys: [], viewKey: 'today:cluster', isLoading: true }),
    { kind: 'none' },
  );
  assert.deepEqual(
    resolveListMotionStep(loadingTracker, { itemKeys: ['10', '9'], viewKey: 'today:cluster', isLoading: false }),
    { kind: 'container-fade', fromOpacity: 0.68, duration: 0.18 },
  );
});

test('expanded or collapsed cluster card preserves its exact state when new logs arrive or across remounts', () => {
  const mkEntry = (idx) => ({
    key: `req-${idx}`,
    item: {
      id: `req-${idx}`,
      statusCode: idx === 12 ? 0 : 200,
      statusTone: idx === 12 ? 'pending' : 'success',
      statusText: idx === 12 ? '请求中' : '200',
      mainTime: `17:51:${String(idx).padStart(2, '0')}`,
      phaseLabel: '执行命令',
      visualCategory: 'command_exec',
      retryCount: 0,
      displayModel: 'gemini-4-hydrogen',
      clientKind: 'antigravity_app',
      clientLabel: 'Antigravity App',
      isOfficial: true,
      routedAccount: 'worker@example.test',
      durationMs: 1200,
      sessionId: 'sess-keep-state',
      sessionTitle: '重构日志列表',
    },
  });

  const initial11 = Array.from({ length: 11 }, (_, i) => mkEntry(11 - i));
  const [group] = groupActivityStreamRows(initial11, 'cluster');
  const overviewKey = `overview:${group.key}`;

  // 默认超过 5 条处于收起状态（展示前 5 条与「展开其余 6 条」）
  const defaultHtml = renderToStaticMarkup(
    React.createElement(ActivityClusterList, {
      entries: initial11,
      language: 'zh-CN',
      mode: 'cluster',
      density: 'compact',
      embedded: true,
    }),
  );
  assert.equal(defaultHtml.match(/data-motion-key=/g)?.length, 5);
  assert.match(defaultHtml, /展开其余 6 条/);

  // 模拟用户展开该卡片（client 侧更新 store getState，SSR 测试同步投影到 getInitialState），之后顶部新来第 12 条在途日志
  useActivityViewStore.getState().toggleClusterExpanded(overviewKey);
  assert.equal(useActivityViewStore.getState().expandedClusterKeys[overviewKey], true);

  const serverSnapshot = useActivityViewStore.getInitialState();
  const prevExpanded = serverSnapshot.expandedClusterKeys;
  const prevCollapsed = serverSnapshot.collapsedClusterKeys;
  try {
    serverSnapshot.expandedClusterKeys = useActivityViewStore.getState().expandedClusterKeys;
    const with12th = [mkEntry(12), ...initial11];
    const [nextGroup] = groupActivityStreamRows(with12th, 'cluster');
    assert.equal(nextGroup.key, group.key);

    const expandedAfterIncomingHtml = renderToStaticMarkup(
      React.createElement(ActivityClusterList, {
        entries: with12th,
        language: 'zh-CN',
        mode: 'cluster',
        density: 'compact',
        embedded: true,
      }),
    );
    // 来新日志后仍保持全量展开（12 条全部保留，不自动切回 5 条折叠态）
    assert.equal(expandedAfterIncomingHtml.match(/data-motion-key=/g)?.length, 12);
    assert.match(expandedAfterIncomingHtml, /收起（仅显示最近 5 条）/);
    assert.doesNotMatch(expandedAfterIncomingHtml, /展开其余/);

    // 独立于「调用日志页」作用域；且整卡被手动折叠后，新来日志也不会意外弹开
    useActivityViewStore.getState().toggleClusterCollapsed(overviewKey);
    assert.equal(useActivityViewStore.getState().collapsedClusterKeys[overviewKey], true);
    serverSnapshot.collapsedClusterKeys = useActivityViewStore.getState().collapsedClusterKeys;

    const collapsedAfterIncomingHtml = renderToStaticMarkup(
      React.createElement(ActivityClusterList, {
        entries: [mkEntry(13), ...with12th],
        language: 'zh-CN',
        mode: 'cluster',
        density: 'compact',
        embedded: true,
      }),
    );
    assert.equal(collapsedAfterIncomingHtml.match(/data-motion-key=/g) ?? null, null);
    assert.match(collapsedAfterIncomingHtml, /13 条/);

    // activity 作用域彼此隔离，依然默认按自己的展开态展示
    const activityHtml = renderToStaticMarkup(
      React.createElement(ActivityClusterList, {
        entries: with12th,
        language: 'zh-CN',
        mode: 'cluster',
        density: 'compact',
        embedded: false,
      }),
    );
    assert.equal(activityHtml.match(/data-motion-key=/g)?.length, 5);
  } finally {
    serverSnapshot.expandedClusterKeys = prevExpanded;
    serverSnapshot.collapsedClusterKeys = prevCollapsed;
  }
});

test('redundant cancelled/verbose status tag is omitted when error banner already explains the failure, keeping numeric codes like 502', () => {
  const cancelledRow = buildStreamRowFromActivityLog({
    log: log({
      id: 'cancel-with-msg',
      path: '/v1internal/x:streamGenerateContent',
      status_code: 499,
      duration_ms: 1230,
      error_source: 'REQUEST_CANCELLED',
      error_message: '客户端取消了请求',
      session_id: 'sess-cancel',
      session_title: 'Token 上报',
      client_source: 'Antigravity App',
      model_id: 'gemini-3.8-flash-high',
      routed_account_email: 'worker@example.test',
    }),
    language: 'zh-CN',
    isPrivacyMode: false,
    modelConfig: null,
    officialCatalog: null,
  });

  const error502Row = buildStreamRowFromActivityLog({
    log: log({
      id: 'err-502',
      path: '/v1internal/x:streamGenerateContent',
      status_code: 502,
      duration_ms: 1660,
      error_source: 'UPSTREAM_HTTP',
      error_message: '上游返回状态码: 502',
      session_id: 'sess-502',
      session_title: 'Review Session Context',
      client_source: 'VS Code',
      model_id: 'deepseek-4.1-flash',
    }),
    language: 'zh-CN',
    isPrivacyMode: false,
    modelConfig: null,
    officialCatalog: null,
  });

  assert.equal(resolveCompactActionTier([cancelledRow], true), 'compact');
  assert.equal(resolveCompactActionTier([error502Row], true), 'status');

  const html = renderToStaticMarkup(
    React.createElement(ActivityClusterList, {
      entries: [
        { key: cancelledRow.id, item: cancelledRow },
        { key: error502Row.id, item: error502Row },
      ],
      language: 'zh-CN',
      mode: 'cluster',
      density: 'compact',
    }),
  );
  assert.doesNotMatch(html, />请求已取消</);
  assert.match(html, /客户端取消了请求/);
  assert.match(html, />会话回复</);
  assert.match(html, />502</);
  assert.match(html, /上游返回状态码: 502/);
  // 取消横幅使用中性灰令牌，真实错误横幅保留错误红令牌
  assert.match(html, /border-\[var\(--studio-badge-neutral-border\)\][^>]*>客户端取消了请求</);
  assert.match(html, /border-\[var\(--studio-badge-error-border\)\][^>]*>上游返回状态码: 502</);

  // IDE Tab 补全被 499 防抖取消：展示真实模型名与「Tab 补全」动作，且中枢链路与日志页一致使用中性样式
  const tabCancelLog = log({
    id: 'tab-cancel-499',
    timestamp: Date.now(),
    path: '/v1internal:streamGenerateContent',
    status_code: 499,
    duration_ms: 189,
    error_source: 'REQUEST_CANCELLED',
    error_message: '客户端取消了请求',
    client_source: 'Antigravity IDE',
    model_id: 'tab_flash_lite_preview',
    is_official_passthrough: true,
    routed_account_email: 'worker@example.test',
  });
  const [tabDispatch] = buildTickerAttributions([], [tabCancelLog], 'zh-CN', false, null);
  const tabTickerRow = buildStreamRowFromTickerDispatch({
    dispatch: tabDispatch,
    rawLog: tabCancelLog,
    language: 'zh-CN',
    modelConfig: null,
    officialCatalog: null,
  });
  assert.equal(tabTickerRow.displayModel, 'tab_flash_lite_preview');
  assert.equal(tabTickerRow.phaseLabel, 'Tab 补全');
  assert.equal(tabTickerRow.visualCategory, 'code_edit');
  assert.equal(tabTickerRow.statusTone, 'cancelled');
  assert.equal(resolveEndpointPhaseLabel(tabCancelLog, 'en-US'), 'Tab Autocomplete');

  const tabHtml = renderToStaticMarkup(
    React.createElement(ActivityClusterList, {
      entries: [{ key: tabTickerRow.id, item: tabTickerRow }],
      language: 'zh-CN',
      mode: 'flat',
      density: 'compact',
    }),
  );
  assert.match(tabHtml, /tab_flash_lite_preview/);
  assert.doesNotMatch(tabHtml, /未知模型/);
  assert.match(tabHtml, />Tab 补全</);
  assert.doesNotMatch(tabHtml, />499</);
  assert.match(tabHtml, /border-\[var\(--studio-badge-neutral-border\)\][^>]*>客户端取消了请求</);
  assert.doesNotMatch(tabHtml, /--studio-badge-error-border/);

  // 若历史旧数据缺失 error_message，仍兜底展示请求已取消标签不丢失提示
  const cancelledNoMsgRow = buildStreamRowFromActivityLog({
    log: log({
      id: 'cancel-no-msg',
      path: '/v1internal/x:streamGenerateContent',
      status_code: 499,
      error_source: 'REQUEST_CANCELLED',
      error_message: null,
      session_id: 'sess-cancel-fallback',
    }),
    language: 'zh-CN',
    isPrivacyMode: false,
    modelConfig: null,
    officialCatalog: null,
  });
  const fallbackHtml = renderToStaticMarkup(
    React.createElement(ActivityClusterList, {
      entries: [{ key: cancelledNoMsgRow.id, item: cancelledNoMsgRow }],
      language: 'zh-CN',
      mode: 'cluster',
      density: 'compact',
    }),
  );
  assert.match(fallbackHtml, />请求已取消</);
});

test('compact table adapts column header, width tier, BYOK marker, and secondary response model across official, BYOK, and mixed traffic', () => {
  const mkItem = (id, patch) => ({
    id,
    statusCode: 200,
    statusTone: 'success',
    statusText: '200',
    mainTime: '14:55:39',
    phaseLabel: '执行命令',
    visualCategory: 'command',
    retryCount: 0,
    displayModel: 'GPT-6.2-Astra (MAX)',
    modelRoute: { requested: 'GPT-6.2-Astra (MAX)', upstream: 'gpt-6.2-astra', response: 'codex/gpt-6.2-astra' },
    clientKind: 'antigravity_app',
    clientLabel: 'Antigravity App',
    isOfficial: false,
    providerName: 'Magpie',
    durationMs: 6530,
    sessionId: 'sess-adaptive',
    timestamp: 1000,
    ...patch,
  });

  const byok1 = mkItem('b1', { timestamp: 2000 });
  const byok2 = mkItem('b2', { timestamp: 1000 });
  const officialLong = mkItem('o1', {
    isOfficial: true,
    providerName: undefined,
    routedAccount: 'long.account.demo@lab.test',
    routedAccountRaw: 'long.account.demo@lab.test',
    displayModel: 'Gemini 4 Neon (X-High)',
    modelRoute: { requested: 'Gemini 4 Neon (X-High)', upstream: 'gemini-4-neon', response: 'gemini-4-neon' },
    timestamp: 3000,
  });
  const officialMasked = mkItem('o2', {
    isOfficial: true,
    providerName: undefined,
    routedAccount: 'lon***@lab.test',
    routedAccountRaw: 'long.account.demo@lab.test',
    displayModel: 'Gemini 4 Neon (X-High)',
    timestamp: 2500,
  });

  assert.deepEqual(resolveCompactRouteLayout([byok1, byok2]), { profile: 'byok', accountTier: 'narrow' });
  assert.deepEqual(resolveCompactRouteLayout([officialMasked]), { profile: 'official', accountTier: 'medium' });
  assert.deepEqual(resolveCompactRouteLayout([officialLong]), { profile: 'official', accountTier: 'wide' });
  assert.deepEqual(resolveCompactRouteLayout([byok1, officialLong]), { profile: 'mixed', accountTier: 'wide' });

  const narrowGrid = resolveCompactGridLayout(true, false, 'subagent', 'narrow');
  assert.equal(narrowGrid.gridStyle['--mdl-md'], 'minmax(164px,1fr)');
  assert.equal(narrowGrid.gridStyle['--acc-md'], 'minmax(84px,118px)');

  const byokHtml = renderToStaticMarkup(
    React.createElement(ActivityClusterList, {
      entries: [{ key: 'b1', item: byok1 }, { key: 'b2', item: byok2 }],
      language: 'zh-CN',
      mode: 'cluster',
      density: 'compact',
    }),
  );
  assert.match(byokHtml, />服务商</);
  assert.doesNotMatch(byokHtml, />实际账号</);
  assert.doesNotMatch(byokHtml, />BYOK</);
  assert.match(byokHtml, /codex\/gpt-6\.2-astra/);
  assert.match(byokHtml, /@\[256px\]\/model:inline-flex/);
  assert.doesNotMatch(
    renderToStaticMarkup(
      React.createElement(ActivityClusterList, {
        entries: [{
          key: 'equiv',
          item: mkItem('equiv', {
            isOfficial: true,
            providerName: undefined,
            routedAccount: 'lon***@lab.test',
            displayModel: 'Gemini 4 Neon (X-High)',
            modelRoute: { requested: 'Gemini 4 Neon (X-High)', upstream: 'gemini-4-neon-xhigh', response: 'gemini-4-neon-xhigh' },
          }),
        }],
        language: 'zh-CN',
        mode: 'cluster',
        density: 'compact',
      }),
    ),
    /→/,
  );

  const mixedHtml = renderToStaticMarkup(
    React.createElement(ActivityClusterList, {
      entries: [{ key: 'o1', item: officialLong }, { key: 'b1', item: byok1 }],
      language: 'zh-CN',
      mode: 'cluster',
      density: 'compact',
    }),
  );
  assert.match(mixedHtml, />账号 \/ 服务商</);
  assert.match(mixedHtml, />BYOK</);
  assert.match(mixedHtml, /long\.account\.demo@lab\.test/);
  assert.match(mixedHtml, /Magpie/);

  const officialHtml = renderToStaticMarkup(
    React.createElement(ActivityClusterList, {
      entries: [{ key: 'o1', item: officialLong }, { key: 'o2', item: officialMasked }],
      language: 'zh-CN',
      mode: 'cluster',
      density: 'compact',
    }),
  );
  assert.match(officialHtml, />实际账号</);
  assert.doesNotMatch(officialHtml, />BYOK</);
});

test('sanitized activity diagnostics strips secrets and preserves safe protocol/cache/prefix metadata', () => {
  const dirtyLog = log({
    id: 'req-secret-1',
    timestamp: 1_700_000_000_000,
    method: 'POST',
    path: '/v1beta/models/custom-secret-slot:streamGenerateContent?key=AIzaSySecretKey123456789012345',
    status_code: 502,
    duration_ms: 1234,
    first_token_ms: 320,
    tokens_per_second: 42.567,
    speed_metrics_version: 5,
    client_source: 'ide',
    session_id: 'private-session-uuid-123',
    provider_name: 'CorpInternalProxy.local',
    host_account_email: 'host@private.corp',
    routed_account_email: 'routed@private.corp',
    routed_account_id: 'acc-secret-id',
    tool_call_name: 'secret_tool',
    input_tokens: 120,
    output_tokens: 2,
    cache_read_tokens: 80,
    total_tokens: 202,
    retry_count: 1,
    error_source: 'UPSTREAM_RESPONSE',
    error_message:
      'Bearer tok_secret_abc failed for alice@example.com at https://relay.internal/v1/chat?api_key=sk-proj-1234567890abcdef and /Users/alice/secret.env',
    model_identity_json: JSON.stringify({
      requested_model_id: 'gpt-5.4-fast',
      provider_model_id: 'gpt-5.4',
      response_model_id: 'gpt-5.4-2026',
      requested_service_tier: 'priority',
      response_service_tier: 'priority',
      reasoning_profile: { level: 'high' },
      generations: [
        { input: 20, output: 1, cache_read: 80, cache_write: 0, reasoning: 0, cache_reported: true, reported: true, complete: true },
        { input: 100, output: 1, cache_read: 0, cache_write: 0, reasoning: 0, cache_reported: false, reported: true, complete: true },
      ],
    }),
    extra_metadata_json: JSON.stringify({
      response_id: 'resp_safe_01',
      usage_complete: true,
      failure_kind: 'upstream_5xx',
      tool_calls: [{ name: 'secret_tool', target: '/Users/alice/private.txt' }],
      byok_diagnostics: {
        post_attempts: 2,
        generations: 2,
        usage_reports: 2,
        retry_reasons: ['tool_correction'],
        prefix: {
          tool_declarations_changed: false,
          tool_permissions_changed: true,
          tools_changed: true,
          matched: 1,
          compared: 1,
        },
      },
    }),
  });

  const text = buildSanitizedActivityDiagnostics(dirtyLog);
  for (const forbidden of [
    'AIzaSySecretKey',
    'tok_secret_abc',
    'sk-proj-1234567890abcdef',
    'alice@example.com',
    'host@private.corp',
    'routed@private.corp',
    'acc-secret-id',
    'private-session-uuid-123',
    'CorpInternalProxy.local',
    '/Users/alice',
    'secret_tool',
    'custom-secret-slot',
  ]) {
    assert.ok(!text.includes(forbidden), `sanitized diagnostics leaked ${forbidden}: ${text}`);
  }
  const parsed = JSON.parse(text);
  assert.equal(parsed.protocol_route.path_kind, '/v1beta/models/:model:streamGenerateContent');
  assert.equal(parsed.model.requested_service_tier, 'priority');
  assert.equal(parsed.model.response_service_tier, 'priority');
  assert.equal(parsed.usage.cache_hit_rate_pct, 80);
  assert.equal(parsed.upstream_response_id, 'resp_safe_01');
  assert.equal(parsed.byok_diagnostics.prefix.tool_permissions_changed, true);
  assert.equal(parsed.byok_diagnostics.prefix.tool_declarations_changed, false);

  assert.equal(calculateActivityCacheHitRate(dirtyLog), 80);
  const diag = resolveByokDiagnostics(JSON.parse(dirtyLog.extra_metadata_json).byok_diagnostics, ZH_DICT);
  assert.ok(diag?.prefix.includes('工具权限变化') && !diag.prefix.includes('工具声明或权限变化'));
});
