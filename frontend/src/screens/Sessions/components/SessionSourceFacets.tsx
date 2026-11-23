import { surfaceControlBg, surfaceControlBorder } from './sessionHeaderStyles';
import { useState, useMemo, useRef, useEffect, useCallback } from 'react';
import { ChevronUp, ChevronDown, Laptop } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { getSourceDisplayName, type SessionSourceType, type SessionUiState, type SourceCounts } from '../types';
import { computeSourceCounts, filterSessionsWithoutSource } from '../filterAndSorter';
import { StudioSegmented } from '../../../components/StudioSegmented';

/** 来源 Tab 的完整顺序。 */
const SOURCE_TABS: Array<SessionSourceType | null> = [
  null,
  'STANDALONE_APP',
  'IDE',
  'CLI',
  'VSCODE',
  'INTELLIJ_IDEA',
  'ANDROID_STUDIO',
  'XCODE',
  'JETBRAINS',
  'ZED',
];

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
  switch (source) {
    case null:
      return total;
    case 'STANDALONE_APP':
      return counts.appCount;
    case 'IDE':
      return counts.ideCount;
    case 'CLI':
      return counts.cliCount;
    case 'VSCODE':
      return counts.vscodeCount;
    case 'INTELLIJ_IDEA':
      return counts.intellijCount;
    case 'ANDROID_STUDIO':
      return counts.androidStudioCount;
    case 'XCODE':
      return counts.xcodeCount;
    case 'JETBRAINS':
      return counts.jetbrainsCount;
    case 'ZED':
      return counts.zedCount;
    default:
      return 0;
  }
}

export function SessionSourceFacets({
  state,
  onSourceTabChange,
  isGrouped,
  onToggleAllGroups,
}: SessionSourceFacetsProps) {
  const { t } = useTranslation();
  const { sourceScrollRef, updateSourceOverflow, sourceMaskImage } = useSourceOverflow(state);

  // 搜索词、选定工程或清理规则激活时，来源胶囊计数联动反映当前筛选范围；可见项仍锚定全量已存在宿主防止打字闪跳
  const hasFacetFilter =
    state.currentFilter.query.trim() !== '' ||
    state.currentFilter.selectedWorkspace !== null ||
    state.currentFilter.cleanupRule.isCustomActive;

  const scopedFacetCounts = useMemo(() => {
    if (!hasFacetFilter) {
      return { counts: state, total: state.sessions.length };
    }
    const scoped = filterSessionsWithoutSource(state.sessions, state.currentFilter);
    return { counts: computeSourceCounts(scoped), total: scoped.length };
  }, [hasFacetFilter, state]);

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
        count: readCountFromBucket(scopedFacetCounts.counts, scopedFacetCounts.total, source),
      })),
    [scopedFacetCounts, state]
  );

  return (
    <div className="flex items-center justify-between gap-2.5 px-4 py-1.5 min-w-0">
      <div className="flex items-center gap-2 min-w-0 flex-1">
        {/* 左侧来源维度轻量标识：窄窗下收起释放空间避免选项卡截断 */}
        <span className="hidden @[640px]:inline-flex items-center gap-1.5 px-0.5 text-[11.5px] font-semibold text-[var(--studio-text-muted)] shrink-0">
          <Laptop size={13} className="text-[var(--studio-icon-muted)]" />
          <span>{t('sessionsDimensionSource' as never) || '来源'}</span>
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
              label: getSourceDisplayName(source),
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
              ? t('sessionsCollapseAll' as never) || '全部折叠'
              : t('sessionsExpandAll' as never) || '全部展开'
          }
          className={`flex h-7 shrink-0 items-center gap-1 rounded-lg border px-2 text-[11.5px] font-medium transition-colors cursor-pointer ${surfaceControlBg} ${surfaceControlBorder} text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-accent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_5%,var(--md-sys-color-surface-container-high))]`}
        >
          {allExpanded ? <ChevronUp size={13} /> : <ChevronDown size={13} />}
          <span className="hidden @[600px]:inline">
            {allExpanded
              ? t('sessionsCollapseAll' as never) || '全部折叠'
              : t('sessionsExpandAll' as never) || '全部展开'}
          </span>
        </button>
      )}
    </div>
  );
}
