import React, { useState, useMemo } from 'react';
import { Filter, Calendar, MessageSquare, AlertTriangle, CheckSquare, Ban } from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';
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
 * 快速筛选与清理规则对话框
 * （1:1 对齐 CMP `session/components/SessionCleanupRuleDialog.kt`，固定最大宽度 520px）。
 */
export const SessionCleanupRuleDialog: React.FC<SessionCleanupRuleDialogProps> = ({
  currentRule,
  allSessions,
  onDismiss,
  onApplyRule,
  onApplyAndBatchSelect,
  onResetRule,
}) => {
  const { t } = useTranslation();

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
      title={t('sessionsCleanupRuleDialogTitle' as never) || '会话清理与快速筛选规则'}
      subtitle={t('sessionsCleanupRuleDialogSubtitle' as never) || '设置陈旧未活动或低交互测试会话的命中条件，以便快速批量归档或清理'}
      icon={<Filter size={20} />}
      maxWidth={520}
      onDismiss={onDismiss}
      actions={
        <div className="flex w-full items-center justify-between">
          <button
            type="button"
            onClick={handleReset}
            className="rounded px-2 py-1 text-xs text-[var(--md-sys-color-on-surface-variant)] hover:text-[var(--md-sys-color-on-surface)]"
          >
            {t('commonReset' as never) || '重置规则'}
          </button>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={onDismiss}
              className="rounded-lg border border-[var(--md-sys-color-outline-variant)] px-4 py-2 text-xs font-semibold text-[var(--md-sys-color-on-surface)] transition-colors hover:bg-black/5 dark:hover:bg-white/10"
            >
              {t('commonCancel' as never) || '取消'}
            </button>
            <button
              type="button"
              onClick={handleApplyAndSelect}
              disabled={matchedSessionIds.size === 0}
              className="flex items-center gap-1.5 rounded-lg border border-[var(--md-sys-color-primary)] px-3 py-2 text-xs font-semibold text-[var(--md-sys-color-primary)] transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] disabled:opacity-40"
            >
              <CheckSquare size={13} />
              <span>全选命中的会话 ({matchedSessionIds.size})</span>
            </button>
            <StudioButton onClick={handleApply}>
              {t('commonApply' as never) || '应用规则'}
            </StudioButton>
          </div>
        </div>
      }
    >
      <div className="flex flex-col gap-4 py-2">
        {/* 命中统计看板 */}
        <div className="flex items-center justify-between rounded-xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container)] p-3">
          <div className="flex flex-col">
            <span className="text-xs font-semibold text-[var(--md-sys-color-on-surface)]">
              当前命中筛选条件的会话
            </span>
            <span className="text-[11px] text-[var(--studio-text-muted)]">
              条件之间为「满足其一即可」的或关系
            </span>
          </div>
          <span className="text-base font-bold tabular-nums text-[var(--md-sys-color-primary)]">
            {matchedSessionIds.size} / {allSessions.length}
          </span>
        </div>

        {/* 规则 1：陈旧未活动天数 */}
        <div className="flex flex-col gap-2 rounded-xl border border-[var(--md-sys-color-outline-variant)] p-3.5">
          <div className="flex items-center justify-between">
            <label className="flex cursor-pointer items-center gap-2 text-xs font-semibold text-[var(--md-sys-color-on-surface)]">
              <input
                type="checkbox"
                checked={inactiveEnabled}
                onChange={(e) => setInactiveEnabled(e.target.checked)}
                className="h-4 w-4 rounded accent-[var(--md-sys-color-primary)]"
              />
              <Calendar size={14} />
              <span>长期未活动会话</span>
            </label>
            <span className="text-xs font-semibold tabular-nums text-[var(--md-sys-color-primary)]">
              {inactiveDays} 天以上
            </span>
          </div>
          {inactiveEnabled && (
            <div className="flex items-center gap-3 pt-1">
              <input
                type="range"
                min={7}
                max={180}
                step={1}
                value={inactiveDays}
                onChange={(e) => setInactiveDays(Number(e.target.value))}
                className="flex-1 accent-[var(--md-sys-color-primary)]"
              />
              <div className="flex gap-1.5 text-[10px]">
                {[14, 30, 60, 90].map((d) => (
                  <button
                    key={d}
                    type="button"
                    onClick={() => setInactiveDays(d)}
                    className={`rounded px-1.5 py-0.5 border ${
                      inactiveDays === d
                        ? 'bg-[var(--md-sys-color-primary)] text-white border-[var(--md-sys-color-primary)]'
                        : 'border-[var(--md-sys-color-outline-variant)] text-[var(--studio-text-muted)]'
                    }`}
                  >
                    {d}天
                  </button>
                ))}
              </div>
            </div>
          )}
        </div>

        {/* 规则 2：低交互会话 */}
        <div className="flex flex-col gap-2 rounded-xl border border-[var(--md-sys-color-outline-variant)] p-3.5">
          <div className="flex items-center justify-between">
            <label className="flex cursor-pointer items-center gap-2 text-xs font-semibold text-[var(--md-sys-color-on-surface)]">
              <input
                type="checkbox"
                checked={lowInteractionEnabled}
                onChange={(e) => setLowInteractionEnabled(e.target.checked)}
                className="h-4 w-4 rounded accent-[var(--md-sys-color-primary)]"
              />
              <MessageSquare size={14} />
              <span>极少交互的测试会话</span>
            </label>
            <span className="text-xs font-semibold tabular-nums text-[var(--md-sys-color-primary)]">
              最多 {maxInteractions} 步
            </span>
          </div>
          {lowInteractionEnabled && (
            <div className="flex items-center gap-3 pt-1">
              <input
                type="range"
                min={1}
                max={20}
                step={1}
                value={maxInteractions}
                onChange={(e) => setMaxInteractions(Number(e.target.value))}
                className="flex-1 accent-[var(--md-sys-color-primary)]"
              />
              <div className="flex gap-1.5 text-[10px]">
                {[1, 3, 5, 10].map((steps) => (
                  <button
                    key={steps}
                    type="button"
                    onClick={() => setMaxInteractions(steps)}
                    className={`rounded px-1.5 py-0.5 border ${
                      maxInteractions === steps
                        ? 'bg-[var(--md-sys-color-primary)] text-white border-[var(--md-sys-color-primary)]'
                        : 'border-[var(--md-sys-color-outline-variant)] text-[var(--studio-text-muted)]'
                    }`}
                  >
                    ≤{steps}步
                  </button>
                ))}
              </div>
            </div>
          )}
        </div>

        {/* 规则 3：异常或无法解析的会话 */}
        <div className="flex items-center justify-between rounded-xl border border-[var(--md-sys-color-outline-variant)] p-3.5">
          <label className="flex cursor-pointer items-center gap-2 text-xs font-semibold text-[var(--md-sys-color-on-surface)]">
            <input
              type="checkbox"
              checked={abnormalEnabled}
              onChange={(e) => setAbnormalEnabled(e.target.checked)}
              className="h-4 w-4 rounded accent-[var(--md-sys-color-primary)]"
            />
            <AlertTriangle size={14} style={{ color: 'var(--studio-status-warning)' }} />
            <span>异常、损坏或无法打开的会话</span>
          </label>
        </div>

        {/* 规则 4：空壳会话（无对话内容） */}
        <div className="flex items-center justify-between rounded-xl border border-[var(--md-sys-color-outline-variant)] p-3.5">
          <label className="flex cursor-pointer items-center gap-2 text-xs font-semibold text-[var(--md-sys-color-on-surface)]">
            <input
              type="checkbox"
              checked={emptySessionsEnabled}
              onChange={(e) => setEmptySessionsEnabled(e.target.checked)}
              className="h-4 w-4 rounded accent-[var(--md-sys-color-primary)]"
            />
            <Ban size={14} style={{ color: 'var(--studio-text-muted)' }} />
            <span>空会话（无任何对话内容）</span>
          </label>
          <span className="text-[11px] text-[var(--studio-text-muted)]">
            {allSessions.filter((s) => s.isEmpty).length} 条
          </span>
        </div>
      </div>
    </StudioDialogScaffold>
  );
};
