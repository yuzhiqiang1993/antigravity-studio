import React, { useEffect, useState } from 'react';
import {
  ChevronDown,
  Trash2,
  Pencil,
  Check,
} from 'lucide-react';
import { useTranslation } from '../../../i18n';
import {
  StudioDropdownMenu,
  StudioDropdownMenuItem,
  StudioMenuDivider,
} from '../../../components/StudioMenu';
import { fillTemplate, formatTokenDisplay, INPUT_TOKEN_LIMIT_OPTIONS, OUTPUT_TOKEN_LIMIT_OPTIONS } from '../providerUtils';
import type { CatalogModelConfig, ProviderProtocol } from '../types';
import { CustomTokenInputDialog } from './CustomTokenInputDialog';

/** 模型目录行卡片（对齐 CMP `CatalogModelRowCard.kt`，额外提供删除操作）。 */
export const CatalogModelRowCard: React.FC<{
  config: CatalogModelConfig;
  isChecked: boolean;
  isSingleMode: boolean;
  protocol: ProviderProtocol;
  onToggleCheck: () => void;
  onConfigureReasoning: () => void;
  onUpdateModelConfig: (config: CatalogModelConfig) => void;
  onRemoveModel: () => void;
  onTestModel: () => void;
}> = ({
  config,
  isChecked,
  isSingleMode,
  protocol,
  onToggleCheck,
  onConfigureReasoning,
  onUpdateModelConfig,
  onRemoveModel,
  onTestModel,
}) => {
  const { s } = useTranslation();
  const [inputMenuOpen, setInputMenuOpen] = useState(false);
  const [outputMenuOpen, setOutputMenuOpen] = useState(false);
  const [tokenDialogTarget, setTokenDialogTarget] = useState<'input' | 'output' | null>(null);
  const [customValue, setCustomValue] = useState('');
  const [isEditingName, setIsEditingName] = useState(false);
  const [nameDraft, setNameDraft] = useState(config.name);

  useEffect(() => {
    setNameDraft(config.name);
  }, [config.name]);

  const commitNameEdit = () => {
    const trimmed = nameDraft.trim();
    const finalName = trimmed !== '' ? trimmed : config.id;
    if (finalName !== config.name) {
      onUpdateModelConfig({ ...config, name: finalName });
    }
    setIsEditingName(false);
  };

  const isInputMissing = isChecked && (!config.inputTokenLimit || config.inputTokenLimit <= 0);
  const isOutputMissing = isChecked && (!config.outputTokenLimit || config.outputTokenLimit <= 0);

  const reasoningLabel = (() => {
    if (!config.isReasoning) return s.modelsReasoningConfig;
    const ordered = (['LOW', 'MEDIUM', 'HIGH', 'X_HIGH', 'MAX', 'ADAPTIVE'] as const).filter((level) =>
      config.reasoningDraft.levels.includes(level),
    );
    const levelsStr =
      ordered.length > 0
        ? ordered
            .map((level) =>
              level === 'X_HIGH' ? 'X-High' : level.charAt(0) + level.slice(1).toLowerCase(),
            )
            .join(' · ')
        : config.reasoningDraft.customValue ?? null;
    return levelsStr ? `${s.modelsReasoning} · ${levelsStr}` : s.modelsReasoning;
  })();

  return (
    <div
      className="flex w-full flex-col gap-2.5 rounded-xl border px-3.5 py-3 transition-colors duration-150"
      style={{
        backgroundColor: isChecked
          ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 4%, transparent)'
          : 'var(--md-sys-color-surface, #FFFFFF)',
        borderColor: isChecked
          ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 45%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)',
      }}
    >
      {/* 顶行 */}
      <div className="flex w-full items-center justify-between gap-2.5">
        <div className="flex min-w-0 flex-1 items-center gap-2.5">
          {!isSingleMode && (
            <button
              type="button"
              onClick={onToggleCheck}
              className="flex h-[22px] w-[22px] shrink-0 cursor-pointer items-center justify-center rounded-lg border-2 transition-all"
              style={{
                backgroundColor: isChecked ? 'var(--md-sys-color-primary, #0284C7)' : 'var(--md-sys-color-surface, #FFFFFF)',
                borderColor: isChecked
                  ? 'var(--md-sys-color-primary, #0284C7)'
                  : 'color-mix(in srgb, var(--md-sys-color-outline, #94A3B8) 75%, transparent)',
                borderWidth: isChecked ? 1 : 2,
              }}
              aria-label={config.name}
            >
              {isChecked && <span className="text-[12px] font-bold leading-none" style={{ color: 'var(--md-sys-color-on-primary, #FFFFFF)' }}>✓</span>}
            </button>
          )}

          {config.vendor && config.vendor.trim() !== '' && (
            <span
              className="h-[26px] shrink-0 truncate rounded-lg border px-2 text-[10px] leading-[24px] font-medium"
              style={{
                backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 60%, transparent)',
                borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)',
                color: 'var(--md-sys-color-on-surface-variant, #475569)',
                maxWidth: 120,
              }}
            >
              {config.vendor}
            </span>
          )}

          <div className="flex min-w-0 flex-1 flex-col gap-0.5">
            {isEditingName ? (
              <div className="flex min-w-0 items-center gap-1.5" onClick={(e) => e.stopPropagation()}>
                <input
                  autoFocus
                  type="text"
                  value={nameDraft}
                  onChange={(e) => setNameDraft(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') {
                      commitNameEdit();
                    } else if (e.key === 'Escape') {
                      setNameDraft(config.name);
                      setIsEditingName(false);
                    }
                  }}
                  onBlur={commitNameEdit}
                  placeholder={config.id}
                  className="h-7 min-w-0 flex-1 rounded-md border px-2 text-[13px] font-semibold outline-none transition-colors"
                  style={{
                    backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
                    borderColor: 'var(--md-sys-color-primary, #0284C7)',
                    color: 'var(--md-sys-color-on-surface, #0F172A)',
                  }}
                />
                <button
                  type="button"
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={commitNameEdit}
                  className="flex h-7 w-7 shrink-0 cursor-pointer items-center justify-center rounded-md border transition-colors hover:brightness-105"
                  style={{
                    backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 12%, transparent)',
                    borderColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 35%, transparent)',
                    color: 'var(--md-sys-color-primary, #0284C7)',
                  }}
                  title={s.commonSave || '保存'}
                >
                  <Check size={13} />
                </button>
              </div>
            ) : (
              <div className="group/name flex min-w-0 items-center gap-1.5">
                <span
                  className="min-w-0 truncate text-[14px] font-semibold"
                  style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
                  title={config.name}
                >
                  {config.name}
                </span>
                <button
                  type="button"
                  onClick={(e) => {
                    e.stopPropagation();
                    setNameDraft(config.name);
                    setIsEditingName(true);
                  }}
                  className="flex h-5 w-5 shrink-0 cursor-pointer items-center justify-center rounded text-[var(--studio-icon-muted)] opacity-0 transition-opacity group-hover/name:opacity-100 hover:text-[var(--md-sys-color-primary,#0284C7)]"
                  title={s.providerModelNameEditTooltip || '修改模型显示名称'}
                >
                  <Pencil size={12} />
                </button>
                {config.isUnavailable && (
                  <span
                    className="shrink-0 rounded px-1.5 py-px text-[10px]"
                    style={{
                      backgroundColor: 'color-mix(in srgb, var(--studio-status-warning, #92400E) 12%, transparent)',
                      color: 'var(--studio-status-warning, #92400E)',
                    }}
                  >
                    {s.providerUnprobedCatalog}
                  </span>
                )}
              </div>
            )}
            <span
              className="truncate font-mono text-[12px]"
              style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 70%, transparent)' }}
              title={config.id}
            >
              {config.id}
            </span>
          </div>
        </div>

        {/* 测试状态 / 测试按钮 / 删除 */}
        <div className="flex shrink-0 items-center gap-1.5">
          {!isSingleMode && (
            <button
              type="button"
              onClick={onRemoveModel}
              className="flex h-[26px] w-[26px] shrink-0 cursor-pointer items-center justify-center rounded-md text-[var(--studio-icon-muted)] transition-colors hover:bg-rose-50 hover:text-rose-500 dark:hover:bg-rose-950/40 dark:hover:text-rose-400"
              title={s.commonDelete}
            >
              <Trash2 size={13} />
            </button>
          )}
          {config.isTesting ? (
            <span
              className="inline-flex h-[26px] items-center gap-1.5 rounded-md px-2 text-[10px]"
              style={{
                backgroundColor: 'var(--md-sys-color-surface-variant, #E2E8F0)',
                color: 'var(--md-sys-color-on-surface-variant, #475569)',
              }}
            >
              <span className="h-3 w-3 animate-spin rounded-full border-2 border-current border-t-transparent" />
              {s.providerTesting}
            </span>
          ) : config.testStatusText ? (
            <button
              type="button"
              disabled={!isChecked || config.isUnavailable}
              onClick={() => {
                if (config.isTestSuccess) onTestModel();
              }}
              className="inline-flex h-[26px] items-center gap-1 rounded-md px-2 text-[10px] font-semibold transition-all enabled:cursor-pointer enabled:hover:brightness-[1.04] disabled:cursor-default"
              style={{
                backgroundColor: config.isTestSuccess
                  ? 'var(--studio-status-success-container, #DCFCE7)'
                  : 'var(--md-sys-color-error-container, #FEE2E2)',
                color: config.isTestSuccess
                  ? 'var(--studio-status-on-success-container, #064E3B)'
                  : 'var(--md-sys-color-on-error-container, #7F1D1D)',
              }}
            >
              <span
                className="h-1.5 w-1.5 rounded-full"
                style={{
                  backgroundColor: config.isTestSuccess
                    ? 'var(--studio-status-success, #047857)'
                    : 'var(--md-sys-color-error, #B91C1C)',
                }}
              />
              {config.testStatusText}
            </button>
          ) : (
            <button
              type="button"
              disabled={!isChecked || config.isUnavailable}
              onClick={onTestModel}
              className="h-[26px] rounded-md border px-2.5 text-[12px] transition-colors enabled:cursor-pointer enabled:hover:bg-black/5 disabled:cursor-not-allowed disabled:opacity-40 dark:enabled:hover:bg-white/10"
              style={{
                borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 80%, transparent)',
                color: 'var(--md-sys-color-primary, #0284C7)',
              }}
            >
              {s.providerTestBtn}
            </button>
          )}
        </div>
      </div>

      {/* 底行：Token 上限 + 能力开关 */}
      <div className="flex w-full flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-1.5">
          {/* 上下文上限 */}
          <div className="relative">
            <button
              type="button"
              onClick={() => setInputMenuOpen((open) => !open)}
              className="inline-flex h-6 cursor-pointer items-center gap-1 rounded-md border px-2 text-[10px] transition-colors hover:brightness-[1.03]"
              style={{
                backgroundColor: isInputMissing
                  ? 'color-mix(in srgb, var(--studio-status-warning, #92400E) 12%, transparent)'
                  : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 50%, transparent)',
                borderColor: isInputMissing
                  ? 'color-mix(in srgb, var(--studio-status-warning, #92400E) 85%, transparent)'
                  : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)',
                color: isInputMissing ? 'var(--studio-status-warning, #92400E)' : 'var(--md-sys-color-on-surface, #0F172A)',
                fontWeight: isInputMissing ? 600 : 400,
              }}
            >
              {`${s.providerInputTokenPrefix.replace('$label', formatTokenDisplay(config.inputTokenLimit, s.commonNotSet))}${isInputMissing ? ' *' : ''}`}
              <ChevronDown size={14} />
            </button>

            <StudioDropdownMenu
              open={inputMenuOpen}
              onClose={() => setInputMenuOpen(false)}
              minWidth={140}
            >
              {INPUT_TOKEN_LIMIT_OPTIONS.map((option) => (
                <StudioDropdownMenuItem
                  key={option.limit}
                  text={option.label}
                  onClick={() => {
                    setInputMenuOpen(false);
                    onUpdateModelConfig({
                      ...config,
                      inputTokenLimit: option.limit,
                      inputTokenLimitSource: 'configured',
                    });
                  }}
                />
              ))}
              <StudioMenuDivider />
              <StudioDropdownMenuItem
                text={s.providerCustomTokenOption}
                onClick={() => {
                  setInputMenuOpen(false);
                  setTokenDialogTarget('input');
                  setCustomValue('');
                }}
              />
              {config.inputTokenLimit !== null && config.inputTokenLimit !== undefined && (
                <StudioDropdownMenuItem
                  isDestructive
                  leadingIcon={<Trash2 size={14} />}
                  text={s.providerClearTokenOption}
                  onClick={() => {
                    setInputMenuOpen(false);
                    onUpdateModelConfig({
                      ...config,
                      inputTokenLimit: null,
                      inputTokenLimitSource: 'unknown',
                    });
                  }}
                />
              )}
            </StudioDropdownMenu>
          </div>

          {/* 输出上限 */}
          <div className="relative">
            <button
              type="button"
              onClick={() => setOutputMenuOpen((open) => !open)}
              className="inline-flex h-6 cursor-pointer items-center gap-1 rounded-md border px-2 text-[10px] transition-colors hover:brightness-[1.03]"
              style={{
                backgroundColor: isOutputMissing
                  ? 'color-mix(in srgb, var(--studio-status-warning, #92400E) 12%, transparent)'
                  : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 50%, transparent)',
                borderColor: isOutputMissing
                  ? 'color-mix(in srgb, var(--studio-status-warning, #92400E) 85%, transparent)'
                  : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)',
                color: isOutputMissing ? 'var(--studio-status-warning, #92400E)' : 'var(--md-sys-color-on-surface, #0F172A)',
                fontWeight: isOutputMissing ? 600 : 400,
              }}
            >
              {`${s.providerOutputTokenPrefix.replace('$label', formatTokenDisplay(config.outputTokenLimit, s.commonNotSet))}${isOutputMissing ? ' *' : ''}`}
              <ChevronDown size={14} />
            </button>

            <StudioDropdownMenu
              open={outputMenuOpen}
              onClose={() => setOutputMenuOpen(false)}
              minWidth={140}
            >
              {OUTPUT_TOKEN_LIMIT_OPTIONS.map((option) => (
                <StudioDropdownMenuItem
                  key={option.limit}
                  text={option.label}
                  onClick={() => {
                    setOutputMenuOpen(false);
                    onUpdateModelConfig({
                      ...config,
                      outputTokenLimit: option.limit,
                      outputTokenLimitSource: 'configured',
                    });
                  }}
                />
              ))}
              <StudioMenuDivider />
              <StudioDropdownMenuItem
                text={s.providerCustomTokenOption}
                onClick={() => {
                  setOutputMenuOpen(false);
                  setTokenDialogTarget('output');
                  setCustomValue('');
                }}
              />
              {config.outputTokenLimit !== null && config.outputTokenLimit !== undefined && (
                <StudioDropdownMenuItem
                  isDestructive
                  leadingIcon={<Trash2 size={14} />}
                  text={s.providerClearTokenOption}
                  onClick={() => {
                    setOutputMenuOpen(false);
                    onUpdateModelConfig({
                      ...config,
                      outputTokenLimit: null,
                      outputTokenLimitSource: 'unknown',
                    });
                  }}
                />
              )}
            </StudioDropdownMenu>
          </div>
        </div>

        {/* 能力开关 */}
        <div className="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            onClick={() => onUpdateModelConfig({ ...config, isVision: !config.isVision })}
            className="h-6 cursor-pointer rounded-md border px-2 text-[10px] transition-all hover:brightness-[1.04]"
            style={{
              backgroundColor: config.isVision
                ? 'var(--studio-feature-vision-bg, #F0F6FA)'
                : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 40%, transparent)',
              borderColor: config.isVision
                ? 'var(--studio-feature-border, #CBD5E1)'
                : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)',
              color: config.isVision
                ? 'var(--studio-feature-vision-fg, #0369A1)'
                : 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 65%, transparent)',
              fontWeight: config.isVision ? 600 : 400,
            }}
          >
            {s.modelsVision}
          </button>

          <button
            type="button"
            onClick={() => onUpdateModelConfig({ ...config, isTools: !config.isTools })}
            className="h-6 cursor-pointer rounded-md border px-2 text-[10px] transition-all hover:brightness-[1.04]"
            style={{
              backgroundColor: config.isTools
                ? 'var(--studio-feature-tools-bg, #F0F7F6)'
                : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 40%, transparent)',
              borderColor: config.isTools
                ? 'var(--studio-feature-border, #CBD5E1)'
                : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)',
              color: config.isTools
                ? 'var(--studio-feature-tools-fg, #0F766E)'
                : 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 65%, transparent)',
              fontWeight: config.isTools ? 600 : 400,
            }}
          >
            {s.modelsTools}
          </button>

          <button
            type="button"
            onClick={onConfigureReasoning}
            className="h-6 cursor-pointer rounded-md border px-2 text-[10px] transition-all hover:brightness-[1.04]"
            style={{
              backgroundColor: config.isReasoning
                ? 'var(--studio-feature-reasoning-bg, #F7F3FA)'
                : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 40%, transparent)',
              borderColor: config.isReasoning
                ? 'var(--studio-feature-border, #CBD5E1)'
                : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)',
              color: config.isReasoning
                ? 'var(--studio-feature-reasoning-fg, #6B21A8)'
                : 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 65%, transparent)',
              fontWeight: config.isReasoning ? 600 : 400,
            }}
            title={protocol}
          >
            {reasoningLabel}
          </button>
        </div>
      </div>

      {tokenDialogTarget !== null && (
        <CustomTokenInputDialog
          title={
            tokenDialogTarget === 'input'
              ? fillTemplate(s.providerCustomInputTokenTitle, { model: config.name })
              : fillTemplate(s.providerCustomOutputTokenTitle, { model: config.name })
          }
          initialValue={tokenDialogTarget === 'input' ? config.inputTokenLimit ?? null : config.outputTokenLimit ?? null}
          value={customValue}
          onValueChange={setCustomValue}
          onConfirm={(parsed) => {
            if (tokenDialogTarget === 'input') {
              onUpdateModelConfig({
                ...config,
                inputTokenLimit: parsed,
                inputTokenLimitSource: parsed !== null ? 'configured' : 'unknown',
              });
            } else {
              onUpdateModelConfig({
                ...config,
                outputTokenLimit: parsed,
                outputTokenLimitSource: parsed !== null ? 'configured' : 'unknown',
              });
            }
            setTokenDialogTarget(null);
          }}
          onDismiss={() => setTokenDialogTarget(null)}
        />
      )}
    </div>
  );
};
