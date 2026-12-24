import { ArrowUpCircle, Bookmark, ChevronLeft, ChevronRight, Flame, Ghost, PackagePlus, Sparkles, ThumbsUp, X } from 'lucide-react';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioIconButton } from '../../../components/ui/StudioIconButton';
import { StudioSegmented, type StudioSegmentedOption } from '../../../components/ui/StudioSegmented';
import type { ThemeFilters, ThemeView, themePage } from '../../../domain/theme/gallery';
import { useTranslation } from '../../../i18n';

interface ThemePagerProps {
  range: ReturnType<typeof themePage>;
  onPage: (page: number) => void;
}

export function ThemePager({ range, onPage }: ThemePagerProps) {
  const { s } = useTranslation();
  const { page, pages } = range;
  if (pages <= 1) return null;
  return (
    <nav aria-label={s.hostThemePage} className="flex shrink-0 items-center gap-1 text-xs tabular-nums">
      <StudioIconButton size="xs" icon={<ChevronLeft size={15} />} tooltip={s.hostThemePrevPage}
        disabled={page === 1} onClick={() => onPage(page - 1)} />
      <select
        aria-label={s.hostThemePage}
        value={page}
        onChange={(e) => onPage(Number(e.target.value))}
        className="h-7 cursor-pointer rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] px-1.5 text-[var(--studio-text-primary)] focus-visible:border-[var(--md-sys-color-primary)]"
      >
        {Array.from({ length: pages }, (_, i) => <option key={i} value={i + 1}>{i + 1} / {pages}</option>)}
      </select>
      <StudioIconButton size="xs" icon={<ChevronRight size={15} />} tooltip={s.hostThemeNextPage}
        disabled={page === pages} onClick={() => onPage(page + 1)} />
    </nav>
  );
}

interface ThemeGalleryToolsProps extends ThemePagerProps {
  view: ThemeView;
  filters: ThemeFilters;
  hasFilter: boolean;
  hasReactions: boolean;
  hasPets: boolean;
  batchMode: boolean;
  onChange: (patch: Partial<ThemeFilters>) => void;
  onReset: () => void;
}

export function ThemeGalleryTools({
  view, filters, hasFilter, hasReactions, hasPets, batchMode, onChange, onReset, range, onPage,
}: ThemeGalleryToolsProps) {
  const { s, t } = useTranslation();
  const discover = view === 'discover';
  const sorts: StudioSegmentedOption<ThemeFilters['sort']>[] = discover
    ? [
        { value: 'popular', label: s.hostThemeSortPopular, icon: <Flame size={12} /> },
        { value: 'newest', label: s.hostThemeSortNewest, icon: <Sparkles size={12} /> },
      ]
    : [
        { value: 'default', label: s.hostThemeSortDefault },
        { value: 'name', label: s.hostThemeSortName },
      ];
  if (discover && hasReactions) sorts.push(
    { value: 'likes', label: s.hostThemeSortLikes, icon: <ThumbsUp size={12} /> },
    { value: 'favorites', label: s.hostThemeSortFavorites, icon: <Bookmark size={12} /> },
  );
  if (batchMode && range.pages === 1) return null;
  return (
    <div className="flex flex-wrap items-center gap-x-2 gap-y-1.5 text-[var(--studio-text-secondary)]">
      {!batchMode && (
        <>
          <StudioButton size="xs" variant={filters.saved ? 'tonal' : 'text'}
            aria-pressed={filters.saved} icon={<Bookmark size={13} fill={filters.saved ? 'currentColor' : 'none'} />}
            onClick={() => onChange({ saved: !filters.saved })}>
            {s.hostThemeSaved}
          </StudioButton>
          <StudioButton size="xs" variant={filters.liked ? 'tonal' : 'text'}
            aria-pressed={filters.liked} icon={<ThumbsUp size={13} fill={filters.liked ? 'currentColor' : 'none'} />}
            onClick={() => onChange({ liked: !filters.liked })}>
            {s.hostThemeLiked}
          </StudioButton>
          {view !== 'local' && (
            <StudioButton size="xs" variant={filters.status === 'updates' ? 'tonal' : 'text'}
              aria-pressed={filters.status === 'updates'} icon={<ArrowUpCircle size={13} />}
              onClick={() => onChange({ status: filters.status === 'updates' ? 'all' : 'updates' })}>
              {s.hostThemeUpdateBadge}
            </StudioButton>
          )}
          {discover && hasPets && (
            <StudioButton size="xs" variant={filters.petOnly ? 'tonal' : 'text'}
              aria-pressed={filters.petOnly} icon={<Ghost size={13} />}
              onClick={() => onChange({ petOnly: !filters.petOnly })}>
              {s.hostThemeFilterPet}
            </StudioButton>
          )}
          {discover && (
            <StudioButton size="xs" variant={filters.status === 'uninstalled' ? 'tonal' : 'text'}
              aria-pressed={filters.status === 'uninstalled'} icon={<PackagePlus size={13} />}
              onClick={() => onChange({ status: filters.status === 'uninstalled' ? 'all' : 'uninstalled' })}>
              {s.hostThemeUninstalled}
            </StudioButton>
          )}
          {filters.author && (
            <StudioButton size="xs" variant="tonal" icon={<X size={12} />} onClick={() => onChange({ author: null })}>
              <span className="max-w-36 truncate">{filters.author}</span>
            </StudioButton>
          )}
          {hasFilter && (
            <StudioButton size="xs" variant="text" onClick={onReset}>{s.hostThemeClearFilterBtn}</StudioButton>
          )}
        </>
      )}
      <div className="ml-auto flex flex-wrap items-center justify-end gap-2">
        {(hasFilter || range.pages > 1) && (
          <span role="status" className="text-xs tabular-nums">{t('hostThemeResultCount', { count: range.total })}</span>
        )}
        {!batchMode && (
          <div className="max-w-full overflow-x-auto">
            <StudioSegmented size="xs" aria-label={s.hostThemeSort} value={filters.sort} options={sorts}
              onChange={(sort) => onChange({ sort })} />
          </div>
        )}
        <ThemePager range={range} onPage={onPage} />
      </div>
    </div>
  );
}
