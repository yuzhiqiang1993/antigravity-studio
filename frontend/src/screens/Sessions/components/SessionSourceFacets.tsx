import { surfaceControlBg, surfaceControlBorder } from './sessionHeaderStyles';
import { useState, useMemo, useRef, useEffect, useCallback } from 'react';
import { ChevronUp, ChevronDown, Laptop } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { getSourceDisplayName, type SessionSourceType, type SessionUiState } from '../types';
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

export function SessionSourceFacets({
  state,
  onSourceTabChange,
  isGrouped,
  onToggleAllGroups,
}: SessionSourceFacetsProps) {
  const { t } = useTranslation();
  const { sourceScrollRef, updateSourceOverflow, sourceMaskImage } = useSourceOverflow(state);

  const sourceCountOf = useMemo(
    () => (source: SessionSourceType | null): number => {
      switch (source) {
        case null:
          return state.sessions.length;
        case 'STANDALONE_APP':
          return state.appCount;
        case 'IDE':
          return state.ideCount;
        case 'CLI':
          return state.cliCount;
        case 'VSCODE':
          return state.vscodeCount;
        case 'INTELLIJ_IDEA':
          return state.intellijCount;
        case 'ANDROID_STUDIO':
          return state.androidStudioCount;
        case 'XCODE':
          return state.xcodeCount;
        case 'JETBRAINS':
          return state.jetbrainsCount;
        case 'ZED':
          return state.zedCount;
        default:
          return 0;
      }
    },
    [state]
  );

  const allExpanded = state.groups.length > 0 && state.groups.every((g) => g.isExpanded);

  // 可见分面集合（计数为 0 的来源不占位），滑动胶囊与按钮共用同一份顺序
  const visibleSourceTabs = useMemo(
    () =>
      SOURCE_TABS.filter(
        (source) => source === null || source === state.activeSourceTab || sourceCountOf(source) > 0
      ).map((source) => ({
        source,
        count: sourceCountOf(source),
      })),
    [sourceCountOf, state.activeSourceTab]
  );

  return (
    <div className="flex items-center justify-between gap-2.5 px-4 py-2 min-w-0">
      <div className="flex items-center gap-2.5 min-w-0 flex-1">
        {/* 左侧来源维度轻量标识：窄窗下收起释放空间避免选项卡截断 */}
        <span className="hidden @[640px]:inline-flex items-center gap-1.5 px-0.5 text-[11.5px] font-semibold text-[var(--studio-text-muted)] shrink-0">
          <Laptop size={13} className="text-[var(--studio-icon-muted)]" />
          <span>{t('sessionsDimensionSource' as never) || '来源'}</span>
        </span>

        {/* 来源分面：溢出时动态显示边缘渐隐，不生硬硬切 */}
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
            value={state.activeSourceTab ?? 'ALL'}
            onChange={(tabKey) => {
              onSourceTabChange(tabKey === 'ALL' ? null : (tabKey as SessionSourceType));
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
