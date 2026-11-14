import React, { useMemo, useState } from 'react';
import {
  Bot,
  Check,
  ChevronDown,
  Copy,
  Folder,
  MessageSquare,
} from 'lucide-react';
import { StudioTooltip } from '../../components/StudioTooltip';
import {
  ActivityStreamRow,
  buildSessionCopyTooltip,
  clientSourceIcon,
  highlightMatch,
  type ActivityStreamLabels,
  type ActivityStreamRowItem,
} from './ActivityStreamRow';
import {
  groupActivityStreamRows,
  type ActivityListMode,
} from './activityCluster';

export interface ActivityClusterEntryInput {
  key: string;
  item: ActivityStreamRowItem;
  isSelected?: boolean;
  clickable?: boolean;
  ariaLabel?: string;
  onClick?: () => void;
}

export interface ActivityClusterListProps {
  entries: ActivityClusterEntryInput[];
  en: boolean;
  mode?: ActivityListMode;
  embedded?: boolean;
  searchTerm?: string;
  copiedSessionId?: string | null;
  labels?: ActivityStreamLabels;
  onCopySessionId?: (sessionId: string, e: React.MouseEvent) => void;
}

/**
 * 会话聚落时间流列表容器：
 * 将连续同一会话的调用聚合成组，客户端/工程/会话/路由只在组头展示一次，
 * 组内用细竖线时间轨串联单行动作、首字/总耗时与环形上下文指示器。
 */
const DEFAULT_VISIBLE_CLUSTER_ITEMS = 5;

export const ActivityClusterList: React.FC<ActivityClusterListProps> = ({
  entries,
  en,
  mode = 'cluster',
  embedded = false,
  searchTerm = '',
  copiedSessionId,
  labels,
  onCopySessionId,
}) => {
  const groups = useMemo(() => groupActivityStreamRows(entries, mode), [entries, mode]);
  const [collapsedKeys, setCollapsedKeys] = useState<Record<string, boolean>>({});
  const [expandedMoreKeys, setExpandedMoreKeys] = useState<Record<string, boolean>>({});

  const toggleCollapse = (clusterIdentity: string) => {
    setCollapsedKeys((prev) => ({
      ...prev,
      [clusterIdentity]: !prev[clusterIdentity],
    }));
  };

  const toggleExpandMore = (clusterIdentity: string) => {
    setExpandedMoreKeys((prev) => ({
      ...prev,
      [clusterIdentity]: !prev[clusterIdentity],
    }));
  };

  if (mode === 'timeline') {
    return (
      <div
        className={
          embedded
            ? '@container divide-y divide-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_42%,transparent)]'
            : '@container rounded-xl border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_65%,transparent)] bg-[var(--md-sys-color-surface)] shadow-2xs overflow-hidden divide-y divide-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_42%,transparent)]'
        }
      >
        {groups.map((group) => {
          const { entry } = group.entries[0];
          return (
            <ActivityStreamRow
              key={entry.key}
              item={entry.item}
              en={en}
              variant="timeline"
              embedded={embedded}
              isSelected={entry.isSelected}
              clickable={entry.clickable}
              searchTerm={searchTerm}
              copiedSessionId={copiedSessionId}
              ariaLabel={entry.ariaLabel}
              labels={labels}
              onClick={entry.onClick}
              onCopySessionId={onCopySessionId}
            />
          );
        })}
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-2.5">
      {groups.map((group) => {
        if (group.kind === 'standalone') {
          const { entry } = group.entries[0];
          return (
            <ActivityStreamRow
              key={entry.key}
              item={entry.item}
              en={en}
              variant="standalone"
              isSelected={entry.isSelected}
              clickable={entry.clickable}
              searchTerm={searchTerm}
              copiedSessionId={copiedSessionId}
              ariaLabel={entry.ariaLabel}
              labels={labels}
              onClick={entry.onClick}
              onCopySessionId={onCopySessionId}
            />
          );
        }

        const header = group.headerItem;
        const ClientIcon = clientSourceIcon(header.clientKind);
        const isPrivacy = Boolean(header.isPrivacyMode);
        const clusterIdentity = `${header.sessionId || group.key}:${group.entries[0]?.entry.key}`;
        const isCollapsed = Boolean(collapsedKeys[clusterIdentity]);
        const hasMultiple = group.entries.length > 1;
        const hasSelectedChild = group.entries.some((e) => e.entry.isSelected);
        const hasPendingChild = group.entries.some((e) => e.entry.item.statusTone === 'pending');

        const sessionTitleNode = header.sessionTitle ? (
          <>
            <MessageSquare size={12.5} className="shrink-0 text-[var(--studio-text-accent)]" />
            <span className="truncate font-semibold text-[13px] text-[var(--studio-text-primary)]">
              {highlightMatch(header.sessionTitle, searchTerm)}
            </span>
          </>
        ) : header.sessionId ? (
          <>
            <MessageSquare size={12.5} className="shrink-0 text-[var(--studio-icon-muted)]" />
            <span className="truncate font-medium text-xs text-[var(--studio-text-secondary)]">
              {en ? 'Untitled session' : '未命名会话'}
            </span>
          </>
        ) : null;

        const sessionCopyTooltip = header.sessionId
          ? buildSessionCopyTooltip(
              header.sessionId,
              en,
              copiedSessionId === header.sessionId,
              isPrivacy,
            )
          : '';

        return (
          <section
            key={group.key}
            className={`@container rounded-xl border bg-[var(--md-sys-color-surface)] shadow-2xs overflow-hidden transition-colors ${
              hasSelectedChild
                ? 'border-[var(--md-sys-color-primary)] ring-1 ring-[var(--md-sys-color-primary)]/40'
                : hasPendingChild
                  ? 'border-[color-mix(in_srgb,var(--md-sys-color-primary)_40%,var(--md-sys-color-outline-variant))]'
                  : 'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_65%,transparent)]'
            }`}
          >
            {/* 聚落组头：只保留会话静态上下文（客户端 · 工作区 · 可点击复制 ID 的会话标题 · 条数） */}
            <header
              onClick={hasMultiple ? () => toggleCollapse(clusterIdentity) : undefined}
              className={`flex items-center justify-between gap-3 px-3 py-1.5 bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_32%,var(--md-sys-color-surface))] border-b border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_45%,transparent)] text-xs min-w-0 ${
                hasMultiple ? 'cursor-pointer hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_52%,var(--md-sys-color-surface))]' : ''
              } ${isCollapsed ? 'border-b-0' : ''}`}
            >
              <div className="flex items-center gap-2 min-w-0 flex-1 overflow-hidden whitespace-nowrap">
                <span className="inline-flex items-center gap-1 font-semibold text-[var(--studio-text-secondary)] shrink-0">
                  <ClientIcon size={12.5} className="shrink-0 text-[var(--studio-icon-muted)]" />
                  <span>{header.clientLabel}</span>
                </span>

                {header.workspaceName && (
                  <>
                    <span className="text-[var(--studio-text-muted)] font-bold select-none shrink-0">·</span>
                    <span
                      className="inline-flex items-center gap-1 text-[var(--studio-text-secondary)] font-medium shrink-0 max-w-[160px] @[900px]:max-w-[240px] @[1200px]:max-w-[320px] truncate"
                      title={
                        header.workspacePath
                          ? `${header.workspaceName}\n${header.workspacePath}`
                          : header.workspaceName
                      }
                    >
                      <Folder size={11.5} className="shrink-0 text-[var(--studio-icon-muted)]" />
                      <span className="truncate">{highlightMatch(header.workspaceName, searchTerm)}</span>
                    </span>
                  </>
                )}

                {sessionTitleNode && (
                  <>
                    <span className="text-[var(--studio-text-muted)] font-bold select-none shrink-0">·</span>
                    <div className="min-w-0 shrink overflow-hidden">
                      {header.sessionId && onCopySessionId ? (
                        <StudioTooltip
                          position="above"
                          maxWidth={460}
                          className="min-w-0 flex items-center overflow-hidden"
                          text={sessionCopyTooltip}
                        >
                          <button
                            type="button"
                            onClick={(e) => {
                              e.stopPropagation();
                              onCopySessionId(header.sessionId!, e);
                            }}
                            className="inline-flex items-center gap-1.5 text-left hover:text-[var(--studio-text-accent)] transition-colors cursor-pointer group/title max-w-full"
                          >
                            {sessionTitleNode}
                            {copiedSessionId === header.sessionId ? (
                              <Check size={12} className="shrink-0 text-[var(--studio-text-success)]" />
                            ) : (
                              <Copy
                                size={11}
                                className="shrink-0 opacity-0 group-hover/title:opacity-85 transition-opacity text-[var(--studio-text-secondary)]"
                              />
                            )}
                          </button>
                        </StudioTooltip>
                      ) : (
                        <div className="inline-flex items-center gap-1.5 max-w-full">{sessionTitleNode}</div>
                      )}
                    </div>
                  </>
                )}

                {header.isSubagent && (
                  <span
                    className="inline-flex shrink-0 items-center gap-1 rounded px-1.5 py-[1px] text-[11px] font-semibold border studio-badge-info select-none"
                    title={labels?.subagentTitle || (en ? 'Subagent session' : '该请求来自子代理（Subagent）会话')}
                  >
                    <Bot size={11} className="shrink-0" />
                    <span>{labels?.subagent || (en ? 'Subagent' : '子代理')}</span>
                  </span>
                )}
              </div>

              {hasMultiple && (
                <span className="inline-flex shrink-0 items-center gap-0.5 rounded-full px-2 py-[1px] text-[10.5px] font-mono font-semibold bg-[color-mix(in_srgb,var(--md-sys-color-surface)_85%,transparent)] border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_65%,transparent)] text-[var(--studio-text-secondary)] select-none">
                  <span>{group.entries.length} {en ? (group.entries.length === 1 ? 'item' : 'items') : '条'}</span>
                  <ChevronDown
                    size={11}
                    className={`transition-transform duration-150 ${isCollapsed ? '-rotate-90' : ''}`}
                  />
                </span>
              )}
            </header>

            {/* 聚落时间线子行（超过 5 条默认折叠其余记录，避免单个长会话霸屏） */}
            {!isCollapsed && (() => {
              const hasHiddenInteresting = group.entries
                .slice(DEFAULT_VISIBLE_CLUSTER_ITEMS)
                .some((e) => e.entry.isSelected || e.entry.item.statusTone === 'pending');
              const isOverflow = group.entries.length > DEFAULT_VISIBLE_CLUSTER_ITEMS;
              const isExpandedMore = Boolean(expandedMoreKeys[clusterIdentity]) || hasHiddenInteresting;
              const visibleEntries =
                isOverflow && !isExpandedMore
                  ? group.entries.slice(0, DEFAULT_VISIBLE_CLUSTER_ITEMS)
                  : group.entries;
              const hiddenCount = group.entries.length - visibleEntries.length;

              return (
                <div className="flex flex-col">
                  {visibleEntries.map(({ entry, accountChanged, modelChanged }, idx) => (
                    <ActivityStreamRow
                      key={entry.key}
                      item={entry.item}
                      en={en}
                      variant="clustered"
                      hasTimelineSpine={visibleEntries.length > 1}
                      isFirstInCluster={idx === 0}
                      isLastInCluster={idx === visibleEntries.length - 1}
                      accountChanged={accountChanged}
                      modelChanged={modelChanged}
                      isSelected={entry.isSelected}
                      clickable={entry.clickable}
                      searchTerm={searchTerm}
                      copiedSessionId={copiedSessionId}
                      ariaLabel={entry.ariaLabel}
                      labels={labels}
                      onClick={entry.onClick}
                      onCopySessionId={onCopySessionId}
                    />
                  ))}
                  {isOverflow && !hasHiddenInteresting && (
                    <button
                      type="button"
                      onClick={() => toggleExpandMore(clusterIdentity)}
                      className="flex items-center justify-center gap-1.5 border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_42%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_20%,var(--md-sys-color-surface))] py-1.5 text-[11.5px] font-medium text-[var(--studio-text-secondary)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_45%,var(--md-sys-color-surface))] hover:text-[var(--studio-text-accent)] transition-colors cursor-pointer"
                    >
                      <ChevronDown
                        size={12}
                        className={`transition-transform duration-150 ${isExpandedMore ? 'rotate-180' : ''}`}
                      />
                      <span>
                        {isExpandedMore
                          ? en
                            ? `Show recent ${DEFAULT_VISIBLE_CLUSTER_ITEMS}`
                            : `收起（仅显示最近 ${DEFAULT_VISIBLE_CLUSTER_ITEMS} 条）`
                          : en
                            ? `Show ${hiddenCount} earlier`
                            : `展开其余 ${hiddenCount} 条`}
                      </span>
                    </button>
                  )}
                </div>
              );
            })()}
          </section>
        );
      })}
    </div>
  );
};
