import React, { useCallback, useMemo, useState } from 'react';
import { AlertCircle, Gauge, Circle, RotateCw, RotateCcw } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import type { I18nDictionary } from '../../../i18n';
import { fillTemplate, formatCommaNumber, formatTokenDisplay } from '../providerUtils';
import {
  defaultForCustomModel,
  hasCompressionPolicyChanged,
  resolveThresholdSliderBounds,
  type ThresholdSliderBounds,
} from '../policyUtils';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';
import { StudioSegmented } from '../../../components/StudioSegmented';
import { StudioSlider } from '../../../components/StudioSlider';
import type { ModelCompressionPolicy, PolicyInputMode, PolicyPresetTab } from '../types';

/** 策略快捷预设档（1:1 对齐 CMP `PolicyPresetTab`）。 */
interface PresetTabDefinition {
  tab: PolicyPresetTab;
  limitTokens: number | null;
  thresholdTokens: number | null;
}

const PRESET_TABS: PresetTabDefinition[] = [
  { tab: 'DEFAULT', limitTokens: null, thresholdTokens: null },
  { tab: 'K256', limitTokens: 256_000, thresholdTokens: 128_000 },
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
function cleanModelDisplayName(displayName: string | null | undefined, modelId: string): string {
  const raw = displayName?.trim() ? displayName : modelId;
  const cleaned = raw
    .replace(/^p_[0-9a-zA-Z]+-/, '')
    .replace(/^upstream-[0-9a-fA-F-]+-?/, '');
  return cleaned.trim() || raw;
}

/** 依据初始策略反查命中档位：优先匹配滑块安全区间内的预设/默认容量，保留自定义手输。 */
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
  const outputReserve = policy.max_output_tokens || defaultPolicy.max_output_tokens;
  const presetHit = PRESET_TABS.slice(1, -1).find((tab) => {
    if (tab.limitTokens === null || policy.max_token_limit !== tab.limitTokens) return false;
    const bounds = resolveThresholdSliderBounds(tab.limitTokens, outputReserve);
    return policy.token_threshold >= bounds.min && policy.token_threshold <= bounds.max;
  });
  if (presetHit) return presetHit.tab;

  if (policy.max_token_limit === defaultPolicy.max_token_limit) {
    const defaultBounds = resolveThresholdSliderBounds(defaultPolicy.max_token_limit, outputReserve);
    if (policy.token_threshold >= defaultBounds.min && policy.token_threshold <= defaultBounds.max) {
      return 'DEFAULT';
    }
  }
  return 'CUSTOM';
}

export interface PolicyEditorDialogProps {
  modelId: string;
  modelDisplayName?: string | null;
  initialPolicy?: ModelCompressionPolicy | null;
  defaultPolicy?: ModelCompressionPolicy | null;
  hasDefaultPolicy?: boolean;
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
 * → 容量分布条 → Footer（校验错误 / 重启提示 + 取消 / 保存）。
 */
export const PolicyEditorDialog: React.FC<PolicyEditorDialogProps> = ({
  modelId,
  modelDisplayName,
  initialPolicy,
  defaultPolicy,
  hasDefaultPolicy,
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
    initialPolicy || defaultPolicy ? 'TOKENS' : 'PERCENT',
  );
  const [maxLimitText, setMaxLimitText] = useState(() =>
    String((initialPolicy ?? resolvedDefault).max_token_limit),
  );
  const [thresholdText, setThresholdText] = useState(() =>
    initialPolicy || defaultPolicy
      ? String((initialPolicy ?? resolvedDefault).token_threshold)
      : '54',
  );

  const isDefaultMode = selectedTab === 'DEFAULT';
  const isCustomMode = selectedTab === 'CUSTOM';

  /** 会话容量上限（预设模式取对应容量，自定义模式按上下文或数值解析）。 */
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

  /** 压缩预备线（支持预设模式下通过滑块灵活调整，以及自定义模式下按百分比或数值输入）。 */
  const displayThreshold = useMemo(() => {
    if (thresholdMode === 'PERCENT') {
      const trimmed = thresholdText.trim();
      if (!/^\d+$/.test(trimmed)) return 0;
      const pct = Number.parseInt(trimmed, 10);
      if (pct <= 0 || pct >= 100) return 0;
      return Math.max(Math.floor((displayLimit * pct) / 100), 0);
    }
    return parseTokenOrSuffix(thresholdText) ?? 0;
  }, [thresholdMode, thresholdText, displayLimit]);

  const thresholdBounds = useMemo(
    () => resolveThresholdSliderBounds(displayLimit, safeOutputReserve),
    [displayLimit, safeOutputReserve],
  );

  const presetDefaultThreshold = useMemo(() => {
    if (isDefaultMode) return resolvedDefault.token_threshold;
    const preset = PRESET_TABS.find((item) => item.tab === selectedTab);
    return preset?.thresholdTokens ?? resolvedDefault.token_threshold;
  }, [isDefaultMode, selectedTab, resolvedDefault]);

  const handleSliderThresholdChange = useCallback((nextValue: number) => {
    setThresholdMode('TOKENS');
    setThresholdText(String(nextValue));
  }, []);

  const thresholdPercent = displayLimit > 0
    ? Math.round((displayThreshold / displayLimit) * 100)
    : 0;

  const isExactDefault =
    displayLimit === resolvedDefault.max_token_limit &&
    displayThreshold === resolvedDefault.token_threshold &&
    safeOutputReserve === resolvedDefault.max_output_tokens;

  const validationError = useMemo(() => {
    if (isDefaultMode && isExactDefault) return null;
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
  }, [isDefaultMode, isExactDefault, displayLimit, displayThreshold, contextWindow, safeOutputReserve, s]);

  const isValid = (isDefaultMode && isExactDefault) || validationError === null;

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
    } else if (tab === 'DEFAULT') {
      setLimitMode('TOKENS');
      setThresholdMode('TOKENS');
      setMaxLimitText(String(resolvedDefault.max_token_limit));
      setThresholdText(String(resolvedDefault.token_threshold));
    }
  }, [resolvedDefault]);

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

  const policyToSave = useMemo((): ModelCompressionPolicy | null => {
    if (isDefaultMode && isExactDefault) return null;
    return {
      ...resolvedDefault,
      enabled: true,
      token_threshold: displayThreshold,
      max_token_limit: displayLimit,
      max_output_tokens: safeOutputReserve,
      strategy: resolvedDefault.strategy || 'CHECKPOINT_STRATEGY_SAME_MODEL',
    };
  }, [isDefaultMode, isExactDefault, resolvedDefault, displayThreshold, displayLimit, safeOutputReserve]);

  const hasChanges = useMemo(
    () =>
      isValid &&
      hasCompressionPolicyChanged({
        nextPolicy: policyToSave,
        initialPolicy,
        defaultPolicy: resolvedDefault,
        isCustomModel,
        hasDefaultPolicy,
      }),
    [isValid, policyToSave, initialPolicy, resolvedDefault, isCustomModel, hasDefaultPolicy],
  );

  const handleSave = useCallback(async () => {
    if (saving) return;
    setSaving(true);
    try {
      const shouldClose = await onSave(policyToSave);
      if (shouldClose) onDismiss();
    } finally {
      setSaving(false);
    }
  }, [saving, policyToSave, onSave, onDismiss]);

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
    <StudioDialogScaffold
      title={
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <span className="text-base font-bold leading-tight">{s.modelsCompressionPolicy}</span>
          <span
            className="truncate rounded px-2 py-0.5 text-[10px] font-bold border studio-badge-active"
            title={cleanDisplayName}
          >
            {cleanDisplayName}
          </span>
        </div>
      }
      subtitle={
        contextWindow !== undefined && contextWindow !== null
          ? fillTemplate(s.policyModelContext, {
              context: formatTokenDisplay(contextWindow, s.commonNotSet),
            })
          : undefined
      }
      maxWidth={840}
      maxHeight="90vh"
      zIndex={9100}
      onDismiss={() => { if (!saving) onDismiss(); }}
      disableBackdropClose={saving}
      disableEscapeKey={saving}
      actionsClassName="justify-between"
      contentClassName="flex flex-col gap-3.5"
      actions={
        <>
          <div className="min-w-0 flex-1 pr-3">
            {validationError ? (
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
            ) : (
              <div className="flex items-center gap-1.5">
                <RotateCw
                  size={14}
                  className="shrink-0"
                  style={{
                    color: hasChanges
                      ? 'var(--studio-text-warning, #78350F)'
                      : 'var(--md-sys-color-on-surface-variant, #475569)',
                  }}
                />
                <span
                  className={`truncate text-[12px] ${hasChanges ? 'font-medium' : ''}`}
                  style={{
                    color: hasChanges
                      ? 'var(--studio-text-warning, #78350F)'
                      : 'var(--md-sys-color-on-surface-variant, #475569)',
                  }}
                  title={hasChanges ? s.policyRestartHostModifiedHint : s.policyRestartHostHint}
                >
                  {hasChanges ? s.policyRestartHostModifiedHint : s.policyRestartHostHint}
                </span>
              </div>
            )}
          </div>

          <div className="flex shrink-0 items-center gap-2.5">
            <StudioButton
              variant="outlined"
              size="sm"
              onClick={onDismiss}
              disabled={saving}
            >
              {s.commonCancel}
            </StudioButton>
            <StudioButton
              variant="primary"
              size="sm"
              onClick={handleSave}
              disabled={!isValid || saving}
            >
              {s.policySaveStrategy}
            </StudioButton>
          </div>
        </>
      }
    >
      {/* 预设分段选择器 */}
          <div className="flex flex-col gap-1.5">
            <StudioSegmented<PolicyPresetTab>
              size="md"
              equalWidth
              value={selectedTab}
              onChange={selectPreset}
              options={PRESET_TABS.map((definition) => ({
                value: definition.tab,
                label: presetLabel(definition.tab, s),
                disabled: !isPresetAvailable(definition.tab),
              }))}
            />

            <span className="text-[12px] leading-relaxed" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
              {isDefaultMode && isExactDefault
                ? s.policyDefaultDesc
                : isCustomMode
                  ? s.policyCustomDesc
                  : s.policyPresetDesc}
            </span>
          </div>

          {/* 参数卡片 */}
          {!isCustomMode ? (
            <div className="flex flex-col gap-3.5 sm:flex-row sm:items-stretch">
              <MetricCard
                title={s.policyContextLimit}
                value={displayLimit}
                badgeText={formatTokenDisplay(displayLimit, s.commonNotSet)}
                description={s.policyContextLimitHelp}
                helperText={[
                  fillTemplate(s.policyBufferSummary, {
                    buffer: formatTokenDisplay(Math.max(displayLimit - displayThreshold, 0), s.commonNotSet),
                  }),
                  contextWindow && contextWindow > 0
                    ? fillTemplate(s.policyWindowPercent, {
                        pct: `${Math.round((displayLimit / contextWindow) * 1000) / 10}`,
                      })
                    : null,
                ]
                  .filter(Boolean)
                  .join(' · ')}
              />
              <ThresholdSliderCard
                title={s.policyCheckpoint}
                value={displayThreshold}
                percent={thresholdPercent}
                bounds={thresholdBounds}
                defaultThreshold={presetDefaultThreshold}
                description={s.policyCheckpointHelp}
                onChange={handleSliderThresholdChange}
                s={s}
              />
            </div>
          ) : (
            <div className="flex flex-col gap-3.5 sm:flex-row">
              <CustomFieldCard
                title={s.policyContextLimit}
                badgeText={formatTokenDisplay(displayLimit, s.commonNotSet)}
                description={s.policyContextLimitHelp}
                unit={limitMode}
                onUnitChange={handleLimitModeChange}
                inputValue={maxLimitText}
                onValueChange={updateLimit}
                helperText={limitHelperText}
              />
              <CustomFieldCard
                title={s.policyCheckpoint}
                badgeText={`${formatTokenDisplay(displayThreshold, s.commonNotSet)} (${thresholdPercent}%)`}
                description={s.policyCheckpointHelp}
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
              <span className="text-[12px] leading-relaxed" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
                {s.modelsReasoningConfig}
              </span>
            </div>
          )}
    </StudioDialogScaffold>
  );
};

/** 预设模式只读容量卡片。 */
const MetricCard: React.FC<{
  title: string;
  value: number;
  badgeText: string;
  description?: string;
  helperText?: string;
}> = ({ title, value, badgeText, description, helperText }) => (
  <div
    className="flex flex-1 flex-col justify-between gap-2.5 rounded-[10px] border px-3.5 py-3"
    style={{
      backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 45%, transparent)',
      borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 60%, transparent)',
    }}
  >
    <div className="flex flex-col gap-1.5">
      <div className="flex h-5 items-center justify-between gap-2">
        <span className="text-[11px] font-medium" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
          {title}
        </span>
        <span
          className="rounded-md px-1.5 py-0.5 text-[10px] font-bold tabular-nums"
          style={{
            backgroundColor: 'var(--md-sys-color-primary-container, #E0F2FE)',
            color: 'var(--md-sys-color-on-primary-container, #075985)',
          }}
        >
          {badgeText}
        </span>
      </div>
      <span className="text-[17px] font-bold tabular-nums" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
        {formatCommaNumber(value)}
      </span>
      {description && (
        <p className="text-[11.5px] leading-relaxed" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
          {description}
        </p>
      )}
    </div>
    {helperText && (
      <span className="flex h-6 items-center text-[11.5px] tabular-nums" style={{ color: 'var(--studio-text-tertiary, #475569)' }}>
        {helperText}
      </span>
    )}
  </div>
);

/** 预设模式可调压缩预备线卡片：在 50K 到保留 128K 缓冲上限之间拖动或一键定位。 */
const ThresholdSliderCard: React.FC<{
  title: string;
  value: number;
  percent: number;
  bounds: ThresholdSliderBounds;
  defaultThreshold: number;
  description?: string;
  onChange: (nextValue: number) => void;
  s: I18nDictionary;
}> = ({ title, value, percent, bounds, defaultThreshold, description, onChange, s }) => {
  const sliderValue = Math.min(Math.max(value, bounds.min), bounds.snappedMax);
  const canReset = value !== defaultThreshold && defaultThreshold >= bounds.min && defaultThreshold <= bounds.max;
  const isAtMin = value === bounds.min;
  const isAtMax = value === bounds.snappedMax;

  return (
    <div
      className="flex flex-1 flex-col justify-between gap-2.5 rounded-[10px] border px-3.5 py-3"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 45%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 60%, transparent)',
      }}
    >
      <div className="flex flex-col gap-1.5">
        <div className="flex h-5 items-center justify-between gap-2">
          <div className="flex items-center gap-1.5 min-w-0">
            <span className="truncate text-[11px] font-medium" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
              {title}
            </span>
            {canReset && (
              <button
                type="button"
                onClick={() => onChange(defaultThreshold)}
                className="inline-flex cursor-pointer items-center gap-0.5 rounded px-1 py-0.5 text-[10px] font-medium transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_12%,transparent)]"
                style={{ color: 'var(--studio-text-accent, #075985)' }}
              >
                <RotateCcw size={10} />
                <span>{s.policyResetThreshold}</span>
              </button>
            )}
          </div>
          <span
            className="shrink-0 rounded-md px-1.5 py-0.5 text-[10px] font-bold tabular-nums"
            style={{
              backgroundColor: 'var(--md-sys-color-primary-container, #E0F2FE)',
              color: 'var(--md-sys-color-on-primary-container, #075985)',
            }}
          >
            {`${formatTokenDisplay(value, s.commonNotSet)} · ${percent}%`}
          </span>
        </div>

        <div className="flex items-baseline justify-between gap-2">
          <span className="text-[17px] font-bold tabular-nums" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
            {formatCommaNumber(value)}
          </span>
          <div className="flex shrink-0 items-center gap-1 text-[10.5px] tabular-nums">
            <button
              type="button"
              onClick={() => onChange(bounds.min)}
              className={`cursor-pointer rounded px-1.5 py-0.5 font-medium transition-colors ${
                isAtMin ? 'font-semibold' : 'hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_8%,transparent)]'
              }`}
              style={{
                backgroundColor: isAtMin
                  ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 14%, transparent)'
                  : 'transparent',
                color: isAtMin ? 'var(--studio-text-accent, #075985)' : 'var(--studio-text-tertiary, #475569)',
              }}
            >
              {formatTokenDisplay(bounds.min, s.commonNotSet)}
            </button>
            <span style={{ color: 'var(--studio-text-muted, #64748B)' }}>~</span>
            <button
              type="button"
              onClick={() => onChange(bounds.snappedMax)}
              className={`cursor-pointer rounded px-1.5 py-0.5 font-medium transition-colors ${
                isAtMax ? 'font-semibold' : 'hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_8%,transparent)]'
              }`}
              style={{
                backgroundColor: isAtMax
                  ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 14%, transparent)'
                  : 'transparent',
                color: isAtMax ? 'var(--studio-text-accent, #075985)' : 'var(--studio-text-tertiary, #475569)',
              }}
            >
              {fillTemplate(s.policyMaxShort, { value: formatTokenDisplay(bounds.snappedMax, s.commonNotSet) })}
            </button>
          </div>
        </div>

        {description && (
          <p className="text-[11.5px] leading-relaxed" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
            {description}
          </p>
        )}
      </div>

      <StudioSlider
        min={bounds.min}
        max={bounds.snappedMax}
        step={bounds.step}
        value={sliderValue}
        disabled={bounds.snappedMax <= bounds.min}
        onChange={onChange}
        ariaLabel={title}
        formatValue={(next) => formatTokenDisplay(next, s.commonNotSet)}
      />
    </div>
  );
};

/** 自定义模式智能输入卡片（1:1 对齐 CMP `PolicyCustomFieldCard`）。 */
const CustomFieldCard: React.FC<{
  title: string;
  badgeText: string;
  description?: string;
  unit: PolicyInputMode;
  onUnitChange: (mode: PolicyInputMode) => void;
  inputValue: string;
  onValueChange: (value: string) => void;
  helperText: string;
}> = ({ title, badgeText, description, unit, onUnitChange, inputValue, onValueChange, helperText }) => {
  const [focused, setFocused] = useState(false);

  return (
    <div
      className="flex flex-1 flex-col justify-between gap-2.5 rounded-xl border px-3.5 py-3.5"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 45%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 60%, transparent)',
      }}
    >
      <div className="flex flex-col gap-1.5">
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

        {description && (
          <p className="text-[11.5px] leading-relaxed" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
            {description}
          </p>
        )}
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
          <LegendDot color="var(--studio-badge-success-dot, #065F46)" label={s.policyLegendNormal} />
          <LegendDot color="var(--studio-badge-warning-dot, #92400E)" label={s.policyLegendArchive} />
          <LegendDot
            color="var(--studio-text-muted, #4B5B70)"
            label={s.policyLegendUnused}
          />
        </div>
      </div>

      <div
        className="flex h-2.5 w-full overflow-hidden rounded-full"
        style={{ backgroundColor: 'var(--md-sys-color-surface-container-high, #E2E8F0)' }}
      >
        <div style={{ width: `${thresholdPct * 100}%`, backgroundColor: 'var(--studio-badge-success-dot, #065F46)' }} />
        {compressPct > 0.001 && (
          <div style={{ width: `${compressPct * 100}%`, backgroundColor: 'var(--studio-badge-warning-dot, #92400E)' }} />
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
        <span className="text-[10px]" style={{ color: 'var(--studio-text-tertiary, #475569)' }}>
          0
        </span>
        <span className="text-[10px] font-bold" style={{ color: 'var(--studio-text-warning, #78350F)' }}>
          {formatTokenDisplay(threshold, s.commonNotSet)}
        </span>
        <span className="text-[10px] font-bold" style={{ color: 'var(--studio-text-info, #075985)' }}>
          {formatTokenDisplay(limit, s.commonNotSet)}
        </span>
        <span className="text-[10px]" style={{ color: 'var(--studio-text-tertiary, #475569)' }}>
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
