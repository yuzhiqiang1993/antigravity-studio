import React, { useState, useMemo } from 'react';
import { Filter, Calendar, MessageSquare, AlertTriangle, CheckSquare, Ban } from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';
import { StudioSlider } from '../../../components/StudioSlider';
import { StudioCheckbox } from '../../../components/StudioCheckbox';
import { useTranslation } from '../../../i18n';
import type { SessionCleanupRule, SessionSummary } from '../types';
import { matchesCleanupRule } from '../filterAndSorter';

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
    draftRule, matchedSessionIds, inactiveEnabled, setInactiveEnabled,
    inactiveDays, setInactiveDays, lowInteractionEnabled,
    setLowInteractionEnabled, maxInteractions, setMaxInteractions,
    abnormalEnabled, setAbnormalEnabled, emptySessionsEnabled,
    setEmptySessionsEnabled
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
      maxWidth={520}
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
      <div className="flex flex-col gap-4 py-2">
        {/* 命中统计看板 */}
        <div className="flex items-center justify-between rounded-xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container)] p-3">
          <div className="flex flex-col">
            <span className="text-xs font-semibold text-[var(--md-sys-color-on-surface)]">
              {s.sessionsCleanupMatchedHeader}
            </span>
            <span className="text-[11px] text-[var(--studio-text-muted)]">
              {s.sessionsCleanupMatchedOrHint}
            </span>
          </div>
          <span className="text-base font-bold tabular-nums text-[var(--studio-text-accent)]">
            {matchedSessionIds.size} / {allSessions.length}
          </span>
        </div>

        {/* 规则 1：陈旧未活动天数 */}
        <InactiveDaysRule
          inactiveEnabled={inactiveEnabled}
          setInactiveEnabled={setInactiveEnabled}
          inactiveDays={inactiveDays}
          setInactiveDays={setInactiveDays}
        />

        {/* 规则 2：低交互会话 */}
        <InteractionCountRule
          lowInteractionEnabled={lowInteractionEnabled}
          setLowInteractionEnabled={setLowInteractionEnabled}
          maxInteractions={maxInteractions}
          setMaxInteractions={setMaxInteractions}
        />

        {/* 规则 3：异常或无法解析的会话 */}
        <div className="flex items-center justify-between rounded-xl border border-[var(--md-sys-color-outline-variant)] p-3.5">
          <label className="flex cursor-pointer items-center gap-2 text-xs font-semibold text-[var(--md-sys-color-on-surface)]">
            <StudioCheckbox
              checked={abnormalEnabled}
              onCheckedChange={setAbnormalEnabled}
            />
            <AlertTriangle size={14} style={{ color: 'var(--studio-status-warning)' }} />
            <span>{s.sessionsCleanupRuleAbnormalTitle}</span>
          </label>
        </div>

        {/* 规则 4：空壳会话（无对话内容） */}
        <div className="flex items-center justify-between rounded-xl border border-[var(--md-sys-color-outline-variant)] p-3.5">
          <label className="flex cursor-pointer items-center gap-2 text-xs font-semibold text-[var(--md-sys-color-on-surface)]">
            <StudioCheckbox
              checked={emptySessionsEnabled}
              onCheckedChange={setEmptySessionsEnabled}
            />
            <Ban size={14} style={{ color: 'var(--studio-text-muted)' }} />
            <span>{s.sessionsCleanupEmptyTitle}</span>
          </label>
          <span className="text-[11px] text-[var(--studio-text-muted)]">
            {s.sessionsCleanupCountUnit.replace('$count', String(allSessions.filter((sess) => sess.isEmpty).length))}
          </span>
        </div>
      </div>
    </StudioDialogScaffold>
  );
};

interface InactiveDaysRuleProps {
  inactiveEnabled: boolean;
  setInactiveEnabled: React.Dispatch<React.SetStateAction<boolean>>;
  inactiveDays: number;
  setInactiveDays: React.Dispatch<React.SetStateAction<number>>;
}

function InactiveDaysRule({
  inactiveEnabled,
  setInactiveEnabled,
  inactiveDays,
  setInactiveDays,
}: InactiveDaysRuleProps) {
  const { s } = useTranslation();

  return (
    <div className="flex flex-col gap-2 rounded-xl border border-[var(--md-sys-color-outline-variant)] p-3.5">
      <div className="flex items-center justify-between">
        <label className="flex cursor-pointer items-center gap-2 text-xs font-semibold text-[var(--md-sys-color-on-surface)]">
          <StudioCheckbox
            checked={inactiveEnabled}
            onCheckedChange={setInactiveEnabled}
          />
          <Calendar size={14} />
          <span>{s.sessionsCleanupRuleInactiveTitle}</span>
        </label>
        <span className="text-xs font-semibold tabular-nums text-[var(--studio-text-accent)]">
          {s.sessionsCleanupInactiveDaysUnit.replace('$days', String(inactiveDays))}
        </span>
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
                    ? 'bg-[var(--md-sys-color-primary)] text-white border-[var(--md-sys-color-primary)]'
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
}

function InteractionCountRule({
  lowInteractionEnabled,
  setLowInteractionEnabled,
  maxInteractions,
  setMaxInteractions,
}: InteractionCountRuleProps) {
  const { s } = useTranslation();

  return (
    <div className="flex flex-col gap-2 rounded-xl border border-[var(--md-sys-color-outline-variant)] p-3.5">
      <div className="flex items-center justify-between">
        <label className="flex cursor-pointer items-center gap-2 text-xs font-semibold text-[var(--md-sys-color-on-surface)]">
          <StudioCheckbox
            checked={lowInteractionEnabled}
            onCheckedChange={setLowInteractionEnabled}
          />
          <MessageSquare size={14} />
          <span>{s.sessionsCleanupRuleLowInteractionTitle}</span>
        </label>
        <span className="text-xs font-semibold tabular-nums text-[var(--studio-text-accent)]">
          {s.sessionsCleanupMaxStepsUnit.replace('$steps', String(maxInteractions))}
        </span>
      </div>
      {lowInteractionEnabled && (
        <div className="flex items-center gap-3 pt-1">
          <StudioSlider
            min={1}
            max={20}
            step={1}
            value={maxInteractions}
            onChange={setMaxInteractions}
            className="flex-1"
            ariaLabel={s.sessionsCleanupMaxStepsSliderLabel}
          />
          <div className="flex gap-1.5 text-[10px]">
            {[1, 3, 5, 10].map((steps) => (
              <button
                key={steps}
                type="button"
                onClick={() => setMaxInteractions(steps)}
                className={`rounded-lg px-2 py-0.5 border text-xs font-medium transition-all active:scale-95 cursor-pointer ${
                  maxInteractions === steps
                    ? 'bg-[var(--md-sys-color-primary)] text-white border-[var(--md-sys-color-primary)]'
                    : 'border-[var(--md-sys-color-outline-variant)] text-[var(--studio-text-muted)] hover:bg-black/5 dark:hover:bg-white/10'
                }`}
              >
                {s.sessionsCleanupStepsShort.replace('$steps', String(steps))}
              </button>
            ))}
          </div>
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
  const [inactiveEnabled, setInactiveEnabled] = useState(currentRule.inactiveDaysEnabled || !currentRule.isCustomActive);
  const [inactiveDays, setInactiveDays] = useState(currentRule.inactiveDays || 30);

  const [lowInteractionEnabled, setLowInteractionEnabled] = useState(currentRule.lowInteractionEnabled || !currentRule.isCustomActive);
  const [maxInteractions, setMaxInteractions] = useState(currentRule.maxInteractions || 5);

  const [abnormalEnabled, setAbnormalEnabled] = useState(currentRule.abnormalEnabled || !currentRule.isCustomActive);

  // 空壳会话（无对话内容）默认勾选，保证清理动作不会残留。
  const [emptySessionsEnabled, setEmptySessionsEnabled] = useState(
    currentRule.emptySessionsEnabled || !currentRule.isCustomActive
  );

  const draftRule = useMemo<SessionCleanupRule>(
    () => ({
      isCustomActive: inactiveEnabled || lowInteractionEnabled || abnormalEnabled || emptySessionsEnabled,
      inactiveDaysEnabled: inactiveEnabled,
      inactiveDays,
      lowInteractionEnabled,
      maxInteractions,
      abnormalEnabled,
      emptySessionsEnabled,
    }),
    [inactiveEnabled, inactiveDays, lowInteractionEnabled, maxInteractions, abnormalEnabled, emptySessionsEnabled]
  );

  // 计算当前命中清理规则的会话列表与数量
  const matchedSessionIds = useMemo(() => {
    if (!draftRule.isCustomActive) return new Set<string>();
    const now = Date.now();
    const set = new Set<string>();
    for (const s of allSessions) {
      if (matchesCleanupRule(s, draftRule, now)) {
        set.add(s.id);
      }
    }
    return set;
  }, [allSessions, draftRule]);

  return {
    draftRule, matchedSessionIds, inactiveEnabled, setInactiveEnabled, inactiveDays,
    setInactiveDays, lowInteractionEnabled, setLowInteractionEnabled, maxInteractions,
    setMaxInteractions, abnormalEnabled, setAbnormalEnabled, emptySessionsEnabled,
    setEmptySessionsEnabled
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
