import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Pin,
  Folder,
  Copy,
  Check,
  FolderInput,
  Pencil,
  ExternalLink,
  Trash2,
  Code2,
  AppWindow,
  Laptop,
  Terminal,
  Loader2,
  AlertTriangle,
  MoreHorizontal,
} from 'lucide-react';
import { StatusBadge } from '../../../components/StatusBadge';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { StudioCheckbox } from '../../../components/StudioCheckbox';
import { useTranslation } from '../../../i18n';
import type { SessionSourceType, SessionSummary } from '../types';
import { cleanDisplayTitle, workspaceFileName } from '../filterAndSorter';
import { getSessionSources, resolveSourceDisplayName } from '../types';
import { useReducedMotion } from '../../../hooks/useReducedMotion';
import { popElement } from '../../../components/motion/gsapMotion';
import { formatCompactTokens, resolveModelContextProfile } from '../../../domain/model/contextWindow';
import { useModelStore } from '../../../stores/useModelStore';
import { ContextUsageIndicator } from '../../../components/ContextUsageIndicator';
import { formatBytes } from '../../../utils/format';
import { copySessionIdToClipboard } from '../../../utils/sessionCopy';

export interface CompactSessionCardProps {
  session: SessionSummary;
  isActive?: boolean;
  activeActionLabel?: string;
  isSelectionMode?: boolean;
  isSelected?: boolean;
  isGeneratingTitle?: boolean;
  isGroupedChild?: boolean;
  onCardClick?: () => void;
  onToggleSelect: (session: SessionSummary) => void;
  onRename: (session: SessionSummary) => void;
  onMove: (session: SessionSummary) => void;
  onReveal: (session: SessionSummary) => void;
  onDelete: (session: SessionSummary) => void;
  onTogglePin?: (session: SessionSummary) => void;
  onCopySessionId?: (id: string) => void;
  showWorkspaceBadge?: boolean;
}

function resolveSourceIcon(source: SessionSourceType) {
  switch (source) {
    case 'STANDALONE_APP':
      return AppWindow;
    case 'IDE':
      return Laptop;
    case 'VSCODE':
      return Code2;
    case 'CLI':
    case 'INTELLIJ_IDEA':
    case 'ANDROID_STUDIO':
    case 'JETBRAINS':
    case 'XCODE':
    case 'ZED':
      return Terminal;
    default:
      return null;
  }
}

/**
 * 会话台账单行条目（Structured Session Ledger Row）：
 * - 嵌入统一列表承接面或工作区分组卡片内部，以 1px 水平细线分隔，消除卡片套娃；
 * - 第 1 行：[置顶标记 / 加载] [标题] [唯一高权重状态徽章] ―― [悬停/聚焦渐显动作坞] [相对时间]；
 * - 第 2 行：[无边框轻排版：宿主 · 工程 · 可复制短 ID] ―― [定宽垂直对齐：轮次/调用 | 上下文水位环 | 存储体积]。
 */
const CompactSessionCardInner: React.FC<CompactSessionCardProps> = ({
  session,
  isActive = false,
  activeActionLabel,
  isSelectionMode = false,
  isSelected = false,
  isGeneratingTitle = false,
  isGroupedChild = false,
  onCardClick,
  onToggleSelect,
  onRename,
  onMove,
  onReveal,
  onDelete,
  onTogglePin,
  onCopySessionId,
  showWorkspaceBadge = true,
}) => {
  const { t, language } = useTranslation();
  const reducedMotion = useReducedMotion();
  const [copied, setCopied] = useState(false);
  const [actionsOpen, setActionsOpen] = useState(false);
  const copyTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const copyBtnRef = useRef<HTMLButtonElement | null>(null);
  const actionsWrapRef = useRef<HTMLDivElement | null>(null);
  const firstActionRef = useRef<HTMLButtonElement | null>(null);

  useEffect(() => {
    return () => {
      if (copyTimerRef.current !== null) {
        clearTimeout(copyTimerRef.current);
        copyTimerRef.current = null;
      }
    };
  }, []);

  useEffect(() => {
    if (isSelectionMode) setActionsOpen(false);
  }, [isSelectionMode]);

  useEffect(() => {
    if (!actionsOpen) return;
    const onDocPointerDown = (e: MouseEvent) => {
      if (actionsWrapRef.current && !actionsWrapRef.current.contains(e.target as Node)) {
        setActionsOpen(false);
      }
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setActionsOpen(false);
    };
    document.addEventListener('mousedown', onDocPointerDown);
    document.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('mousedown', onDocPointerDown);
      document.removeEventListener('keydown', onKeyDown);
    };
  }, [actionsOpen]);

  const isZh = language !== 'en-US';

  // 数据更新时给条目一次轻微高亮，让刷新带来的变化可见但不过分
  const cardRef = useRef<HTMLDivElement | null>(null);
  const previousUpdatedAt = useRef(session.updatedAtEpochMillis);
  useEffect(() => {
    const previous = previousUpdatedAt.current;
    previousUpdatedAt.current = session.updatedAtEpochMillis;
    const element = cardRef.current;
    if (!element || session.updatedAtEpochMillis <= previous || reducedMotion) return;
    element.classList.remove('studio-card-flash');
    void element.offsetWidth;
    element.classList.add('studio-card-flash');
    return () => element.classList.remove('studio-card-flash');
  }, [session.updatedAtEpochMillis, reducedMotion]);

  const displayTitle = useMemo(
    () => cleanDisplayTitle(session.title, session.id, isZh),
    [session.title, session.id, isZh]
  );

  const sizeText = useMemo(() => formatBytes(session.sizeBytes), [session.sizeBytes]);
  const hasSize = (session.sizeBytes || 0) > 0;
  const isLargeFile = (session.sizeBytes || 0) >= 50 * 1024 * 1024;

  const config = useModelStore((state) => state.config);
  const officialCatalog = useModelStore((state) => state.officialCatalog);

  const contextProfile = useMemo(
    () => resolveModelContextProfile(session.lastModelId, config, officialCatalog),
    [session.lastModelId, config, officialCatalog]
  );

  const { tokenText, tokenTooltip, isHighContext, isCriticalContext } = useMemo(() => {
    const ctxTokens = session.contextTokens || 0;
    const totalTokens = session.totalTokens || 0;
    const ctxWindow =
      contextProfile.workingLimit ??
      (session.contextBreakdown?.context_limit && session.contextBreakdown.context_limit > 0
        ? session.contextBreakdown.context_limit
        : null);
    const ctxPhysical =
      contextProfile.physicalLimit ??
      (session.contextBreakdown?.physical_context_limit &&
      session.contextBreakdown.physical_context_limit > 0
        ? session.contextBreakdown.physical_context_limit
        : null);
    const ctxRatio = ctxTokens > 0 && ctxWindow ? (ctxTokens / ctxWindow) * 100 : null;
    if (ctxTokens > 0) {
      const ratioPart =
        ctxRatio != null && ctxWindow
          ? ` (${ctxRatio.toFixed(1)}% / ${formatCompactTokens(ctxWindow)})`
          : '';
      const tipLines = [
        `${isZh ? '当前上下文 (Ctx)' : 'Context (Ctx)'}: ${ctxTokens.toLocaleString()} Tokens${ratioPart}`,
      ];
      if (ctxWindow) {
        const remaining = ctxWindow - ctxTokens;
        tipLines.push(
          remaining >= 0
            ? `${isZh ? '剩余可用' : 'Remaining'}: ${formatCompactTokens(remaining)}`
            : `${isZh ? '超出上限' : 'Over limit'}: ${formatCompactTokens(-remaining)}`
        );
      }
      if (ctxPhysical && ctxWindow && ctxPhysical !== ctxWindow) {
        tipLines.push(
          `${isZh ? '物理窗口' : 'Physical Window'}: ${formatCompactTokens(ctxPhysical)}`
        );
      }
      if (totalTokens > 0) {
        tipLines.push(
          `${isZh ? '累计消耗' : 'Cumulative'}: ${totalTokens.toLocaleString()} Tokens`
        );
      }
      return {
        tokenText: `Ctx ${formatCompactTokens(ctxTokens)}`,
        tokenTooltip: tipLines.join(' · '),
        isHighContext: ctxRatio != null && ctxRatio >= 75 && ctxRatio < 90,
        isCriticalContext: ctxRatio != null && ctxRatio >= 90,
      };
    }
    if (totalTokens <= 0) {
      return { tokenText: '', tokenTooltip: '', isHighContext: false, isCriticalContext: false };
    }
    return {
      tokenText: `${formatCompactTokens(totalTokens)} tok`,
      tokenTooltip: `${isZh ? '累计消耗' : 'Cumulative'}: ${totalTokens.toLocaleString()} Tokens`,
      isHighContext: false,
      isCriticalContext: false,
    };
  }, [session.contextTokens, session.totalTokens, session.contextBreakdown, contextProfile, isZh]);

  const { timeText, absoluteTimeText } = useMemo(() => {
    if (!session.updatedAtEpochMillis) {
      return { timeText: '--', absoluteTimeText: '' };
    }
    const now = Date.now();
    const diffMs = Math.max(0, now - session.updatedAtEpochMillis);
    const diffMin = Math.floor(diffMs / 60000);
    let rel: string;
    if (diffMin < 1) rel = t('sessionsJustNow' as never) || '刚刚';
    else if (diffMin < 60) rel = t('sessionsMinutesAgo' as never, { count: diffMin }) || `${diffMin} 分钟前`;
    else {
      const diffHour = Math.floor(diffMin / 60);
      if (diffHour < 24) rel = t('sessionsHoursAgo' as never, { count: diffHour }) || `${diffHour} 小时前`;
      else {
        const diffDay = Math.floor(diffHour / 24);
        if (diffDay < 30) rel = t('sessionsDaysAgo' as never, { count: diffDay }) || `${diffDay} 天前`;
        else {
          const d = new Date(session.updatedAtEpochMillis);
          rel = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
        }
      }
    }
    const d = new Date(session.updatedAtEpochMillis);
    const pad = (n: number) => String(n).padStart(2, '0');
    const abs = `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
    return {
      timeText: rel,
      absoluteTimeText: `${isZh ? '最近更新' : 'Last updated'}: ${abs}`,
    };
  }, [session.updatedAtEpochMillis, t, isZh]);

  const workspaceLabel =
    session.workspaceName ||
    workspaceFileName(session.workspacePath) ||
    t('sessionsGeneralWorkspace' as never) ||
    '通用工程';

  const handleCopyId = (e: React.MouseEvent) => {
    e.stopPropagation();
    if (onCopySessionId) {
      onCopySessionId(session.id);
    } else {
      void copySessionIdToClipboard(session.id, {
        explicitPath: session.directoryPath,
        en: !isZh,
        notifySuccess: false,
      });
    }
    setCopied(true);
    popElement(copyBtnRef.current, 1.08);
    if (copyTimerRef.current !== null) {
      clearTimeout(copyTimerRef.current);
    }
    copyTimerRef.current = setTimeout(() => {
      copyTimerRef.current = null;
      setCopied(false);
    }, 1800);
  };

  const sources = getSessionSources(session);

  const { callsDisplay, callsTooltip } = useMemo(() => {
    const calls = session.modelCallCount || 0;
    const steps = session.stepCount || 0;
    let tooltip: string;
    if (steps > 0 && calls > 0 && calls !== steps) {
      tooltip = isZh
        ? `你发起了 ${steps} 轮对话，后台共调用模型 ${calls} 次（统计自本地会话库与网关记录）`
        : `${steps} user turns and ${calls} model calls total (from session DB & gateway logs)`;
    } else if (steps > 0) {
      tooltip = isZh ? `你发起了 ${steps} 轮对话（按用户输入轮次统计）` : `${steps} user turns`;
    } else if (calls > 0) {
      tooltip = isZh ? `后台共调用模型 ${calls} 次` : `${calls} model calls total`;
    } else {
      tooltip = isZh ? '暂无已记录的用户对话轮次' : 'No recorded user turns yet';
    }

    let node: React.ReactNode;
    if (steps > 0 && calls > 0 && calls !== steps) {
      node = (
        <span className="text-[var(--studio-text-muted)]">
          <strong className="font-semibold text-[var(--studio-text-secondary)]">{steps}</strong>
          <span className="font-sans mx-0.5">{isZh ? '轮' : 't'}</span>
          <span className="mx-1 opacity-60">·</span>
          <strong className="font-semibold text-[var(--studio-text-secondary)]">{calls}</strong>
          <span className="font-sans ml-0.5">{isZh ? '次' : 'c'}</span>
        </span>
      );
    } else if (calls > 0 && steps === 0) {
      node = (
        <span className="text-[var(--studio-text-muted)]">
          <strong className="font-semibold text-[var(--studio-text-secondary)]">{calls}</strong>
          <span className="font-sans ml-0.5">{isZh ? '次调用' : ' calls'}</span>
        </span>
      );
    } else if (steps > 0) {
      node = (
        <span className="text-[var(--studio-text-muted)]">
          <strong className="font-semibold text-[var(--studio-text-secondary)]">{steps}</strong>
          <span className="font-sans ml-0.5">{isZh ? '轮对话' : ' turns'}</span>
        </span>
      );
    } else {
      node = <span className="text-[var(--studio-text-muted)] opacity-60">—</span>;
    }
    return { callsDisplay: node, callsTooltip: tooltip };
  }, [session.stepCount, session.modelCallCount, isZh]);

  const rowSurfaceClass = isSelected
    ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_32%,var(--md-sys-color-surface))] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_42%,var(--md-sys-color-surface))]'
    : isActive
      ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary)_5%,var(--md-sys-color-surface))] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_9%,var(--md-sys-color-surface))]'
      : session.isAbnormal
        ? 'bg-[color-mix(in_srgb,var(--studio-status-warning-container)_14%,var(--md-sys-color-surface))] hover:bg-[color-mix(in_srgb,var(--studio-status-warning-container)_26%,var(--md-sys-color-surface))]'
        : 'hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_38%,var(--md-sys-color-surface))]';

  const contextToneClass = isCriticalContext
    ? 'font-semibold text-[var(--studio-text-error)]'
    : isHighContext
      ? 'font-semibold text-[var(--studio-text-warning)]'
      : 'font-medium text-[var(--studio-text-secondary)]';

  const pinActionLabel = session.isPinned
    ? isZh ? '取消置顶' : 'Unpin'
    : t('sessionsTogglePin' as never) || '置顶会话';
  const moveLabel = t('sessionsMoveWorkspace' as never) || '迁移工作区';
  const renameLabel = t('sessionsRename' as never) || '重命名标题';
  const revealLabel = t('sessionsOpenWorkspace' as never) || '打开所属项目目录';
  const deleteLabel = t('sessionsDelete' as never) || '删除会话';

  return (
    <div
      ref={cardRef}
      onClick={isSelectionMode ? () => onToggleSelect(session) : onCardClick}
      onMouseLeave={() => {
        if (actionsOpen) setActionsOpen(false);
      }}
      className={`group relative flex items-center gap-3 py-2.5 select-none transition-colors duration-150 [content-visibility:auto] [contain-intrinsic-size:auto_62px] [contain:layout_style] ${
        isGroupedChild ? 'pl-10 pr-4' : 'px-4'
      } ${isSelectionMode || onCardClick ? 'cursor-pointer' : ''} ${rowSurfaceClass}`}
    >
      {/* 批量模式复选框 */}
      {isSelectionMode && (
        <div className="flex shrink-0 items-center" onClick={(e) => e.stopPropagation()}>
          <StudioCheckbox
            checked={isSelected}
            onChange={() => onToggleSelect(session)}
            size={16}
            aria-label={session.title}
          />
        </div>
      )}

      {/* 双行精密结构内容区 */}
      <div className="min-w-0 flex-1 flex flex-col gap-1.5">
        {/* 第 1 行：[置顶图标 / AI 加载] [标题] [唯一高权重状态徽章] ―――― [文档流操作组 / ⋯] [相对时间] */}
        <div className="flex items-center justify-between gap-3 min-w-0">
          <div className="flex min-w-0 flex-1 items-center gap-2">
            {session.isPinned && (
              <StudioTooltip text={isZh ? '已置顶会话' : 'Pinned session'}>
                <Pin size={12.5} className="shrink-0 text-[var(--studio-text-accent)] fill-current" />
              </StudioTooltip>
            )}

            {isGeneratingTitle && (
              <Loader2 size={13} className="shrink-0 animate-spin text-[var(--studio-text-accent)]" />
            )}

            <span
              className={`truncate text-[13.5px] leading-snug tracking-[-0.005em] ${
                isActive
                  ? 'font-bold text-[var(--studio-text-accent)]'
                  : 'font-semibold text-[var(--studio-text-primary)]'
              }`}
              title={session.title}
            >
              {displayTitle}
            </span>

            {isActive && (
              <StatusBadge
                variant="active"
                label={activeActionLabel || (isZh ? '运行中' : 'Running')}
                ping={true}
                size="sm"
                className="shrink-0"
              />
            )}

            {session.isAbnormal && (
              <StatusBadge
                variant="warning"
                label={t('sessionsCleanupAbnormal' as never) || '损坏会话'}
                size="sm"
                className="shrink-0"
              />
            )}
          </div>

          {/* 右侧：文档流操作坞（正常态显露轻量 ⋯ 提示，悬停/点击展开 5 项操作，批量模式自动让位）+ 相对时间 */}
          <div className="flex shrink-0 items-center gap-1.5" onClick={(e) => e.stopPropagation()}>
            {!isSelectionMode && (
              <div ref={actionsWrapRef} className="flex items-center">
                <button
                  type="button"
                  aria-label={isZh ? '更多会话操作' : 'Session actions'}
                  aria-expanded={actionsOpen}
                  onClick={() => {
                    setActionsOpen(true);
                    requestAnimationFrame(() => firstActionRef.current?.focus());
                  }}
                  className={`${
                    actionsOpen
                      ? 'hidden'
                      : 'flex group-hover:hidden group-focus-within:hidden'
                  } h-6 w-6 items-center justify-center rounded-md text-[var(--studio-icon-muted)]/75 hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)] cursor-pointer transition-colors`}
                >
                  <MoreHorizontal size={14} />
                </button>

                <div
                  className={`${
                    actionsOpen
                      ? 'flex'
                      : 'hidden group-hover:flex group-focus-within:flex'
                  } items-center gap-0.5 rounded-lg border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)] bg-[var(--md-sys-color-surface-container-high)] px-1 py-0.5 shadow-2xs`}
                >
                  {onTogglePin && (
                    <StudioTooltip text={pinActionLabel}>
                      <button
                        ref={firstActionRef}
                        type="button"
                        aria-label={pinActionLabel}
                        onClick={() => onTogglePin(session)}
                        className={`flex h-5 w-5 items-center justify-center rounded transition-[scale,background-color,color] duration-150 active:scale-95 cursor-pointer ${
                          session.isPinned
                            ? 'text-[var(--studio-text-accent)] bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_55%,transparent)]'
                            : 'text-[var(--studio-icon-muted)] hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)]'
                        }`}
                      >
                        <Pin size={12} className={session.isPinned ? 'fill-current' : undefined} />
                      </button>
                    </StudioTooltip>
                  )}

                  <StudioTooltip text={moveLabel}>
                    <button
                      ref={!onTogglePin ? firstActionRef : undefined}
                      type="button"
                      aria-label={moveLabel}
                      onClick={() => onMove(session)}
                      className="flex h-5 w-5 items-center justify-center rounded text-[var(--studio-icon-muted)] transition-[scale,background-color,color] duration-150 hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)] active:scale-95 cursor-pointer"
                    >
                      <FolderInput size={12.5} />
                    </button>
                  </StudioTooltip>

                  <StudioTooltip text={renameLabel}>
                    <button
                      type="button"
                      aria-label={renameLabel}
                      onClick={() => onRename(session)}
                      className="flex h-5 w-5 items-center justify-center rounded text-[var(--studio-icon-muted)] transition-[scale,background-color,color] duration-150 hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)] active:scale-95 cursor-pointer"
                    >
                      <Pencil size={12} />
                    </button>
                  </StudioTooltip>

                  <StudioTooltip text={revealLabel}>
                    <button
                      type="button"
                      aria-label={revealLabel}
                      onClick={() => onReveal(session)}
                      className="flex h-5 w-5 items-center justify-center rounded text-[var(--studio-icon-muted)] transition-[scale,background-color,color] duration-150 hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)] active:scale-95 cursor-pointer"
                    >
                      <ExternalLink size={12} />
                    </button>
                  </StudioTooltip>

                  <StudioTooltip text={deleteLabel}>
                    <button
                      type="button"
                      aria-label={deleteLabel}
                      onClick={() => onDelete(session)}
                      className="flex h-5 w-5 items-center justify-center rounded text-[var(--studio-icon-muted)] transition-[scale,background-color,color] duration-150 hover:text-[var(--studio-text-error)] hover:bg-[var(--studio-badge-error-bg)] active:scale-95 cursor-pointer"
                    >
                      <Trash2 size={12} />
                    </button>
                  </StudioTooltip>
                </div>
              </div>
            )}

            <StudioTooltip text={absoluteTimeText} className="inline-flex shrink-0">
              <span className="w-[64px] text-right font-mono text-[11.5px] tabular-nums text-[var(--studio-text-muted)] cursor-default whitespace-nowrap">
                {timeText}
              </span>
            </StudioTooltip>
          </div>
        </div>

        {/* 第 2 行：[无边框轻排版：宿主 · 工程 · 可复制短 ID] ―――― [定宽垂直对齐：轮次/调用 | 上下文水位 | 体积] */}
        <div className="flex flex-col @[720px]:flex-row @[720px]:items-center @[720px]:justify-between gap-x-3 gap-y-1.5 min-w-0">
          {/* 左侧轻质副线元信息流（消除三重边框方框噪音） */}
          <div className="flex items-center gap-1.5 min-w-0 flex-1 overflow-hidden whitespace-nowrap text-[11.5px] text-[var(--studio-text-secondary)]">
            {/* 宿主来源 */}
            {sources.map((source, idx) => {
              const Icon = resolveSourceIcon(source);
              const label = resolveSourceDisplayName(
                source,
                session.sourceType === source ? session.hostDetail : undefined
              );
              return (
                <React.Fragment key={source}>
                  {idx > 0 && <span className="text-[var(--studio-text-muted)] opacity-60">·</span>}
                  <span className="inline-flex items-center gap-1 shrink-0 font-medium text-[var(--studio-text-secondary)]">
                    {Icon && <Icon size={11.5} className="shrink-0 text-[var(--studio-icon-muted)]" />}
                    <span>{label}</span>
                  </span>
                </React.Fragment>
              );
            })}

            {(session.sourceUnknown || sources.length === 0) && (
              <span className="inline-flex items-center gap-1 shrink-0 text-[var(--studio-text-muted)]">
                <span>{t('sessionsSourceUnknown' as never)}</span>
              </span>
            )}

            {session.sourceDetectionIncomplete && (
              <>
                <span className="text-[var(--studio-text-muted)] opacity-60">·</span>
                <span className="inline-flex items-center gap-1 shrink-0 text-[var(--studio-text-warning)] font-medium">
                  <AlertTriangle size={11} className="shrink-0" />
                  <span>{t('sessionsSourceIncompleteBadge' as never)}</span>
                </span>
              </>
            )}

            {/* 所属工程（平铺模式下展示，目录分组下自动消重） */}
            {showWorkspaceBadge && (
              <>
                <span className="text-[var(--studio-text-muted)] opacity-60 shrink-0">·</span>
                <span
                  className="inline-flex items-center gap-1 min-w-0 max-w-[200px] @[960px]:max-w-[260px] text-[var(--studio-text-secondary)]"
                  title={session.workspacePath || workspaceLabel}
                >
                  <Folder size={11.5} className="shrink-0 text-[var(--studio-icon-muted)]" />
                  <span className="truncate">{workspaceLabel}</span>
                </span>
              </>
            )}

            {/* 会话短 ID 微按钮（定宽防抖，复制完成后立即收起黑底 Tooltip 避免遮挡标题） */}
            <span className="text-[var(--studio-text-muted)] opacity-60 shrink-0">·</span>
            <StudioTooltip
              enabled={!copied}
              text={`${t('sessionsCopySessionId' as never) || '复制会话 ID'}\n${session.id}`}
              className="inline-flex shrink-0"
            >
              <button
                ref={copyBtnRef}
                type="button"
                onClick={handleCopyId}
                aria-label={t('sessionsCopySessionId' as never) || '复制会话 ID'}
                className={`inline-flex min-w-[78px] items-center justify-center gap-1 rounded px-1.5 py-[1px] font-mono text-[11px] transition-colors duration-150 cursor-pointer active:scale-95 ${
                  copied
                    ? 'studio-badge-success border font-semibold'
                    : 'text-[var(--studio-text-muted)] hover:text-[var(--studio-text-accent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_8%,transparent)]'
                }`}
              >
                <span>{copied ? (isZh ? '已复制' : 'Copied') : `#${session.id.slice(0, 8)}`}</span>
                {copied ? (
                  <Check size={10.5} className="shrink-0 text-[var(--studio-text-success)]" />
                ) : (
                  <Copy size={10} className="shrink-0 opacity-60 group-hover:opacity-90 transition-opacity" />
                )}
              </button>
            </StudioTooltip>
          </div>

          {/* 右侧：定宽 3 列纵向对齐遥测轨道（对称左右留白，总宽 302px） */}
          <div className="flex items-center shrink-0 font-mono text-[11.5px] tabular-nums whitespace-nowrap">
            {/* 1. 对话轮次 · 模型调用 */}
            <StudioTooltip text={callsTooltip} className="inline-flex shrink-0">
              <div className="w-auto @[720px]:w-[108px] @[720px]:text-right pr-2.5 border-r border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_50%,transparent)] truncate cursor-default">
                {callsDisplay}
              </div>
            </StudioTooltip>

            {/* 2. 上下文水位（圆环右置与日志页同源，对称间距避免贴线） */}
            <div
              className="w-auto @[720px]:w-[116px] px-2.5 border-r border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_50%,transparent)] flex items-center justify-end shrink-0"
              onClick={(e) => e.stopPropagation()}
            >
              {tokenText ? (
                (session.contextTokens || 0) > 0 ? (
                  <ContextUsageIndicator
                    contextTokens={session.contextTokens}
                    contextLimit={contextProfile}
                    breakdown={session.contextBreakdown}
                    size="xs"
                    className="flex-row-reverse !px-0.5 !py-0.5 rounded-md hover:bg-[var(--md-sys-color-surface-variant)]/80"
                  >
                    <span className={`text-[11.5px] font-mono tabular-nums leading-none ${contextToneClass}`}>
                      {tokenText}
                    </span>
                  </ContextUsageIndicator>
                ) : (
                  <span className={`text-[11.5px] font-mono tabular-nums ${contextToneClass}`} title={tokenTooltip}>
                    {tokenText}
                  </span>
                )
              ) : (
                <span className="text-[var(--studio-text-muted)] opacity-60">—</span>
              )}
            </div>

            {/* 3. 文件体积 */}
            <div className="w-auto @[720px]:w-[78px] pl-2.5 text-right shrink-0">
              {hasSize ? (
                <span
                  className={
                    isLargeFile
                      ? 'font-semibold text-[var(--studio-text-warning)]'
                      : 'text-[var(--studio-text-muted)]'
                  }
                >
                  {sizeText}
                </span>
              ) : (
                <span className="text-[var(--studio-text-muted)] opacity-60">—</span>
              )}
            </div>
          </div>
        </div>
      </div>
    </div>
  );
};

/**
 * 长列表下避免无关状态变化（勾选、批量模式、数据刷新）触发整表重渲染：
 * 只有 session 引用或选中态变化时才重新渲染。
 */
export const CompactSessionCard = React.memo(CompactSessionCardInner);
