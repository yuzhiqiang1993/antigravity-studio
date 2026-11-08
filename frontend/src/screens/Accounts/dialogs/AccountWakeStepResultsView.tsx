import React from 'react';
import {
  CheckCircle2,
  TriangleAlert,
  CircleAlert,
  Clock,
  ChevronUp,
  ChevronDown,
  Loader2,
  MinusCircle,
} from 'lucide-react';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import { useTranslation } from '../../../i18n';
import { maskEmail, isClaudeEligibleAccount } from '../types';
import {
  AccountWakeItemState,
  AccountWakeProgress,
  AccountWakeStatus,
  QuotaStatusPill,
  familyFiveHourCountdown,
} from './AccountWakeComponents';
import { argonQuotaDisplay } from '../argonQuota';

/** 状态徽章 */
const StatusBadge: React.FC<{
  status: AccountWakeStatus;
  itemState: AccountWakeItemState | undefined;
  progress: AccountWakeProgress;
  wakeGemini: boolean;
  wakeArgon: boolean;
  wakeClaude: boolean;
}> = ({ status, itemState, progress, wakeGemini, wakeArgon, wakeClaude }) => {
  const { t } = useTranslation();

  if (status === 'PENDING') {
    return (
      <span
        className="flex h-6 w-6 items-center justify-center"
        style={{ color: 'var(--md-sys-color-outline-variant, #CBD5E1)' }}
      >
        <Clock size={16} />
      </span>
    );
  }

  if (status === 'RUNNING') {
    return (
      <span
        className="flex items-center gap-1.5 rounded-xl px-2 py-1 text-[10px] font-semibold"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 15%, transparent)',
          color: 'var(--md-sys-color-primary, #0284C7)',
        }}
      >
        <Loader2 size={12} className="animate-spin" />
        {t('accountsWakeStatusRunning', {
          current: progress.finishedCount + 1,
          total: progress.totalCount,
        })}
      </span>
    );
  }

  if (status === 'SUCCESS') {
    const badges: string[] = [];
    if (wakeGemini && itemState?.geminiSuccess === true) badges.push('Gemini');
    if (wakeArgon && itemState?.argonSuccess === true) badges.push('Argon');
    if (wakeClaude && itemState?.claudeSuccess === true) badges.push('Claude');

    const text =
      badges.length > 0
        ? `${t('accountsWakeStatusSuccess')} · ${badges.join(' & ')} ●`
        : t('accountsWakeStatusSuccess');
    return (
      <span
        className="flex items-center gap-1.5 rounded-xl px-2 py-1 text-[10px] font-bold"
        style={{
          backgroundColor:
            'color-mix(in srgb, var(--studio-status-success, #047857) 15%, transparent)',
          color: 'var(--studio-status-success, #047857)',
        }}
      >
        <CheckCircle2 size={14} />
        {text}
      </span>
    );
  }

  if (status === 'PARTIAL_SUCCESS') {
    return (
      <span
        className="flex items-center gap-1.5 rounded-xl px-2 py-1 text-[10px] font-bold"
        style={{
          backgroundColor:
            'color-mix(in srgb, var(--studio-status-warning, #92400E) 15%, transparent)',
          color: 'var(--studio-status-warning, #92400E)',
        }}
      >
        <CheckCircle2 size={14} />
        {t('accountsWakeStatusPartial')}
      </span>
    );
  }

  if (status === 'RATE_LIMITED') {
    return (
      <span
        className="flex items-center gap-1.5 rounded-xl px-2 py-1 text-[10px] font-bold"
        style={{
          backgroundColor:
            'color-mix(in srgb, var(--studio-status-warning, #92400E) 18%, transparent)',
          color: 'var(--studio-status-warning, #92400E)',
        }}
      >
        <TriangleAlert size={14} />
        {t('accountsWakeStatusRateLimited')}
      </span>
    );
  }

  return (
    <span
      className="flex items-center gap-1.5 rounded-xl px-2 py-1 text-[10px] font-bold"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-error, #B91C1C) 15%, transparent)',
        color: 'var(--md-sys-color-error, #B91C1C)',
      }}
    >
      <CircleAlert size={14} />
      {t('accountsWakeStatusFailed')}
    </span>
  );
};

/** 可用性状态小徽章 */
const AssignedStatusBadge: React.FC<{ family: string; status: string }> = ({
  family,
  status,
}) => {
  const { t } = useTranslation();
  const map: Record<string, { bg: string; color: string; key: string }> = {
    AVAILABLE: {
      bg: 'color-mix(in srgb, var(--studio-status-success, #047857) 15%, transparent)',
      color: 'var(--studio-status-success, #047857)',
      key: 'accountsWakeSyncAvailable',
    },
    RESTRICTED: {
      bg: 'color-mix(in srgb, var(--md-sys-color-error, #B91C1C) 15%, transparent)',
      color: 'var(--md-sys-color-error, #B91C1C)',
      key: 'accountsWakeSyncRestricted',
    },
    RATE_LIMITED: {
      bg: 'color-mix(in srgb, var(--studio-status-warning, #92400E) 15%, transparent)',
      color: 'var(--studio-status-warning, #92400E)',
      key: 'accountsWakeSyncRateLimited',
    },
  };
  const entry = map[status];
  if (!entry) return null;

  return (
    <span
      className="mt-0.5 inline-flex w-fit rounded px-1.5 py-0.5 text-[10px] font-bold"
      style={{ backgroundColor: entry.bg, color: entry.color }}
    >
      {t('accountsWakeSyncStatus', { family, status: t(entry.key as never) })}
    </span>
  );
};

export interface AccountWakeStepResultsViewProps {
  selectedAccounts: AccountInfo[];
  progress: AccountWakeProgress;
  quotas: Record<string, AccountQuotaSnapshot>;
  isPrivacyMode: boolean;
  expandedAccountIds: string[];
  wakePrompt: string;
  wakeGemini: boolean;
  wakeArgon: boolean;
  wakeClaude: boolean;
  isSingleMode?: boolean;
  onToggleExpanded: (accountId: string) => void;
}

export const AccountWakeStepResultsView: React.FC<AccountWakeStepResultsViewProps> = ({
  selectedAccounts,
  progress,
  quotas,
  isPrivacyMode,
  expandedAccountIds,
  wakePrompt,
  wakeGemini,
  wakeArgon,
  wakeClaude,
  isSingleMode = false,
  onToggleExpanded,
}) => {
  const { t } = useTranslation();
  const isRunning = progress.isRunning;

  const allStates = Object.values(progress.states);
  const successCount = allStates.filter(
    (st) => st.status === 'SUCCESS' || st.status === 'PARTIAL_SUCCESS'
  ).length;
  const failedCount = allStates.filter(
    (st) => st.status === 'FAILED' || st.status === 'RATE_LIMITED'
  ).length;

  const progressRatio = progress.totalCount > 0 ? progress.finishedCount / progress.totalCount : 0;
  const now = Math.floor(Date.now() / 1000);

  return (
    <div className="flex h-full w-full flex-col gap-2.5">
      {/* 1. 总览面板（单账号模式下隐藏） */}
      {!isSingleMode && (
        <div
          className="flex w-full flex-col gap-2 rounded-xl border px-3.5 py-2.5"
          style={{
            backgroundColor: isRunning
              ? 'color-mix(in srgb, var(--md-sys-color-primary-container, #E0F2FE) 22%, transparent)'
              : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 40%, transparent)',
            borderColor: isRunning
              ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 35%, transparent)'
              : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 30%, transparent)',
          }}
        >
          <div className="flex w-full items-center justify-between">
            <div className="flex min-w-0 items-center gap-2">
              {isRunning ? (
                <>
                  <Loader2
                    size={16}
                    className="shrink-0 animate-spin"
                    style={{ color: 'var(--md-sys-color-primary, #0284C7)' }}
                  />
                  <span
                    className="truncate text-[12px] font-semibold"
                    style={{ color: 'var(--md-sys-color-primary, #0284C7)' }}
                  >
                    {t('accountsWakeStep3RunningHint')}
                  </span>
                </>
              ) : (
                <>
                  <CheckCircle2
                    size={16}
                    className="shrink-0"
                    style={{ color: 'var(--studio-status-success, #047857)' }}
                  />
                  <span
                    className="truncate text-[12px] font-semibold"
                    style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
                  >
                    {t('accountsWakeStep3FinishedSummary', {
                      success: successCount,
                      failed: failedCount,
                      total: progress.totalCount,
                    })}
                  </span>
                </>
              )}
            </div>

            <span
              className="shrink-0 rounded-md border px-2 py-0.5 font-mono text-[10px] font-bold"
              style={{
                backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface, #FFFFFF) 70%, transparent)',
                borderColor:
                  'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 40%, transparent)',
                color: isRunning
                  ? 'var(--md-sys-color-primary, #0284C7)'
                  : 'var(--md-sys-color-on-surface, #0F172A)',
              }}
            >
              {progress.finishedCount} / {progress.totalCount}
            </span>
          </div>

          <div
            className="h-1.5 w-full overflow-hidden rounded-full"
            style={{ backgroundColor: 'var(--md-sys-color-surface-variant, #F1F5F9)' }}
          >
            <div
              className="h-full rounded-full transition-all duration-300"
              style={{
                width: `${progressRatio * 100}%`,
                backgroundColor: isRunning
                  ? 'var(--md-sys-color-primary, #0284C7)'
                  : 'var(--studio-status-success, #047857)',
              }}
            />
          </div>
        </div>
      )}

      {/* 2. 结果卡片流 */}
      <div
        className="flex w-full flex-1 flex-col gap-1.5 overflow-y-auto rounded-xl border p-2"
        style={{
          borderColor:
            'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 25%, transparent)',
        }}
      >
        {selectedAccounts.map((account) => {
          const itemState = progress.states[account.id];
          const status: AccountWakeStatus = itemState?.status ?? 'PENDING';
          const isExpanded = expandedAccountIds.includes(account.id);
          const displayEmail = isPrivacyMode
            ? maskEmail(account.profile?.email || '')
            : account.profile?.email || '';
          const snapshot = quotas[account.id];
          const argonDisp = argonQuotaDisplay(snapshot);

          const cardStyle = (() => {
            switch (status) {
              case 'SUCCESS':
                return {
                  bg: 'color-mix(in srgb, var(--studio-status-success, #047857) 8%, transparent)',
                  border: 'color-mix(in srgb, var(--studio-status-success, #047857) 35%, transparent)',
                };
              case 'PARTIAL_SUCCESS':
                return {
                  bg: 'color-mix(in srgb, var(--studio-status-warning, #92400E) 8%, transparent)',
                  border: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 25%, transparent)',
                };
              case 'RATE_LIMITED':
                return {
                  bg: 'color-mix(in srgb, var(--studio-status-warning, #92400E) 10%, transparent)',
                  border: 'color-mix(in srgb, var(--studio-status-warning, #92400E) 45%, transparent)',
                };
              case 'FAILED':
                return {
                  bg: 'color-mix(in srgb, var(--md-sys-color-error, #B91C1C) 8%, transparent)',
                  border: 'color-mix(in srgb, var(--md-sys-color-error, #B91C1C) 35%, transparent)',
                };
              case 'RUNNING':
                return {
                  bg: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 8%, transparent)',
                  border: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 45%, transparent)',
                };
              default:
                return {
                  bg: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 28%, transparent)',
                  border: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 25%, transparent)',
                };
            }
          })();

          const geminiText =
            itemState?.geminiResponse ||
            itemState?.geminiMessage ||
            (status === 'RUNNING'
              ? t('accountsWakeDetailsCalling')
              : status === 'PENDING'
                ? t('accountsWakeDetailsPendingCall')
                : t('accountsWakeDetailsNoResponse'));

          const argonText =
            itemState?.argonResponse ||
            itemState?.argonMessage ||
            (status === 'RUNNING'
              ? t('accountsWakeDetailsCalling')
              : status === 'PENDING'
                ? t('accountsWakeDetailsPendingCall')
                : t('accountsWakeDetailsNoResponse'));

          const claudeText =
            itemState?.claudeResponse ||
            itemState?.claudeMessage ||
            (status === 'RUNNING'
              ? t('accountsWakeDetailsCalling')
              : status === 'PENDING'
                ? t('accountsWakeDetailsPendingCall')
                : t('accountsWakeDetailsNoResponse'));

          return (
            <div
              key={account.id}
              className="flex w-full flex-col gap-1.5 rounded-[10px] border px-3.5 py-2 transition-all"
              style={{ backgroundColor: cardStyle.bg, borderColor: cardStyle.border }}
            >
              {/* 行 1：邮箱 + 标签 + 状态徽章 + 展开箭头 */}
              <div
                role="button"
                onClick={() => onToggleExpanded(account.id)}
                className="flex w-full cursor-pointer items-center justify-between gap-2"
              >
                <div className="flex min-w-0 flex-1 items-center gap-1.5">
                  <span
                    className="truncate text-[14px] font-semibold"
                    style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
                  >
                    {displayEmail}
                  </span>
                  {(account.tags || []).map((tag) => (
                    <span
                      key={tag}
                      className="shrink-0 rounded px-1.5 py-px text-[10px]"
                      style={{
                        backgroundColor:
                          'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 60%, transparent)',
                        color: 'var(--md-sys-color-on-surface-variant, #475569)',
                      }}
                    >
                      {tag}
                    </span>
                  ))}
                </div>

                <div className="flex shrink-0 items-center gap-1.5">
                  <StatusBadge
                    status={status}
                    itemState={itemState}
                    progress={progress}
                    wakeGemini={wakeGemini}
                    wakeArgon={wakeArgon}
                    wakeClaude={wakeClaude}
                  />
                  {isExpanded ? (
                    <ChevronUp
                      size={16}
                      style={{
                        color: isExpanded
                          ? 'var(--md-sys-color-primary, #0284C7)'
                          : 'var(--md-sys-color-outline, #94A3B8)',
                      }}
                    />
                  ) : (
                    <ChevronDown
                      size={16}
                      style={{ color: 'var(--md-sys-color-outline, #94A3B8)' }}
                    />
                  )}
                </div>
              </div>

              {/* 行 2：配额状态药丸 */}
              <div
                role="button"
                onClick={() => onToggleExpanded(account.id)}
                className="flex cursor-pointer items-center gap-2 flex-wrap"
              >
                <QuotaStatusPill
                  label="Gemini"
                  countdown={familyFiveHourCountdown(snapshot, 'gemini', now)}
                  activeColor="var(--md-sys-color-primary, #0284C7)"
                  inactiveText={t('accountsWakeWindowInactive')}
                />
                {argonDisp && argonDisp.state !== 'disabled' && (
                  <span
                    className="flex h-6 items-center gap-1.5 rounded-md border px-2 text-[10px] leading-none"
                    style={{
                      backgroundColor: 'color-mix(in srgb, #F59E0B 12%, transparent)',
                      borderColor: 'color-mix(in srgb, #F59E0B 40%, transparent)',
                      color: '#D97706',
                      fontWeight: 600,
                    }}
                  >
                    <span className="h-1.5 w-1.5 shrink-0 rounded-full bg-[#F59E0B]" />
                    Argon: {argonDisp.state === 'independent' ? '独立配额' : '共用配额'}
                  </span>
                )}
                {wakeClaude && isClaudeEligibleAccount(account, snapshot) && (
                  <QuotaStatusPill
                    label="Claude"
                    countdown={familyFiveHourCountdown(snapshot, 'claude', now)}
                    activeColor="var(--md-sys-color-secondary, #6366F1)"
                    inactiveText={t('accountsWakeWindowInactive')}
                  />
                )}
              </div>

              {/* 折叠审计面板 */}
              {isExpanded && (
                <div
                  className="flex w-full flex-col gap-2 rounded-lg border p-2.5 mt-1"
                  style={{
                    backgroundColor:
                      'color-mix(in srgb, var(--md-sys-color-surface, #FFFFFF) 90%, transparent)',
                    borderColor:
                      'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)',
                  }}
                >
                  {/* 提示词行 */}
                  <div className="flex w-full items-start gap-2">
                    <span
                      className="w-[84px] shrink-0 text-[11px] font-bold"
                      style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
                    >
                      {t('accountsWakeDetailsRequest')}:
                    </span>
                    <span
                      className="min-w-0 flex-1 text-[12px]"
                      style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
                    >
                      {itemState?.prompt ?? wakePrompt}
                    </span>
                  </div>

                  {/* Gemini 结果行 */}
                  {wakeGemini && (
                    <div className="flex w-full items-start gap-2">
                      <span
                        className="w-[84px] shrink-0 text-[11px] font-bold"
                        style={{ color: 'var(--md-sys-color-primary, #0284C7)' }}
                      >
                        Gemini:
                      </span>
                      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                        {itemState?.geminiSkipped ? (
                          <span
                            className="inline-flex w-fit items-center gap-1 rounded px-1.5 py-0.5 text-[10px] font-medium"
                            style={{
                              backgroundColor:
                                'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 70%, transparent)',
                              color: 'var(--md-sys-color-outline, #94A3B8)',
                            }}
                          >
                            <MinusCircle size={10} />
                            {itemState.geminiMessage || t('accountsWakeTargetSkippedBadge')}
                          </span>
                        ) : (
                          <>
                            {itemState?.geminiModel != null && (
                              <span
                                className="text-[10px] font-mono"
                                style={{ color: 'var(--md-sys-color-primary, #0284C7)' }}
                              >
                                {t('accountsWakeDetailsModel')}: {itemState.geminiModel}
                              </span>
                            )}
                            <span
                              className="break-words text-[12px]"
                              style={{
                                color:
                                  itemState?.geminiSuccess === false
                                    ? 'var(--md-sys-color-error, #B91C1C)'
                                    : 'var(--md-sys-color-on-surface-variant, #475569)',
                              }}
                            >
                              {geminiText}
                            </span>
                            {itemState?.geminiAssignedStatus != null && (
                              <AssignedStatusBadge
                                family="Gemini"
                                status={itemState.geminiAssignedStatus}
                              />
                            )}
                          </>
                        )}
                      </div>
                    </div>
                  )}

                  {/* Argon 结果行 */}
                  {wakeArgon && (
                    <div className="flex w-full items-start gap-2">
                      <span
                        className="w-[84px] shrink-0 text-[11px] font-bold"
                        style={{ color: '#D97706' }}
                      >
                        Argon:
                      </span>
                      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                        {itemState?.argonSkipped ? (
                          <span
                            className="inline-flex w-fit items-center gap-1 rounded px-1.5 py-0.5 text-[10px] font-medium"
                            style={{
                              backgroundColor:
                                'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 70%, transparent)',
                              color: 'var(--md-sys-color-outline, #94A3B8)',
                            }}
                          >
                            <MinusCircle size={10} />
                            {itemState.argonMessage || t('accountsWakeTargetSkippedBadge')}
                          </span>
                        ) : (
                          <>
                            {itemState?.argonModel != null && (
                              <span className="text-[10px] font-mono text-[#D97706]">
                                {t('accountsWakeDetailsModel')}: {itemState.argonModel}
                              </span>
                            )}
                            <span
                              className="break-words text-[12px]"
                              style={{
                                color:
                                  itemState?.argonSuccess === false
                                    ? 'var(--md-sys-color-error, #B91C1C)'
                                    : 'var(--md-sys-color-on-surface-variant, #475569)',
                              }}
                            >
                              {argonText}
                            </span>
                          </>
                        )}
                      </div>
                    </div>
                  )}

                  {/* Claude 结果行 */}
                  {wakeClaude && (
                    <div className="flex w-full items-start gap-2">
                      <span
                        className="w-[84px] shrink-0 text-[11px] font-bold"
                        style={{ color: 'var(--md-sys-color-secondary, #6366F1)' }}
                      >
                        Claude:
                      </span>
                      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                        {itemState?.claudeSkipped ? (
                          <span
                            className="inline-flex w-fit items-center gap-1 rounded px-1.5 py-0.5 text-[10px] font-medium"
                            style={{
                              backgroundColor:
                                'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 70%, transparent)',
                              color: 'var(--md-sys-color-outline, #94A3B8)',
                            }}
                          >
                            <MinusCircle size={10} />
                            {itemState.claudeMessage || t('accountsWakeTargetSkippedBadge')}
                          </span>
                        ) : (
                          <>
                            {itemState?.claudeModel != null && (
                              <span
                                className="text-[10px] font-mono"
                                style={{ color: 'var(--md-sys-color-secondary, #6366F1)' }}
                              >
                                {t('accountsWakeDetailsModel')}: {itemState.claudeModel}
                              </span>
                            )}
                            <span
                              className="break-words text-[12px]"
                              style={{
                                color:
                                  itemState?.claudeSuccess === false
                                    ? 'var(--md-sys-color-error, #B91C1C)'
                                    : 'var(--md-sys-color-on-surface-variant, #475569)',
                              }}
                            >
                              {claudeText}
                            </span>
                            {itemState?.claudeAssignedStatus != null && (
                              <AssignedStatusBadge
                                family="Claude"
                                status={itemState.claudeAssignedStatus}
                              />
                            )}
                          </>
                        )}
                      </div>
                    </div>
                  )}

                  {/* 错误汇总 */}
                  {itemState?.errorMessage && (
                    <div className="flex w-full items-start gap-2">
                      <span
                        className="w-[84px] shrink-0 text-[11px] font-bold"
                        style={{ color: 'var(--md-sys-color-error, #B91C1C)' }}
                      >
                        {t('commonError')}:
                      </span>
                      <span
                        className="min-w-0 flex-1 break-words text-[12px]"
                        style={{ color: 'var(--md-sys-color-error, #B91C1C)' }}
                      >
                        {itemState.errorMessage}
                      </span>
                    </div>
                  )}
                </div>
              )}
            </div>
          );
        })}
      </div>
    </div>
  );
};
