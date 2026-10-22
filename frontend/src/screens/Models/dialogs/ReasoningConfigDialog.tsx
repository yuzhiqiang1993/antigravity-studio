import React, { useMemo, useState } from 'react';
import { X, Brain, AlertCircle, Check } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { fillTemplate } from '../providerUtils';
import { StudioModalBackdrop } from '../../../components/StudioModalBackdrop';
import { StudioSwitch } from '../../../components/StudioSwitch';
import {
  customMapping,
  defaultLevels,
  isMappingSupported,
  levelLabel,
  REASONING_LEVEL_ORDER,
  resolveMapping,
} from '../reasoningSupport';
import type { ProviderProtocol, ReasoningConfigDraft, ReasoningLevel } from '../types';

export interface ReasoningConfigDialogProps {
  modelName: string;
  protocol: ProviderProtocol;
  outputTokenLimit?: number | null;
  initialDraft: ReasoningConfigDraft;
  onDismiss: () => void;
  onConfirm: (draft: ReasoningConfigDraft) => void;
}

/**
 * 推理配置弹窗（1:1 对齐 CMP `ReasoningConfigDialog.kt`）。
 *
 * 结构：Header（图标 + 标题 + 模型名）→ 总开关卡片 → 可用档位 2 列网格
 * → 自定义推理参数 → Gemini 专属思考预算 → 校验错误条 → 取消 / 确定。
 */
export const ReasoningConfigDialog: React.FC<ReasoningConfigDialogProps> = ({
  modelName,
  protocol,
  outputTokenLimit,
  initialDraft,
  onDismiss,
  onConfirm,
}) => {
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

  /** 可勾选档位：协议默认档位 + 已配置档位，并按协议支持度过滤（1:1 对齐 CMP 过滤逻辑）。 */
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

  React.useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        onDismiss();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [onDismiss]);

  return (
    <StudioModalBackdrop onDismiss={onDismiss} zIndex={10100}>
      <div
        className="flex max-h-[88vh] w-full flex-col overflow-hidden rounded-3xl border shadow-2xl transition-all duration-200 ease-out"
        style={{
          width: 'min(480px, 94vw)',
          backgroundColor: 'var(--md-sys-color-surface-container-high, #FFFFFF)',
          borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
          color: 'var(--studio-text-primary, #0F172A)',
          boxShadow:
            '0 25px 50px -12px rgba(0, 0, 0, 0.28), 0 0 0 1px color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
        }}
        role="dialog"
        aria-modal="true"
        aria-label={s.reasoningDialogTitle}
      >
        {/* Header */}
        <div className="flex shrink-0 items-center justify-between gap-3 px-5 py-3.5">
          <div className="flex min-w-0 items-center gap-2.5">
            <div
              className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg"
              style={{
                backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 10%, transparent)',
                color: 'var(--md-sys-color-primary, #0284C7)',
              }}
            >
              <Brain size={18} />
            </div>
            <div className="flex min-w-0 flex-col gap-0.5">
              <span className="text-[16px] font-bold leading-tight">{s.reasoningDialogTitle}</span>
              <span
                className="truncate text-[12px]"
                style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
                title={modelName}
              >
                {modelName}
              </span>
            </div>
          </div>

          <button
            type="button"
            onClick={onDismiss}
            aria-label={s.commonClose}
            className="flex h-7 w-7 shrink-0 cursor-pointer items-center justify-center rounded-full transition-colors hover:bg-black/5 dark:hover:bg-white/10"
            style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
          >
            <X size={16} />
          </button>
        </div>

        <div className="h-px w-full shrink-0" style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 40%, transparent)' }} />

        {/* Body */}
        <div className="flex min-h-0 flex-1 flex-col gap-3.5 overflow-y-auto px-5 py-4">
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

                <span className="text-[12px]" style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 75%, transparent)' }}>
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
          )}
        </div>

        <div className="h-px w-full shrink-0" style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 40%, transparent)' }} />

        {/* Footer */}
        <div className="flex shrink-0 items-center justify-end gap-2.5 px-5 py-3">
          <button
            type="button"
            onClick={onDismiss}
            className="h-[34px] cursor-pointer rounded-lg border px-4 text-[12px] font-semibold transition-colors hover:bg-black/5 dark:hover:bg-white/10"
            style={{
              borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)',
              color: 'var(--md-sys-color-on-surface, #0F172A)',
            }}
          >
            {s.commonCancel}
          </button>
          <button
            type="button"
            onClick={handleConfirm}
            className="h-[34px] cursor-pointer rounded-lg px-4 text-[12px] font-semibold transition-all hover:brightness-[1.05] active:scale-[0.98]"
            style={{
              backgroundColor: 'var(--md-sys-color-primary, #0284C7)',
              color: 'var(--md-sys-color-on-primary, #FFFFFF)',
            }}
          >
            {s.commonConfirm}
          </button>
        </div>
      </div>
    </StudioModalBackdrop>
  );
};

/** 弹窗内紧凑输入框（1:1 对齐 CMP `StudioDialogInputField`，固定高度 36px）。 */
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
