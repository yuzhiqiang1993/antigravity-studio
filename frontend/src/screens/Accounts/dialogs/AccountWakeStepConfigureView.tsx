import React, { useState } from 'react';
import {
  ChevronDown,
  Check,
  Minus,
  Plus,
  Gauge,
  MessageSquare,
  Sparkles,
  Zap,
} from 'lucide-react';
import { StudioCheckbox } from '../StudioForm';
import { StudioDropdownMenu, StudioDropdownMenuItem } from '../StudioMenu';
import { useTranslation } from '../../../i18n';
import { WakeModelOption } from './AccountWakeComponents';

/**
 * 唤醒向导 Step 2：模型与参数
 * （1:1 对齐 CMP `dialogs/AccountWakeStepConfigureView.kt`）
 *
 * 三组配置：Gemini / Claude 目标模型卡（并排）、并发数步进器、唤醒提示词多行输入。
 */
export interface AccountWakeStepConfigureViewProps {
  selectedCount: number;
  wakeGemini: boolean;
  wakeClaude: boolean;
  hasClaudeAccounts?: boolean;
  geminiOptions: WakeModelOption[];
  claudeOptions: WakeModelOption[];
  selectedGeminiModelId: string;
  selectedClaudeModelId: string;
  effectiveConcurrency: number;
  recommendedConcurrency: number;
  wakePrompt: string;
  defaultPrompt: string;
  onToggleWakeGemini: (checked: boolean) => void;
  onToggleWakeClaude: (checked: boolean) => void;
  onSelectGeminiModel: (modelId: string) => void;
  onSelectClaudeModel: (modelId: string) => void;
  onConcurrencyChange: (value: number) => void;
  onPromptChange: (value: string) => void;
  onResetPrompt: () => void;
}

export const AccountWakeStepConfigureView: React.FC<AccountWakeStepConfigureViewProps> = ({
  selectedCount,
  wakeGemini,
  wakeClaude,
  hasClaudeAccounts = true,
  geminiOptions,
  claudeOptions,
  selectedGeminiModelId,
  selectedClaudeModelId,
  effectiveConcurrency,
  recommendedConcurrency,
  wakePrompt,
  defaultPrompt,
  onToggleWakeGemini,
  onToggleWakeClaude,
  onSelectGeminiModel,
  onSelectClaudeModel,
  onConcurrencyChange,
  onPromptChange,
  onResetPrompt,
}) => {
  const { t } = useTranslation();

  const minConcurrency = 1;
  const maxConcurrency = Math.max(selectedCount, 1);
  const showClaude = hasClaudeAccounts && claudeOptions.length > 0;

  return (
    <div className="flex h-full w-full flex-col gap-3.5">
      {/* 1. 目标模型族卡片（支持 Claude 账号时并排展示；无 Claude 账号时仅展示 Gemini 避免界面元素泄漏） */}
      <div className="flex w-full items-stretch gap-3">
        <ModelDeckCard
          checked={wakeGemini}
          accentColor="var(--md-sys-color-primary, #0284C7)"
          title={t('accountsWakeTargetGemini')}
          badge={t('accountsWakeTargetGeminiBadge')}
          options={geminiOptions}
          selectedModelId={selectedGeminiModelId}
          canToggle={showClaude}
          onToggle={onToggleWakeGemini}
          onSelectModel={onSelectGeminiModel}
          fallbackIcon={<Sparkles size={14} />}
        />
        {showClaude && (
          <ModelDeckCard
            checked={wakeClaude}
            accentColor="var(--md-sys-color-secondary, #6366F1)"
            title={t('accountsWakeTargetClaude')}
            badge={t('accountsWakeTargetClaudeBadge')}
            options={claudeOptions}
            selectedModelId={selectedClaudeModelId}
            onToggle={onToggleWakeClaude}
            onSelectModel={onSelectClaudeModel}
            fallbackIcon={<Zap size={14} />}
          />
        )}
      </div>

      {/* 2. 并发数步进器 */}
      <div
        className="flex w-full items-center justify-between rounded-xl border px-4 py-2.5"
        style={{
          backgroundColor:
            'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 30%, transparent)',
          borderColor:
            'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 25%, transparent)',
        }}
      >
        <div className="flex min-w-0 items-center gap-2">
          <Gauge size={18} style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />
          <span
            className="text-[14px] font-semibold"
            style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
          >
            {t('accountsWakeConcurrencyLabel')}
          </span>
          <span className="text-[12px]" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
            ({t('accountsWakeConcurrencyRecommended', { recommended: recommendedConcurrency })} ·{' '}
            {t('accountsWakeConcurrencyRange', { min: minConcurrency, max: maxConcurrency })})
          </span>
        </div>

        <div
          className="flex shrink-0 items-center rounded-md border p-1"
          style={{
            backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
            borderColor:
              'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 40%, transparent)',
          }}
        >
          <button
            type="button"
            disabled={effectiveConcurrency <= minConcurrency}
            onClick={() => onConcurrencyChange(Math.max(minConcurrency, effectiveConcurrency - 1))}
            className={`flex h-6.5 w-7 items-center justify-center rounded transition-colors ${
              effectiveConcurrency > minConcurrency
                ? 'cursor-pointer hover:bg-black/5 dark:hover:bg-white/10'
                : 'cursor-not-allowed opacity-45'
            }`}
            style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
            aria-label="decrease"
          >
            <Minus size={14} />
          </button>
          <span
            className="px-2.5 text-[14px] font-bold"
            style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
          >
            {effectiveConcurrency}
          </span>
          <button
            type="button"
            disabled={effectiveConcurrency >= maxConcurrency}
            onClick={() =>
              onConcurrencyChange(Math.min(maxConcurrency, effectiveConcurrency + 1))
            }
            className={`flex h-6.5 w-7 items-center justify-center rounded transition-colors ${
              effectiveConcurrency < maxConcurrency
                ? 'cursor-pointer hover:bg-black/5 dark:hover:bg-white/10'
                : 'cursor-not-allowed opacity-45'
            }`}
            style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
            aria-label="increase"
          >
            <Plus size={14} />
          </button>
        </div>
      </div>

      {/* 3. 唤醒提示词 */}
      <div
        className="flex min-h-0 w-full flex-1 flex-col gap-2.5 rounded-2xl border p-3.5"
        style={{
          backgroundColor:
            'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 30%, transparent)',
          borderColor:
            'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 25%, transparent)',
        }}
      >
        <div className="flex w-full items-center justify-between">
          <div className="flex items-center gap-2">
            <MessageSquare size={18} style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />
            <span
              className="text-[14px] font-semibold"
              style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
            >
              {t('accountsWakePromptLabel')}
            </span>
          </div>
          {wakePrompt !== defaultPrompt && (
            <button
              type="button"
              onClick={onResetPrompt}
              className="flex h-6 cursor-pointer items-center rounded px-2 text-[12px] font-medium transition-colors hover:brightness-[0.97]"
              style={{
                backgroundColor:
                  'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 70%, transparent)',
                color: 'var(--md-sys-color-on-surface-variant, #475569)',
              }}
            >
              {t('accountsWakePromptReset')}
            </button>
          )}
        </div>

        <div
          className="flex min-h-0 w-full flex-1 rounded-md border"
          style={{
            backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
            borderColor:
              'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 40%, transparent)',
          }}
        >
          <textarea
            value={wakePrompt}
            onChange={(e) => onPromptChange(e.target.value)}
            placeholder={t('accountsWakePromptPlaceholder')}
            className="min-h-[96px] w-full flex-1 resize-none bg-transparent p-3 text-[14px] leading-5 outline-none placeholder:text-[var(--md-sys-color-outline,#94A3B8)]"
            style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
          />
        </div>
      </div>
    </div>
  );
};

/** 目标模型族配置卡片（1:1 对齐 CMP `ModelDeckCard`） */
const ModelDeckCard: React.FC<{
  checked: boolean;
  accentColor: string;
  title: string;
  badge: string;
  options: WakeModelOption[];
  selectedModelId: string;
  canToggle?: boolean;
  onToggle: (checked: boolean) => void;
  onSelectModel: (modelId: string) => void;
  fallbackIcon: React.ReactNode;
}> = ({
  checked,
  accentColor,
  title,
  badge,
  options,
  selectedModelId,
  canToggle = true,
  onToggle,
  onSelectModel,
  fallbackIcon,
}) => {
  const [menuOpen, setMenuOpen] = useState(false);

  const selectedOption =
    options.find((o) => o.id === selectedModelId) ?? options[0] ?? null;
  const triggerEnabled = checked;

  return (
    <div
      className="flex min-w-0 flex-1 flex-col gap-2.5 rounded-xl border px-3.5 py-3"
      style={{
        backgroundColor: checked
          ? `color-mix(in srgb, ${accentColor} 5%, transparent)`
          : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 22%, transparent)',
        borderColor: checked
          ? `color-mix(in srgb, ${accentColor} 40%, transparent)`
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 22%, transparent)',
      }}
    >
      <div className="flex w-full items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          <StudioCheckbox
            checked={checked}
            disabled={!canToggle}
            onCheckedChange={canToggle ? onToggle : undefined}
          />
          <span
            className="truncate text-[14px]"
            style={{
              color: checked ? 'var(--md-sys-color-on-surface, #0F172A)' : 'var(--md-sys-color-outline, #94A3B8)',
              fontWeight: checked ? 700 : 500,
            }}
          >
            {title}
          </span>
        </div>
        <span
          className="shrink-0 rounded border px-1.5 py-0.5 text-[10px] font-semibold"
          style={{
            backgroundColor: checked
              ? `color-mix(in srgb, ${accentColor} 12%, transparent)`
              : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 25%, transparent)',
            borderColor: checked
              ? `color-mix(in srgb, ${accentColor} 35%, transparent)`
              : 'transparent',
            color: checked ? accentColor : 'var(--md-sys-color-on-surface-variant, #475569)',
          }}
        >
          {badge}
        </span>
      </div>

      <div className="relative w-full">
        <button
          type="button"
          disabled={!triggerEnabled}
          onClick={() => setMenuOpen(true)}
          className={`flex h-9 w-full items-center justify-between rounded-md border px-3 transition-colors ${
            triggerEnabled ? 'cursor-pointer' : 'cursor-not-allowed'
          }`}
          style={{
            backgroundColor: triggerEnabled
              ? 'var(--md-sys-color-surface, #FFFFFF)'
              : 'color-mix(in srgb, var(--md-sys-color-surface, #FFFFFF) 50%, transparent)',
            borderColor: triggerEnabled
              ? menuOpen
                ? `color-mix(in srgb, ${accentColor} 80%, transparent)`
                : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 60%, transparent)'
              : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 25%, transparent)',
            boxShadow: triggerEnabled && menuOpen ? '0 2px 6px rgba(15,23,42,0.10)' : undefined,
          }}
        >
          <span
            className="min-w-0 flex-1 truncate text-left text-[14px] font-semibold"
            style={{
              color: triggerEnabled ? 'var(--md-sys-color-on-surface, #0F172A)' : 'var(--md-sys-color-outline, #94A3B8)',
            }}
          >
            {selectedOption ? selectedOption.displayName : '—'}
          </span>
          <ChevronDown
            size={18}
            style={{ color: triggerEnabled ? accentColor : 'var(--md-sys-color-outline, #94A3B8)' }}
          />
        </button>

        <StudioDropdownMenu
          open={menuOpen}
          onClose={() => setMenuOpen(false)}
          minWidth={280}
          maxHeight={260}
          className="w-[320px] max-w-full"
        >
          {options.map((option) => {
            const isCurrent = option.id === selectedOption?.id;
            return (
              <StudioDropdownMenuItem
                key={option.id}
                text={
                  <span className="flex min-w-0 flex-col gap-0.5">
                    <span
                      className="truncate text-[14px]"
                      style={{
                        color: isCurrent ? accentColor : 'var(--md-sys-color-on-surface, #0F172A)',
                        fontWeight: isCurrent ? 700 : 500,
                      }}
                    >
                      {option.displayName}
                    </span>
                    {option.displayName !== option.id && option.id.trim() !== '' && (
                      <span
                        className="truncate text-[12px]"
                        style={{
                          color:
                            'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 65%, transparent)',
                        }}
                      >
                        {option.id}
                      </span>
                    )}
                  </span>
                }
                isSelected={isCurrent}
                leadingIcon={isCurrent ? <Check size={16} style={{ color: accentColor }} /> : fallbackIcon}
                onClick={() => {
                  onSelectModel(option.id);
                  setMenuOpen(false);
                }}
              />
            );
          })}
        </StudioDropdownMenu>
      </div>
    </div>
  );
};
