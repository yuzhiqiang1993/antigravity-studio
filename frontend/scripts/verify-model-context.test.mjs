import assert from 'node:assert/strict';
import { test } from 'bun:test';
import { act } from 'react';
import { createHookRenderer } from './react-hook-harness.mjs';
import {
  usePolicyInputs, usePolicyValues, usePolicyValidation, usePolicyInputChanges,
} from '../src/screens/Models/dialogs/usePolicyDraft.ts';
import {
  defaultForCustomModel,
  hasCompressionPolicyChanged,
  resolveEffectivePolicy,
  resolveOfficialContextLimit,
  resolveThresholdSliderBounds,
} from '../src/domain/model/policyUtils.ts';
import { mergeDiscoveredTokenLimit } from '../src/screens/Models/lib/configMapper.ts';
import { resolveModelContextProfile } from '../src/domain/model/contextWindow.ts';
import { formatContextSummaryText, resolveContextLimitMeta, resolveContextUsage } from '../src/domain/model/contextBreakdown.ts';
import {
  findOfficialCompressionAssignment, indexOfficialCompressionAssignments, resolveGroupCatalogPolicy, resolveGroupPolicy,
} from '../src/domain/model/grouping.ts';

const renderPolicy = createHookRenderer();

test('policy editor applies the same output reserve to presets, token and percent inputs', async () => {
  let draft;
  function Editor(props) {
    const inputs = usePolicyInputs(props);
    const values = usePolicyValues(props, inputs);
    draft = { ...usePolicyValidation(props, inputs, values), ...usePolicyInputChanges(props, inputs, values) };
    return null;
  }
  await renderPolicy(Editor, { contextWindow: 320000, outputTokenLimit: 128000, isCustomModel: true });
  assert.ok(draft.isValid);
  assert.equal(draft.isPresetAvailable('K256'), false);
  await act(() => draft.updateLimit('60%'));
  assert.ok(draft.isValid);
  await act(() => draft.updateLimit('192001'));
  assert.ok(!draft.isValid && draft.validationError.includes('192,001') && draft.validationError.includes('192,000'));
  await act(() => draft.updateLimit('192000'));
  assert.ok(draft.isValid);
  await act(() => draft.updateThreshold('175617'));
  assert.equal(draft.isValid, false);
});

test('the main output bounds the working window and the summary reserve bounds the threshold', () => {
  const policy = { ...defaultForCustomModel(256000, 128000), max_token_limit: 224000, token_threshold: 200000 };
  assert.deepEqual(resolveEffectivePolicy(policy, 256000, 128000),
    { ...policy, max_token_limit: 128000, token_threshold: 111616 });
  assert.equal(defaultForCustomModel(256000, 160000).max_token_limit, 96000);
  assert.deepEqual(resolveEffectivePolicy(policy, 200000, 8000),
    { ...policy, max_token_limit: 192000, token_threshold: 184000, max_output_tokens: 8000 });
});

test('official context uses the catalog window instead of smaller maxTokens', () => {
  assert.equal(resolveOfficialContextLimit({ contextWindow: 10000, maxTokens: 2000, inputTokenLimit: 10000 }), 10000);
  assert.equal(resolveOfficialContextLimit({ contextWindow: null, inputTokenLimit: 8192, maxTokens: 2000 }), 8192);
  assert.equal(resolveOfficialContextLimit({ contextWindow: null, inputTokenLimit: null, maxTokens: 2000 }), 2000);
});

test('discovered limits update catalog values but preserve explicit and legacy settings', () => {
  assert.deepEqual(mergeDiscoveredTokenLimit(128000, 'catalog', 256000), { value: 256000, source: 'catalog' });
  assert.deepEqual(mergeDiscoveredTokenLimit(128000, 'configured', 256000), { value: 128000, source: 'configured' });
  assert.deepEqual(mergeDiscoveredTokenLimit(128000, 'unknown', 256000), { value: 128000, source: 'unknown' });
  assert.deepEqual(mergeDiscoveredTokenLimit(128000, 'estimated', 256000), { value: 256000, source: 'catalog' });
  assert.deepEqual(mergeDiscoveredTokenLimit(128000, 'catalog', null), { value: 128000, source: 'catalog' });
});

test('missing upstream limits stay unset until configured', () => {
  assert.deepEqual(mergeDiscoveredTokenLimit(null, null, null), { value: null, source: 'unknown' });
  assert.deepEqual(mergeDiscoveredTokenLimit(null, null, 65536), { value: 65536, source: 'catalog' });
});

test('dynamic priority resolution resolves official and BYOK model context windows without hardcoding', () => {
  const officialCatalog = {
    schema_version: 1,
    fetched_at: Date.now(),
    tier_groups: {},
    role_model_ids: {},
    replacements: [],
    models: [
      {
        catalog_model_id: 'gemini-3.8-flash-high',
        runtime_model_id: 'gemini-3.8-flash-high',
        display_name: 'Gemini 3.8 Flash',
        supports_vision: true,
        supports_tools: true,
        supports_reasoning: true,
        is_recommended: true,
        is_deprecated: false,
        roles: [],
        tier_group_ids: [],
        identity_resolution: 'DYNAMIC',
        max_tokens: 1048576,
      },
      {
        catalog_model_id: 'claude-opus-5-5-thinking',
        display_name: 'Claude Opus 5.5 Thinking',
        supports_vision: true,
        supports_tools: true,
        supports_reasoning: true,
        is_recommended: true,
        is_deprecated: false,
        roles: [],
        tier_group_ids: [],
        identity_resolution: 'DYNAMIC',
        context_window: 1000000,
        max_tokens: 200000,
      },
      {
        catalog_model_id: 'shared-name-model',
        display_name: 'Shared Name',
        supports_vision: true,
        supports_tools: true,
        supports_reasoning: true,
        is_recommended: true,
        is_deprecated: false,
        roles: [],
        tier_group_ids: [],
        identity_resolution: 'DYNAMIC',
        max_tokens: 1048576,
      },
    ],
  };

  const config = {
    provider_model_bindings: [
      {
        binding_id: 'bind-deepseek',
        provider_config_id: 'prov-1',
        provider_model_id: 'deepseek-chat',
        canonical_model_id: null,
        provider_vendor: 'deepseek',
        display_name: 'DeepSeek Chat',
        identity_resolution: 'USER_EXPLICIT',
        source: 'byok',
        capabilities: { supports_streaming: true, supports_reasoning: false, supports_tools: true, supports_vision: false },
        token_limits: {
          context_window: 131072,
          context_window_source: 'configured',
          input_token_limit_source: 'unknown',
          output_token_limit_source: 'unknown',
        },
        enabled: true,
      },
      {
        binding_id: 'bind-shared-unset',
        provider_config_id: 'prov-2',
        provider_model_id: 'shared-name-model',
        canonical_model_id: null,
        provider_vendor: 'custom',
        display_name: 'Shared Name Custom',
        identity_resolution: 'USER_EXPLICIT',
        source: 'byok',
        capabilities: { supports_streaming: true, supports_reasoning: false, supports_tools: true, supports_vision: false },
        token_limits: {
          context_window_source: 'unknown',
          input_token_limit_source: 'unknown',
          output_token_limit_source: 'unknown',
        },
        enabled: true,
      },
    ],
    model_route_variants: [
      {
        variant_id: 'byok-group-auto-deepseek',
        binding_id: 'bind-deepseek',
        catalog_model_id: 'deepseek-chat',
        runtime_model_id: 'deepseek-chat',
        display_name: 'DeepSeek Auto',
        kind: 'custom',
        tier_member_variant_ids: [],
        enabled: true,
      },
      {
        variant_id: 'byok-shared-unset',
        binding_id: 'bind-shared-unset',
        catalog_model_id: 'shared-name-model',
        runtime_model_id: 'shared-name-model',
        display_name: 'Shared Unset Auto',
        kind: 'custom',
        tier_member_variant_ids: [],
        enabled: true,
      },
    ],
  };

  // 1. 官方目录模型：解析真实 1048576，禁止退回 300K
  assert.equal(
    resolveModelContextProfile('gemini-3.8-flash-high', config, officialCatalog).workingLimit,
    1048576,
  );
  assert.equal(
    resolveModelContextProfile('claude-opus-5-5-thinking', config, officialCatalog).workingLimit,
    1000000,
  );

  // 2. BYOK 配置模型：优先使用 configured token_limits
  assert.equal(
    resolveModelContextProfile('byok-group-auto-deepseek', config, officialCatalog).workingLimit,
    131072,
  );
  assert.equal(
    resolveModelContextProfile('deepseek-chat', config, officialCatalog).workingLimit,
    131072,
  );

  // 3. BYOK 独占性：未配置上限的 BYOK 模型返回 null，绝不误穿帮套用同名官方上限
  assert.equal(
    resolveModelContextProfile('byok-shared-unset', config, officialCatalog).workingLimit,
    null,
  );

  // 4. 显式容量标签支持
  assert.equal(
    resolveModelContextProfile('custom-model[1m]', null, null).workingLimit,
    1000000,
  );
  assert.equal(
    resolveModelContextProfile('custom-model[256k]', null, null).workingLimit,
    256000,
  );

  // 5. 完全未知模型：诚实返回 null，绝不返回伪造的 300K / 200K / 128K
  assert.equal(
    resolveModelContextProfile('completely-unknown-model', config, officialCatalog).workingLimit,
    null,
  );
});

test('resolveContextUsage avoids simulated breakdowns and handles unknown limits cleanly', () => {
  // 无真实权重时，categories 必须为空数组，禁止伪造 10500 / 37200 / 3600 / 600
  const emptyWeightsUsage = resolveContextUsage(169400, 1048576, null);
  assert.equal(emptyWeightsUsage.totalTokens, 169400);
  assert.equal(emptyWeightsUsage.contextLimit, 1048576);
  assert.equal(emptyWeightsUsage.totalPct, 16.2);
  assert.equal(emptyWeightsUsage.categories.length, 0);

  // 窗口上限未知时，contextLimit 为 0，百分比为 0，禁止回退 300K
  const unknownLimitUsage = resolveContextUsage(120000, null, null);
  assert.equal(unknownLimitUsage.totalTokens, 120000);
  assert.equal(unknownLimitUsage.contextLimit, 0);
  assert.equal(unknownLimitUsage.totalPct, 0);

  // 有真实后端 breakdown 时，按真实限额准确计算百分比
  const realBreakdown = {
    system_prompt_tokens: 3500,
    tools_tokens: 12400,
    messages_tokens: 150000,
    mcp_tokens: 500,
    skills_tokens: 3000,
    total_tokens: 169400,
    context_limit: 1048576,
    system_prompt_pct: 0.3,
    tools_pct: 1.2,
    messages_pct: 14.3,
    mcp_pct: 0.0,
    skills_pct: 0.3,
    total_pct: 16.2,
  };
  const resolved = resolveContextUsage(169400, 1048576, realBreakdown);
  assert.equal(resolved.contextLimit, 1048576);
  assert.equal(resolved.categories.length, 5);
  assert.equal(resolved.categories[0].tokens, 3500);
  assert.equal(resolved.categories[1].tokens, 12400);
  assert.equal(resolved.categories[2].tokens, 150000);
});

test('官方压缩指派按匹配层级、候选顺序、配置顺序选择，列表和编辑器保持一致', () => {
  const assignments = ['a-low', ' B-HIGH ', 'b-high', 'c[1m]-low'].map((target_id, i) => ({
    target_type: 'official_catalog_model', target_id, policy: { max_token_limit: i + 1 },
  }));
  for (const source of [assignments, indexOfficialCompressionAssignments(assignments)]) {
    assert.equal(findOfficialCompressionAssignment(['a-high', 'b-high'], source), assignments[1]);
    assert.equal(findOfficialCompressionAssignment(['b-high', 'a-low'], source), assignments[1]);
    assert.equal(findOfficialCompressionAssignment(['c[256k]-high', 'a-high'], source), assignments[0]);
    assert.equal(findOfficialCompressionAssignment(['c[256k]-high'], source), assignments[3]);
  }
});

test('Plan A resolves checkpointer working limit, physical window, threshold, and 1B family override', () => {
  const officialCatalog = {
    schema_version: 1,
    fetched_at: Date.now(),
    tier_groups: {},
    role_model_ids: {},
    replacements: [],
    models: [
      {
        catalog_model_id: 'gemini-4-argon-medium',
        runtime_model_id: 'MODEL_PLACEHOLDER_M418',
        display_name: 'Gemini 4 Argon (Medium)',
        supports_vision: true,
        supports_tools: true,
        supports_reasoning: true,
        is_recommended: true,
        is_deprecated: false,
        roles: [],
        tier_group_ids: [],
        identity_resolution: 'DYNAMIC',
        max_tokens: 1048576,
        output_token_limit: 65536,
        effective_context_profile: {
          working_limit: 256000,
          physical_limit: 1048576,
          compression_threshold: 50000,
          limit_kind: 'official_compression',
        },
        compression_policy: {
          enabled: true,
          checkpoint_model: 'MODEL_PLACEHOLDER_M50',
          strategy: 'CHECKPOINT_STRATEGY_SAME_MODEL',
          max_overhead_ratio: '0.15',
          moving_window_size: '',
          use_last_planner_model: true,
          is_sync: true,
          max_user_requests: 10,
          include_last_user_message: true,
          include_conversation_log: false,
          include_running_task_snapshots: true,
          include_subagent_snapshots: true,
          include_artifact_snapshots: true,
          retry_config: {
            max_retries: 4,
            initial_sleep_duration_ms: 1000,
            exponential_multiplier: 2,
            include_error_feedback: false,
          },
          token_threshold: 50000,
          max_token_limit: 256000,
          max_output_tokens: 32768,
        },
      },
    ],
  };

  // 1. 直接消费后端 GetOfficialCatalog 注入的权威 effective_context_profile
  const officialProfile = resolveModelContextProfile('gemini-4-argon-medium', null, officialCatalog);
  assert.deepEqual(officialProfile, {
    workingLimit: 256000,
    physicalLimit: 1048576,
    compressionThreshold: 50000,
    limitKind: 'official_compression',
  });
  assert.equal(resolveModelContextProfile('gemini-4-argon-medium', null, officialCatalog).workingLimit, 256000);

  // 2. 直接消费后端 ResolveModelContextProfiles 返回的权威 4-Pass 结果（含 1B 家族自定义压缩与 BYOK 压缩）
  const backendResolved = {
    'gemini-4-argon-medium': {
      working_limit: 500000,
      physical_limit: 1048576,
      compression_threshold: 120000,
      limit_kind: 'custom_compression',
    },
    'custom-200k': {
      working_limit: 120000,
      physical_limit: 200000,
      compression_threshold: 40000,
      limit_kind: 'custom_compression',
    },
  };
  const customCfg = {
    compression_policy_assignments: [
      {
        target_type: 'official_catalog_model',
        target_id: 'gemini-4-argon-high',
        policy: {
          ...officialCatalog.models[0].compression_policy,
          max_token_limit: 500000,
          token_threshold: 120000,
        },
      },
    ],
  };

  const customProfile = resolveModelContextProfile(
    'gemini-4-argon-medium',
    customCfg,
    officialCatalog,
    backendResolved,
  );
  assert.deepEqual(customProfile, {
    workingLimit: 500000,
    physicalLimit: 1048576,
    compressionThreshold: 120000,
    limitKind: 'custom_compression',
  });

  const byokProfile = resolveModelContextProfile(
    'custom-200k',
    customCfg,
    officialCatalog,
    backendResolved,
  );
  assert.deepEqual(byokProfile, {
    workingLimit: 120000,
    physicalLimit: 200000,
    compressionThreshold: 40000,
    limitKind: 'custom_compression',
  });

  // 4. Models 分组策略匹配与官方真实默认值提取
  const fakeGroup = {
    baseName: 'Gemini 4 Argon',
    baseItem: {
      catalogModelId: 'gemini-4-argon-medium',
      displayName: 'Gemini 4 Argon (Medium)',
      maxTokens: 1048576,
      outputTokenLimit: 65536,
      compressionPolicy: officialCatalog.models[0].compression_policy,
    },
    variants: [
      {
        label: 'Medium',
        model: {
          catalogModelId: 'gemini-4-argon-medium',
          displayName: 'Gemini 4 Argon (Medium)',
          compressionPolicy: officialCatalog.models[0].compression_policy,
        },
      },
    ],
  };
  const groupPolicy = resolveGroupPolicy(fakeGroup, customCfg.compression_policy_assignments);
  assert.equal(groupPolicy?.max_token_limit, 500000);
  const index = indexOfficialCompressionAssignments(customCfg.compression_policy_assignments);
  assert.equal(resolveGroupPolicy(fakeGroup, index), groupPolicy);
  const groupDefault = resolveGroupCatalogPolicy(fakeGroup);
  assert.equal(groupDefault.max_token_limit, 256000);
  assert.equal(groupDefault.token_threshold, 50000);
  const noBasePolicy = { ...fakeGroup, baseItem: { ...fakeGroup.baseItem, compressionPolicy: null } };
  assert.equal(resolveGroupCatalogPolicy(noBasePolicy), groupDefault);
  assert.equal(resolveGroupCatalogPolicy({ ...noBasePolicy, variants: [] }), null);

  // 5. resolveContextUsage 支持 Plan A 画像与 >100% 超过工作上限统计
  const overflowUsage = resolveContextUsage(280000, officialProfile, null);
  assert.equal(overflowUsage.contextLimit, 256000);
  assert.equal(overflowUsage.physicalLimit, 1048576);
  assert.equal(overflowUsage.compressionThreshold, 50000);
  assert.equal(overflowUsage.limitKind, 'official_compression');
  assert.equal(overflowUsage.totalPct, 109.4);

  // 6. 在线目录缺席时回退 backendBreakdown 的方案 A 元信息
  const fallbackUsage = resolveContextUsage(169400, { workingLimit: null, physicalLimit: null, compressionThreshold: null, limitKind: null }, {
    system_prompt_tokens: 3500,
    tools_tokens: 12400,
    messages_tokens: 150000,
    mcp_tokens: 500,
    skills_tokens: 3000,
    total_tokens: 169400,
    context_limit: 256000,
    system_prompt_pct: 1.4,
    tools_pct: 4.8,
    messages_pct: 58.6,
    mcp_pct: 0.2,
    skills_pct: 1.2,
    total_pct: 66.2,
    physical_context_limit: 1048576,
    compression_threshold: 50000,
    limit_kind: 'official_compression',
  });
  assert.equal(fallbackUsage.contextLimit, 256000);
  assert.equal(fallbackUsage.physicalLimit, 1048576);
  assert.equal(fallbackUsage.compressionThreshold, 50000);
  assert.equal(fallbackUsage.limitKind, 'official_compression');
});

test('formatContextSummaryText and resolveContextLimitMeta focus on window size and remaining space without checkpointer jargon', () => {
  const profile = {
    workingLimit: 256000,
    physicalLimit: 1048576,
    compressionThreshold: 50000,
    limitKind: 'official_compression',
  };

  const rawBreakdown = {
    system_prompt_tokens: 12500,
    tools_tokens: 5500,
    messages_tokens: 116500,
    mcp_tokens: 509,
    skills_tokens: 4900,
    total_tokens: 139909,
    context_limit: 256000,
    system_prompt_pct: 4.9,
    tools_pct: 2.2,
    messages_pct: 45.5,
    mcp_pct: 0.2,
    skills_pct: 1.9,
    total_pct: 54.7,
    physical_context_limit: 1048576,
    compression_threshold: 50000,
    limit_kind: 'official_compression',
  };

  const usage = resolveContextUsage(139909, profile, rawBreakdown);
  const summaryZh = formatContextSummaryText(usage, 'zh-CN');
  assert.equal(summaryZh.hasLimit, true);
  assert.equal(summaryZh.usedStr, '139.9K');
  assert.equal(summaryZh.limitStr, '256.0K');
  assert.equal(summaryZh.remainingStr, '116.1K');
  assert.equal(summaryZh.physicalStr, '1.0M');
  assert.equal(summaryZh.physicalRatioPct, '13.3');
  assert.equal(summaryZh.tooltipText, '54.7% · 已用 139.9K / 256.0K · 剩余 116.1K · 物理窗口 1.0M');
  assert.ok(!summaryZh.tooltipText.includes('预备线'));

  const summaryEn = formatContextSummaryText(usage, 'en-US');
  assert.equal(summaryEn.tooltipText, '54.7% · 139.9K / 256.0K used · 116.1K left · Model max 1.0M');
  assert.ok(!summaryEn.tooltipText.includes('Trigger'));

  const metaZh = resolveContextLimitMeta(usage, summaryZh.limitStr, 'zh-CN');
  assert.equal(metaZh.kindBadge, '默认压缩上限');
  assert.ok(!metaZh.kindBadge.includes('检查点'));

  const customMeta = resolveContextLimitMeta({ limitKind: 'custom_compression' }, '512.0K', 'zh-CN');
  assert.equal(customMeta.kindBadge, '自定义上限');

  // 超出配置上限的场景应正确显示超出数量，且物理窗口等于工作上限时不重复展示
  const overUsage = resolveContextUsage(280000, {
    workingLimit: 256000,
    physicalLimit: 256000,
    compressionThreshold: 50000,
    limitKind: 'physical',
  }, null);
  const overSummary = formatContextSummaryText(overUsage, 'zh-CN');
  assert.equal(overSummary.remainingTokens, -24000);
  assert.equal(overSummary.overStr, '24.0K');
  assert.equal(overSummary.physicalStr, null);
  assert.equal(overSummary.tooltipText, '109.4% · 已用 280.0K / 256.0K · 超出 24.0K');
});

test('hasCompressionPolicyChanged distinguishes unchanged defaults from real overrides and resets', () => {
  const defaultPolicy = defaultForCustomModel(1_048_576, 16_384);
  const custom512k = { ...defaultPolicy, max_token_limit: 512_000, token_threshold: 280_000 };

  assert.equal(hasCompressionPolicyChanged({
    nextPolicy: null,
    initialPolicy: defaultPolicy,
    defaultPolicy,
    isCustomModel: false,
    hasDefaultPolicy: true,
  }), false);

  assert.equal(hasCompressionPolicyChanged({
    nextPolicy: custom512k,
    initialPolicy: defaultPolicy,
    defaultPolicy,
    isCustomModel: false,
    hasDefaultPolicy: true,
  }), true);

  assert.equal(hasCompressionPolicyChanged({
    nextPolicy: null,
    initialPolicy: custom512k,
    defaultPolicy,
    isCustomModel: false,
    hasDefaultPolicy: true,
  }), true);

  assert.equal(hasCompressionPolicyChanged({
    nextPolicy: custom512k,
    initialPolicy: custom512k,
    defaultPolicy,
    isCustomModel: false,
    hasDefaultPolicy: true,
  }), false);

  assert.equal(hasCompressionPolicyChanged({
    nextPolicy: defaultPolicy,
    initialPolicy: null,
    defaultPolicy,
    isCustomModel: false,
    hasDefaultPolicy: false,
  }), true);

  assert.equal(hasCompressionPolicyChanged({
    nextPolicy: null,
    initialPolicy: defaultPolicy,
    defaultPolicy,
    isCustomModel: false,
    hasDefaultPolicy: false,
  }), true);

  assert.equal(hasCompressionPolicyChanged({
    nextPolicy: null,
    initialPolicy: null,
    defaultPolicy,
    isCustomModel: true,
    hasDefaultPolicy: true,
  }), false);
});

test('resolveThresholdSliderBounds clamps presets from 50K to limit minus 128K buffer and degrades safely for small limits', () => {
  const k512 = resolveThresholdSliderBounds(512_000, 32_768);
  assert.deepEqual(k512, {
    min: 50_000,
    max: 384_000,
    step: 1000,
    snappedMax: 384_000,
    hasFull128KBuffer: true,
  });

  const officialDefault512KiB = resolveThresholdSliderBounds(524_288, 32_768);
  assert.equal(officialDefault512KiB.min, 50_000);
  assert.equal(officialDefault512KiB.snappedMax, 396_000);
  assert.equal(officialDefault512KiB.hasFull128KBuffer, true);
  assert.ok(524_288 - officialDefault512KiB.snappedMax >= 128_000);

  const k256 = resolveThresholdSliderBounds(256_000, 16_384);
  assert.equal(k256.min, 50_000);
  assert.equal(k256.snappedMax, 128_000);

  const smallWindow = resolveThresholdSliderBounds(64_000, 16_384);
  assert.equal(smallWindow.hasFull128KBuffer, false);
  assert.ok(smallWindow.min >= 1 && smallWindow.min < smallWindow.snappedMax);
  assert.ok(smallWindow.snappedMax <= 64_000 - 16_384);
});
