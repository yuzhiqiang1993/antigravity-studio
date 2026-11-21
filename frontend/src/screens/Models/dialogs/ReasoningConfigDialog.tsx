import React, { useMemo, useState } from 'react';
import { Brain, AlertCircle, Check } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { fillTemplate } from '../../../domain/model/providerUtils';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';
import { StudioSwitch } from '../../../components/StudioSwitch';
import {
  customMapping,
  defaultLevels,
  isMappingSupported,
  levelLabel,
  REASONING_LEVEL_ORDER,
  resolveMapping,
} from '../reasoningSupport';
import type { ProviderProtocol, ReasoningConfigDraft, ReasoningLevel } from '../../../domain/model/types';

export interface ReasoningConfigDialogProps {
  modelName: string;
  protocol: ProviderProtocol;
  outputTokenLimit?: number | null;
  initialDraft: ReasoningConfigDraft;
  onDismiss: () => void;
  onConfirm: (draft: ReasoningConfigDraft) => void;
}

/**
 * 推理配置弹窗。
 *
 * 结构：Header（图标 + 标题 + 模型名）→ 总开关卡片 → 可用档位 2 列网格
 * → 自定义推理参数 → Gemini 专属思考预算 → 校验错误条 → 取消 / 确定。
 */

function useReasoningDraft(props: ReasoningConfigDialogProps) {
  const { protocol, outputTokenLimit, initialDraft } = props;

  const { s } = useTranslation();

  const [enabled, setEnabled] = useState(initialDraft.enabled);
  const [selectedLevels, setSelectedLevels] = useState<ReasoningLevel[]>(initialDraft.levels);
  const [customValue, setCustomValue] = useState(initialDraft.customValue ?? '');
  const [thinkingBudget, setThinkingBudget] = useState(
    initialDraft.thinkingBudget !== undefined && initialDraft.thinkingBudget !== null
      ? String(initialDraft.thinkingBudget)
      : '',
  );
  const [minThinkingBudget, setMinThinkingBudget] = useState(
    initialDraft.minThinkingBudget !== undefined && initialDraft.minThinkingBudget !== null
      ? String(initialDraft.minThinkingBudget)
      : '',
  );
  const [validationError, setValidationError] = useState<string | null>(null);

  /** 可勾选档位：协议默认档位 + 已配置档位，并按协议支持度过滤。 */
  const selectableLevels = useMemo(() => {
    const isBudgetOnlyConfig =
      initialDraft.levels.length === 0 &&
      Object.keys(initialDraft.mappings).length === 0 &&
      (initialDraft.thinkingBudget !== undefined && initialDraft.thinkingBudget !== null ||
        initialDraft.minThinkingBudget !== undefined && initialDraft.minThinkingBudget !== null);

    const candidates = isBudgetOnlyConfig ? [] : defaultLevels(protocol);
    const merged = Array.from(new Set<ReasoningLevel>([...candidates, ...initialDraft.levels]));

    return merged
      .filter((level) => {
        const configured = initialDraft.mappings[level];
        if (configured) return isMappingSupported(protocol, configured, outputTokenLimit ?? null);
        const suggested = resolveMapping(protocol, level, initialDraft.mappings, outputTokenLimit ?? null);
        return suggested !== null;
      })
      .sort((a, b) => REASONING_LEVEL_ORDER.indexOf(a) - REASONING_LEVEL_ORDER.indexOf(b));
  }, [protocol, outputTokenLimit, initialDraft]);

  const customPlaceholder = useMemo(() => {
    switch (protocol) {
      case 'openai_chat_completions':
      case 'openai_responses':
        return 'high / xhigh';
      case 'anthropic_messages':
        return 'adaptive / 16384';
      default:
        return 'high / 8192';
    }
  }, [protocol]);

  return {
    s, enabled, setEnabled, selectedLevels, setSelectedLevels, customValue, setCustomValue,
    thinkingBudget, setThinkingBudget, minThinkingBudget, setMinThinkingBudget,
    validationError, setValidationError, selectableLevels, customPlaceholder,
  };
}

function useReasoningConfirmation(props: ReasoningConfigDialogProps, draft: ReturnType<typeof useReasoningDraft>) {
  const { protocol, outputTokenLimit, initialDraft, onConfirm } = props;
  const {
    s, enabled, selectedLevels, customValue, thinkingBudget, minThinkingBudget,
    setValidationError,
  } = draft;

  const handleConfirm = () => {
    setValidationError(null);

    if (!enabled) {
      onConfirm({
        enabled: false,
        levels: [],
        customValue: null,
        thinkingBudget: null,
        minThinkingBudget: null,
        mappings: {},
        configuredSupported: false,
      });
      return;
    }

    const parseBudget = (value: string, label: string): number | null | undefined => {
      if (value.trim() === '') return null;
      if (!/^-?\d+$/.test(value.trim())) {
        setValidationError(fillTemplate(s.reasoningMustBeInteger, { label }));
        return undefined;
      }
      return Number.parseInt(value.trim(), 10);
    };

    const budget = parseBudget(thinkingBudget, s.reasoningBudget);
    if (budget === undefined) return;
    const minBudget = parseBudget(minThinkingBudget, s.reasoningMinBudget);
    if (minBudget === undefined) return;

    if (protocol === 'gemini_generate_content') {
      if (budget !== null && budget < -1) {
        setValidationError(s.reasoningGeminiBudgetValidation);
        return;
      }
      if (minBudget !== null && minBudget <= 0) {
        setValidationError(s.reasoningMinBudgetMustPositive);
        return;
      }
      if (budget !== null && budget > 0 && minBudget !== null && minBudget > budget) {
        setValidationError(s.reasoningMinBudgetExceedsBudget);
        return;
      }
    }

    if (protocol !== 'gemini_generate_content' && (budget !== null || minBudget !== null)) {
      setValidationError(s.reasoningOnlyGeminiSupportsBudget);
      return;
    }

    const custom = customValue.trim() === '' ? null : customValue.trim();
    if (custom !== null && customMapping(protocol, custom, outputTokenLimit ?? null) === null) {
      setValidationError(s.reasoningCustomValueInvalid);
      return;
    }

    const invalidLevel = selectedLevels.find(
      (level) => resolveMapping(protocol, level, initialDraft.mappings, outputTokenLimit ?? null) === null,
    );
    if (invalidLevel) {
      setValidationError(fillTemplate(s.reasoningLevelInvalid, { level: levelLabel(invalidLevel) }));
      return;
    }

    if (selectedLevels.length === 0 && custom === null && budget === null && minBudget === null) {
      setValidationError(s.reasoningSelectAtLeastOne);
      return;
    }

    onConfirm({
      ...initialDraft,
      enabled: true,
      levels: selectedLevels,
      customValue: custom,
      thinkingBudget: budget,
      minThinkingBudget: minBudget,
    });
  };

  return { handleConfirm };
}

function renderReasoningLevels(draft: ReturnType<typeof useReasoningDraft>) {
  const { s, selectedLevels, setSelectedLevels, setValidationError, selectableLevels } = draft;

  return (
    <div className="flex flex-col gap-2">
      <span className="text-[12px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
        {s.reasoningAvailableLevels}
      </span>

      <div className="grid grid-cols-2 gap-2">
        {selectableLevels.map((level) => {
          const isSelected = selectedLevels.includes(level);
          return (
            <button
              key={level}
              type="button"
              onClick={() => {
                setSelectedLevels((current) =>
                  isSelected ? current.filter((item) => item !== level) : [...current, level],
                );
                setValidationError(null);
              }}
              className={`flex h-[38px] cursor-pointer items-center justify-between gap-2 rounded-lg border px-2.5 text-[12px] transition-all duration-150 ${
                isSelected ? 'font-bold' : 'font-medium'
              }`}
              style={{
                backgroundColor: isSelected
                  ? 'color-mix(in srgb, var(--md-sys-color-primary-container, #E0F2FE) 85%, transparent)'
                  : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 40%, transparent)',
                borderColor: isSelected
                  ? 'var(--md-sys-color-primary, #0284C7)'
                  : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
                borderWidth: isSelected ? 2 : 1,
                color: isSelected
                  ? 'var(--md-sys-color-on-primary-container, #075985)'
                  : 'var(--md-sys-color-on-surface, #0F172A)',
              }}
            >
              <span className="truncate">{levelLabel(level)}</span>
              {isSelected && (
                <span
                  className="flex h-4 w-4 shrink-0 items-center justify-center rounded-full"
                  style={{ backgroundColor: 'var(--md-sys-color-primary, #0284C7)' }}
                >
                  <Check size={12} style={{ color: 'var(--md-sys-color-on-primary, #FFFFFF)' }} />
                </span>
              )}
            </button>
          );
        })}
      </div>
    </div>
  );
}

function renderReasoningParameters(props: ReasoningConfigDialogProps, draft: ReturnType<typeof useReasoningDraft>) {
  const { protocol } = props;
  const {
    s, customValue, setCustomValue, thinkingBudget, setThinkingBudget, minThinkingBudget,
    setMinThinkingBudget, validationError, setValidationError, customPlaceholder,
  } = draft;

  return (
    <>
      {/* 自定义推理参数 */}
      <div className="flex flex-col gap-1.5">
        <div className="flex items-center gap-1.5">
          <span className="text-[12px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
            {s.reasoningCustomValue}
          </span>
          <span
            className="rounded px-1.5 py-0.5 text-[10px] font-medium"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-on-surface, #0F172A) 6%, transparent)',
              color: 'var(--md-sys-color-on-surface-variant, #475569)',
            }}
          >
            {s.reasoningOptional}
          </span>
        </div>

        <DialogInputField
          value={customValue}
          onValueChange={(next) => {
            setCustomValue(next);
            setValidationError(null);
          }}
          placeholder={customPlaceholder}
        />

        <span className="text-[12px]" style={{ color: 'var(--studio-text-muted, #4B5B70)' }}>
          {s.reasoningCustomValueDesc}
        </span>
      </div>

      {/* Gemini 思考预算 */}
      {protocol === 'gemini_generate_content' && (
        <div className="flex flex-col gap-2.5 sm:flex-row">
          <div className="flex flex-1 flex-col gap-1.5">
            <span className="text-[12px] font-medium" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
              {s.reasoningDefaultBudget}
            </span>
            <DialogInputField
              value={thinkingBudget}
              onValueChange={(next) => {
                setThinkingBudget(next);
                setValidationError(null);
              }}
              placeholder={s.reasoningDynamicBudgetPlaceholder}
            />
          </div>
          <div className="flex flex-1 flex-col gap-1.5">
            <span className="text-[12px] font-medium" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
              {s.reasoningMinBudgetTitle}
            </span>
            <DialogInputField
              value={minThinkingBudget}
              onValueChange={(next) => {
                setMinThinkingBudget(next);
                setValidationError(null);
              }}
              placeholder="1024"
            />
          </div>
        </div>
      )}

      {/* 校验错误 */}
      {validationError && (
        <div
          className="flex w-full items-center gap-1.5 rounded-md border px-2.5 py-2"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-error-container, #FEE2E2) 50%, transparent)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-error, #B91C1C) 35%, transparent)',
          }}
        >
          <AlertCircle size={16} className="shrink-0" style={{ color: 'var(--md-sys-color-error, #B91C1C)' }} />
          <span className="text-[12px]" style={{ color: 'var(--md-sys-color-error, #B91C1C)' }}>
            {validationError}
          </span>
        </div>
      )}
    </>
  );
}

export const ReasoningConfigDialog: React.FC<ReasoningConfigDialogProps> = (props) => {
  const { modelName, onDismiss } = props;

  const draft = useReasoningDraft(props);
  const { s, enabled, setEnabled, setValidationError } = draft;
  const confirmation = useReasoningConfirmation(props, draft);
  const { handleConfirm } = confirmation;
  return (
    <StudioDialogScaffold
      title={s.reasoningDialogTitle}
      subtitle={modelName}
      icon={<Brain size={18} />}
      maxWidth={480}
      zIndex={10100}
      onDismiss={onDismiss}
      contentClassName="flex flex-col gap-3.5"
      actions={
        <>
          <StudioButton
            variant="outlined"
            size="sm"
            onClick={onDismiss}
          >
            {s.commonCancel}
          </StudioButton>
          <StudioButton
            variant="primary"
            size="sm"
            onClick={handleConfirm}
          >
            {s.commonConfirm}
          </StudioButton>
        </>
      }
    >
      {/* 总开关卡片 */}
          <div
            className="flex w-full items-center justify-between gap-3 rounded-[10px] border px-3.5 py-2.5"
            style={{
              backgroundColor: enabled
                ? 'color-mix(in srgb, var(--md-sys-color-primary-container, #E0F2FE) 55%, transparent)'
                : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 45%, transparent)',
              borderColor: enabled
                ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 40%, transparent)'
                : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
            }}
          >
            <div className="flex min-w-0 flex-col gap-0.5">
              <span className="text-[14px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
                {s.reasoningEnableTitle}
              </span>
              <span className="text-[12px]" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
                {s.reasoningEnableSubtitle}
              </span>
            </div>

            <StudioSwitch
              checked={enabled}
              onChange={(next) => {
                setEnabled(next);
                setValidationError(null);
              }}
            />
          </div>

          {enabled && (
            <>
              {/* 可用推理档位 */}
              {renderReasoningLevels(draft)}
              {renderReasoningParameters(props, draft)}
            </>
          )}
    </StudioDialogScaffold>
  );
};

/** 弹窗内紧凑输入框。 */
const DialogInputField: React.FC<{
  value: string;
  onValueChange: (value: string) => void;
  placeholder?: string;
}> = ({ value, onValueChange, placeholder = '' }) => {
  const [focused, setFocused] = useState(false);

  return (
    <input
      value={value}
      placeholder={placeholder}
      onChange={(event) => onValueChange(event.target.value)}
      onFocus={() => setFocused(true)}
      onBlur={() => setFocused(false)}
      className="h-9 w-full rounded-lg border px-2.5 text-[12px] outline-none transition-colors"
      style={{
        backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
        borderColor: focused
          ? 'var(--md-sys-color-primary, #0284C7)'
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 55%, transparent)',
        borderWidth: focused ? 2 : 1,
        color: 'var(--md-sys-color-on-surface, #0F172A)',
      }}
    />
  );
};
