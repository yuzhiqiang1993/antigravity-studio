import React, { useCallback, useMemo } from 'react';
import { Bot, ChevronDown, Folder, MessageSquare } from 'lucide-react';
import { COPY_FEEDBACK_MS, useCopyFeedback } from '../../hooks/useCopyFeedback';
import { useTranslation } from '../../i18n';
import { formatSessionCopyText } from '../../utils/sessionCopy';
import { resolveClusterSessionId } from '../../domain/activity/streamRowSession';
import { useActivityViewStore } from '../../stores/useActivityViewStore';
import {
  ActivityStreamRow,
  clientSourceIcon,
  highlightMatch,
  resolveCompactActionTier,
  resolveCompactGridLayout,
  resolveCompactRouteLayout,
  type ActivityStreamLabels,
  type ActivityStreamRowItem,
  type ActivityStreamRowProps,
  type CompactActionWidthTier,
  type CompactRouteLayout,
} from './ActivityStreamRow';
import {
  groupActivityStreamRows,
  type ActivityClusterGroup,
  type ActivityListDensity,
  type ActivityListMode,
} from '../../domain/activity/activityCluster';
import { ActivitySessionCopyButton } from './ActivityRowCells';
import { WorkspacePathActions } from '../shared/WorkspacePathActions';

interface ActivityClusterEntryInput {
  key: string;
  item: ActivityStreamRowItem;
  isSelected?: boolean;
  clickable?: boolean;
  ariaLabel?: string;
  onClick?: () => void;
}

interface ActivityClusterListProps {
  entries: ActivityClusterEntryInput[];
  en: boolean;
  mode?: ActivityListMode;
  density?: ActivityListDensity;
  embedded?: boolean;
  searchTerm?: string;
  labels?: ActivityStreamLabels;
  onSelectEntry?: (key: string) => void;
}

type RowOptions = Pick<ActivityClusterListProps,
  'density' | 'en' | 'labels' | 'searchTerm' | 'onSelectEntry'
> & {
  hasDatePrefix: boolean;
  copiedSessionId: string | null;
  onCopySessionId: (sessionId: string, e: React.MouseEvent) => void;
};

type Group = ActivityClusterGroup<ActivityClusterEntryInput>;

function EntryRow({ entry, options, ...layout }: {
  entry: ActivityClusterEntryInput;
  options: RowOptions;
} & Pick<ActivityStreamRowProps, 'variant' | 'embedded' | 'compactActionTier' | 'compactRouteProfile' | 'compactAccountTier' |
  'hasTimelineSpine' | 'isFirstInCluster' | 'isLastInCluster'>) {
  const { onSelectEntry, copiedSessionId, ...shared } = options;
  const isSessionCopied = Boolean(copiedSessionId && entry.item.sessionId && copiedSessionId === entry.item.sessionId);
  return (
    <ActivityStreamRow
      {...shared}
      {...layout}
      isSessionCopied={isSessionCopied}
      item={entry.item}
      motionKey={entry.key}
      selectKey={entry.key}
      onSelect={onSelectEntry}
      isSelected={entry.isSelected}
      clickable={entry.clickable}
      ariaLabel={entry.ariaLabel}
      onClick={entry.onClick}
    />
  );
}

function CompactHeader({ options, isClusterHead, actionTier, routeLayout, embedded }: {
  options: RowOptions;
  isClusterHead: boolean;
  actionTier: CompactActionWidthTier;
  routeLayout: CompactRouteLayout;
  embedded?: boolean;
}) {
  const { density, en, labels, hasDatePrefix } = options;
  if (density !== 'compact') return null;
  const { gridClass, gridStyle, headerColClass } = resolveCompactGridLayout(
    isClusterHead,
    hasDatePrefix,
    actionTier,
    routeLayout.accountTier,
  );
  const routeColLabel = routeLayout.profile === 'byok'
    ? (labels?.colProvider ?? (en ? 'Provider' : '服务商'))
    : routeLayout.profile === 'mixed'
      ? (labels?.colRouteTarget ?? (en ? 'Account / Provider' : '账号 / 服务商'))
      : (labels?.colAccount ?? (en ? 'Account' : '实际账号'));
  return (
    <div
      aria-hidden="true"
      style={gridStyle}
      className={`hidden ${gridClass} ${
        !isClusterHead && embedded ? 'px-4' : 'px-3.5'
      } py-1.5 bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_34%,var(--md-sys-color-surface))] border-b border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_45%,transparent)] text-xs font-semibold text-[var(--studio-text-tertiary)] select-none`}
    >
      <div>{labels?.colTime ?? (en ? 'Time' : '时间')}</div>
      <div>{labels?.colAction ?? (en ? 'Action' : '动作')}</div>
      {!isClusterHead && <div>{labels?.colSession ?? (en ? 'Session' : '所属会话')}</div>}
      <div className={headerColClass}>{labels?.colModel ?? (en ? 'Model' : '实际模型')}</div>
      <div className={headerColClass}>{routeColLabel}</div>
      <div className="text-right">{labels?.colTtft ?? (en ? 'TTFT' : '首字')}</div>
      <div className="text-right">{labels?.colDuration ?? (en ? 'Duration' : '耗时')}</div>
      <div className="text-right whitespace-nowrap">{labels?.colRate ?? (en ? 'Out TPS' : '输出速率')}</div>
      <div className="text-right">{labels?.colCache ?? (en ? 'Cache' : '缓存')}</div>
      <div className="text-right">{labels?.colContext ?? (en ? 'Context' : '上下文')}</div>
    </div>
  );
}

function ClusterSessionTitle({ header, options }: { header: ActivityStreamRowItem; options: RowOptions }) {
  const { en, searchTerm = '', copiedSessionId, onCopySessionId } = options;
  const headerSessionId = resolveClusterSessionId(header);
  const sessionTitleNode = header.sessionTitle ? (
    <>
      <MessageSquare size={13.5} className="shrink-0 text-[var(--studio-text-accent)]" />
      <span className="truncate font-semibold text-[13.5px] text-[var(--studio-text-primary)]">
        {highlightMatch(header.sessionTitle, searchTerm)}
      </span>
    </>
  ) : (
    <>
      <MessageSquare size={13.5} className="shrink-0 text-[var(--studio-icon-muted)]" />
      <span className="truncate font-medium text-[12.5px] text-[var(--studio-text-secondary)]">
        {en ? 'Untitled session' : '未命名会话'}
      </span>
    </>
  );
  return (
    <>
      <span className="text-[var(--studio-text-muted)] font-bold select-none shrink-0">·</span>
      <div className="min-w-0 flex-1 overflow-hidden">
        <ActivitySessionCopyButton
          sessionId={headerSessionId}
          en={en}
          copied={copiedSessionId === headerSessionId}
          isPrivacyMode={header.isPrivacyMode}
          sessionTitle={header.sessionTitle}
          titleNode={sessionTitleNode}
          spanClassName="inline-flex items-center gap-1.5"
          onCopySessionId={onCopySessionId}
        />
      </div>
    </>
  );
}

function ClusterHeader({ group, options, isCollapsed, onToggle }: {
  group: Group;
  options: RowOptions;
  isCollapsed: boolean;
  onToggle: () => void;
}) {
  const { en, labels, searchTerm = '' } = options;
  const header = group.headerItem;
  const ClientIcon = clientSourceIcon(header.clientKind);
  const hasMultiple = group.entries.length > 1;
  return (
    <header
      onClick={hasMultiple ? onToggle : undefined}
      className={`flex items-center justify-between gap-3 px-3.5 py-2 bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_34%,var(--md-sys-color-surface))] border-b border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_45%,transparent)] text-[12.5px] min-w-0 ${
        hasMultiple ? 'cursor-pointer hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_52%,var(--md-sys-color-surface))]' : ''
      } ${isCollapsed ? 'border-b-0' : ''}`}
    >
      <div className="flex items-center gap-2 min-w-0 flex-1 overflow-hidden whitespace-nowrap">
        <span className="inline-flex items-center gap-1.5 font-semibold text-[var(--studio-text-secondary)] shrink-0">
          <ClientIcon size={13} className="shrink-0 text-[var(--studio-icon-muted)]" />
          <span>{header.clientLabel}</span>
        </span>

        {header.workspaceName && (
          <>
            <span className="text-[var(--studio-text-muted)] font-bold select-none shrink-0">·</span>
            <span className="group/ws inline-flex items-center gap-0.5 shrink min-w-0 max-w-[200px] @[900px]:max-w-[280px] @[1200px]:max-w-[360px] @[1480px]:max-w-[480px]">
              <span
                className="inline-flex items-center gap-1 text-[var(--studio-text-secondary)] font-medium min-w-0 truncate"
                title={
                  header.workspacePath
                    ? `${header.workspaceName}\n${header.workspacePath}`
                    : header.workspaceName
                }
              >
                <Folder size={12} className="shrink-0 text-[var(--studio-icon-muted)]" />
                <span className="truncate">{highlightMatch(header.workspaceName, searchTerm)}</span>
              </span>
              {header.workspacePath && (
                <WorkspacePathActions
                  workspacePath={header.workspacePath}
                  iconSize={11.5}
                  className="opacity-65 group-hover/ws:opacity-100 focus-within:opacity-100 transition-opacity"
                />
              )}
            </span>
          </>
        )}

        <ClusterSessionTitle header={header} options={options} />

        {header.isSubagent && (
          <span
            className="inline-flex shrink-0 items-center gap-1 rounded px-1.5 py-[1px] text-[11.5px] font-semibold border studio-badge-info select-none"
            title={labels?.subagentTitle || (en ? 'Subagent session' : '该请求来自子代理（Subagent）会话')}
          >
            <Bot size={11.5} className="shrink-0" />
            <span>{labels?.subagent || (en ? 'Subagent' : '子代理')}</span>
          </span>
        )}
      </div>

      {hasMultiple && (
        <span className="inline-flex shrink-0 items-center gap-1 rounded-full px-2.5 py-0.5 text-xs font-mono font-semibold bg-[color-mix(in_srgb,var(--md-sys-color-surface)_85%,transparent)] border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_65%,transparent)] text-[var(--studio-text-secondary)] select-none">
          <span>{group.entries.length} {en ? (group.entries.length === 1 ? 'item' : 'items') : '条'}</span>
          <ChevronDown
            size={12}
            className={`transition-transform duration-150 ${isCollapsed ? '-rotate-90' : ''}`}
          />
        </span>
      )}
    </header>
  );
}

const DEFAULT_VISIBLE_CLUSTER_ITEMS = 5;

function ClusterRows({ group, options, clusterIdentity }: { group: Group; options: RowOptions; clusterIdentity: string }) {
  const { en } = options;
  const expanded = useActivityViewStore((st) => Boolean(st.expandedClusterKeys[clusterIdentity]));
  const toggleExpandMore = useActivityViewStore((st) => st.toggleClusterExpanded);
  const isOverflow = group.entries.length > DEFAULT_VISIBLE_CLUSTER_ITEMS;
  const hasHiddenInteresting = isOverflow && group.entries.some(
    (entry, index) => index >= DEFAULT_VISIBLE_CLUSTER_ITEMS && (entry.isSelected || entry.item.statusTone === 'pending'),
  );
  const isExpandedMore = expanded || hasHiddenInteresting;
  const visibleEntries =
    isOverflow && !isExpandedMore
      ? group.entries.slice(0, DEFAULT_VISIBLE_CLUSTER_ITEMS)
      : group.entries;
  const hiddenCount = group.entries.length - visibleEntries.length;
  const visibleItems = visibleEntries.map((entry) => entry.item);
  const groupActionTier = resolveCompactActionTier(visibleItems, true);
  const groupRouteLayout = resolveCompactRouteLayout(visibleItems);

  return (
    <div className="flex flex-col">
      <CompactHeader options={options} isClusterHead actionTier={groupActionTier} routeLayout={groupRouteLayout} />
      {visibleEntries.map((entry, idx) => (
        <EntryRow
          key={entry.key}
          entry={entry}
          options={options}
          variant="clustered"
          compactActionTier={groupActionTier}
          compactRouteProfile={groupRouteLayout.profile}
          compactAccountTier={groupRouteLayout.accountTier}
          hasTimelineSpine={visibleEntries.length > 1}
          isFirstInCluster={idx === 0}
          isLastInCluster={idx === visibleEntries.length - 1}
        />
      ))}
      {isOverflow && !hasHiddenInteresting && (
        <button
          type="button"
          onClick={() => toggleExpandMore(clusterIdentity)}
          className="flex items-center justify-center gap-1.5 border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_42%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_20%,var(--md-sys-color-surface))] py-2 text-[12.5px] font-semibold text-[var(--studio-text-secondary)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_45%,var(--md-sys-color-surface))] hover:text-[var(--studio-text-accent)] transition-colors cursor-pointer"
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
}

function ClusterCard({ group, options, embedded }: { group: Group; options: RowOptions; embedded: boolean }) {
  const clusterIdentity = `${embedded ? 'overview' : 'activity'}:${group.key}`;
  const collapsed = useActivityViewStore((st) => Boolean(st.collapsedClusterKeys[clusterIdentity]));
  const toggleCollapse = useActivityViewStore((st) => st.toggleClusterCollapsed);
  const isCollapsed = group.entries.length > 1 && collapsed;
  const hasSelectedChild = group.entries.some((entry) => entry.isSelected);
  const hasPendingChild = group.entries.some((entry) => entry.item.statusTone === 'pending');
  return (
    <section
      className={`@container rounded-xl border bg-[var(--md-sys-color-surface)] shadow-2xs overflow-hidden transition-colors ${
        hasSelectedChild
          ? 'border-[var(--md-sys-color-primary)] ring-1 ring-[var(--md-sys-color-primary)]/40'
          : hasPendingChild
            ? 'border-[color-mix(in_srgb,var(--md-sys-color-primary)_40%,var(--md-sys-color-outline-variant))]'
            : 'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_65%,transparent)]'
      }`}
    >
      <ClusterHeader group={group} options={options} isCollapsed={isCollapsed} onToggle={() => toggleCollapse(clusterIdentity)} />
      {!isCollapsed && <ClusterRows group={group} options={options} clusterIdentity={clusterIdentity} />}
    </section>
  );
}

/**
 * 会话聚落时间流列表容器：
 * 将连续同一会话的调用聚合成组，客户端/工程/会话/路由只在组头展示一次，
 * 组内用细竖线时间轨串联单行动作、首字/总耗时与环形上下文指示器。
 */
export const ActivityClusterList: React.FC<ActivityClusterListProps> = ({
  entries,
  en,
  mode = 'cluster',
  density = 'compact',
  embedded = false,
  searchTerm = '',
  labels,
  onSelectEntry,
}) => {
  const { s } = useTranslation();
  const { copiedKey: copiedSessionId, triggerCopy } = useCopyFeedback(COPY_FEEDBACK_MS.activity);
  const onCopySessionId = useCallback((id: string, e: React.MouseEvent) => {
    e.stopPropagation();
    void triggerCopy(id, formatSessionCopyText(id), s.commonCopied);
  }, [triggerCopy, s.commonCopied]);
  const view = useMemo(() => {
    if (mode !== 'timeline') return { mode, groups: groupActivityStreamRows(entries, mode) };
    const items = entries.map((entry) => entry.item);
    return { mode, actionTier: resolveCompactActionTier(items, false), routeLayout: resolveCompactRouteLayout(items) };
  }, [entries, mode]);
  const hasDatePrefix = useMemo(() => entries.some((e) => e.item.mainTime.includes(' ')), [entries]);
  const options = { density, en, labels, searchTerm, copiedSessionId, onCopySessionId, onSelectEntry, hasDatePrefix };
  if (view.mode === 'timeline') {
    return (
      <div
        className={
          embedded
            ? '@container'
            : '@container rounded-xl border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_65%,transparent)] bg-[var(--md-sys-color-surface)] shadow-2xs overflow-hidden'
        }
      >
        <CompactHeader
          options={options}
          isClusterHead={false}
          actionTier={view.actionTier}
          routeLayout={view.routeLayout}
          embedded={embedded}
        />
        <div className="divide-y divide-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_42%,transparent)]">
          {entries.map((entry) => (
            <EntryRow
              key={entry.key}
              entry={entry}
              options={options}
              variant="timeline"
              compactActionTier={view.actionTier}
              compactRouteProfile={view.routeLayout.profile}
              compactAccountTier={view.routeLayout.accountTier}
              embedded={embedded}
            />
          ))}
        </div>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-2.5">
      {view.groups.map((group) => {
        if (group.kind === 'standalone') {
          const entry = group.entries[0];
          const soloRouteLayout = resolveCompactRouteLayout([entry.item]);
          return (
            <EntryRow
              key={entry.key}
              entry={entry}
              options={options}
              variant="standalone"
              compactActionTier={resolveCompactActionTier([entry.item], false)}
              compactRouteProfile={soloRouteLayout.profile}
              compactAccountTier={soloRouteLayout.accountTier}
            />
          );
        }
        return <ClusterCard key={group.key} group={group} options={options} embedded={embedded} />;
      })}
    </div>
  );
};
