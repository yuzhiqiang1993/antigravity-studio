import { formatMessage } from '../../../i18n/lookup.ts';
import React from 'react';
import { Search, X } from 'lucide-react';
import { clsx } from 'clsx';
import type { I18nDictionary } from '../../../i18n';
import { StudioCheckbox } from '../../../components/ui/StudioCheckbox';

interface SidebarTabItemProps {
  active: boolean;
  onClick: () => void;
  icon: React.ReactNode;
  label: string;
  count: number;
}

export const SidebarTabItem: React.FC<SidebarTabItemProps> = ({ active, onClick, icon, label, count }) => (
  <button
    type="button"
    onClick={onClick}
    className={clsx(
      'w-full flex items-center justify-between p-2.5 rounded-lg text-xs font-medium transition-all cursor-pointer text-left',
      active
        ? 'bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)] font-semibold shadow-2xs'
        : 'text-[var(--studio-text-secondary)] hover:bg-black/5 dark:hover:bg-white/5 hover:text-[var(--studio-text-primary)]'
    )}
  >
    <div className="flex items-center gap-2 min-w-0">
      <span className={clsx(active ? 'text-[var(--md-sys-color-on-primary-container)]' : 'text-[var(--studio-text-muted)]')}>
        {icon}
      </span>
      <span className="truncate">{label}</span>
    </div>
    {count > 0 && (
      <span
        className={clsx(
          'size-4.5 rounded-full text-[10px] font-bold flex items-center justify-center shrink-0 tabular-nums',
          active
            ? 'bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)]'
            : 'bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)]'
        )}
      >
        {count}
      </span>
    )}
  </button>
);

interface CategoryHeaderProps {
  s: I18nDictionary;
  title: string;
  subtitle: string;
  search: string;
  onSearchChange: (val: string) => void;
  searchPlaceholder: string;
  selectedCount: number;
  totalCount: number;
  onSelectAll: () => void;
  onClear: () => void;
}

export const CategoryHeader: React.FC<CategoryHeaderProps> = ({
  s,
  title,
  subtitle,
  search,
  onSearchChange,
  searchPlaceholder,
  selectedCount,
  totalCount,
  onSelectAll,
  onClear,
}) => (
  <div className="space-y-2 pb-2.5 border-b border-[var(--md-sys-color-outline-variant)]/30 mb-2">
    <div className="flex items-center justify-between">
      <div>
        <h4 className="text-xs font-bold text-[var(--studio-text-primary)] leading-tight">{title}</h4>
        <p className="text-[11px] text-[var(--studio-text-muted)] mt-0.5">{subtitle}</p>
      </div>
      <div className="flex items-center gap-2">
        {totalCount > 0 && (
          <button
            type="button"
            onClick={onSelectAll}
            className="text-[11px] text-[var(--studio-text-accent)] hover:underline cursor-pointer font-medium"
          >
            {s.activityModelLatencyFilterSelectAll}
          </button>
        )}
        {selectedCount > 0 && (
          <button
            type="button"
            onClick={onClear}
            className="text-[11px] text-[var(--studio-status-destructive)] hover:underline cursor-pointer font-medium"
          >
            {formatMessage(s, 'activityFilterClearCategory', { count: selectedCount })}
          </button>
        )}
      </div>
    </div>

    <div className="relative flex items-center">
      <Search size={13} className="absolute left-2.5 text-[var(--studio-text-muted)] pointer-events-none" />
      <input
        type="text"
        value={search}
        onChange={(e) => onSearchChange(e.target.value)}
        placeholder={searchPlaceholder}
        className="h-7 w-full rounded-lg border border-[var(--md-sys-color-outline-variant)]/50 bg-[var(--md-sys-color-surface-container-highest)]/30 pl-8 pr-7 text-xs text-[var(--studio-text-primary)] placeholder-[var(--studio-text-muted)] focus:border-[var(--md-sys-color-primary)] focus:bg-[var(--md-sys-color-surface)] focus:outline-none transition-colors"
      />
      {search.trim().length > 0 && (
        <button
          type="button"
          onClick={() => onSearchChange('')}
          className="absolute right-2 text-[var(--studio-text-muted)] hover:text-[var(--studio-text-primary)] cursor-pointer"
        >
          <X size={12} />
        </button>
      )}
    </div>
  </div>
);

interface FacetItemRowProps {
  checked: boolean;
  onToggle: () => void;
  icon?: React.ReactNode;
  title: string;
  subtitle?: string;
  count: number;
}

export const FacetItemRow: React.FC<FacetItemRowProps> = ({ checked, onToggle, icon, title, subtitle, count }) => (
  <div
    onClick={onToggle}
    className={clsx(
      'group flex items-center justify-between p-2 rounded-lg cursor-pointer select-none transition-all border',
      checked
        ? 'bg-[var(--md-sys-color-primary-container)]/30 border-[var(--md-sys-color-primary)]/40 text-[var(--studio-text-primary)] shadow-2xs'
        : 'bg-[var(--md-sys-color-surface-container-lowest)]/40 hover:bg-black/5 dark:hover:bg-white/5 border-transparent text-[var(--studio-text-secondary)]'
    )}
  >
    <div className="flex items-center gap-2.5 min-w-0 flex-1 pr-2">
      <StudioCheckbox checked={checked} onChange={onToggle} size={15} />
      {icon && <div className="shrink-0 flex items-center">{icon}</div>}
      <div className="flex flex-col min-w-0">
        <span
          className={clsx(
            'text-xs truncate font-medium',
            checked ? 'text-[var(--studio-text-primary)] font-semibold' : 'group-hover:text-[var(--studio-text-primary)]'
          )}
          title={title}
        >
          {title}
        </span>
        {subtitle && (
          <span className="text-[10.5px] text-[var(--studio-text-muted)] truncate font-mono">
            {subtitle}
          </span>
        )}
      </div>
    </div>

    <span
      className={clsx(
        'shrink-0 rounded px-1.5 py-0.5 font-mono text-[10px] tabular-nums transition-colors',
        checked
          ? 'bg-[var(--md-sys-color-primary)] text-white font-bold'
          : 'bg-[var(--md-sys-color-surface-container-highest)]/60 text-[var(--studio-text-muted)] group-hover:text-[var(--studio-text-primary)]'
      )}
    >
      {count.toLocaleString()}
    </span>
  </div>
);

export const EmptyFacetHint: React.FC<{ message: string }> = ({ message }) => (
  <div className="py-8 flex flex-col items-center justify-center text-xs text-[var(--studio-text-muted)] gap-1">
    <span>{message}</span>
  </div>
);
