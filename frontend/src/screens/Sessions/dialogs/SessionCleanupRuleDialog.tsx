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
  const { s } = useTranslation();

  const {
    draftRule, matchedSessionIds, ruleCounts, protectedCount,
    matchMode, setMatchMode,
    inactiveEnabled, setInactiveEnabled, inactiveDays, setInactiveDays,
    lowInteractionEnabled, setLowInteractionEnabled, maxInteractions, setMaxInteractions,
    abnormalEnabled, setAbnormalEnabled, emptySessionsEnabled, setEmptySessionsEnabled,
    excludeProtected, setExcludeProtected,
  } = useCleanupRuleDraft({ currentRule, allSessions });

  const handleApply = () => {
    onApplyRule(draftRule);
    onDismiss();
  };

  const handleApplyAndSelect = () => {
    onApplyAndBatchSelect(draftRule, matchedSessionIds);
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
          matchedSessionIds={matchedSessionIds}
          handleApplyAndSelect={handleApplyAndSelect}
          handleApply={handleApply}
        />
      }
    >
      <div className="flex flex-col gap-3.5 py-2">
        {/* 命中统计看板与条件组合方式 */}
        <CleanupMatchSummaryCard
          matchedCount={matchedSessionIds.size}
          totalCount={allSessions.length}
          matchMode={matchMode}
          onChangeMatchMode={setMatchMode}
        />

        {/* 规则 1：陈旧未活动天数 */}
        <InactiveDaysRule
          inactiveEnabled={inactiveEnabled}
          setInactiveEnabled={setInactiveEnabled}
          inactiveDays={inactiveDays}
          setInactiveDays={setInactiveDays}
          matchCount={ruleCounts.inactive}
        />

        {/* 规则 2：浅交互测试会话（按模型调用次数 + 深度会话护栏） */}
        <InteractionCountRule
          lowInteractionEnabled={lowInteractionEnabled}
          setLowInteractionEnabled={setLowInteractionEnabled}
          maxInteractions={maxInteractions}
          setMaxInteractions={setMaxInteractions}
          matchCount={ruleCounts.lowInteraction}
        />

        {/* 规则 3：异常或无法解析的会话 */}
        <CleanupToggleRow
          checked={abnormalEnabled}
          onCheckedChange={setAbnormalEnabled}
          icon={<AlertTriangle size={14} style={{ color: 'var(--studio-status-warning)' }} />}
          label={s.sessionsCleanupRuleAbnormalTitle}
          trailing={s.sessionsCleanupCountUnit.replace('$count', String(ruleCounts.abnormal))}
        />

        {/* 规则 4：空壳会话（无对话内容） */}
        <CleanupToggleRow
          checked={emptySessionsEnabled}
          onCheckedChange={setEmptySessionsEnabled}
          icon={<Ban size={14} style={{ color: 'var(--studio-text-muted)' }} />}
          label={s.sessionsCleanupEmptyTitle}
          trailing={s.sessionsCleanupCountUnit.replace('$count', String(ruleCounts.empty))}
        />

        {/* 全局保护：默认跳过已置顶与运行中的会话 */}
        <CleanupToggleRow
          checked={excludeProtected}
          onCheckedChange={setExcludeProtected}
          icon={<ShieldCheck size={14} className="text-[var(--studio-text-accent)]" />}
          label={s.sessionsCleanupExcludeProtectedTitle}
          trailing={s.sessionsCleanupProtectedCountUnit.replace('$count', String(protectedCount))}
          trailingAccent={excludeProtected && protectedCount > 0}
          variant="subtle"
        />
      </div>
    </StudioDialogScaffold>
  );
};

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

interface InactiveDaysRuleProps {
  inactiveEnabled: boolean;
  setInactiveEnabled: React.Dispatch<React.SetStateAction<boolean>>;
  inactiveDays: number;
  setInactiveDays: React.Dispatch<React.SetStateAction<number>>;
  matchCount: number;
}

function InactiveDaysRule({
  inactiveEnabled,
  setInactiveEnabled,
  inactiveDays,
  setInactiveDays,
  matchCount,
}: InactiveDaysRuleProps) {
  const { s } = useTranslation();

  return (
    <div className="flex flex-col gap-2 rounded-xl border border-[var(--md-sys-color-outline-variant)] p-3.5">
      <div className="flex items-center justify-between gap-2">
        <label className="flex cursor-pointer items-center gap-2 text-xs font-semibold text-[var(--md-sys-color-on-surface)]">
          <StudioCheckbox
            checked={inactiveEnabled}
            onCheckedChange={setInactiveEnabled}
          />
          <Calendar size={14} />
          <span>{s.sessionsCleanupRuleInactiveTitle}</span>
        </label>
        <div className="flex items-center gap-2.5 shrink-0">
          <span className="text-[11px] tabular-nums text-[var(--studio-text-muted)]">
            {s.sessionsCleanupCountUnit.replace('$count', String(matchCount))}
          </span>
          <span className="text-xs font-semibold tabular-nums text-[var(--studio-text-accent)]">
            {s.sessionsCleanupInactiveDaysUnit.replace('$days', String(inactiveDays))}
          </span>
        </div>
      </div>
      {inactiveEnabled && (
        <div className="flex items-center gap-3 pt-1">
          <StudioSlider
            min={7}
            max={180}
            step={1}
            value={inactiveDays}
            onChange={setInactiveDays}
            className="flex-1"
            ariaLabel={s.sessionsCleanupInactiveSliderLabel}
          />
          <div className="flex gap-1.5 text-[10px]">
            {[14, 30, 60, 90].map((d) => (
              <button
                key={d}
                type="button"
                onClick={() => setInactiveDays(d)}
                className={`rounded-lg px-2 py-0.5 border text-xs font-medium transition-all active:scale-95 cursor-pointer ${
                  inactiveDays === d
                    ? 'bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)] border-[var(--md-sys-color-primary)]'
                    : 'border-[var(--md-sys-color-outline-variant)] text-[var(--studio-text-muted)] hover:bg-black/5 dark:hover:bg-white/10'
                }`}
              >
                {s.sessionsCleanupDaysShort.replace('$days', String(d))}
              </button>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

interface InteractionCountRuleProps {
  lowInteractionEnabled: boolean;
  setLowInteractionEnabled: React.Dispatch<React.SetStateAction<boolean>>;
  maxInteractions: number;
  setMaxInteractions: React.Dispatch<React.SetStateAction<number>>;
  matchCount: number;
}

function InteractionCountRule({
  lowInteractionEnabled,
  setLowInteractionEnabled,
  maxInteractions,
  setMaxInteractions,
  matchCount,
}: InteractionCountRuleProps) {
  const { s } = useTranslation();

  return (
    <div className="flex flex-col gap-2 rounded-xl border border-[var(--md-sys-color-outline-variant)] p-3.5">
      <div className="flex items-center justify-between gap-2">
        <label className="flex cursor-pointer items-center gap-2 text-xs font-semibold text-[var(--md-sys-color-on-surface)]">
          <StudioCheckbox
            checked={lowInteractionEnabled}
            onCheckedChange={setLowInteractionEnabled}
          />
          <Zap size={14} />
          <span>{s.sessionsCleanupRuleLowInteractionTitle}</span>
        </label>
        <div className="flex items-center gap-2.5 shrink-0">
          <span className="text-[11px] tabular-nums text-[var(--studio-text-muted)]">
            {s.sessionsCleanupCountUnit.replace('$count', String(matchCount))}
          </span>
          <span className="text-xs font-semibold tabular-nums text-[var(--studio-text-accent)]">
            {s.sessionsCleanupMaxCallsUnit.replace('$calls', String(maxInteractions))}
          </span>
        </div>
      </div>
      {lowInteractionEnabled && (
        <div className="flex flex-col gap-2 pt-1">
          <div className="flex items-center gap-3">
            <StudioSlider
              min={1}
              max={20}
              step={1}
              value={maxInteractions}
              onChange={setMaxInteractions}
              className="flex-1"
              ariaLabel={s.sessionsCleanupMaxCallsSliderLabel}
            />
            <div className="flex gap-1.5 text-[10px]">
              {[1, 3, 5, 10].map((calls) => (
                <button
                  key={calls}
                  type="button"
                  onClick={() => setMaxInteractions(calls)}
                  className={`rounded-lg px-2 py-0.5 border text-xs font-medium transition-all active:scale-95 cursor-pointer ${
                    maxInteractions === calls
                      ? 'bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)] border-[var(--md-sys-color-primary)]'
                      : 'border-[var(--md-sys-color-outline-variant)] text-[var(--studio-text-muted)] hover:bg-black/5 dark:hover:bg-white/10'
                  }`}
                >
                  {s.sessionsCleanupCallsShort.replace('$calls', String(calls))}
                </button>
              ))}
            </div>
          </div>
          <p className="text-[11px] leading-relaxed text-[var(--studio-text-muted)]">
            {s.sessionsCleanupLowInteractionGuardHint}
          </p>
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
  const { s } = useTranslation();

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
          {s.sessionsCleanupSelectMatched.replace('$count', String(matchedSessionIds.size))}
        </StudioButton>
        <StudioButton size="sm" onClick={handleApply}>
          {s.commonApply}
        </StudioButton>
      </div>
    </div>
  );
}
