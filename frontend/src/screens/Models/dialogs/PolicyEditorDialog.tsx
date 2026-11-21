import React, { useCallback, useMemo, useState } from 'react';
import { AlertCircle, Gauge, RotateCw } from 'lucide-react';
import { useTranslation, type I18nDictionary } from '../../../i18n';
import { fillTemplate, formatCommaNumber, formatTokenDisplay } from '../../../domain/model/providerUtils';
import {
  cleanModelDisplayName,
  defaultForCustomModel,
  detectPresetTab,
  hasCompressionPolicyChanged,
  MAX_TOKEN_VALUE,
  parseTokenOrSuffix,
  PRESET_TABS,
  resolveThresholdSliderBounds,
} from '../../../domain/model/policyUtils';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';
import { StudioSegmented } from '../../../components/StudioSegmented';
import type { ModelCompressionPolicy, PolicyInputMode, PolicyPresetTab } from '../../../domain/model/types';
import {
  CapacityBarCard,
  CustomFieldCard,
  MetricCard,
  ThresholdSliderCard,
} from './PolicyEditorCards';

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

      <CapacityBarCard
        threshold={displayThreshold}
        limit={displayLimit}
        capacity={contextWindow ?? displayLimit * 2}
      />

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
