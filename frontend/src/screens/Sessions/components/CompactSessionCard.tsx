import React, { useEffect, useRef, useState } from 'react';
import { StudioCheckbox } from '../../../components/StudioCheckbox';
import { useTranslation } from '../../../i18n';
import type { SessionSummary } from '../types';
import { useReducedMotion } from '../../../hooks/useReducedMotion';
import { SessionIdentity, SessionTitle } from './SessionCardIdentity';
import { SessionCardTelemetry } from './SessionCardTelemetry';
import { SessionCardActions } from './SessionCardActions';
import { SessionSubagentTreePanel } from './SessionSubagentTreePanel';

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
  const { language } = useTranslation();
  const cardRef = useSessionRowFlash(session);
  const [actionsOpen, setActionsOpen] = useState(false);
  const [subagentsExpanded, setSubagentsExpanded] = useState(false);
  const hasSubagents = Math.max(session.subagentCount ?? 0, session.activeSubagentCount ?? 0) > 0;

  const isZh = language !== 'en-US';

  const rowSurfaceClass = isSelected
    ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_32%,var(--md-sys-color-surface))] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_42%,var(--md-sys-color-surface))]'
    : isActive
      ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary)_5%,var(--md-sys-color-surface))] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_9%,var(--md-sys-color-surface))]'
      : session.isAbnormal
        ? 'bg-[color-mix(in_srgb,var(--studio-status-warning-container)_14%,var(--md-sys-color-surface))] hover:bg-[color-mix(in_srgb,var(--studio-status-warning-container)_26%,var(--md-sys-color-surface))]'
        : isSelectionMode || onCardClick
          ? 'hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_38%,var(--md-sys-color-surface))]'
          : 'hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_22%,var(--md-sys-color-surface))]';

  return (
    <div ref={cardRef} className="flex flex-col">
      <div
        onClick={isSelectionMode ? () => onToggleSelect(session) : onCardClick}
        onMouseLeave={() => {
          if (actionsOpen) setActionsOpen(false);
        }}
        className={`group relative flex items-center gap-3 py-2.5 select-none transition-colors duration-150 ${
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
            <SessionTitle
              session={session}
              isZh={isZh}
              isGeneratingTitle={isGeneratingTitle}
              isActive={isActive}
              activeActionLabel={activeActionLabel}
              subagentsExpanded={subagentsExpanded}
              onToggleSubagents={() => setSubagentsExpanded((prev) => !prev)}
              onRename={!isSelectionMode ? onRename : undefined}
            />

            {/* 右侧：文档流操作坞（正常态显露轻量 ⋯ 提示，悬停/点击展开 5 项操作，批量模式自动让位）+ 相对时间 */}
            <SessionCardActions
              isSelectionMode={isSelectionMode}
              setActionsOpen={setActionsOpen}
              actionsOpen={actionsOpen}
              isZh={isZh}
              session={session}
              onTogglePin={onTogglePin}
              onMove={onMove}
              onRename={onRename}
              onReveal={onReveal}
              onDelete={onDelete}
            />
          </div>

          {/* 第 2 行：[无边框轻排版：宿主 · 工程 · 可复制短 ID] ―――― [定宽垂直对齐：轮次/调用 | 上下文水位 | 体积] */}
          <div className="flex flex-col @[720px]:flex-row @[720px]:items-center @[720px]:justify-between gap-x-3 gap-y-1.5 min-w-0">
            {/* 左侧轻质副线元信息流（消除三重边框方框噪音） */}
            <SessionIdentity
              session={session}
              showWorkspaceBadge={showWorkspaceBadge}
              onCopySessionId={onCopySessionId}
              isZh={isZh}
            />

            {/* 右侧：定宽 3 列纵向对齐遥测轨道（对称左右留白，总宽 302px） */}
            <SessionCardTelemetry session={session} isZh={isZh} />
          </div>
        </div>
      </div>

      {hasSubagents && subagentsExpanded && (
        <SessionSubagentTreePanel
          sessionId={session.id}
          activeSubagentCount={session.activeSubagentCount}
          onCopySubagentId={onCopySessionId}
        />
      )}
    </div>
  );
};

/**
 * 长列表下避免无关状态变化（勾选、批量模式、数据刷新）触发整表重渲染：
 * 只有 session 引用或选中态变化时才重新渲染。
 */
export const CompactSessionCard = React.memo(CompactSessionCardInner);

function useSessionRowFlash(session: SessionSummary) {
  const reducedMotion = useReducedMotion();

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
