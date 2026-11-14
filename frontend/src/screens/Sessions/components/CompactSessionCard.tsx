import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Pin,
  Folder,
  Clock,
  Copy,
  Check,
  FolderInput,
  Pencil,
  ExternalLink,
  Trash2,
  Code2,
  Sparkles,
  Laptop,
  Terminal,
  Loader2,
} from 'lucide-react';
import { StatusBadge } from '../../../components/StatusBadge';
import { MUTED_BADGE_CLASS } from '../../../theme/mutedBadge';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { useTranslation } from '../../../i18n';
import type { SessionSummary } from '../types';
import { cleanDisplayTitle, workspaceFileName } from '../filterAndSorter';
import { getSessionSources, resolveSourceDisplayName } from '../types';
import { useReducedMotion } from '../../../hooks/useReducedMotion';
import { formatCompactTokens, resolveModelContextProfile } from '../../../utils/modelContextWindow';
import { useModelStore } from '../../../stores/useModelStore';
import { ContextUsageIndicator } from '../../../components/ContextUsageIndicator';

export interface CompactSessionCardProps {
  session: SessionSummary;
  isActive?: boolean;
  activeActionLabel?: string;
  isSelectionMode?: boolean;
  isSelected?: boolean;
  isGeneratingTitle?: boolean;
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

/**
 * 桌面端紧凑会话卡片（1:1 对齐 CMP CompactSessionCard.kt 与截图设计）。
 * - 紧凑双行集约布局（呼吸感充足、层级分明）；
 * - 默认彻底隐藏复选框，批量管理模式下展开；
 * - 第一行：置顶图钉 + AI 加载指示器 + 清洗标题 ―― 行内操作工具组 + 步数状态徽章；
 * - 第二行：工程微胶囊 + 宿主来源微胶囊 + 上次刷新时间 + 会话短 ID 复制胶囊 ―― 文件大小微胶囊。
 */
const CompactSessionCardInner: React.FC<CompactSessionCardProps> = ({
  session,
  isActive = false,
  activeActionLabel,
  isSelectionMode = false,
  isSelected = false,
  isGeneratingTitle = false,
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
  const copyTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    return () => {
      if (copyTimerRef.current !== null) {
        clearTimeout(copyTimerRef.current);
        copyTimerRef.current = null;
      }
    };
  }, []);

  const isZh = language !== 'en-US';

  // 数据更新时给卡片一次轻微高亮，让刷新带来的变化可见但不过分
  const cardRef = useRef<HTMLDivElement | null>(null);
  const previousUpdatedAt = useRef(session.updatedAtEpochMillis);
  useEffect(() => {
    const previous = previousUpdatedAt.current;
    previousUpdatedAt.current = session.updatedAtEpochMillis;
    const element = cardRef.current;
    if (!element || session.updatedAtEpochMillis <= previous || reducedMotion) return;
    element.classList.remove('studio-card-flash');
    // 强制一次样式重算，保证连续更新也能重新触发同一段动画
    void element.offsetWidth;
    element.classList.add('studio-card-flash');
    return () => element.classList.remove('studio-card-flash');
  }, [session.updatedAtEpochMillis, reducedMotion]);

  const displayTitle = useMemo(
    () => cleanDisplayTitle(session.title, session.id, isZh),
    [session.title, session.id, isZh]
  );

  const sizeText = useMemo(() => {
    const bytes = session.sizeBytes || 0;
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
    return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
  }, [session.sizeBytes]);

  const config = useModelStore((state) => state.config);
  const officialCatalog = useModelStore((state) => state.officialCatalog);

  const contextProfile = useMemo(
    () => resolveModelContextProfile(session.lastModelId, config, officialCatalog),
    [session.lastModelId, config, officialCatalog],
  );

  const { tokenText, tokenTooltip, isHighContext } = useMemo(() => {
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
        `${language === 'en-US' ? 'Context (Ctx)' : '当前上下文 (Ctx)'}: ${ctxTokens.toLocaleString()} Tokens${ratioPart}`,
      ];
      if (ctxWindow) {
        const remaining = ctxWindow - ctxTokens;
        if (remaining >= 0) {
          tipLines.push(
            `${language === 'en-US' ? 'Remaining' : '剩余可用'}: ${formatCompactTokens(remaining)}`,
          );
        } else {
          tipLines.push(
            `${language === 'en-US' ? 'Over limit' : '超出上限'}: ${formatCompactTokens(-remaining)}`,
          );
        }
      }
      if (ctxPhysical && ctxWindow && ctxPhysical !== ctxWindow) {
        tipLines.push(
          `${language === 'en-US' ? 'Physical Window' : '物理窗口'}: ${formatCompactTokens(ctxPhysical)}`,
        );
      }
      if (totalTokens > 0) {
        tipLines.push(
          `${language === 'en-US' ? 'Cumulative' : '累计消耗'}: ${totalTokens.toLocaleString()} Tokens`,
        );
      }
      return {
        tokenText: `Ctx ${formatCompactTokens(ctxTokens)}`,
        tokenTooltip: tipLines.join(' · '),
        isHighContext: ctxRatio != null && ctxRatio >= 75,
      };
    }
    if (totalTokens <= 0) {
      return { tokenText: '', tokenTooltip: '', isHighContext: false };
    }
    return {
      tokenText: `${formatCompactTokens(totalTokens)} tok`,
      tokenTooltip: `${language === 'en-US' ? 'Cumulative' : '累计消耗'}: ${totalTokens.toLocaleString()} Tokens`,
      isHighContext: false,
    };
  }, [session.contextTokens, session.totalTokens, session.contextBreakdown, contextProfile, language]);

  const isLargeFile = (session.sizeBytes || 0) >= 50 * 1024 * 1024;

  const timeText = useMemo(() => {
    if (!session.updatedAtEpochMillis) return '--';
    const now = Date.now();
    const diffMs = now - session.updatedAtEpochMillis;
    const diffMin = Math.floor(diffMs / 60000);
    if (diffMin < 1) return t('sessionsJustNow' as never) || '刚刚';
    if (diffMin < 60) return t('sessionsMinutesAgo' as never, { count: diffMin }) || `${diffMin} 分钟前`;
    const diffHour = Math.floor(diffMin / 60);
    if (diffHour < 24) return t('sessionsHoursAgo' as never, { count: diffHour }) || `${diffHour} 小时前`;
    const diffDay = Math.floor(diffHour / 24);
    if (diffDay < 30) return t('sessionsDaysAgo' as never, { count: diffDay }) || `${diffDay} 天前`;
    const d = new Date(session.updatedAtEpochMillis);
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
  }, [session.updatedAtEpochMillis, t]);

  const workspaceLabel =
    session.workspaceName ||
    workspaceFileName(session.workspacePath) ||
    t('sessionsGeneralWorkspace' as never) ||
    '通用工程';

  const handleCopyId = (e: React.MouseEvent) => {
    e.stopPropagation();
    const copyText = session.directoryPath
      ? `${session.id} (路径: ${session.directoryPath})`
      : session.id;
    if (onCopySessionId) {
      onCopySessionId(session.id);
    } else if (navigator.clipboard) {
      navigator.clipboard.writeText(copyText);
    }
    setCopied(true);
    if (copyTimerRef.current !== null) {
      clearTimeout(copyTimerRef.current);
    }
    copyTimerRef.current = setTimeout(() => {
      copyTimerRef.current = null;
      setCopied(false);
    }, 2000);
  };

  const sources = getSessionSources(session);

  return (
    <div
      ref={cardRef}
      onClick={onCardClick}
      className={`group relative flex items-center gap-3.5 rounded-xl border px-4 py-3 select-none transition-[translate,box-shadow,border-color,background-color] duration-200 ease-[cubic-bezier(0.2,0,0,1)] cursor-pointer [content-visibility:auto] [contain-intrinsic-size:auto_72px] [contain:layout_style] ${
        isActive
          ? 'bg-[var(--md-sys-color-primary-container,#E0F2FE)]/35 border-[var(--md-sys-color-primary,#0284C7)]/70 shadow-[0_4px_16px_-10px_rgba(2,132,199,0.55)]'
          : isSelected
          ? 'bg-[var(--md-sys-color-primary-container,#E0F2FE)]/45 border-[var(--md-sys-color-primary,#0284C7)]/55 shadow-[0_2px_10px_-8px_rgba(2,132,199,0.45)]'
          : 'bg-[var(--md-sys-color-surface-container,#FFFFFF)] border-[var(--md-sys-color-outline-variant,#CBD5E1)]/70 hover:-translate-y-0.5 hover:border-[var(--md-sys-color-primary,#0284C7)]/45 hover:bg-[var(--md-sys-color-surface-container-high,#FFFFFF)] hover:shadow-[0_10px_24px_-16px_rgba(2,132,199,0.5)] active:translate-y-0 active:shadow-xs'
      }`}
    >
      {/* 激活态左侧主色指示条 */}
      {isActive && (
        <div className="studio-accent-bar absolute left-0 top-0 bottom-0 w-1 rounded-l-xl bg-[var(--md-sys-color-primary,#0284C7)]" />
      )}

      {/* 批量模式下的复选框（平滑淡入滑出，非批量模式彻底隐藏） */}
      {isSelectionMode && (
        <div className="flex shrink-0 items-center" onClick={(e) => e.stopPropagation()}>
          <input
            type="checkbox"
            checked={isSelected}
            onChange={() => onToggleSelect(session)}
            className="h-4 w-4 cursor-pointer rounded accent-[var(--md-sys-color-primary,#0284C7)] transition-[scale] duration-150 hover:scale-110 active:scale-95"
            aria-label={session.title}
          />
        </div>
      )}

      {/* 卡片双行核心流式排布 */}
      <div className="min-w-0 flex-1 flex flex-col gap-2">
        {/* 第一行：[置顶图钉] [AI Loading] [主标题] ............ [行内操作按钮组] [步数微徽章] */}
        <div className="flex items-center justify-between gap-2">
          {/* 左侧：图钉 + 标题 */}
          <div className="flex min-w-0 flex-1 items-center gap-2">
            {session.isPinned && (
              <StudioTooltip text={t('sessionsTogglePin' as never) || '置顶会话'}>
                <Pin size={13} className="shrink-0 text-[var(--md-sys-color-primary,#0284C7)] fill-current" />
              </StudioTooltip>
            )}

            {isGeneratingTitle && (
              <Loader2 size={13} className="shrink-0 animate-spin text-[var(--md-sys-color-primary,#0284C7)]" />
            )}

            <span
              className={`truncate text-sm leading-snug ${
                isActive
                  ? 'font-bold text-[var(--studio-text-accent)]'
                  : 'font-semibold text-[var(--studio-text-primary,#0F172A)]'
              }`}
              title={session.title}
            >
              {displayTitle}
            </span>
          </div>

          {/* 右侧：行内操作按钮组 + 步数徽章 */}
          <div className="flex shrink-0 items-center gap-2" onClick={(e) => e.stopPropagation()}>
            {/* 行内操作按钮组 */}
            <div className="flex items-center gap-1 transition-opacity">
              {onTogglePin && (
                <StudioTooltip text={t('sessionsTogglePin' as never) || '切换置顶'}>
                  <button
                    type="button"
                    onClick={() => onTogglePin(session)}
                    className={`flex h-6 w-6 items-center justify-center rounded-md transition-[scale,background-color,color] duration-150 hover:scale-110 active:scale-95 ${
                      session.isPinned
                        ? 'text-[var(--md-sys-color-on-primary-container)] bg-[var(--md-sys-color-primary-container,#E0F2FE)]'
                        : 'text-[var(--studio-text-muted,#64748B)] hover:text-[var(--studio-text-primary,#0F172A)] hover:bg-black/5 dark:hover:bg-white/5'
                    }`}
                  >
                    <Pin size={12} className={session.isPinned ? 'fill-current' : undefined} />
                  </button>
                </StudioTooltip>
              )}

              <StudioTooltip text={t('sessionsMoveWorkspace' as never) || '迁移工作区'}>
                <button
                  type="button"
                  onClick={() => onMove(session)}
                  className="flex h-6 w-6 items-center justify-center rounded-md text-[var(--studio-text-muted,#64748B)] transition-[scale,background-color,color] duration-150 hover:scale-110 hover:text-[var(--studio-text-primary,#0F172A)] hover:bg-black/5 active:scale-95 dark:hover:bg-white/5"
                >
                  <FolderInput size={13} />
                </button>
              </StudioTooltip>

              <StudioTooltip text={t('sessionsRename' as never) || '重命名标题'}>
                <button
                  type="button"
                  onClick={() => onRename(session)}
                  className="flex h-6 w-6 items-center justify-center rounded-md text-[var(--studio-text-muted,#64748B)] transition-[scale,background-color,color] duration-150 hover:scale-110 hover:text-[var(--studio-text-primary,#0F172A)] hover:bg-black/5 active:scale-95 dark:hover:bg-white/5"
                >
                  <Pencil size={13} />
                </button>
              </StudioTooltip>

              <StudioTooltip text={t('sessionsOpenWorkspace' as never) || '打开所属项目目录'}>
                <button
                  type="button"
                  onClick={() => onReveal(session)}
                  className="flex h-6 w-6 items-center justify-center rounded-md text-[var(--studio-text-muted,#64748B)] transition-[scale,background-color,color] duration-150 hover:scale-110 hover:text-[var(--studio-text-primary,#0F172A)] hover:bg-black/5 active:scale-95 dark:hover:bg-white/5"
                >
                  <ExternalLink size={13} />
                </button>
              </StudioTooltip>

              <StudioTooltip text={t('sessionsDelete' as never) || '删除会话'}>
                <button
                  type="button"
                  onClick={() => onDelete(session)}
                  className="flex h-6 w-6 items-center justify-center rounded-md text-[var(--studio-icon-muted,#4B5B70)] transition-[scale,background-color,color] duration-150 hover:scale-110 hover:text-[var(--studio-text-error,#7F1D1D)] hover:bg-[var(--studio-badge-error-bg)] active:scale-95"
                >
                  <Trash2 size={13} />
                </button>
              </StudioTooltip>
            </div>

            {/* 运行态与步数徽章 */}
            {isActive && (
              <StatusBadge
                variant="active"
                label={activeActionLabel || (isZh ? '运行中' : 'Running')}
                ping={true}
                size="sm"
              />
            )}
            {session.isAbnormal ? (
              <StatusBadge
                variant="warning"
                label={t('sessionsCleanupAbnormal' as never) || '损坏会话'}
                size="sm"
              />
            ) : (
              <StudioTooltip
                text={(() => {
                  const calls = session.modelCallCount || 0;
                  if (session.stepCount > 0 && calls > 0 && calls !== session.stepCount) {
                    return isZh
                      ? `你发起了 ${session.stepCount} 轮对话，后台共调用模型 ${calls} 次（统计自本地会话库与网关记录）`
                      : `${session.stepCount} user turns and ${calls} model calls total (from session DB & gateway logs)`;
                  }
                  if (session.stepCount > 0) {
                    return isZh
                      ? `你发起了 ${session.stepCount} 轮对话（按用户输入轮次统计）`
                      : `${session.stepCount} user turns`;
                  }
                  if (calls > 0) {
                    return isZh ? `后台共调用模型 ${calls} 次` : `${calls} model calls total`;
                  }
                  return isZh ? '暂无已记录的用户对话轮次' : 'No recorded user turns yet';
                })()}
                className="inline-flex shrink-0 cursor-default"
              >
                <StatusBadge
                  variant={session.stepCount > 0 || (session.modelCallCount || 0) > 0 ? 'info' : 'neutral'}
                  label={(() => {
                    const calls = session.modelCallCount || 0;
                    if (session.stepCount > 0 && calls > 0 && calls !== session.stepCount) {
                      return isZh
                        ? `${session.stepCount} 轮 · ${calls} 次模型调用`
                        : `${session.stepCount} turns · ${calls} calls`;
                    }
                    if (calls > 0 && session.stepCount === 0) {
                      return isZh ? `${calls} 次模型调用` : `${calls} calls`;
                    }
                    return isZh ? `${session.stepCount} 轮对话` : `${session.stepCount} turns`;
                  })()}
                  size="sm"
                />
              </StudioTooltip>
            )}
          </div>
        </div>

        {/* 第二行：[工程名微胶囊] · [宿主微胶囊] · [上次刷新相对时间] · [Monospace 会话短 ID 胶囊] ............ [体积] */}
        <div className="flex flex-wrap items-center gap-2.5">
          {/* 所属工程微胶囊 */}
          {showWorkspaceBadge && (
            <div
              className="flex items-center gap-1 rounded-md border px-2 py-0.5 text-xs border-[var(--md-sys-color-outline-variant,#CBD5E1)]/60 bg-[var(--md-sys-color-surface-container-high,#F8FAFC)] dark:bg-[var(--md-sys-color-surface-container-high,#1E293B)] text-[var(--studio-text-secondary,#475569)]"
              title={session.workspacePath || workspaceLabel}
            >
              <Folder size={12} className="shrink-0 text-[var(--md-sys-color-primary,#0284C7)]" />
              <span className="max-w-[180px] truncate">{workspaceLabel}</span>
            </div>
          )}

          {/* 宿主来源微胶囊 */}
          {sources.map((source) => {
            const Icon = source === 'VSCODE' ? Code2 : source === 'STANDALONE_APP' ? Sparkles : source === 'IDE' ? Laptop : source === 'CLI' || source === 'INTELLIJ_IDEA' || source === 'JETBRAINS' ? Terminal : null;
            const label = resolveSourceDisplayName(source, session.sourceType === source ? session.hostDetail : undefined);
            return (
              <div key={source} className={`flex items-center gap-1 rounded-md border px-2 py-0.5 text-xs font-semibold ${MUTED_BADGE_CLASS}`}>
                {Icon && <Icon size={11} />}
                <span>{label}</span>
              </div>
            );
          })}
          {(session.sourceUnknown || sources.length === 0) && (
            <div className={`rounded-md border px-2 py-0.5 text-xs font-semibold ${MUTED_BADGE_CLASS}`}>
              {t('sessionsSourceUnknown' as never)}
            </div>
          )}
          {session.sourceDetectionIncomplete && (
            <div className={`rounded-md border px-2 py-0.5 text-xs font-semibold ${MUTED_BADGE_CLASS}`}>
              {t('sessionsSourceIncompleteBadge' as never)}
            </div>
          )}

          {/* 上次刷新相对时间 */}
          <div className="flex items-center gap-1 text-xs text-[var(--studio-text-muted,#64748B)]">
            <Clock size={12} className="shrink-0" />
            <span>上次刷新 {timeText}</span>
          </div>

          {/* 会话短 ID 药丸微徽章（点击复制） */}
          <StudioTooltip text={copied ? (t('sessionsCopySessionIdSuccess' as never) || '已复制') : (t('sessionsCopySessionId' as never) || '复制会话 ID')}>
            <button
              type="button"
              onClick={handleCopyId}
              className={`flex items-center gap-1 rounded-md border px-2 py-0.5 text-xs font-mono transition-[scale,border-color,background-color,color] duration-150 active:scale-95 ${
                copied
                  ? 'studio-badge-success'
                  : 'border-[var(--md-sys-color-outline-variant,#CBD5E1)]/60 bg-[var(--md-sys-color-surface-container-high,#F8FAFC)] dark:bg-[var(--md-sys-color-surface-container-high,#1E293B)] text-[var(--studio-text-secondary,#334155)] hover:border-[var(--md-sys-color-primary,#0284C7)] hover:text-[var(--studio-text-accent,#075985)]'
              }`}
            >
              <span>ID: {session.id.slice(0, 8)}</span>
              {copied ? <Check size={11} className="text-[var(--studio-text-success)]" /> : <Copy size={11} className="text-[var(--studio-icon-muted)]" />}
            </button>
          </StudioTooltip>

          {/* 右侧对齐：上下文/Token 消耗与文件存储体积 */}
          <div className="flex-1" />
          {tokenText && (
            (session.contextTokens || 0) > 0 ? (
              <ContextUsageIndicator
                contextTokens={session.contextTokens}
                contextLimit={contextProfile}
                breakdown={session.contextBreakdown}
                size="xs"
              >
                <span
                  className={`text-xs font-mono tabular-nums ${
                    isHighContext
                      ? 'font-semibold text-[var(--studio-text-warning)]'
                      : 'text-[var(--studio-text-muted,#4B5B70)]'
                  }`}
                >
                  {tokenText}
                </span>
              </ContextUsageIndicator>
            ) : (
              <span
                className={`text-xs font-mono tabular-nums ${
                  isHighContext
                    ? 'font-semibold text-[var(--studio-text-warning)]'
                    : 'text-[var(--studio-text-muted,#4B5B70)]'
                }`}
                title={tokenTooltip}
              >
                {tokenText}
              </span>
            )
          )}
          {tokenText && session.sizeBytes > 0 && (
            <span className="text-xs text-[var(--studio-text-muted,#4B5B70)]">·</span>
          )}
          {session.sizeBytes > 0 && (
            <span
              className={`text-xs font-mono tabular-nums ${
                isLargeFile
                  ? 'font-semibold text-[var(--studio-text-warning)]'
                  : 'text-[var(--studio-text-muted,#4B5B70)]'
              }`}
            >
              {sizeText}
            </span>
          )}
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
