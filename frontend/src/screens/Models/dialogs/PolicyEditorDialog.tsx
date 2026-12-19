import {
  usePolicyInputs,
  usePolicyValues,
  usePolicyValidation,
  usePolicyInputChanges,
  type PolicyEditorDialogProps,
} from './usePolicyDraft';
import React, { useCallback, useMemo, useState } from 'react';
import { AlertCircle, Gauge, RotateCw } from 'lucide-react';
import { type I18nDictionary } from '../../../i18n';
import { fillTemplate } from '../../../i18n/interpolate';
import { formatCommaNumber, formatTokenDisplay } from '../../../domain/model/providerUtils';
import {
  cleanModelDisplayName, hasCompressionPolicyChanged, PRESET_TABS,
} from '../../../domain/model/policyUtils';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import type { ModelCompressionPolicy, PolicyPresetTab } from '../../../domain/model/types';
import {
  CapacityBarCard,
  CustomFieldCard,
  MetricCard,
  ThresholdSliderCard,
} from './PolicyEditorCards';

export type { PolicyEditorDialogProps };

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

function usePolicySave(
  props: PolicyEditorDialogProps,
  inputs: ReturnType<typeof usePolicyInputs>,
  values: ReturnType<typeof usePolicyValues>,
  validation: ReturnType<typeof usePolicyValidation>,
) {
  const { initialPolicy, hasDefaultPolicy, isCustomModel, onDismiss, onSave } = props;
  const { resolvedDefault, safeOutputReserve, isDefaultMode } = inputs;
  const { displayLimit, displayThreshold, isExactDefault } = values;
  const { isValid } = validation;

  const [saving, setSaving] = useState(false);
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

  return { saving, hasChanges, handleSave };
}

function renderPolicyActions(
  props: PolicyEditorDialogProps,
  inputs: ReturnType<typeof usePolicyInputs>,
  validation: ReturnType<typeof usePolicyValidation>,
  save: ReturnType<typeof usePolicySave>,
) {
  const { onDismiss } = props;
  const { s } = inputs;
  const { validationError, isValid } = validation;
  const { saving, hasChanges, handleSave } = save;

  return (
    <>
      <div className="min-w-0 flex-1 pr-3">
        {validationError ? (
          <div className="flex items-center gap-1.5">
            <AlertCircle size={16} className="shrink-0" style={{ color: 'var(--md-sys-color-error)' }} />
            <span
              className="text-[12px] leading-relaxed"
              style={{ color: 'var(--md-sys-color-error)' }}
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
                  ? 'var(--studio-text-warning)'
                  : 'var(--md-sys-color-on-surface-variant)',
              }}
            />
            <span
              className={`truncate text-[12px] ${hasChanges ? 'font-medium' : ''}`}
              style={{
                color: hasChanges
                  ? 'var(--studio-text-warning)'
                  : 'var(--md-sys-color-on-surface-variant)',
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
  );
}

function renderPolicyFields(
  props: PolicyEditorDialogProps,
  inputs: ReturnType<typeof usePolicyInputs>,
  values: ReturnType<typeof usePolicyValues>,
  validation: ReturnType<typeof usePolicyValidation>,
  changes: ReturnType<typeof usePolicyInputChanges>,
) {
  const { contextWindow } = props;
  const { s, limitMode, thresholdMode, maxLimitText, thresholdText, isCustomMode } = inputs;
  const {
    displayLimit, displayThreshold, thresholdBounds, presetDefaultThreshold,
    handleSliderThresholdChange, thresholdPercent,
  } = values;
  const { limitHelperText, thresholdHelperText } = validation;
  const { handleLimitModeChange, handleThresholdModeChange, updateLimit, updateThreshold } = changes;

  return (
    <>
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
    </>
  );
}

function PolicyPresetSelector({ inputs, changes, isExactDefault }: {
  inputs: ReturnType<typeof usePolicyInputs>;
  changes: ReturnType<typeof usePolicyInputChanges>;
  isExactDefault: boolean;
}) {
  const { s, selectedTab, isDefaultMode, isCustomMode } = inputs;
  const { selectPreset, isPresetAvailable } = changes;
  return (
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

      <span className="text-[12px] leading-relaxed" style={{ color: 'var(--md-sys-color-on-surface-variant)' }}>
        {isDefaultMode && isExactDefault
          ? s.policyDefaultDesc
          : isCustomMode
            ? s.policyCustomDesc
            : s.policyPresetDesc}
      </span>
    </div>
  );
}

export const PolicyEditorDialog: React.FC<PolicyEditorDialogProps> = (props) => {
  const { modelId, modelDisplayName, contextWindow, isCustomModel, onDismiss } = props;

  const inputs = usePolicyInputs(props);
  const { s } = inputs;
  const values = usePolicyValues(props, inputs);
  const { displayLimit, displayThreshold, isExactDefault } = values;
  const validation = usePolicyValidation(props, inputs, values);
  const changes = usePolicyInputChanges(props, inputs, values);
  const save = usePolicySave(props, inputs, values, validation);
  const { saving } = save;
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
        contextWindow != null && inputs.safeLimit !== null
          ? fillTemplate(s.policyModelContext, {
              context: formatCommaNumber(contextWindow),
              output: formatCommaNumber(inputs.plannerOutput),
              available: formatCommaNumber(inputs.safeLimit),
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
        renderPolicyActions(props, inputs, validation, save)
      }
    >
      <PolicyPresetSelector inputs={inputs} changes={changes} isExactDefault={isExactDefault} />

      {renderPolicyFields(props, inputs, values, validation, changes)}

      {isCustomModel && (
        <p className="text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
          {s.policyCliGatewayHelp}
        </p>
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
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 40%, transparent)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 45%, transparent)',
          }}
        >
          <Gauge size={14} className="mt-0.5 shrink-0" style={{ color: 'var(--md-sys-color-primary)' }} />
          <span className="text-[12px] leading-relaxed" style={{ color: 'var(--md-sys-color-on-surface-variant)' }}>
            {s.modelsReasoningConfig}
          </span>
        </div>
      )}
    </StudioDialogScaffold>
  );
};
