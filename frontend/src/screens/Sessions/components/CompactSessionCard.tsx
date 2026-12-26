import React, { useEffect, useRef, useState } from 'react';
import { StudioCheckbox } from '../../../components/ui/StudioCheckbox';
import { sessionTitleOrFallback } from '../../../domain/session/filterAndSorter';
import type { TranslationContext } from '../../../i18n';
import type { ModelContextProfile } from '../../../domain/model/contextWindow';
import type { SessionSummary } from '../../../domain/session/types';
import { SessionIdentity, SessionTitle } from './SessionCardIdentity';
import { SessionCardTelemetry } from './SessionCardTelemetry';
import { SessionCardActions } from './SessionCardActions';
import { SessionSubagentTreePanel } from './SessionSubagentTreePanel';

// 屏幕外的占位和双行内容使用相同的最小高度，分隔线由列表额外提供。
const ROW_HEIGHT = 'min-h-[94px] @[720px]:min-h-[69px]';

// 每个列表共用一个观察器，上下各提前挂载约 7 行。
export function createSessionRowObserver() {
  const listeners = new Map<Element, (visible: boolean) => void>();
  let observer: IntersectionObserver | undefined;
  return (row: HTMLElement, update: (visible: boolean) => void) => {
    if (typeof IntersectionObserver === 'undefined') {
      update(true);
      return;
    }
    observer ??= new IntersectionObserver((entries) => {
      for (const entry of entries) listeners.get(entry.target)?.(entry.isIntersecting);
    }, { root: row.closest('.overflow-y-auto'), rootMargin: '480px 0px' });
    listeners.set(row, update);
    observer.observe(row);
    return () => {
      listeners.delete(row);
      observer?.unobserve(row);
      if (!listeners.size) {
        observer?.disconnect();
        observer = undefined;
      }
    };
  };
}

interface CompactSessionCardProps {
  session: SessionSummary;
  initiallyVisible: boolean;
  observeRow: ReturnType<typeof createSessionRowObserver>;
  t: TranslationContext['t'];
  language: TranslationContext['language'];
  contextProfile?: ModelContextProfile;
  isActive?: boolean;
  activeActionLabel?: string;
  isSelectionMode?: boolean;
  isSelected?: boolean;
  isDeleting?: boolean;
  isAnyDeleting?: boolean;
  isGroupedChild?: boolean;
  reducedMotion: boolean;
  onToggleSelect: (session: SessionSummary) => void;
  onRename: (session: SessionSummary) => void;
  onMove: (session: SessionSummary) => void;
  onHandoff?: (session: SessionSummary) => void;
  onReveal: (session: SessionSummary) => void;
  onDelete: (session: SessionSummary) => void;
  onTogglePin?: (session: SessionSummary) => void;
  showWorkspaceBadge?: boolean;
}

/**
 * 会话台账单行条目（Structured Session Ledger Row）：
 * - 嵌入统一列表承接面或工作区分组卡片内部，以 1px 水平细线分隔，消除卡片套娃；
 * - 第 1 行：[置顶标记 / 加载] [标题] [唯一高权重状态徽章] ―― [悬停/聚焦渐显动作坞] [相对时间]；
 * - 第 2 行：[无边框轻排版：宿主 · 工程 · 可复制短 ID] ―― [定宽垂直对齐：轮次/调用 | 上下文水位环 | 存储体积]。
 */
const CompactSessionCardInner: React.FC<CompactSessionCardProps> = ({
  session, initiallyVisible, observeRow, t, language, contextProfile,
  isActive = false, activeActionLabel, isSelectionMode = false, isSelected = false,
  isDeleting = false, isAnyDeleting = false,
  isGroupedChild = false, reducedMotion, showWorkspaceBadge = true,
  onToggleSelect, onRename, onMove, onHandoff, onReveal, onDelete, onTogglePin,
}) => {
  const [visible, setVisible] = useState(initiallyVisible);
  const [focused, setFocused] = useState(false);
  const [actionsOpen, setActionsOpen] = useState(false);
  const [subagentsExpanded, setSubagentsExpanded] = useState(false);
  const hasSubagents = Math.max(session.subagentCount ?? 0, session.activeSubagentCount ?? 0) > 0;
  const mounted = visible || focused || (hasSubagents && subagentsExpanded);
  const cardRef = useSessionRowFlash(session, reducedMotion || !mounted);
  useEffect(() => {
    if (cardRef.current) return observeRow(cardRef.current, setVisible);
  }, [cardRef, observeRow]);

  if (!mounted) return <div ref={cardRef} aria-hidden="true" className={`box-content ${ROW_HEIGHT}`} />;
  const rowSurfaceClass = sessionRowSurface(isSelected, isActive, session.isAbnormal, isSelectionMode);

  return (
    <div
      ref={cardRef}
      className="flex flex-col"
      onFocus={() => setFocused(true)}
      onBlur={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget)) setFocused(false);
      }}
    >
      <div
        onClick={isSelectionMode && !isAnyDeleting ? () => onToggleSelect(session) : undefined}
        onMouseLeave={() => {
          if (actionsOpen) setActionsOpen(false);
        }}
        aria-busy={isDeleting || undefined}
        className={`group relative flex items-center gap-3 py-2.5 select-none transition-[background-color,opacity] duration-150 ${ROW_HEIGHT} ${
          isGroupedChild ? 'pl-10 pr-4' : 'px-4'
        } ${isSelectionMode && !isAnyDeleting ? 'cursor-pointer' : ''} ${
          isDeleting ? 'opacity-60 pointer-events-none' : ''
        } ${rowSurfaceClass}`}
      >
        {isSelectionMode && (
          <SessionSelectionBox session={session} t={t} isSelected={isSelected} disabled={isAnyDeleting} onToggleSelect={onToggleSelect} />
        )}

        {/* 双行精密结构内容区 */}
        <div className="min-w-0 flex-1 flex flex-col gap-1.5">
          {/* 第 1 行：[置顶图标 / AI 加载] [标题] [唯一高权重状态徽章] ―――― [文档流操作组 / ⋯] [相对时间] */}
          <div className="flex items-center justify-between gap-3 min-w-0">
            <SessionTitle
              session={session}
              t={t}
              language={language}
              isActive={isActive}
              activeActionLabel={activeActionLabel}
              subagentsExpanded={subagentsExpanded}
              onToggleSubagents={() => setSubagentsExpanded((prev) => !prev)}
              onRename={!isSelectionMode && !isAnyDeleting ? onRename : undefined}
            />

            <SessionCardActions
              isSelectionMode={isSelectionMode}
              isDeleting={isDeleting}
              isAnyDeleting={isAnyDeleting}
              setActionsOpen={setActionsOpen}
              actionsOpen={actionsOpen}
              t={t}
              session={session}
              onTogglePin={onTogglePin}
              onMove={onMove}
              onHandoff={onHandoff}
              onRename={onRename}
              onReveal={onReveal}
              onDelete={onDelete}
            />
          </div>

          {/* 第 2 行：[无边框轻排版：宿主 · 工程 · 可复制短 ID] ―――― [定宽垂直对齐：轮次/调用 | 上下文水位 | 体积] */}
          <div className="flex flex-col @[720px]:flex-row @[720px]:items-center @[720px]:justify-between gap-x-3 gap-y-1.5 min-w-0">
            <SessionIdentity session={session} showWorkspaceBadge={showWorkspaceBadge} t={t} />
            <SessionCardTelemetry session={session} contextProfile={contextProfile} t={t} language={language} />
          </div>
        </div>
      </div>

      {hasSubagents && subagentsExpanded && (
        <SessionSubagentTreePanel sessionId={session.id} activeSubagentCount={session.activeSubagentCount} />
      )}
    </div>
  );
};

/**
 * 长列表下避免无关状态变化（勾选、批量模式、数据刷新）触发整表重渲染：
 * 只有 session 引用或选中态变化时才重新渲染。
 */
export const CompactSessionCard = React.memo(CompactSessionCardInner);

function sessionRowSurface(isSelected: boolean, isActive: boolean, isAbnormal: boolean, isSelectionMode: boolean) {
  return isSelected
    ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_32%,var(--md-sys-color-surface))] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_42%,var(--md-sys-color-surface))]'
    : isActive
      ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary)_5%,var(--md-sys-color-surface))] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_9%,var(--md-sys-color-surface))]'
      : isAbnormal
        ? 'bg-[color-mix(in_srgb,var(--studio-status-warning-container)_14%,var(--md-sys-color-surface))] hover:bg-[color-mix(in_srgb,var(--studio-status-warning-container)_26%,var(--md-sys-color-surface))]'
        : isSelectionMode
          ? 'hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_38%,var(--md-sys-color-surface))]'
          : 'hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_22%,var(--md-sys-color-surface))]';
}

function SessionSelectionBox({ session, t, isSelected, disabled = false, onToggleSelect }: Pick<
  CompactSessionCardProps, 'session' | 't' | 'onToggleSelect'
> & { isSelected: boolean; disabled?: boolean }) {
  return (
    <div className="flex shrink-0 items-center" onClick={(e) => e.stopPropagation()}>
      <StudioCheckbox
        checked={isSelected}
        disabled={disabled}
        onChange={() => onToggleSelect(session)}
        size={16}
        aria-label={sessionTitleOrFallback(session, t)}
      />
    </div>
  );
}

function useSessionRowFlash(session: SessionSummary, reducedMotion: boolean) {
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

  return cardRef;
}
