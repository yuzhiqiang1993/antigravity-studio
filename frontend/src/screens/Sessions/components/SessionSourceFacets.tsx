import { surfaceControlBg, surfaceControlBorder } from './sessionHeaderStyles';
import { useState, useMemo, useRef, useEffect, useCallback } from 'react';
import { ChevronUp, ChevronDown, Laptop } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { getSourceDisplayName, type SessionSourceType, type SessionUiState, type SourceCounts } from '../../../domain/session/types';
import { computeSourceCounts, filterSessionsWithoutSource, SESSION_SOURCE_COUNTS } from '../../../domain/session/filterAndSorter';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';

const SOURCE_TABS = [null, ...SESSION_SOURCE_COUNTS.keys()];

function useSourceOverflow(state: SessionUiState) {
  // 检测来源分面横向溢出，仅在真正需要滚动时加右侧渐变提示遮罩
  const sourceScrollRef = useRef<HTMLDivElement | null>(null);
  const [sourceOverflow, setSourceOverflow] = useState<{ left: boolean; right: boolean }>({
    left: false,
    right: false,
  });

  const updateSourceOverflow = useCallback(() => {
    const el = sourceScrollRef.current;
    if (!el) return;
    const left = el.scrollLeft > 2;
    const right = el.scrollLeft + el.clientWidth < el.scrollWidth - 2;
    setSourceOverflow((prev) =>
      prev.left === left && prev.right === right ? prev : { left, right }
    );
  }, []);

  useEffect(() => {
    const el = sourceScrollRef.current;
    if (!el || typeof ResizeObserver === 'undefined') return;
    updateSourceOverflow();
    const ro = new ResizeObserver(updateSourceOverflow);
    ro.observe(el);
    return () => ro.disconnect();
  }, [updateSourceOverflow, state.sessions.length, state.activeSourceTab]);

  const sourceMaskImage = sourceOverflow.left && sourceOverflow.right
    ? 'linear-gradient(to right, transparent, black 18px, black calc(100% - 22px), transparent)'
    : sourceOverflow.right
      ? 'linear-gradient(to right, black calc(100% - 22px), transparent)'
      : sourceOverflow.left
        ? 'linear-gradient(to right, transparent, black 18px)'
        : undefined;

  return { sourceScrollRef, updateSourceOverflow, sourceMaskImage };
}

interface SessionSourceFacetsProps {
  state: SessionUiState;
  onSourceTabChange: (source: SessionSourceType | null) => void;
  isGrouped: boolean;
  onToggleAllGroups: () => void;
}

function readCountFromBucket(counts: SourceCounts, total: number, source: SessionSourceType | null): number {
  if (source === null) return total;
  const field = SESSION_SOURCE_COUNTS.get(source);
  return field ? counts[field] : 0;
}

// 排序不改变来源计数。未选定宿主且规则与时间无关时，可直接使用列表已有的筛选结果。
function useScopedFacets({ sessions, currentFilter, activeSourceTab, filteredSessions }: SessionUiState) {
  const hasFacetFilter = currentFilter.query.trim() !== '' ||
    currentFilter.selectedWorkspace !== null || currentFilter.cleanupRule.isCustomActive;
  const recalculate = activeSourceTab !== null ||
    (currentFilter.cleanupRule.isCustomActive && currentFilter.cleanupRule.inactiveDaysEnabled);
  return useMemo(() => {
    if (!hasFacetFilter) return null;
    const scoped = recalculate ? filterSessionsWithoutSource(sessions, currentFilter) : filteredSessions;
    return { counts: computeSourceCounts(scoped), total: scoped.length };
  }, [hasFacetFilter, recalculate, sessions, currentFilter, filteredSessions]);
}

export function SessionSourceFacets({
  state,
  onSourceTabChange,
  isGrouped,
  onToggleAllGroups,
}: SessionSourceFacetsProps) {
  const { t } = useTranslation();
  const { sourceScrollRef, updateSourceOverflow, sourceMaskImage } = useSourceOverflow(state);

  const scopedFacetCounts = useScopedFacets(state);
  const allExpanded = state.groups.length > 0 && state.groups.every((g) => g.isExpanded);

  // 可见分面集合（全局计数为 0 的未用宿主不占位），徽标数字展示当前筛选联动计数
  const visibleSourceTabs = useMemo(
    () =>
      SOURCE_TABS.filter(
        (source) =>
          source === null ||
          source === state.activeSourceTab ||
          readCountFromBucket(state, state.sessions.length, source) > 0
      ).map((source) => ({
        source,
        count: readCountFromBucket(
          scopedFacetCounts?.counts ?? state, scopedFacetCounts?.total ?? state.sessions.length, source,
        ),
      })),
    [scopedFacetCounts, state]
  );

  return (
    <div className="flex items-center justify-between gap-2.5 px-4 py-1.5 min-w-0">
      <div className="flex items-center gap-2 min-w-0 flex-1">
        {/* 左侧来源维度轻量标识：窄窗下收起释放空间避免选项卡截断 */}
        <span className="hidden @[640px]:inline-flex items-center gap-1.5 px-0.5 text-[11.5px] font-semibold text-[var(--studio-text-muted)] shrink-0">
          <Laptop size={13} className="text-[var(--studio-icon-muted)]" />
          <span>{t('sessionsDimensionSource')}</span>
        </span>

        {/* 来源分面：无外轨轻量胶囊（消除上下两行双层灰槽套娃），支持二次点击已选宿主返回「全部」 */}
        <div
          ref={sourceScrollRef}
          onScroll={updateSourceOverflow}
          style={
            sourceMaskImage
              ? { maskImage: sourceMaskImage, WebkitMaskImage: sourceMaskImage }
              : undefined
          }
          className="min-w-0 flex-1 overflow-x-auto"
        >
          <StudioSegmented<string>
            size="sm"
            variant="ghost"
            value={state.activeSourceTab ?? 'ALL'}
            onChange={(tabKey) => {
              const currentKey = state.activeSourceTab ?? 'ALL';
              const nextKey = tabKey === currentKey && tabKey !== 'ALL' ? 'ALL' : tabKey;
              onSourceTabChange(nextKey === 'ALL' ? null : (nextKey as SessionSourceType));
            }}
            options={visibleSourceTabs.map(({ source, count }) => ({
              value: source ?? 'ALL',
              label: source === null ? t('commonAll') : getSourceDisplayName(source),
              count,
            }))}
          />
        </div>
      </div>

      {/* 展开/折叠全部：仅在目录分组模式呈现于第二行右侧，避免上行切换时 36px 横向跳动 */}
      {isGrouped && state.groups.length > 0 && (
        <button
          type="button"
          onClick={onToggleAllGroups}
          aria-label={
            allExpanded
              ? t('sessionsCollapseAll')
              : t('sessionsExpandAll')
          }
          className={`flex h-7 shrink-0 items-center gap-1 rounded-lg border px-2 text-[11.5px] font-medium transition-colors cursor-pointer ${surfaceControlBg} ${surfaceControlBorder} text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-accent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_5%,var(--md-sys-color-surface-container-high))]`}
        >
          {allExpanded ? <ChevronUp size={13} /> : <ChevronDown size={13} />}
          <span className="hidden @[600px]:inline">
            {allExpanded
              ? t('sessionsCollapseAll')
              : t('sessionsExpandAll')}
          </span>
        </button>
      )}
    </div>
  );
}
