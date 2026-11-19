import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { ArrowUpCircle, CheckCircle2, RotateCw, X } from 'lucide-react';
import { StudioApi } from '../ipc/bindings';
import { useTranslation } from '../i18n';
import { useUpdateStore } from '../stores/useUpdateStore';
import { useModalPresenceStore } from '../stores/useModalPresenceStore';
import { useInFlightSessionStore } from '../stores/useInFlightSessionStore';
import { notify } from '../stores/useNotificationStore';
import { useStableInFlightGuard } from '../hooks/useStableInFlightGuard';
import {
  buildUpdateMetaParts,
  countLiveInFlightSessions,
  extractChangelogHighlight,
  getUpdateAssetPresentation,
} from '../utils/updatePresentation';

const TOAST_AUTO_HIDE_MS = 8000;

/**
 * 全局「轻羽浮笺」宿主与里程碑调度器：
 * - 每版本至多在「首次发现」与「后台下载就绪且稳定空闲」两个里程碑各轻触 1 次；
 * - 仅当窗口可见且无任意模态框遮挡时出现；8 秒后自动静默退场，悬停/聚焦暂停；
 * - 固定右下角 320px（z-[9800]，严格低于模态遮罩 9990 与 Snackbar 9999，最小宽下与居中 Snackbar 保留 60px 净空）。
 */
export const UpdateToastHost: React.FC = () => {
  const { s, language } = useTranslation();
  const activeRelease = useUpdateStore((st) => st.activeRelease);
  const downloadState = useUpdateStore((st) => st.downloadState);
  const showUpdateDialog = useUpdateStore((st) => st.showUpdateDialog);
  const toastMode = useUpdateStore((st) => st.toastMode);
  const installing = useUpdateStore((st) => st.installing);
  const tryShowMilestoneToast = useUpdateStore((st) => st.tryShowMilestoneToast);
  const triggerReadyPulse = useUpdateStore((st) => st.triggerReadyPulse);
  const dismissToast = useUpdateStore((st) => st.dismissToast);
  const openUpdateDialog = useUpdateStore((st) => st.openUpdateDialog);
  const setInstalling = useUpdateStore((st) => st.setInstalling);

  const modalOpenCount = useModalPresenceStore((st) => st.openCount);
  const { isIdleStable } = useStableInFlightGuard();

  const [docVisible, setDocVisible] = useState(() =>
    typeof document === 'undefined' ? true : document.visibilityState === 'visible',
  );
  const [paused, setPaused] = useState(false);
  const prevIdleStableRef = useRef(isIdleStable);
  const hideTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    if (typeof document === 'undefined') return;
    const handleVis = () => setDocVisible(document.visibilityState === 'visible');
    document.addEventListener('visibilitychange', handleVis);
    return () => document.removeEventListener('visibilitychange', handleVis);
  }, []);

  const asset = useMemo(
    () => (activeRelease ? getUpdateAssetPresentation(activeRelease, downloadState) : null),
    [activeRelease, downloadState],
  );
  const completed = Boolean(
    activeRelease?.has_update && downloadState.status === 'completed' && asset?.matchesDownload,
  );
  const canAutoInstall = Boolean(
    completed && activeRelease?.download_url && asset?.name && activeRelease?.can_auto_install,
  );

  // 里程碑触发调度：仅在窗口可见且无模态框打开时生效
  useEffect(() => {
    const justBecameIdle = !prevIdleStableRef.current && isIdleStable;
    prevIdleStableRef.current = isIdleStable;

    if (!activeRelease?.has_update || showUpdateDialog || modalOpenCount > 0 || !docVisible) {
      return;
    }

    if (completed) {
      // 支持自动安装重启时，需等网关进入 2 秒稳定空闲后再放行就绪里程碑
      if (canAutoInstall && !isIdleStable) return;
      const shown = tryShowMilestoneToast('ready');
      if (!shown && justBecameIdle) {
        triggerReadyPulse();
      }
      return;
    }

    if (downloadState.status === 'idle') {
      tryShowMilestoneToast('discovered');
    }
  }, [
    activeRelease,
    downloadState.status,
    completed,
    canAutoInstall,
    showUpdateDialog,
    modalOpenCount,
    docVisible,
    isIdleStable,
    tryShowMilestoneToast,
    triggerReadyPulse,
  ]);

  // 有模态框突然打开时主动收敛浮笺，绝不压层抢焦点
  useEffect(() => {
    if ((modalOpenCount > 0 || showUpdateDialog) && toastMode) {
      dismissToast();
    }
  }, [modalOpenCount, showUpdateDialog, toastMode, dismissToast]);

  // 8 秒静默退场（悬停或聚焦暂停）
  useEffect(() => {
    if (hideTimerRef.current !== null) {
      clearTimeout(hideTimerRef.current);
      hideTimerRef.current = null;
    }
    if (!toastMode || paused) return;
    hideTimerRef.current = setTimeout(() => {
      hideTimerRef.current = null;
      dismissToast();
    }, TOAST_AUTO_HIDE_MS);
    return () => {
      if (hideTimerRef.current !== null) {
        clearTimeout(hideTimerRef.current);
        hideTimerRef.current = null;
      }
    };
  }, [toastMode, paused, dismissToast]);

  const handlePrimaryClick = useCallback(async () => {
    const mode = toastMode;
    dismissToast();
    if (mode === 'ready' && canAutoInstall) {
      if (installing) return;
      const currentLive = countLiveInFlightSessions(
        useInFlightSessionStore.getState().activeSessions,
      );
      if (currentLive > 0) {
        openUpdateDialog();
        return;
      }
      setInstalling(true);
      try {
        await StudioApi.autoInstallUpdate();
      } catch (err: any) {
        setInstalling(false);
        notify.error(`自动安装失败: ${err?.message || '未知错误'}`);
      }
      return;
    }
    openUpdateDialog();
  }, [toastMode, dismissToast, canAutoInstall, installing, openUpdateDialog, setInstalling]);

  if (!toastMode || !activeRelease?.has_update || showUpdateDialog || modalOpenCount > 0) {
    return null;
  }

  const preferredLang: 'zh' | 'en' = language === 'en-US' ? 'en' : 'zh';
  const version = activeRelease.latest_version;
  const isReady = toastMode === 'ready';

  const title = isReady
    ? s.updateToastReadyTitle.replace('$version', version)
    : s.updateToastDiscoveredTitle.replace('$version', version);

  let description = '';
  if (isReady) {
    description = canAutoInstall ? s.updateToastReadyAutoDesc : s.updateToastReadyManualDesc;
  } else {
    const highlight = extractChangelogHighlight(activeRelease.release_notes || '', preferredLang);
    if (highlight) {
      description = highlight;
    } else {
      const meta = buildUpdateMetaParts({
        publishedAt: activeRelease.published_at,
        assetSize: activeRelease.asset_size,
      });
      description = meta.length > 0 ? meta.join(' · ') : s.updateToastDiscoveredFallback;
    }
  }

  const ctaLabel = isReady
    ? installing
      ? s.updateDialogInstalling
      : canAutoInstall
        ? s.updateDialogAutoInstall
        : s.updateDialogInstallNow
    : s.updateBeaconReview;

  const mountTarget =
    (typeof document !== 'undefined' &&
      (document.getElementById('studio-dialog-root') || document.body)) ||
    null;
  if (!mountTarget) return null;

  return createPortal(
    <div
      className="fixed right-5 bottom-5 z-[9800] w-[320px] max-w-[calc(100vw-40px)] select-none studio-toast-enter"
      onMouseEnter={() => setPaused(true)}
      onMouseLeave={() => setPaused(false)}
      onFocusCapture={() => setPaused(true)}
      onBlurCapture={() => setPaused(false)}
      role="status"
      aria-live="polite"
    >
      <div
        className="flex items-start gap-3 rounded-2xl border px-3.5 py-3 shadow-lg"
        style={{
          backgroundColor: 'var(--md-sys-color-surface-container-high)',
          borderColor:
            'color-mix(in srgb, var(--md-sys-color-primary) 34%, var(--md-sys-color-outline-variant))',
        }}
      >
        <span
          className={`mt-0.5 flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border ${
            isReady ? 'studio-badge-success' : 'studio-badge-active'
          }`}
        >
          {isReady ? (
            <CheckCircle2 size={16} strokeWidth={2.2} />
          ) : (
            <ArrowUpCircle size={16} strokeWidth={2.2} />
          )}
        </span>

        <div className="flex min-w-0 flex-1 flex-col gap-1.5">
          <div className="flex items-center justify-between gap-2">
            <span className="truncate text-[13px] font-bold leading-snug text-[var(--studio-text-primary)]">
              {title}
            </span>
            <button
              type="button"
              onClick={dismissToast}
              aria-label="Close"
              className="flex h-6 w-6 shrink-0 items-center justify-center rounded-md text-[var(--studio-text-muted)] transition-colors hover:bg-[var(--md-sys-color-surface-variant)] hover:text-[var(--studio-text-primary)] cursor-pointer"
            >
              <X size={14} />
            </button>
          </div>

          <p className="truncate text-xs leading-relaxed text-[var(--studio-text-secondary)]">
            {description}
          </p>

          <div className="mt-0.5 flex justify-end">
            <button
              type="button"
              disabled={installing}
              onClick={() => void handlePrimaryClick()}
              className="inline-flex h-[30px] items-center gap-1.5 rounded-lg bg-[var(--md-sys-color-primary)] px-3 text-xs font-semibold text-[var(--md-sys-color-on-primary)] transition-[filter,transform] duration-150 hover:brightness-105 active:scale-[0.98] disabled:opacity-60 cursor-pointer"
            >
              {isReady && canAutoInstall && (
                <RotateCw size={12} strokeWidth={2.2} className={installing ? 'animate-spin' : ''} />
              )}
              <span>{ctaLabel}</span>
            </button>
          </div>
        </div>
      </div>
    </div>,
    mountTarget,
  );
};
