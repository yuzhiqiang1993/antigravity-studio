import React, { useMemo, useState } from 'react';
import {
  Bot,
  Check,
  ChevronDown,
  Copy,
  Cpu,
  Folder,
  MessageSquare,
} from 'lucide-react';
import { StudioTooltip } from '../../components/StudioTooltip';
import {
  ActivityStreamRow,
  clientSourceIcon,
  highlightMatch,
  strategyIcon,
  type ActivityStreamLabels,
  type ActivityStreamRowItem,
} from './ActivityStreamRow';
import {
  groupActivityStreamRows,
  sessionAccentColor,
  shortSessionAnchor,
  type ActivityListMode,
} from './activityCluster';
import { maskActivitySessionId } from './displayPrivacy';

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
const DEFAULT_VISIBLE_CLUSTER_STEPS = 5;

export const ActivityClusterList: React.FC<ActivityClusterListProps> = ({
  entries,
  en,
  mode = 'cluster',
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

  return (
    <div className="flex flex-col gap-2.5">
      {groups.map((group) => {
        if (group.kind === 'standalone') {
          const { entry } = group.entries[0];
          const hasSess = Boolean(entry.item.sessionId);
          const isPriv = Boolean(entry.item.isPrivacyMode);
          return (
            <ActivityStreamRow
              key={entry.key}
              item={entry.item}
              en={en}
              variant="standalone"
              accentColor={hasSess ? sessionAccentColor(entry.item.sessionId) : undefined}
              sessionAnchor={
                hasSess ? (isPriv ? '#••••' : shortSessionAnchor(entry.item.sessionId)) : undefined
              }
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
        const StrategyIcon = strategyIcon(header.strategyLabel ? header.routingStrategy : null, header.isRelayed);
        const accountLabel = header.isOfficial ? header.routedAccount : header.providerName;
        const showRelayedHost = Boolean(
          header.isOfficial &&
            header.isRelayed &&
            header.hostAccount &&
            header.routedAccount &&
            header.hostAccount !== header.routedAccount,
        );
        const isUpstreamDifferent = Boolean(
          header.upstreamModel &&
            header.upstreamModel.replace(/^models\//i, '').toLowerCase() !==
              header.displayModel.replace(/^models\//i, '').toLowerCase(),
        );
        const isPrivacy = Boolean(header.isPrivacyMode);
        const railColor = sessionAccentColor(header.sessionId);
        const anchorCode = header.sessionId
          ? isPrivacy
            ? '#••••'
            : shortSessionAnchor(header.sessionId)
          : '';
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
          <span className="font-mono text-xs text-[var(--studio-text-secondary)] font-medium truncate">
            ID: {isPrivacy ? maskActivitySessionId(header.sessionId, true) : header.sessionId.slice(0, 8)}
          </span>
        ) : null;

        const sessionCopyTooltip =
          copiedSessionId === header.sessionId
            ? en
              ? 'Copied to clipboard'
              : '已复制'
            : `${en ? 'Click to copy session ID' : '点击复制会话 ID'}${
                header.sessionId
                  ? `\nID: ${isPrivacy ? maskActivitySessionId(header.sessionId, true) : header.sessionId}`
                  : ''
              }`;

        return (
          <section
            key={group.key}
            className={`@container relative rounded-xl border bg-[var(--md-sys-color-surface)] shadow-2xs overflow-hidden transition-colors ${
              hasSelectedChild
                ? 'border-[var(--md-sys-color-primary)] ring-1 ring-[var(--md-sys-color-primary)]/40'
                : hasPendingChild
                  ? 'border-[color-mix(in_srgb,var(--md-sys-color-primary)_40%,var(--md-sys-color-outline-variant))]'
                  : 'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_65%,transparent)]'
            }`}
          >
            {/* 左侧 3px 会话并发语义色带（子代理采用虚线轨） */}
            <span
              aria-hidden="true"
              className="pointer-events-none absolute left-0 top-0 bottom-0 w-[3px] z-10"
              style={
                header.isSubagent
                  ? {
                      backgroundImage: `repeating-linear-gradient(to bottom, ${railColor} 0 5px, transparent 5px 8px)`,
                    }
                  : { backgroundColor: railColor }
              }
            />

            {/* 聚落组头：短锚点 · 客户端 · 工程 · 会话标题  <--->  策略与账号 · 模型路由 */}
            <header
              onClick={hasMultiple ? () => toggleCollapse(clusterIdentity) : undefined}
              className={`flex items-center justify-between gap-3 pl-4 pr-3.5 py-2 bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_32%,var(--md-sys-color-surface))] border-b border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_45%,transparent)] text-xs min-w-0 ${
                hasMultiple ? 'cursor-pointer hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_52%,var(--md-sys-color-surface))]' : ''
              } ${isCollapsed ? 'border-b-0' : ''}`}
            >
              {/* 左侧上下文：短锚点 · 客户端 · 工作区 · 会话标题 · 子代理 · 步数 */}
              <div className="flex items-center gap-2 min-w-0 flex-1 overflow-hidden whitespace-nowrap">
                {anchorCode && (
                  <span
                    className="inline-flex shrink-0 items-center rounded px-1.5 py-[1px] font-mono text-[10.5px] font-bold select-none"
                    style={{
                      color: railColor,
                      backgroundColor: `color-mix(in srgb, ${railColor} 12%, transparent)`,
                    }}
                  >
                    {anchorCode}
                  </span>
                )}
                <span className="inline-flex items-center gap-1 font-semibold text-[var(--studio-text-secondary)] shrink-0">
                  <ClientIcon size={12.5} className="shrink-0 text-[var(--studio-icon-muted)]" />
                  <span>{header.clientLabel}</span>
                </span>

                {header.workspaceName && (
                  <>
                    <span className="text-[var(--studio-text-muted)] font-bold select-none">·</span>
                    <span
                      className="inline-flex items-center gap-1 text-[var(--studio-text-secondary)] font-medium shrink-0 max-w-[140px] @[900px]:max-w-[220px] @[1200px]:max-w-[300px] truncate"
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
                    <span className="text-[var(--studio-text-muted)] font-bold select-none">·</span>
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

                {hasMultiple && (
                  <span className="inline-flex shrink-0 items-center gap-0.5 rounded-full px-1.5 py-[1px] text-[10.5px] font-mono font-semibold bg-[color-mix(in_srgb,var(--md-sys-color-surface)_85%,transparent)] border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_65%,transparent)] text-[var(--studio-text-secondary)] select-none">
                    <span>{group.entries.length} {en ? 'steps' : '步'}</span>
                    <ChevronDown
                      size={11}
                      className={`transition-transform duration-150 ${isCollapsed ? '-rotate-90' : ''}`}
                    />
                  </span>
                )}
              </div>

              {/* 右侧路由信息：策略 + 账号 + 模型（只在此组头展示一次） */}
              <div className="hidden @[640px]:flex items-center gap-1.5 shrink-0 font-mono text-[11.5px] whitespace-nowrap">
                {(header.strategyLabel || accountLabel) && (
                  <StudioTooltip
                    position="above"
                    maxWidth={560}
                    text={header.accountTooltip || accountLabel || ''}
                  >
                    <div className="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-md bg-[var(--md-sys-color-surface)] border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)] cursor-help max-w-[260px] @[1060px]:max-w-[380px]">
                      {header.strategyLabel && (
                        <span className="inline-flex items-center gap-1 font-sans font-semibold text-[var(--studio-text-secondary)] shrink-0">
                          <StrategyIcon size={11} className="text-[var(--studio-icon-muted)] shrink-0" />
                          <span>{header.strategyLabel}</span>
                        </span>
                      )}
                      {header.strategyLabel && accountLabel && (
                        <span className="text-[var(--studio-text-muted)]">·</span>
                      )}
                      {accountLabel && (
                        showRelayedHost ? (
                          <span className="inline-flex items-center gap-1 min-w-0 truncate">
                            <span className="hidden @[1060px]:inline text-[var(--studio-text-tertiary)] truncate max-w-[130px]">
                              {header.hostAccount}
                            </span>
                            <span className="hidden @[1060px]:inline text-[var(--studio-text-accent)] font-bold">
                              →
                            </span>
                            <span className="font-semibold text-[var(--studio-text-primary)] truncate max-w-[170px]">
                              {header.routedAccount}
                            </span>
                          </span>
                        ) : (
                          <span className="font-semibold text-[var(--studio-text-primary)] truncate max-w-[180px]">
                            {accountLabel}
                          </span>
                        )
                      )}
                    </div>
                  </StudioTooltip>
                )}

                {(header.displayModel || header.upstreamModel) && (
                  <StudioTooltip
                    position="above"
                    maxWidth={560}
                    text={header.modelTooltip || header.upstreamModel || header.displayModel}
                  >
                    <div className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-[var(--md-sys-color-surface)] border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)] max-w-[250px] @[1120px]:max-w-[340px]">
                      <Cpu size={11} className="text-[var(--studio-icon-muted)] shrink-0" />
                      {isUpstreamDifferent ? (
                        <span className="inline-flex items-center gap-1 min-w-0 truncate">
                          <span className="hidden @[1120px]:inline text-[var(--studio-text-tertiary)] truncate max-w-[130px]">
                            {highlightMatch(header.displayModel, searchTerm)}
                          </span>
                          <span className="hidden @[1120px]:inline text-[var(--studio-text-accent)] font-bold">
                            →
                          </span>
                          <span className="font-semibold text-[var(--studio-text-primary)] truncate">
                            {highlightMatch(header.upstreamModel!, searchTerm)}
                          </span>
                        </span>
                      ) : (
                        <span className="font-semibold text-[var(--studio-text-primary)] truncate">
                          {highlightMatch(header.displayModel, searchTerm)}
                        </span>
                      )}
                    </div>
                  </StudioTooltip>
                )}
              </div>
            </header>

            {/* 聚落时间线子行（超过 5 步默认折叠历史余步，避免单个长会话霸屏） */}
            {!isCollapsed && (() => {
              const hasHiddenInteresting = group.entries
                .slice(DEFAULT_VISIBLE_CLUSTER_STEPS)
                .some((e) => e.entry.isSelected || e.entry.item.statusTone === 'pending');
              const isOverflow = group.entries.length > DEFAULT_VISIBLE_CLUSTER_STEPS;
              const isExpandedMore = Boolean(expandedMoreKeys[clusterIdentity]) || hasHiddenInteresting;
              const visibleEntries =
                isOverflow && !isExpandedMore
                  ? group.entries.slice(0, DEFAULT_VISIBLE_CLUSTER_STEPS)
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
                            ? 'Show recent 5 steps'
                            : `收起历史步数（仅显示最近 ${DEFAULT_VISIBLE_CLUSTER_STEPS} 步）`
                          : en
                            ? `Show ${hiddenCount} earlier steps`
                            : `展开其余 ${hiddenCount} 步`}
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
