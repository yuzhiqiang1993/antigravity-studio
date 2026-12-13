import React, { useState, useMemo } from 'react';
import { Filter, Calendar, Zap, AlertTriangle, CheckSquare, Ban, ShieldCheck } from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioSlider } from '../../../components/ui/StudioSlider';
import { StudioCheckbox } from '../../../components/ui/StudioCheckbox';
import { useTranslation } from '../../../i18n';
import type { SessionCleanupMatchMode, SessionCleanupRule, SessionSummary } from '../../../domain/session/types';
import {
  isInactiveCleanupSession,
  isLowInteractionSession,
  isProtectedCleanupSession,
  matchesCleanupRule,
} from '../../../domain/session/filterAndSorter';

interface SessionCleanupRuleDialogProps {
  currentRule: SessionCleanupRule;
  allSessions: SessionSummary[];
  onDismiss: () => void;
  onApplyRule: (rule: SessionCleanupRule) => void;
  onApplyAndBatchSelect: (rule: SessionCleanupRule, selectedIds: Set<string>) => void;
  onResetRule: () => void;
}

/**
 * 快速筛选与清理规则对话框。
 */
export const SessionCleanupRuleDialog: React.FC<SessionCleanupRuleDialogProps> = ({
  currentRule,
  allSessions,
  onDismiss,
  onApplyRule,
  onApplyAndBatchSelect,
  onResetRule,
}) => {
  const { s, t } = useTranslation();
  const draft = useCleanupRuleDraft({ currentRule, allSessions });

  const handleApply = () => {
    onApplyRule(draft.draftRule);
    onDismiss();
  };

  const handleApplyAndSelect = () => {
    onApplyAndBatchSelect(draft.draftRule, draft.matchedSessionIds);
    onDismiss();
  };

  const handleReset = () => {
    onResetRule();
    onDismiss();
  };

  return (
    <StudioDialogScaffold
      title={s.sessionsCleanupRuleDialogTitle}
      subtitle={s.sessionsCleanupRuleDialogSubtitle}
      icon={<Filter size={20} />}
      maxWidth={540}
      onDismiss={onDismiss}
      actions={
        <CleanupDialogActions
          handleReset={handleReset}
          onDismiss={onDismiss}
          matchedSessionIds={draft.matchedSessionIds}
          handleApplyAndSelect={handleApplyAndSelect}
          handleApply={handleApply}
        />
      }
    >
      <div className="flex flex-col gap-3.5 py-2">
        {/* 命中统计看板与条件组合方式 */}
        <CleanupMatchSummaryCard
          matchedCount={draft.matchedSessionIds.size}
          totalCount={allSessions.length}
          matchMode={draft.matchMode}
          onChangeMatchMode={draft.setMatchMode}
        />

        {/* 规则 1 & 2：阈值类滑块规则 */}
        <CleanupSliderRuleCard
          checked={draft.inactiveEnabled}
          onCheckedChange={draft.setInactiveEnabled}
          icon={<Calendar size={14} />}
          title={s.sessionsCleanupRuleInactiveTitle}
          matchCountText={t('sessionsCleanupCountUnit', { count: draft.ruleCounts.inactive })}
          valueLabel={t('sessionsCleanupInactiveDaysUnit', { days: draft.inactiveDays })}
          min={7}
          max={180}
          value={draft.inactiveDays}
          onChange={draft.setInactiveDays}
          sliderAriaLabel={s.sessionsCleanupInactiveSliderLabel}
          presets={[14, 30, 60, 90]}
          formatPreset={(days) => t('sessionsCleanupDaysShort', { days })}
        />
        <CleanupSliderRuleCard
          checked={draft.lowInteractionEnabled}
          onCheckedChange={draft.setLowInteractionEnabled}
          icon={<Zap size={14} />}
          title={s.sessionsCleanupRuleLowInteractionTitle}
          matchCountText={t('sessionsCleanupCountUnit', { count: draft.ruleCounts.lowInteraction })}
          valueLabel={t('sessionsCleanupMaxCallsUnit', { calls: draft.maxInteractions })}
          min={1}
          max={20}
          value={draft.maxInteractions}
          onChange={draft.setMaxInteractions}
          sliderAriaLabel={s.sessionsCleanupMaxCallsSliderLabel}
          presets={[1, 3, 5, 10]}
          formatPreset={(calls) => t('sessionsCleanupCallsShort', { calls })}
          hint={s.sessionsCleanupLowInteractionGuardHint}
        />

        {/* 规则 3 & 4 & 保护项：开关规则 */}
        <CleanupToggleRulesSection draft={draft} />
      </div>
    </StudioDialogScaffold>
  );
};

function CleanupToggleRulesSection({
  draft,
}: {
  draft: ReturnType<typeof useCleanupRuleDraft>;
}) {
  const { s, t } = useTranslation();

  return (
    <>
      <CleanupToggleRow
        checked={draft.abnormalEnabled}
        onCheckedChange={draft.setAbnormalEnabled}
        icon={<AlertTriangle size={14} style={{ color: 'var(--studio-status-warning)' }} />}
        label={s.sessionsCleanupRuleAbnormalTitle}
        trailing={t('sessionsCleanupCountUnit', { count: draft.ruleCounts.abnormal })}
      />
      <CleanupToggleRow
        checked={draft.emptySessionsEnabled}
        onCheckedChange={draft.setEmptySessionsEnabled}
        icon={<Ban size={14} style={{ color: 'var(--studio-text-muted)' }} />}
        label={s.sessionsCleanupEmptyTitle}
        trailing={t('sessionsCleanupCountUnit', { count: draft.ruleCounts.empty })}
      />
      <CleanupToggleRow
        checked={draft.excludeProtected}
        onCheckedChange={draft.setExcludeProtected}
        icon={<ShieldCheck size={14} className="text-[var(--studio-text-accent)]" />}
        label={s.sessionsCleanupExcludeProtectedTitle}
        trailing={t('sessionsCleanupProtectedCountUnit', { count: draft.protectedCount })}
        trailingAccent={draft.excludeProtected && draft.protectedCount > 0}
        variant="subtle"
      />
    </>
  );
}

interface CleanupToggleRowProps {
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  icon: React.ReactNode;
  label: string;
  trailing: string;
  trailingAccent?: boolean;
  variant?: 'default' | 'subtle';
}

function CleanupToggleRow({
  checked,
  onCheckedChange,
  icon,
  label,
  trailing,
  trailingAccent = false,
  variant = 'default',
}: CleanupToggleRowProps) {
  const containerClass =
    variant === 'subtle'
      ? 'border-dashed bg-[var(--md-sys-color-surface-container-low)] px-3.5 py-2.5'
      : 'p-3.5';
  const labelWeightClass = variant === 'subtle' ? 'font-medium' : 'font-semibold';
  const trailingClass = trailingAccent
    ? 'font-medium text-[var(--studio-text-accent)]'
    : 'text-[var(--studio-text-muted)]';

  return (
    <div className={`flex items-center justify-between rounded-xl border border-[var(--md-sys-color-outline-variant)] ${containerClass}`}>
      <label className={`flex cursor-pointer items-center gap-2 text-xs ${labelWeightClass} text-[var(--md-sys-color-on-surface)]`}>
        <StudioCheckbox checked={checked} onCheckedChange={onCheckedChange} />
        {icon}
        <span>{label}</span>
      </label>
      <span className={`text-[11px] tabular-nums ${trailingClass}`}>{trailing}</span>
    </div>
  );
}

interface CleanupMatchSummaryCardProps {
  matchedCount: number;
  totalCount: number;
  matchMode: SessionCleanupMatchMode;
  onChangeMatchMode: (mode: SessionCleanupMatchMode) => void;
}

function CleanupMatchSummaryCard({
  matchedCount,
  totalCount,
  matchMode,
  onChangeMatchMode,
}: CleanupMatchSummaryCardProps) {
  const { s } = useTranslation();

  return (
    <div className="flex flex-col gap-2 rounded-xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container)] p-3">
      <div className="flex items-center justify-between gap-2">
        <span className="text-xs font-semibold text-[var(--md-sys-color-on-surface)]">
          {s.sessionsCleanupMatchedHeader}
        </span>
        <span className="text-base font-bold tabular-nums text-[var(--studio-text-accent)]">
          {matchedCount} / {totalCount}
        </span>
      </div>
      <div className="flex items-center justify-between gap-2">
        <span className="text-[11px] text-[var(--studio-text-muted)]">
          {matchMode === 'all' ? s.sessionsCleanupMatchedAndHint : s.sessionsCleanupMatchedOrHint}
        </span>
        <div className="inline-flex shrink-0 rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] p-0.5">
          {(['any', 'all'] as const).map((mode) => {
            const active = matchMode === mode;
            const label = mode === 'any' ? s.sessionsCleanupMatchModeAny : s.sessionsCleanupMatchModeAll;
            return (
              <button
                key={mode}
                type="button"
                onClick={() => onChangeMatchMode(mode)}
                className={`rounded-md px-2 py-0.5 text-[11px] font-medium transition-colors cursor-pointer ${
                  active
                    ? 'bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)]'
                    : 'text-[var(--studio-text-muted)] hover:text-[var(--md-sys-color-on-surface)]'
                }`}
              >
                {label}
              </button>
            );
          })}
        </div>
      </div>
    </div>
  );
}

interface CleanupSliderRuleCardProps {
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  icon: React.ReactNode;
  title: string;
  matchCountText: string;
  valueLabel: string;
  min: number;
  max: number;
  value: number;
  onChange: (value: number) => void;
  sliderAriaLabel: string;
  presets: readonly number[];
  formatPreset: (preset: number) => string;
  hint?: string;
}

function CleanupSliderRuleCard({
  checked,
  onCheckedChange,
  icon,
  title,
  matchCountText,
  valueLabel,
  min,
  max,
  value,
  onChange,
  sliderAriaLabel,
  presets,
  formatPreset,
  hint,
}: CleanupSliderRuleCardProps) {
  return (
    <div className="flex flex-col gap-2 rounded-xl border border-[var(--md-sys-color-outline-variant)] p-3.5">
      <div className="flex items-center justify-between gap-2">
        <label className="flex cursor-pointer items-center gap-2 text-xs font-semibold text-[var(--md-sys-color-on-surface)]">
          <StudioCheckbox checked={checked} onCheckedChange={onCheckedChange} />
          {icon}
          <span>{title}</span>
        </label>
        <div className="flex items-center gap-2.5 shrink-0">
          <span className="text-[11px] tabular-nums text-[var(--studio-text-muted)]">
            {matchCountText}
          </span>
          <span className="text-xs font-semibold tabular-nums text-[var(--studio-text-accent)]">
            {valueLabel}
          </span>
        </div>
      </div>
      {checked && (
        <div className="flex flex-col gap-2 pt-1">
          <div className="flex items-center gap-3">
            <StudioSlider
              min={min}
              max={max}
              step={1}
              value={value}
              onChange={onChange}
              className="flex-1"
              ariaLabel={sliderAriaLabel}
            />
            <div className="flex gap-1.5 text-[10px]">
              {presets.map((preset) => (
                <button
                  key={preset}
                  type="button"
                  onClick={() => onChange(preset)}
                  className={`rounded-lg px-2 py-0.5 border text-xs font-medium transition-all active:scale-95 cursor-pointer ${
                    value === preset
                      ? 'bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)] border-[var(--md-sys-color-primary)]'
                      : 'border-[var(--md-sys-color-outline-variant)] text-[var(--studio-text-muted)] hover:bg-black/5 dark:hover:bg-white/10'
                  }`}
                >
                  {formatPreset(preset)}
                </button>
              ))}
            </div>
          </div>
          {hint && (
            <p className="text-[11px] leading-relaxed text-[var(--studio-text-muted)]">
              {hint}
            </p>
          )}
        </div>
      )}
    </div>
  );
}

interface UseCleanupRuleDraftProps {
  currentRule: SessionCleanupRule;
  allSessions: SessionSummary[];
}

function useCleanupRuleDraft({ currentRule, allSessions }: UseCleanupRuleDraftProps) {
  const [matchMode, setMatchMode] = useState<SessionCleanupMatchMode>(
    currentRule.isCustomActive ? (currentRule.matchMode ?? 'any') : 'any'
  );
  const [inactiveEnabled, setInactiveEnabled] = useState(
    currentRule.inactiveDaysEnabled || !currentRule.isCustomActive
  );
  const [inactiveDays, setInactiveDays] = useState(currentRule.inactiveDays || 30);

  const [lowInteractionEnabled, setLowInteractionEnabled] = useState(
    currentRule.lowInteractionEnabled || !currentRule.isCustomActive
  );
  const [maxInteractions, setMaxInteractions] = useState(currentRule.maxInteractions || 3);

  const [abnormalEnabled, setAbnormalEnabled] = useState(
    currentRule.abnormalEnabled || !currentRule.isCustomActive
  );

  // 空壳会话（无对话内容）默认勾选，保证清理动作不会残留。
  const [emptySessionsEnabled, setEmptySessionsEnabled] = useState(
    currentRule.emptySessionsEnabled || !currentRule.isCustomActive
  );
  const [excludeProtected, setExcludeProtected] = useState(
    currentRule.isCustomActive ? (currentRule.excludeProtected ?? true) : true
  );

  const draftRule = useMemo<SessionCleanupRule>(
    () => ({
      isCustomActive:
        inactiveEnabled || lowInteractionEnabled || abnormalEnabled || emptySessionsEnabled,
      matchMode,
      inactiveDaysEnabled: inactiveEnabled,
      inactiveDays,
      lowInteractionEnabled,
      maxInteractions,
      abnormalEnabled,
      emptySessionsEnabled,
      excludeProtected,
    }),
    [
      matchMode,
      inactiveEnabled,
      inactiveDays,
      lowInteractionEnabled,
      maxInteractions,
      abnormalEnabled,
      emptySessionsEnabled,
      excludeProtected,
    ]
  );

  // 使用统一时间戳计算综合命中集合与单条规则独立命中数，确保界面计数完全自洽。
  const { matchedSessionIds, ruleCounts, protectedCount } = useMemo(() => {
    const now = Date.now();
    const matched = new Set<string>();
    const counts = { inactive: 0, lowInteraction: 0, abnormal: 0, empty: 0 };
    let guarded = 0;

    for (const sess of allSessions) {
      const isProtected = isProtectedCleanupSession(sess);
      if (isProtected) {
        guarded++;
      }
      if (excludeProtected && isProtected) {
        continue;
      }
      if (isInactiveCleanupSession(sess, inactiveDays, now)) counts.inactive++;
      if (isLowInteractionSession(sess, maxInteractions)) counts.lowInteraction++;
      if (sess.isAbnormal) counts.abnormal++;
      if (sess.isEmpty) counts.empty++;
      if (draftRule.isCustomActive && matchesCleanupRule(sess, draftRule, now)) {
        matched.add(sess.id);
      }
    }

    return { matchedSessionIds: matched, ruleCounts: counts, protectedCount: guarded };
  }, [allSessions, draftRule, excludeProtected, inactiveDays, maxInteractions]);

  return {
    draftRule, matchedSessionIds, ruleCounts, protectedCount,
    matchMode, setMatchMode,
    inactiveEnabled, setInactiveEnabled, inactiveDays, setInactiveDays,
    lowInteractionEnabled, setLowInteractionEnabled, maxInteractions, setMaxInteractions,
    abnormalEnabled, setAbnormalEnabled, emptySessionsEnabled, setEmptySessionsEnabled,
    excludeProtected, setExcludeProtected,
  };
}

interface CleanupDialogActionsProps {
  handleReset: () => void;
  onDismiss: () => void;
  matchedSessionIds: Set<string>;
  handleApplyAndSelect: () => void;
  handleApply: () => void;
}

function CleanupDialogActions({
  handleReset,
  onDismiss,
  matchedSessionIds,
  handleApplyAndSelect,
  handleApply,
}: CleanupDialogActionsProps) {
  const { s, t } = useTranslation();

  return (
    <div className="flex w-full items-center justify-between">
      <StudioButton
        variant="text"
        size="sm"
        onClick={handleReset}
      >
        {s.commonReset}
      </StudioButton>
      <div className="flex items-center gap-2">
        <StudioButton
          variant="outlined"
          size="sm"
          onClick={onDismiss}
        >
          {s.commonCancel}
        </StudioButton>
        <StudioButton
          variant="outlined"
          size="sm"
          icon={<CheckSquare size={13} />}
          disabled={matchedSessionIds.size === 0}
          onClick={handleApplyAndSelect}
        >
          {t('sessionsCleanupSelectMatched', { count: matchedSessionIds.size })}
        </StudioButton>
        <StudioButton size="sm" onClick={handleApply}>
          {s.commonApply}
        </StudioButton>
      </div>
    </div>
  );
}
