import React from 'react';
import {
  Minus,
  Plus,
  Gauge,
  MessageSquare,
} from 'lucide-react';
import { StudioCheckbox } from '../StudioForm';
import { useTranslation } from '../../../i18n';

/**
 * 唤醒向导 Step 2：模型与参数
 *
 * 极简现代模型族选择：
 * 并排三列极简卡片（Gemini / Gemini 4 Argon / Claude），无表情符号与冗余解释文案。
 * 执行时由后端根据每个账号在快照与官方目录中实际具备的权限动态挑选最优可用模型。
 */
export interface AccountWakeStepConfigureViewProps {
  selectedCount: number;
  wakeGemini: boolean;
  wakeArgon: boolean;
  wakeClaude: boolean;
  effectiveConcurrency: number;
  recommendedConcurrency: number;
  wakePrompt: string;
  defaultPrompt: string;
  hideConcurrency?: boolean;
  onToggleWakeGemini: (checked: boolean) => void;
  onToggleWakeArgon: (checked: boolean) => void;
  onToggleWakeClaude: (checked: boolean) => void;
  onConcurrencyChange: (value: number) => void;
  onPromptChange: (value: string) => void;
  onResetPrompt: () => void;
}

export const AccountWakeStepConfigureView: React.FC<AccountWakeStepConfigureViewProps> = ({
  selectedCount,
  wakeGemini,
  wakeArgon,
  wakeClaude,
  effectiveConcurrency,
  recommendedConcurrency,
  wakePrompt,
  defaultPrompt,
  hideConcurrency = false,
  onToggleWakeGemini,
  onToggleWakeArgon,
  onToggleWakeClaude,
  onConcurrencyChange,
  onPromptChange,
  onResetPrompt,
}) => {
  const { t } = useTranslation();

  const minConcurrency = 1;
  const maxConcurrency = Math.max(selectedCount, 1);

  // 保证至少保留一个勾选目标
  const activeCount = (wakeGemini ? 1 : 0) + (wakeArgon ? 1 : 0) + (wakeClaude ? 1 : 0);

  return (
    <div className="flex h-full w-full flex-col gap-3.5">
      {/* 1. 目标模型族极简卡片组（Gemini / Argon / Claude） */}
      <div className="grid w-full grid-cols-3 gap-3">
        <FamilyDeckCard
          checked={wakeGemini}
          accentColor="var(--md-sys-color-primary, #0284C7)"
          title={t('accountsWakeTargetGemini')}
          badge={t('accountsWakeTargetGeminiBadge')}
          canToggle={!wakeGemini || activeCount > 1}
          onToggle={onToggleWakeGemini}
        />
        <FamilyDeckCard
          checked={wakeArgon}
          accentColor="var(--studio-model-argon, #8B5CF6)"
          title={t('accountsWakeTargetArgon')}
          badge={t('accountsWakeTargetArgonBadge')}
          canToggle={!wakeArgon || activeCount > 1}
          onToggle={onToggleWakeArgon}
        />
        <FamilyDeckCard
          checked={wakeClaude}
          accentColor="var(--md-sys-color-secondary, #6366F1)"
          title={t('accountsWakeTargetClaude')}
          badge={t('accountsWakeTargetClaudeBadge')}
          canToggle={!wakeClaude || activeCount > 1}
          onToggle={onToggleWakeClaude}
        />
      </div>

      {/* 2. 并发数步进器 */}
      {!hideConcurrency && (
        <div
          className="flex w-full items-center justify-between rounded-xl border px-4 py-2.5 transition-colors"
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
            className="flex shrink-0 items-center rounded-lg border p-1"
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
              className="flex h-6.5 min-w-[28px] items-center justify-center text-[13px] font-bold"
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
      )}

      {/* 3. 唤醒提示词 */}
      <div
        className="flex min-h-0 w-full flex-1 flex-col gap-2.5 rounded-2xl border p-3.5 transition-colors"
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
          className="flex min-h-0 w-full flex-1 rounded-xl border transition-colors focus-within:border-[var(--md-sys-color-primary,#0284C7)]"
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
            className="min-h-[88px] w-full flex-1 resize-none bg-transparent p-3 text-[14px] leading-5 outline-none placeholder:text-[var(--md-sys-color-outline,#94A3B8)]"
            style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
          />
        </div>
      </div>
    </div>
  );
};

/** 目标模型族配置卡片（极简模式：复选框 + 标题 + 厂商角标） */
const FamilyDeckCard: React.FC<{
  checked: boolean;
  accentColor: string;
  title: string;
  badge: string;
  canToggle?: boolean;
  onToggle: (checked: boolean) => void;
}> = ({
  checked,
  accentColor,
  title,
  badge,
  canToggle = true,
  onToggle,
}) => {
  const handleCardClick = () => {
    if (!canToggle && checked) return;
    onToggle(!checked);
  };

  return (
    <div
      role="button"
      onClick={handleCardClick}
      className={`group flex h-12 w-full items-center justify-between rounded-xl border px-3.5 transition-all select-none ${
        canToggle || !checked
          ? 'cursor-pointer active:scale-[0.99] hover:shadow-xs'
          : 'cursor-default opacity-90'
      }`}
      style={{
        backgroundColor: checked
          ? `color-mix(in srgb, ${accentColor} 8%, transparent)`
          : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 25%, transparent)',
        borderColor: checked
          ? `color-mix(in srgb, ${accentColor} 50%, transparent)`
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 30%, transparent)',
      }}
    >
      <div className="flex min-w-0 items-center gap-2.5">
        <StudioCheckbox
          checked={checked}
          onCheckedChange={(next) => {
            if (!canToggle && checked) return;
            onToggle(next);
          }}
          enabled={canToggle || !checked}
        />
        <span
          className="truncate text-[14px] font-semibold tracking-tight transition-colors"
          style={{
            color: checked
              ? 'var(--md-sys-color-on-surface, #0F172A)'
              : 'var(--md-sys-color-on-surface-variant, #64748B)',
          }}
        >
          {title}
        </span>
      </div>

      <span
        className="shrink-0 rounded px-1.5 py-0.5 text-[10px] font-semibold"
        style={{
          backgroundColor: checked
            ? `color-mix(in srgb, ${accentColor} 15%, transparent)`
            : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 60%, transparent)',
          color: checked ? accentColor : 'var(--md-sys-color-on-surface-variant, #64748B)',
        }}
      >
        {badge}
      </span>
    </div>
  );
};
