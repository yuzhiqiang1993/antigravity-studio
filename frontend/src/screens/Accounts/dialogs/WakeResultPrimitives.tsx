import React, { useEffect, useState } from 'react';
import {
  CheckCircle2,
  TriangleAlert,
  CircleAlert,
  Clock, Loader2,
  MinusCircle
} from 'lucide-react';
import { useTranslation } from '../../../i18n';
import {
  AccountWakeItemState,
  AccountWakeProgress, AccountWakeStatus
} from './AccountWakeComponents';

/** 状态徽章 */
export const StatusBadge: React.FC<{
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
        style={{ color: 'var(--studio-text-muted, #4B5B70)' }}
      >
        <Clock size={16} />
      </span>
    );
  }

  if (status === 'RUNNING') {
    return (
      <span
        className="flex items-center gap-1.5 rounded-xl border px-2 py-1 text-[10px] font-semibold studio-badge-active"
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
        className="flex items-center gap-1.5 rounded-xl border px-2 py-1 text-[10px] font-bold studio-badge-success"
      >
        <CheckCircle2 size={14} />
        {text}
      </span>
    );
  }

  if (status === 'PARTIAL_SUCCESS') {
    return (
      <span
        className="flex items-center gap-1.5 rounded-xl border px-2 py-1 text-[10px] font-bold studio-badge-warning"
      >
        <CheckCircle2 size={14} />
        {t('accountsWakeStatusPartial')}
      </span>
    );
  }

  if (status === 'RATE_LIMITED') {
    return (
      <span
        className="flex items-center gap-1.5 rounded-xl border px-2 py-1 text-[10px] font-bold studio-badge-warning"
      >
        <TriangleAlert size={14} />
        {t('accountsWakeStatusRateLimited')}
      </span>
    );
  }

  return (
    <span
      className="flex items-center gap-1.5 rounded-xl border px-2 py-1 text-[10px] font-bold studio-badge-error"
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
  const map: Record<string, { badgeClass: string; key: string }> = {
    AVAILABLE: {
      badgeClass: 'studio-badge-success',
      key: 'accountsWakeSyncAvailable',
    },
    RESTRICTED: {
      badgeClass: 'studio-badge-error',
      key: 'accountsWakeSyncRestricted',
    },
    RATE_LIMITED: {
      badgeClass: 'studio-badge-warning',
      key: 'accountsWakeSyncRateLimited',
    },
  };
  const entry = map[status];
  if (!entry) return null;

  return (
    <span
      className={`mt-0.5 inline-flex w-fit rounded border px-1.5 py-0.5 text-[10px] font-bold ${entry.badgeClass}`}
    >
      {t('accountsWakeSyncStatus', { family, status: t(entry.key as never) })}
    </span>
  );
};

/** 单模型族实时状态行（统一 M3 表面与文字层次，去除多色混杂） */
export const FamilyTargetRow: React.FC<{
  label: string;
  modelName?: string | null;
  skipped?: boolean | null;
  success?: boolean | null;
  text: string;
  assignedStatus?: string | null;
  statusFamilyName?: string;
  isAccountRunning: boolean;
}> = ({
  label,
  modelName,
  skipped,
  success,
  text,
  assignedStatus,
  statusFamilyName,
  isAccountRunning,
}) => {
    const { t } = useTranslation();
    const isFamilyRunning = isAccountRunning && !skipped && success == null;

    return (
      <div className="flex w-full items-start gap-3">
        <span
          className="w-[68px] shrink-0 pt-0.5 text-[12px] font-semibold"
          style={{ color: 'var(--studio-text-primary, #0F172A)' }}
        >
          {label}
        </span>
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          {skipped ? (
            <span
              className="inline-flex w-fit items-center gap-1 rounded-md border px-2 py-0.5 text-[11px] font-medium"
              style={{
                backgroundColor:
                  'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 60%, transparent)',
                borderColor:
                  'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)',
                color: 'var(--studio-text-muted, #4B5B70)',
              }}
            >
              <MinusCircle size={11} />
              {text || t('accountsWakeTargetSkippedBadge')}
            </span>
          ) : (
            <>
              {modelName != null && (
                <div className="flex items-center gap-1.5">
                  <span
                    className="inline-flex items-center rounded-md border px-2 py-0.5 font-mono text-[11px] font-medium"
                    style={{
                      backgroundColor:
                        'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 55%, transparent)',
                      borderColor:
                        'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)',
                      color: 'var(--studio-text-secondary, #334155)',
                    }}
                  >
                    {modelName}
                  </span>
                  {isFamilyRunning && (
                    <Loader2
                      size={12}
                      className="animate-spin"
                      style={{ color: 'var(--md-sys-color-primary, #0284C7)' }}
                    />
                  )}
                  {success === true && (
                    <CheckCircle2
                      size={13}
                      style={{ color: 'var(--studio-status-success, #047857)' }}
                    />
                  )}
                  {success === false && (
                    <CircleAlert
                      size={13}
                      style={{ color: 'var(--md-sys-color-error, #B91C1C)' }}
                    />
                  )}
                </div>
              )}
              <div className="flex items-center gap-1.5">
                {modelName == null && isFamilyRunning && (
                  <Loader2
                    size={12}
                    className="shrink-0 animate-spin"
                    style={{ color: 'var(--md-sys-color-primary, #0284C7)' }}
                  />
                )}
                <span
                  className="break-words text-[12px] leading-snug"
                  style={{
                    color:
                      success === false
                        ? 'var(--md-sys-color-error, #B91C1C)'
                        : 'var(--studio-text-tertiary, #475569)',
                  }}
                >
                  {text}
                </span>
              </div>
              {assignedStatus != null && statusFamilyName && (
                <AssignedStatusBadge family={statusFamilyName} status={assignedStatus} />
              )}
            </>
          )}
        </div>
      </div>
    );
  };

/** 叶子秒表徽章：独立驱动 100ms 计时，避免触发整个唤醒弹窗重渲染。 */
export const WakeElapsedBadge: React.FC<{
  isRunning: boolean;
  startedAtMs?: number;
  elapsedMs?: number;
}> = ({ isRunning, startedAtMs, elapsedMs }) => {
  const [liveElapsedMs, setLiveElapsedMs] = useState<number>(() =>
    isRunning && startedAtMs && startedAtMs > 0
      ? Math.max(0, Date.now() - startedAtMs)
      : elapsedMs ?? 0
  );

  useEffect(() => {
    if (!isRunning || !startedAtMs || startedAtMs <= 0) {
      setLiveElapsedMs(elapsedMs ?? 0);
      return;
    }
    setLiveElapsedMs(Math.max(0, Date.now() - startedAtMs));
    const timer = window.setInterval(() => {
      setLiveElapsedMs(Math.max(0, Date.now() - startedAtMs));
    }, 100);
    return () => window.clearInterval(timer);
  }, [isRunning, startedAtMs, elapsedMs]);

  if (liveElapsedMs <= 0) return null;

  return (
    <span
      className="rounded-md border px-2 py-0.5 font-mono text-[10px] font-semibold"
      style={{
        backgroundColor:
          'color-mix(in srgb, var(--md-sys-color-surface, #FFFFFF) 70%, transparent)',
        borderColor:
          'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 40%, transparent)',
        color: 'var(--studio-text-secondary, #475569)',
      }}
    >
      {(liveElapsedMs / 1000).toFixed(1)}s
    </span>
  );
};
