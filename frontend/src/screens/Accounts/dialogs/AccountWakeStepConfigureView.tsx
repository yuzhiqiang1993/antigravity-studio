import React from 'react';
import {
  Check,
  Minus,
  Plus,
  Gauge,
  MessageSquare,
  RotateCcw,
} from 'lucide-react';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import { TranslationParams, I18nKey, useTranslation } from '../../../i18n';
import { isClaudeEligibleAccount } from '../../../domain/quota/types';
import { argonQuotaDisplay } from '../../../domain/quota/argonQuota';
import { familyFiveHourCountdown, resolveArgonWeeklyInfo } from './AccountWakeComponents';

/**
 * 唤醒向导 Step 2：模型与参数
 *
 * 遵循 App M3 统一主题色与低饱和表面层次：
 * 三列等宽双行选择卡（Gemini / Gemini 4 Argon / Claude），完整展示模型族名称与当前配额窗口状态，
 * 不堆叠高饱和多色块或冗余厂商标签。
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
  singleAccount?: AccountInfo | null;
  singleSnapshot?: AccountQuotaSnapshot | null;
  onToggleWakeGemini: (checked: boolean) => void;
  onToggleWakeArgon: (checked: boolean) => void;
  onToggleWakeClaude: (checked: boolean) => void;
  onConcurrencyChange: (value: number) => void;
  onPromptChange: (value: string) => void;
  onResetPrompt: () => void;
}

interface FamilyStatusMeta {
  text: string;
  tone: 'active' | 'inactive' | 'unavailable';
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
  singleAccount,
  singleSnapshot,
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
  const activeCount = (wakeGemini ? 1 : 0) + (wakeArgon ? 1 : 0) + (wakeClaude ? 1 : 0);
  const now = Math.floor(Date.now() / 1000);

  // 解析单账号模式下各模型族的实时窗口状态，内聚到选择卡副行，避免与顶栏重复展示
  const geminiStatus: FamilyStatusMeta = (() => {
    if (!singleAccount) {
      return { text: `5H · ${t('accountsWakeTargetAutoDetectBadge')}`, tone: 'inactive' };
    }
    const cd = familyFiveHourCountdown(singleSnapshot ?? undefined, 'gemini', now);
    return cd
      ? { text: `5H · ${cd}`, tone: 'active' }
      : { text: `5H · ${t('accountsWakeWindowInactive')}`, tone: 'inactive' };
  })();

  const argonStatus: FamilyStatusMeta = (() => {
    if (!singleAccount) {
      return { text: t('accountsWakeTargetAutoDetectBadge'), tone: 'inactive' };
    }
    const disp = singleSnapshot ? argonQuotaDisplay(singleSnapshot) : null;
    if (disp?.state === 'disabled') {
      return { text: t('accountsWakeTargetSkippedReason'), tone: 'unavailable' };
    }
    const weekly = resolveArgonWeeklyInfo(singleSnapshot, now, {
      shared: t('accountsWakePillShared'),
      exhausted: t('accountsWakePillExhausted'),
    });
    if (disp?.state === 'independent') {
      const detail = weekly?.displayText ? ` · ${weekly.displayText}` : '';
      return {
        text: `${t('accountsWakePoolIndependent')}${detail}`,
        tone: weekly?.isExhausted ? 'inactive' : 'active',
      };
    }
    if (disp?.state === 'shared') {
      return { text: t('accountsWakePoolSharedGemini'), tone: 'active' };
    }
    return { text: t('accountsWakeTargetAutoDetectBadge'), tone: 'inactive' };
  })();

  const claudeStatus: FamilyStatusMeta = (() => {
    if (!singleAccount) {
      return { text: `5H · ${t('accountsWakeTargetAutoDetectBadge')}`, tone: 'inactive' };
    }
    if (!isClaudeEligibleAccount(singleAccount, singleSnapshot)) {
      return { text: t('accountsWakeTargetSkippedReason'), tone: 'unavailable' };
    }
    const cd = familyFiveHourCountdown(singleSnapshot ?? undefined, 'claude', now);
    return cd
      ? { text: `5H · ${cd}`, tone: 'active' }
      : { text: `5H · ${t('accountsWakeWindowInactive')}`, tone: 'inactive' };
  })();

  return (
    <div className="flex h-full w-full flex-col gap-3.5">
      {/* 1. 目标模型族三列统一 M3 选择卡 */}
      <div className="grid w-full grid-cols-3 gap-2.5">
        <FamilyDeckCard
          checked={wakeGemini}
          title={t('accountsWakeTargetGemini')}
          status={geminiStatus}
          canToggle={!wakeGemini || activeCount > 1}
          onToggle={onToggleWakeGemini}
        />
        <FamilyDeckCard
          checked={wakeArgon}
          title={t('accountsWakeTargetArgon')}
          status={argonStatus}
          canToggle={!wakeArgon || activeCount > 1}
          onToggle={onToggleWakeArgon}
        />
        <FamilyDeckCard
          checked={wakeClaude}
          title={t('accountsWakeTargetClaude')}
          status={claudeStatus}
          canToggle={!wakeClaude || activeCount > 1}
          onToggle={onToggleWakeClaude}
        />
      </div>

      {/* 2. 并发数步进器（仅批量模式展示） */}
      {!hideConcurrency && (
        renderConcurrencyControl(t, recommendedConcurrency, minConcurrency, maxConcurrency, effectiveConcurrency, onConcurrencyChange)
      )}

      {/* 3. 唤醒提示词（轻量单层圆角输入域，去除笨重双层嵌套外框） */}
      {renderWakePrompt(t, wakePrompt, defaultPrompt, onResetPrompt, onPromptChange, hideConcurrency)}
    </div>
  );
};

/** 目标模型族双行选择卡（M3 统一主题色选中态 + 完整不截断标题 + 实时配额窗口副行） */
const FamilyDeckCard: React.FC<{
  checked: boolean;
  title: string;
  status: FamilyStatusMeta;
  canToggle?: boolean;
  onToggle: (checked: boolean) => void;
}> = ({
  checked,
  title,
  status,
  canToggle = true,
  onToggle,
}) => {
    const isUnavailable = status.tone === 'unavailable';
    const handleCardClick = () => {
      if (!canToggle && checked) return;
      onToggle(!checked);
    };

    return (
      <button
        type="button"
        onClick={handleCardClick}
        aria-pressed={checked}
        className={`group flex w-full flex-col justify-between gap-2 rounded-xl border p-3.5 text-left transition-all duration-150 select-none ${canToggle || !checked
            ? 'cursor-pointer active:scale-[0.99]'
            : 'cursor-default'
          }`}
        style={{
          backgroundColor: checked
            ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 7%, var(--md-sys-color-surface, #FFFFFF))'
            : 'color-mix(in srgb, var(--md-sys-color-surface-container-low, #F8FAFC) 70%, transparent)',
          borderColor: checked
            ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 48%, transparent)'
            : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 38%, transparent)',
          boxShadow: checked
            ? '0 1px 2px color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 10%, transparent)'
            : 'none',
          opacity: isUnavailable && !checked ? 0.65 : 1,
        }}
      >
        {/* 顶行：完整标题 + 右上角精致圆润勾选器 */}
        <div className="flex w-full items-center justify-between gap-2">
          <span
            className="text-[13.5px] font-semibold leading-snug tracking-tight transition-colors"
            style={{
              color: checked
                ? 'var(--studio-text-primary, #0F172A)'
                : 'var(--studio-text-secondary, #475569)',
            }}
          >
            {title}
          </span>

          <span
            className="flex h-[18px] w-[18px] shrink-0 items-center justify-center rounded-full border transition-all duration-150"
            style={{
              backgroundColor: checked
                ? 'var(--md-sys-color-primary, #0284C7)'
                : 'transparent',
              borderColor: checked
                ? 'var(--md-sys-color-primary, #0284C7)'
                : 'color-mix(in srgb, var(--md-sys-color-outline, #94A3B8) 55%, transparent)',
              color: 'var(--md-sys-color-on-primary, #FFFFFF)',
            }}
          >
            {checked && <Check size={11} strokeWidth={3} />}
          </span>
        </div>

        {/* 底行：配额窗口实时状态（等宽数字，低饱和语义点） */}
        <div className="flex w-full items-center gap-1.5">
          <span
            className="h-1.5 w-1.5 shrink-0 rounded-full transition-colors"
            style={{
              backgroundColor:
                status.tone === 'active'
                  ? 'var(--md-sys-color-primary, #0284C7)'
                  : status.tone === 'unavailable'
                    ? 'color-mix(in srgb, var(--md-sys-color-outline, #94A3B8) 40%, transparent)'
                    : 'color-mix(in srgb, var(--md-sys-color-outline, #94A3B8) 65%, transparent)',
            }}
          />
          <span
            className="truncate text-[11.5px] font-medium leading-none tabular-nums"
            style={{
              color:
                status.tone === 'active'
                  ? 'var(--studio-text-accent, var(--md-sys-color-primary, #0284C7))'
                  : 'var(--studio-text-muted, #64748B)',
            }}
          >
            {status.text}
          </span>
        </div>
      </button>
    );
  };

function renderConcurrencyControl(t: (key: I18nKey, params?: TranslationParams) => string, recommendedConcurrency: number, minConcurrency: number, maxConcurrency: number, effectiveConcurrency: number, onConcurrencyChange: (value: number) => void): React.ReactNode {
  return <div
    className="flex w-full items-center justify-between rounded-xl border px-3.5 py-2.5 transition-colors"
    style={{
      backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-container-low, #F8FAFC) 80%, transparent)',
      borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 38%, transparent)',
    }}
  >
    <div className="flex min-w-0 items-center gap-2">
      <Gauge size={16} style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />
      <span
        className="text-[13px] font-semibold"
        style={{ color: 'var(--studio-text-primary, #0F172A)' }}
      >
        {t('accountsWakeConcurrencyLabel')}
      </span>
      <span
        className="truncate text-[11.5px]"
        style={{ color: 'var(--studio-text-muted, #64748B)' }}
      >
        {t('accountsWakeConcurrencyRecommended', { recommended: recommendedConcurrency })} ·{' '}
        {t('accountsWakeConcurrencyRange', { min: minConcurrency, max: maxConcurrency })}
      </span>
    </div>

    <div
      className="flex shrink-0 items-center rounded-lg border p-0.5"
      style={{
        backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)',
      }}
    >
      <button
        type="button"
        disabled={effectiveConcurrency <= minConcurrency}
        onClick={() => onConcurrencyChange(Math.max(minConcurrency, effectiveConcurrency - 1))}
        className={`flex h-6.5 w-7 items-center justify-center rounded-md transition-colors ${effectiveConcurrency > minConcurrency
          ? 'cursor-pointer hover:bg-black/5 dark:hover:bg-white/10'
          : 'cursor-not-allowed opacity-40'}`}
        style={{ color: 'var(--studio-text-secondary, #475569)' }}
        aria-label="decrease"
      >
        <Minus size={13} />
      </button>
      <span
        className="flex h-6.5 min-w-[28px] items-center justify-center text-[12.5px] font-bold tabular-nums"
        style={{ color: 'var(--studio-text-primary, #0F172A)' }}
      >
        {effectiveConcurrency}
      </span>
      <button
        type="button"
        disabled={effectiveConcurrency >= maxConcurrency}
        onClick={() => onConcurrencyChange(Math.min(maxConcurrency, effectiveConcurrency + 1))}
        className={`flex h-6.5 w-7 items-center justify-center rounded-md transition-colors ${effectiveConcurrency < maxConcurrency
          ? 'cursor-pointer hover:bg-black/5 dark:hover:bg-white/10'
          : 'cursor-not-allowed opacity-40'}`}
        style={{ color: 'var(--studio-text-secondary, #475569)' }}
        aria-label="increase"
      >
        <Plus size={13} />
      </button>
    </div>
  </div>;
}

function renderWakePrompt(t: (key: I18nKey, params?: TranslationParams) => string, wakePrompt: string, defaultPrompt: string, onResetPrompt: () => void, onPromptChange: (value: string) => void, hideConcurrency: boolean) {
  return <div className="flex min-h-0 w-full flex-1 flex-col gap-1.5">
    <div className="flex h-6 w-full items-center justify-between px-0.5">
      <div className="flex items-center gap-1.5">
        <MessageSquare
          size={14}
          style={{ color: 'var(--studio-text-tertiary, #475569)' }} />
        <span
          className="text-[12.5px] font-semibold"
          style={{ color: 'var(--studio-text-secondary, #334155)' }}
        >
          {t('accountsWakePromptLabel')}
        </span>
      </div>
      {wakePrompt !== defaultPrompt && (
        <button
          type="button"
          onClick={onResetPrompt}
          className="inline-flex h-6 cursor-pointer items-center gap-1 rounded-md px-2 text-[11.5px] font-medium transition-colors hover:bg-black/5 dark:hover:bg-white/10"
          style={{ color: 'var(--studio-text-accent, var(--md-sys-color-primary, #0284C7))' }}
        >
          <RotateCcw size={11} />
          {t('accountsWakePromptReset')}
        </button>
      )}
    </div>

    <div
      className="flex min-h-0 w-full flex-1 rounded-xl border transition-all focus-within:border-[var(--md-sys-color-primary,#0284C7)]"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-container-lowest, #FFFFFF) 92%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
      }}
    >
      <textarea
        value={wakePrompt}
        onChange={(e) => onPromptChange(e.target.value)}
        rows={hideConcurrency ? 2 : 3}
        placeholder={t('accountsWakePromptPlaceholder')}
        className={`${hideConcurrency ? 'min-h-[68px]' : 'min-h-[84px]'} w-full flex-1 resize-none bg-transparent px-3.5 py-2.5 text-[13.5px] leading-relaxed outline-none placeholder:text-[var(--studio-text-muted,#4B5B70)]`}
        style={{ color: 'var(--studio-text-primary, #0F172A)' }} />
    </div>
  </div>;
}
