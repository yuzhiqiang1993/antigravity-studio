import { useLayoutEffect, useRef, useState } from 'react';
import { StickyNote } from 'lucide-react';
import type { QuotaRefreshState } from '../../../types/ipc';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { QuotaRefreshCountdown } from '../components/QuotaRefreshCountdown';

export interface AccountCardFooterStatusProps {
  accountId: string;
  customNote?: string | null;
  operationFeedback?: { message: string } | null;
  syncTimeText: string;
  syncTimeTooltip: string;
  syncTimeColor: string;
  feedbackColor: string;
  quotaRefreshState?: QuotaRefreshState;
  isRefreshingNow: boolean;
  compact?: boolean;
  onEditNote?: ((anchorEl?: HTMLElement | null) => void) | null;
}

/**
 * 账号卡片底栏左侧状态区：同步时间/操作反馈 + 刷新倒计时 + 空间充足时的备注图标。
 *
 * 空间判定基于「外层可用宽度 - (时间 + 倒计时)固有宽度」，与备注图标自身是否挂载无关，
 * 避免溢出裁切半个图标或来回测量抖动；无备注账号不注册 ResizeObserver。
 */
export function AccountCardFooterStatus({
  accountId,
  customNote,
  operationFeedback,
  syncTimeText,
  syncTimeTooltip,
  syncTimeColor,
  feedbackColor,
  quotaRefreshState,
  isRefreshingNow,
  compact = false,
  onEditNote,
}: AccountCardFooterStatusProps) {
  const note = customNote?.trim() ?? '';
  const canShowNote = note.length > 0 && !operationFeedback;
  const containerRef = useRef<HTMLDivElement | null>(null);
  const leadingRef = useRef<HTMLDivElement | null>(null);
  const [noteFits, setNoteFits] = useState(false);

  // 最小预留宽度 = gap + 备注图标尺寸 + 右内边距（compact: 6 + 18；full: 8 + 20 + 4）
  const minNoteSpace = compact ? 24 : 32;

  useLayoutEffect(() => {
    if (!canShowNote) {
      setNoteFits(false);
      return;
    }
    const container = containerRef.current;
    const leading = leadingRef.current;
    if (!container || !leading) return;

    const measure = () => {
      const fits = container.clientWidth - leading.offsetWidth >= minNoteSpace;
      setNoteFits((prev) => (prev === fits ? prev : fits));
    };

    measure();
    if (typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(measure);
    observer.observe(container);
    observer.observe(leading);
    return () => observer.disconnect();
  }, [canShowNote, minNoteSpace]);

  const gapClass = compact ? 'gap-1.5' : 'gap-2';
  const textClass = compact ? 'text-[10.5px]' : 'text-[11px]';

  return (
    <div
      ref={containerRef}
      className={`flex min-w-0 flex-1 items-center overflow-hidden ${gapClass} ${compact ? '' : 'pr-1'}`}
    >
      <div
        ref={leadingRef}
        className={`flex items-center ${gapClass} ${operationFeedback ? 'min-w-0' : 'shrink-0'}`}
      >
        {operationFeedback ? (
          <StudioTooltip text={operationFeedback.message} className="min-w-0">
            <span
              className={`block truncate font-mono font-medium ${textClass}`}
              style={{ color: feedbackColor }}
            >
              {operationFeedback.message}
            </span>
          </StudioTooltip>
        ) : (
          <StudioTooltip text={syncTimeTooltip} className="shrink-0">
            <span
              className={`block whitespace-nowrap font-mono font-medium tabular-nums ${textClass}`}
              style={{ color: syncTimeColor }}
            >
              {syncTimeText}
            </span>
          </StudioTooltip>
        )}
        <QuotaRefreshCountdown state={quotaRefreshState} isRefreshing={isRefreshingNow} compact={compact} />
      </div>

      {canShowNote && noteFits && (
        <StudioTooltip text={note} maxWidth={320} delay={150} className="shrink-0">
          <button
            type="button"
            data-account-note-anchor={accountId}
            aria-label={note}
            onClick={(event) => {
              event.stopPropagation();
              onEditNote?.(event.currentTarget);
            }}
            className={`inline-flex shrink-0 items-center justify-center rounded-md text-[var(--md-sys-color-on-surface-variant)] transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_12%,transparent)] hover:text-[var(--md-sys-color-primary,#0284C7)] focus-visible:outline-2 focus-visible:outline-[var(--md-sys-color-primary)] ${
              onEditNote ? 'cursor-pointer' : 'cursor-default'
            } ${
              compact
                ? 'h-[18px] w-[18px] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant,#F1F5F9)_75%,transparent)]'
                : 'h-5 w-5'
            }`}
          >
            <StickyNote size={compact ? 11 : 12} aria-hidden="true" />
          </button>
        </StudioTooltip>
      )}
    </div>
  );
}
