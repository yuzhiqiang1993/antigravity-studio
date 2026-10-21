import React, { useCallback, useMemo, useState } from 'react';
import { X, AlertCircle, Gauge, Scissors, Circle } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import type { I18nDictionary } from '../../../i18n';
import { fillTemplate, formatCommaNumber, formatTokenDisplay } from '../providerUtils';
import { defaultForCustomModel } from '../policyUtils';
import { StudioModalBackdrop } from '../../../components/StudioModalBackdrop';
import type { ModelCompressionPolicy, PolicyInputMode, PolicyPresetTab } from '../types';

/** 策略快捷预设档（1:1 对齐 CMP `PolicyPresetTab`）。 */
interface PresetTabDefinition {
  tab: PolicyPresetTab;
  limitTokens: number | null;
  thresholdTokens: number | null;
}

const PRESET_TABS: PresetTabDefinition[] = [
  { tab: 'DEFAULT', limitTokens: null, thresholdTokens: null },
  { tab: 'K256', limitTokens: 256_000, thresholdTokens: 140_000 },
  { tab: 'K384', limitTokens: 384_000, thresholdTokens: 210_000 },
  { tab: 'K512', limitTokens: 512_000, thresholdTokens: 280_000 },
  { tab: 'K640', limitTokens: 640_000, thresholdTokens: 350_000 },
  { tab: 'K768', limitTokens: 768_000, thresholdTokens: 420_000 },
  { tab: 'K896', limitTokens: 896_000, thresholdTokens: 490_000 },
  { tab: 'CUSTOM', limitTokens: null, thresholdTokens: null },
];

/** 单个 Token 上限的绝对上限（1:1 对齐 CMP `MAX_TOKEN_VALUE`）。 */
const MAX_TOKEN_VALUE = 4_294_967_295;

/** 预设档标签（1:1 对齐 CMP `PolicyPresetTab.label`）。 */
function presetLabel(tab: PolicyPresetTab, s: I18nDictionary): string {
  switch (tab) {
    case 'DEFAULT':
      return s.policyPresetDefault;
    case 'K256':
      return '256K';
    case 'K384':
      return '384K';
    case 'K512':
      return '512K';
    case 'K640':
      return '640K';
    case 'K768':
      return '768K';
    case 'K896':
      return '896K';
    default:
      return s.policyPresetCustom;
  }
}

/** 解析带 K / M 后缀的 Token 文本（1:1 对齐 CMP `parseTokenOrSuffix`，K=1000 / M=1000000）。 */
function parseTokenOrSuffix(text: string): number | null {
  const trimmed = text.trim().replace(/,/g, '');
  if (trimmed === '') return null;
  const lower = trimmed.toLowerCase();
  if (lower.endsWith('k')) {
    const num = Number.parseInt(lower.slice(0, -1), 10);
    return Number.isFinite(num) ? num * 1000 : null;
  }
  if (lower.endsWith('m')) {
    const num = Number.parseInt(lower.slice(0, -1), 10);
    return Number.isFinite(num) ? num * 1_000_000 : null;
  }
  if (!/^\d+$/.test(trimmed)) return null;
  const parsed = Number.parseInt(trimmed, 10);
  return Number.isFinite(parsed) ? parsed : null;
}

/** 清洗模型展示名（1:1 对齐 CMP `cleanModelDisplayName`，剥离内部前缀）。 */
export function cleanModelDisplayName(displayName: string | null | undefined, modelId: string): string {
  const raw = displayName?.trim() ? displayName : modelId;
  const cleaned = raw
    .replace(/^p_[0-9a-zA-Z]+-/, '')
    .replace(/^upstream-[0-9a-fA-F-]+-?/, '');
  return cleaned.trim() || raw;
}

/** 依据初始策略反查命中档位（1:1 对齐 CMP `detectPresetTab`）。 */
function detectPresetTab(
  policy: ModelCompressionPolicy | null | undefined,
  defaultPolicy: ModelCompressionPolicy,
): PolicyPresetTab {
  if (!policy) return 'DEFAULT';
  if (
    policy.token_threshold === defaultPolicy.token_threshold &&
    policy.max_token_limit === defaultPolicy.max_token_limit &&
    policy.max_output_tokens === defaultPolicy.max_output_tokens
  ) {
    return 'DEFAULT';
  }
  const hit = PRESET_TABS.slice(1, -1).find(
    (tab) => policy.max_token_limit === tab.limitTokens && policy.token_threshold === tab.thresholdTokens,
  );
  return hit ? hit.tab : 'CUSTOM';
}

/**
 * 策略编辑表单状态（1:1 对齐 CMP `PolicyEditorFormState`）。
 *
 * 该接口描述了压缩策略编辑器的完整受控状态契约，
 * 由 `usePolicyEditorForm` 之类的表单状态钩子实现并消费。
 */
export interface PolicyFormState {
  selectedTab: PolicyPresetTab;
  limitMode: PolicyInputMode;
  thresholdMode: PolicyInputMode;
  maxLimitText: string;
  thresholdText: string;
  displayLimit: number;
  displayThreshold: number;
  isDefaultMode: boolean;
  isCustomMode: boolean;
  validationError: string | null;
  limitHelperText: string;
  thresholdHelperText: string;
  thresholdPercent: number;
  selectPreset: (tab: PolicyPresetTab) => void;
  isPresetAvailable: (tab: PolicyPresetTab) => boolean;
  setLimitInputMode: (mode: PolicyInputMode) => void;
  setThresholdInputMode: (mode: PolicyInputMode) => void;
  updateLimit: (value: string) => void;
  updateThreshold: (value: string) => void;
  buildPolicyToSave: () => ModelCompressionPolicy | null;
}

export interface PolicyEditorDialogProps {
  modelId: string;
  modelDisplayName?: string | null;
  initialPolicy?: ModelCompressionPolicy | null;
  defaultPolicy?: ModelCompressionPolicy | null;
  contextWindow?: number | null;
  outputTokenLimit?: number | null;
  isCustomModel: boolean;
  onDismiss: () => void;
  onSave: (policy: ModelCompressionPolicy | null) => Promise<boolean> | boolean;
}

/**
 * 上下文窗口配置弹窗（1:1 对齐 CMP `PolicyEditorDialog.kt`）。
 *
 * 结构：Header（标题 + 模型徽标 + 上下文说明）→ 预设分段选择器
 * → 参数卡片（预设模式只读指标 / 自定义模式智能输入）
 * → 容量分布条 → Footer（校验错误 + 取消 / 保存）。
 */
export const PolicyEditorDialog: React.FC<PolicyEditorDialogProps> = ({
  modelId,
  modelDisplayName,
  initialPolicy,
  defaultPolicy,
  contextWindow,
  outputTokenLimit,
  isCustomModel,
  onDismiss,
  onSave,
}) => {
  const { s } = useTranslation();
  const [saving, setSaving] = useState(false);

  const resolvedDefault = useMemo(
    () =>
      defaultPolicy ??
      defaultForCustomModel(contextWindow ?? null, Math.min(16_384, outputTokenLimit ?? 16_384)),
    [defaultPolicy, contextWindow, outputTokenLimit],
  );

  const safeOutputReserve = resolvedDefault.max_output_tokens;

  const [selectedTab, setSelectedTab] = useState<PolicyPresetTab>(() =>
    detectPresetTab(initialPolicy, resolvedDefault),
  );
  const [limitMode, setLimitMode] = useState<PolicyInputMode>('TOKENS');
  const [thresholdMode, setThresholdMode] = useState<PolicyInputMode>(
    initialPolicy ? 'TOKENS' : 'PERCENT',
  );
  const [maxLimitText, setMaxLimitText] = useState(() =>
    String((initialPolicy ?? resolvedDefault).max_token_limit),
  );
  const [thresholdText, setThresholdText] = useState(() =>
    initialPolicy ? String(initialPolicy.token_threshold) : '54',
  );

  const isDefaultMode = selectedTab === 'DEFAULT';
  const isCustomMode = selectedTab === 'CUSTOM';

  /** 会话容量上限（预设模式取默认策略值，百分比模式按上下文换算）。 */
  const displayLimit = useMemo(() => {
    if (isDefaultMode) return resolvedDefault.max_token_limit;
    if (limitMode === 'PERCENT') {
      const trimmed = maxLimitText.trim();
      if (!/^\d+$/.test(trimmed)) return 0;
      const pct = Number.parseInt(trimmed, 10);
      if (pct <= 0 || pct > 100) return 0;
      const base = contextWindow ?? 256_000;
      return Math.max(Math.floor((base * pct) / 100), 0);
    }
    return parseTokenOrSuffix(maxLimitText) ?? 0;
  }, [isDefaultMode, limitMode, maxLimitText, contextWindow, resolvedDefault]);

  /** 压缩预备线（预设模式取默认策略值，百分比模式按容量上限换算）。 */
  const displayThreshold = useMemo(() => {
    if (isDefaultMode) return resolvedDefault.token_threshold;
    if (thresholdMode === 'PERCENT') {
      const trimmed = thresholdText.trim();
      if (!/^\d+$/.test(trimmed)) return 0;
      const pct = Number.parseInt(trimmed, 10);
      if (pct <= 0 || pct >= 100) return 0;
      return Math.max(Math.floor((displayLimit * pct) / 100), 0);
    }
    return parseTokenOrSuffix(thresholdText) ?? 0;
  }, [isDefaultMode, thresholdMode, thresholdText, displayLimit, resolvedDefault]);

  const thresholdPercent = displayLimit > 0
    ? Math.round((displayThreshold / displayLimit) * 100)
    : 0;

  const validationError = useMemo(() => {
    if (isDefaultMode) return null;
    const limit = displayLimit;
    const threshold = displayThreshold;
    const safeLimit =
      contextWindow !== undefined && contextWindow !== null
        ? contextWindow - safeOutputReserve
        : null;

    if (limit <= 0) return s.policyLimitMustPositive;
    if (threshold <= 0) return s.policyThresholdMustPositive;
    if (limit > MAX_TOKEN_VALUE || threshold > MAX_TOKEN_VALUE) return s.policyTokenValueTooLarge;
    if (safeLimit !== null && limit > safeLimit) {
      return fillTemplate(s.policyLimitExceedsSafeLimit, {
        limit: formatTokenDisplay(limit, s.commonNotSet),
        safeLimit: formatTokenDisplay(Math.max(safeLimit, 0), s.commonNotSet),
        context: formatTokenDisplay(contextWindow ?? 0, s.commonNotSet),
        reserve: formatTokenDisplay(safeOutputReserve, s.commonNotSet),
      });
    }
    if (contextWindow !== undefined && contextWindow !== null && limit > contextWindow) {
      return fillTemplate(s.policyLimitExceedsContext, {
        limit: formatTokenDisplay(limit, s.commonNotSet),
        context: formatTokenDisplay(contextWindow, s.commonNotSet),
      });
    }
    if (threshold >= limit) {
      return fillTemplate(s.policyThresholdExceedsLimit, {
        threshold: formatTokenDisplay(threshold, s.commonNotSet),
        limit: formatTokenDisplay(limit, s.commonNotSet),
      });
    }
    if (threshold > limit - safeOutputReserve) {
      return fillTemplate(s.policySumExceedsLimit, {
        sum: formatTokenDisplay(threshold + safeOutputReserve, s.commonNotSet),
        limit: formatTokenDisplay(limit, s.commonNotSet),
      });
    }
    return null;
  }, [isDefaultMode, displayLimit, displayThreshold, contextWindow, safeOutputReserve, s]);

  const isValid = isDefaultMode || validationError === null;

  const limitHelperText = useMemo(() => {
    if (contextWindow !== undefined && contextWindow !== null && contextWindow > 0) {
      if (limitMode === 'TOKENS') {
        const pct = Math.round((displayLimit / contextWindow) * 1000) / 10;
        return `${formatCommaNumber(displayLimit)} / ${formatCommaNumber(contextWindow)} (${pct}%)`;
      }
      return `${formatCommaNumber(displayLimit)} Tokens`;
    }
    return `${formatCommaNumber(displayLimit)} Tokens`;
  }, [contextWindow, limitMode, displayLimit]);

  const thresholdHelperText = useMemo(() => {
    if (thresholdMode === 'PERCENT') {
      return `${formatCommaNumber(displayThreshold)} Tokens (${thresholdPercent}%)`;
    }
    return `${thresholdPercent}%`;
  }, [thresholdMode, displayThreshold, thresholdPercent]);

  const selectPreset = useCallback((tab: PolicyPresetTab) => {
    setSelectedTab(tab);
    const definition = PRESET_TABS.find((item) => item.tab === tab);
    if (definition?.limitTokens != null && definition.thresholdTokens != null) {
      setLimitMode('TOKENS');
      setThresholdMode('TOKENS');
      setMaxLimitText(String(definition.limitTokens));
      setThresholdText(String(definition.thresholdTokens));
    }
  }, []);

  const isPresetAvailable = useCallback(
    (tab: PolicyPresetTab): boolean => {
      const definition = PRESET_TABS.find((item) => item.tab === tab);
      if (!definition || definition.limitTokens === null) return true;
      if (contextWindow === undefined || contextWindow === null) return true;
      return definition.limitTokens <= contextWindow - safeOutputReserve;
    },
    [contextWindow, safeOutputReserve],
  );

  const handleLimitModeChange = useCallback(
    (mode: PolicyInputMode) => {
      if (mode === limitMode) return;
      const current = displayLimit;
      setLimitMode(mode);
      if (mode === 'PERCENT') {
        const base = contextWindow ?? 256_000;
        const pct = base > 0 ? Math.round((current / base) * 100) : 50;
        setMaxLimitText(String(pct));
      } else {
        setMaxLimitText(String(current));
      }
    },
    [limitMode, displayLimit, contextWindow],
  );

  const handleThresholdModeChange = useCallback(
    (mode: PolicyInputMode) => {
      if (mode === thresholdMode) return;
      const current = displayThreshold;
      setThresholdMode(mode);
      if (mode === 'PERCENT') {
        const pct = displayLimit > 0 ? Math.round((current / displayLimit) * 100) : 54;
        setThresholdText(String(pct));
      } else {
        setThresholdText(String(current));
      }
    },
    [thresholdMode, displayThreshold, displayLimit],
  );

  const updateLimit = useCallback((value: string) => {
    setSelectedTab('CUSTOM');
    const trimmed = value.trim();
    if (trimmed.includes('%')) {
      setLimitMode('PERCENT');
      setMaxLimitText(trimmed.replace('%', '').trim());
      return;
    }
    const parsed = parseTokenOrSuffix(trimmed);
    if (parsed !== null && parsed > 100) setLimitMode('TOKENS');
    setMaxLimitText(trimmed);
    setThresholdMode('PERCENT');
    setThresholdText('54');
  }, []);

  const updateThreshold = useCallback((value: string) => {
    setSelectedTab('CUSTOM');
    const trimmed = value.trim();
    if (trimmed.includes('%')) {
      setThresholdMode('PERCENT');
      setThresholdText(trimmed.replace('%', '').trim());
      return;
    }
    const parsed = parseTokenOrSuffix(trimmed);
    if (parsed !== null && parsed > 100) setThresholdMode('TOKENS');
    setThresholdText(trimmed);
  }, []);

  const buildPolicyToSave = useCallback((): ModelCompressionPolicy | null => {
    if (isDefaultMode) return null;
    return {
      ...resolvedDefault,
      token_threshold: displayThreshold,
      max_token_limit: displayLimit,
      max_output_tokens: safeOutputReserve,
      use_last_planner_model: true,
      strategy: 'CHECKPOINT_STRATEGY_SAME_MODEL',
    };
  }, [isDefaultMode, resolvedDefault, displayThreshold, displayLimit, safeOutputReserve]);

  const handleSave = useCallback(async () => {
    if (saving) return;
    setSaving(true);
    try {
      const policy = buildPolicyToSave();
      const shouldClose = await onSave(policy);
      if (shouldClose) onDismiss();
    } finally {
      setSaving(false);
    }
  }, [saving, buildPolicyToSave, onSave, onDismiss]);

  React.useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && !saving) {
        event.preventDefault();
        onDismiss();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [onDismiss, saving]);

  const cleanDisplayName = useMemo(
    () => cleanModelDisplayName(modelDisplayName, modelId),
    [modelDisplayName, modelId],
  );

  return (
    <StudioModalBackdrop
      onDismiss={onDismiss}
      disableBackdropClose={saving}
      disableEscapeKey={saving}
      zIndex={9100}
    >
      <div
        className="flex max-h-[90vh] w-full flex-col overflow-hidden rounded-3xl border shadow-2xl transition-all duration-200 ease-out"
        style={{
          width: 'min(840px, 94vw)',
          minWidth: 700,
          backgroundColor: 'var(--md-sys-color-surface-container-high, #FFFFFF)',
          borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
          color: 'var(--studio-text-primary, #0F172A)',
          boxShadow:
            '0 25px 50px -12px rgba(0, 0, 0, 0.28), 0 0 0 1px color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
        }}
        role="dialog"
        aria-modal="true"
        aria-label={s.modelsCompressionPolicy}
      >
        {/* 1. Header */}
        <div className="flex shrink-0 items-start justify-between gap-3 px-6 pt-5 pb-4">
          <div className="flex min-w-0 flex-col gap-1">
            <div className="flex min-w-0 flex-wrap items-center gap-2">
              <h2 className="text-[18px] font-bold leading-tight">{s.modelsCompressionPolicy}</h2>
              <span
                className="truncate rounded px-2 py-0.5 text-[10px] font-bold"
                style={{
                  backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary-container, #E0F2FE) 65%, transparent)',
                  color: 'var(--md-sys-color-primary, #0284C7)',
                }}
                title={cleanDisplayName}
              >
                {cleanDisplayName}
              </span>
            </div>
            {contextWindow !== undefined && contextWindow !== null && (
              <span className="text-[12px]" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
                {fillTemplate(s.policyModelContext, {
                  context: formatTokenDisplay(contextWindow, s.commonNotSet),
                })}
              </span>
            )}
          </div>

          <button
            type="button"
            onClick={onDismiss}
            disabled={saving}
            aria-label={s.commonClose}
            className="flex h-[30px] w-[30px] shrink-0 cursor-pointer items-center justify-center rounded-md transition-colors hover:bg-black/5 disabled:cursor-not-allowed dark:hover:bg-white/10"
            style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
          >
            <X size={16} />
          </button>
        </div>

        <div className="h-px w-full shrink-0" style={{ backgroundColor: 'var(--md-sys-color-outline-variant, #CBD5E1)' }} />

        {/* 2. Body */}
        <div className="flex min-h-0 flex-1 flex-col gap-3.5 overflow-y-auto px-6 py-4">
          {/* 预设分段选择器 */}
          <div className="flex flex-col gap-1.5">
            <div
              className="flex w-full items-center gap-1 rounded-[10px] border p-1"
              style={{
                backgroundColor: 'var(--md-sys-color-surface-container-lowest, #F8FAFC)',
                borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
              }}
            >
              {PRESET_TABS.map((definition) => {
                const isSelected = selectedTab === definition.tab;
                const exceeded = !isPresetAvailable(definition.tab);
                return (
                  <button
                    key={definition.tab}
                    type="button"
                    disabled={exceeded}
                    onClick={() => selectPreset(definition.tab)}
                    className={`h-8 flex-1 rounded-lg text-[12px] transition-all duration-150 ${
                      exceeded
                        ? 'cursor-not-allowed'
                        : isSelected
                          ? 'cursor-default font-bold'
                          : 'cursor-pointer font-medium hover:brightness-[1.03]'
                    }`}
                    style={{
                      backgroundColor: isSelected
                        ? 'var(--md-sys-color-primary, #0284C7)'
                        : 'transparent',
                      color: isSelected
                        ? 'var(--md-sys-color-on-primary, #FFFFFF)'
                        : exceeded
                          ? 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 40%, transparent)'
                          : 'var(--md-sys-color-on-surface-variant, #475569)',
                    }}
                  >
                    {presetLabel(definition.tab, s)}
                  </button>
                );
              })}
            </div>

            <span className="text-[12px]" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
              {isDefaultMode ? s.policyDefaultDesc : isCustomMode ? s.policyCustomDesc : s.policyPresetDesc}
            </span>
          </div>

          {/* 参数卡片 */}
          {!isCustomMode ? (
            <div className="flex flex-col gap-3.5 sm:flex-row">
              <MetricCard
                title={s.policyContextLimit}
                value={displayLimit}
                badgeText={formatTokenDisplay(displayLimit, s.commonNotSet)}
              />
              <MetricCard
                title={s.policyCheckpoint}
                value={displayThreshold}
                badgeText={formatTokenDisplay(displayThreshold, s.commonNotSet)}
              />
            </div>
          ) : (
            <div className="flex flex-col gap-3.5 sm:flex-row">
              <CustomFieldCard
                title={s.policyContextLimit}
                badgeText={formatTokenDisplay(displayLimit, s.commonNotSet)}
                unit={limitMode}
                onUnitChange={handleLimitModeChange}
                inputValue={maxLimitText}
                onValueChange={updateLimit}
                helperText={limitHelperText}
              />
              <CustomFieldCard
                title={s.policyCheckpoint}
                badgeText={`${formatTokenDisplay(displayThreshold, s.commonNotSet)} (${thresholdPercent}%)`}
                unit={thresholdMode}
                onUnitChange={handleThresholdModeChange}
                inputValue={thresholdText}
                onValueChange={updateThreshold}
                helperText={thresholdHelperText}
              />
            </div>
          )}

          {/* 容量分布卡片 */}
          <CapacityBarCard
            threshold={displayThreshold}
            limit={displayLimit}
            capacity={contextWindow ?? displayLimit * 2}
          />

          {/* 自定义模型的策略说明（1:1 对齐 CMP `isCustomModel` 语义） */}
          {isCustomModel && (
            <div
              className="flex items-start gap-2 rounded-lg border px-3 py-2"
              style={{
                backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 40%, transparent)',
                borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)',
              }}
            >
              <Gauge size={14} className="mt-0.5 shrink-0" style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />
              <span className="text-[12px]" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
                {s.modelsReasoningConfig}
              </span>
            </div>
          )}
        </div>

        <div className="h-px w-full shrink-0" style={{ backgroundColor: 'var(--md-sys-color-outline-variant, #CBD5E1)' }} />

        {/* 3. Footer */}
        <div
          className="flex shrink-0 items-center justify-between gap-4 px-6 py-3.5"
          style={{ backgroundColor: 'var(--md-sys-color-surface-container-lowest, #F8FAFC)' }}
        >
          <div className="min-w-0 flex-1">
            {validationError && (
              <div className="flex items-center gap-1.5">
                <AlertCircle size={16} className="shrink-0" style={{ color: 'var(--md-sys-color-error, #B91C1C)' }} />
                <span
                  className="truncate text-[12px]"
                  style={{ color: 'var(--md-sys-color-error, #B91C1C)' }}
                  title={validationError}
                >
                  {validationError}
                </span>
              </div>
            )}
          </div>

          <div className="flex shrink-0 items-center gap-2.5">
            <button
              type="button"
              onClick={onDismiss}
              disabled={saving}
              className="h-8 cursor-pointer rounded-md border px-4 text-[12px] font-medium transition-colors hover:bg-black/5 disabled:cursor-not-allowed disabled:opacity-55 dark:hover:bg-white/10"
              style={{
                borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
                color: 'var(--md-sys-color-on-surface, #0F172A)',
                backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
              }}
            >
              {s.commonCancel}
            </button>
            <button
              type="button"
              onClick={handleSave}
              disabled={!isValid || saving}
              className="h-8 cursor-pointer rounded-md px-4 text-[12px] font-bold transition-all hover:brightness-[1.05] active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-55"
              style={{
                backgroundColor: 'var(--md-sys-color-primary, #0284C7)',
                color: 'var(--md-sys-color-on-primary, #FFFFFF)',
              }}
            >
              {s.policySaveStrategy}
            </button>
          </div>
        </div>
      </div>
    </StudioModalBackdrop>
  );
};

/** 预设模式指标卡片（1:1 对齐 CMP `PolicyMetricCard`）。 */
const MetricCard: React.FC<{ title: string; value: number; badgeText: string }> = ({
  title,
  value,
  badgeText,
}) => (
  <div
    className="flex flex-1 flex-col gap-1.5 rounded-[10px] border px-3 py-3"
    style={{
      backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 45%, transparent)',
      borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 60%, transparent)',
    }}
  >
    <span className="text-[10px] font-medium" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
      {title}
    </span>
    <div className="flex w-full items-center justify-between gap-2">
      <span className="text-[16px] font-bold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
        {formatCommaNumber(value)}
      </span>
      <span
        className="rounded-md px-1.5 py-0.5 text-[10px] font-bold"
        style={{
          backgroundColor: 'var(--md-sys-color-primary-container, #E0F2FE)',
          color: 'var(--md-sys-color-on-primary-container, #075985)',
        }}
      >
        {badgeText}
      </span>
    </div>
  </div>
);

/** 自定义模式智能输入卡片（1:1 对齐 CMP `PolicyCustomFieldCard`）。 */
const CustomFieldCard: React.FC<{
  title: string;
  badgeText: string;
  unit: PolicyInputMode;
  onUnitChange: (mode: PolicyInputMode) => void;
  inputValue: string;
  onValueChange: (value: string) => void;
  helperText: string;
}> = ({ title, badgeText, unit, onUnitChange, inputValue, onValueChange, helperText }) => {
  const [focused, setFocused] = useState(false);

  return (
    <div
      className="flex flex-1 flex-col gap-2.5 rounded-xl border px-3.5 py-3.5"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 45%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 60%, transparent)',
      }}
    >
      <div className="flex w-full items-center justify-between gap-2">
        <span className="text-[12px] font-bold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
          {title}
        </span>
        <span
          className="rounded-md px-1.5 py-0.5 text-[10px] font-bold"
          style={{
            backgroundColor: 'var(--md-sys-color-primary-container, #E0F2FE)',
            color: 'var(--md-sys-color-on-primary-container, #075985)',
          }}
        >
          {badgeText}
        </span>
      </div>

      <div
        className="flex h-[38px] w-full items-center justify-between gap-2 rounded-lg border px-2 py-1"
        style={{
          backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
          borderColor: focused
            ? 'var(--md-sys-color-primary, #0284C7)'
            : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
        }}
      >
        <input
          value={inputValue}
          onChange={(event) => onValueChange(event.target.value)}
          onFocus={() => setFocused(true)}
          onBlur={() => setFocused(false)}
          placeholder={unit === 'PERCENT' ? '54' : '500000'}
          className="min-w-0 flex-1 bg-transparent px-1 text-[14px] font-semibold outline-none"
          style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
        />

        <div
          className="flex shrink-0 items-center gap-0.5 rounded-md p-0.5"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 70%, transparent)',
          }}
        >
          {(['TOKENS', 'PERCENT'] as PolicyInputMode[]).map((mode) => {
            const isSelected = unit === mode;
            return (
              <button
                key={mode}
                type="button"
                onClick={() => onUnitChange(mode)}
                className={`cursor-pointer rounded px-2 py-1 text-[10px] transition-colors ${
                  isSelected ? 'font-bold' : 'font-medium'
                }`}
                style={{
                  backgroundColor: isSelected ? 'var(--md-sys-color-primary, #0284C7)' : 'transparent',
                  color: isSelected
                    ? 'var(--md-sys-color-on-primary, #FFFFFF)'
                    : 'var(--md-sys-color-on-surface-variant, #475569)',
                }}
              >
                {mode === 'TOKENS' ? 'Tokens' : '%'}
              </button>
            );
          })}
        </div>
      </div>

      <span
        className="truncate text-[12px]"
        style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
        title={helperText}
      >
        {helperText}
      </span>
    </div>
  );
};

/** 上下文容量分布卡片（1:1 对齐 CMP `PolicyCapacityBarCard`）。 */
const CapacityBarCard: React.FC<{ threshold: number; limit: number; capacity: number }> = ({
  threshold,
  limit,
  capacity,
}) => {
  const { s } = useTranslation();
  if (limit <= 0 || threshold <= 0 || capacity <= 0) return null;

  const totalScale = capacity > limit ? capacity : limit;
  const thresholdPct = Math.min(Math.max(threshold / totalScale, 0), 1);
  const limitPct = Math.min(Math.max(limit / totalScale, 0), 1);
  const compressPct = Math.max(limitPct - thresholdPct, 0);
  const reservePct = Math.max(1 - limitPct, 0);

  return (
    <div
      className="flex w-full flex-col gap-2.5 rounded-lg border px-3.5 py-3.5"
      style={{
        backgroundColor: 'var(--md-sys-color-surface-container-lowest, #F8FAFC)',
        borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
      }}
    >
      <div className="flex w-full flex-wrap items-center justify-between gap-2">
        <span className="text-[12px] font-bold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
          {s.policyDistribution}
        </span>

        <div className="flex flex-wrap items-center gap-2.5">
          <LegendDot color="var(--studio-status-success, #047857)" label={s.policyLegendNormal} />
          <LegendDot color="var(--studio-status-warning, #92400E)" label={s.policyLegendArchive} />
          <LegendDot
            color="color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 50%, transparent)"
            label={s.policyLegendUnused}
          />
        </div>
      </div>

      <div
        className="flex h-2.5 w-full overflow-hidden rounded-full"
        style={{ backgroundColor: 'var(--md-sys-color-surface-container-high, #E2E8F0)' }}
      >
        <div style={{ width: `${thresholdPct * 100}%`, backgroundColor: 'var(--studio-status-success, #047857)' }} />
        {compressPct > 0.001 && (
          <div style={{ width: `${compressPct * 100}%`, backgroundColor: 'var(--studio-status-warning, #92400E)' }} />
        )}
        {reservePct > 0.001 && (
          <div
            style={{
              width: `${reservePct * 100}%`,
              backgroundColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
            }}
          />
        )}
      </div>

      <div className="flex w-full items-center justify-between">
        <span className="text-[10px]" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
          0
        </span>
        <span className="text-[10px] font-bold" style={{ color: 'var(--studio-status-warning, #92400E)' }}>
          {formatTokenDisplay(threshold, s.commonNotSet)}
        </span>
        <span className="text-[10px] font-bold" style={{ color: 'var(--studio-status-info, #0369A1)' }}>
          {formatTokenDisplay(limit, s.commonNotSet)}
        </span>
        <span className="text-[10px]" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
          {formatTokenDisplay(capacity, s.commonNotSet)}
        </span>
      </div>
    </div>
  );
};

/** 图例圆点（1:1 对齐 CMP `PolicyLegendDot`）。 */
const LegendDot: React.FC<{ color: string; label: string }> = ({ color, label }) => (
  <span className="inline-flex items-center gap-1">
    <Circle size={6} style={{ color, fill: color }} />
    <span className="text-[10px] font-medium" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
      {label}
    </span>
  </span>
);

/** 策略保存动作类型（供外部复用）。 */
export type PolicySaveAction = (policy: ModelCompressionPolicy | null) => Promise<boolean> | boolean;

/** 内部导出：压缩策略剪刀图标（用于外部装饰场景）。 */
export const PolicyScissorsIcon = Scissors;
