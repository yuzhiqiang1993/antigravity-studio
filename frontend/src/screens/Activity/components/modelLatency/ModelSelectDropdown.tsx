import { formatMessage } from '../../../../i18n/lookup.ts';
import React, { useMemo, useRef, useState } from 'react';
import { Check, Filter, Search, X } from 'lucide-react';
import { useTranslation } from '../../../../i18n';
import { StudioChipTrigger, StudioDropdownMenu } from '../../../../components/ui/StudioMenu';
import { fillTemplate } from '../../../../i18n/interpolate';
import type { ModelLatencyStat } from '../../../../domain/model/latencyStats';
import { modelDisplayName, modelLatencySearchText } from './latencyDialogHelpers';

interface ModelSelectDropdownProps {
  open: boolean;
  onOpenChange: (next: boolean) => void;
  allStats: ModelLatencyStat[];
  selectedCount: number;
  isFiltered: boolean;
  excludedModels: Set<string>;
  hoveredModelId: string | null;
  setHoveredModelId: (modelId: string | null) => void;
  toggleModel: (modelId: string) => void;
  onSelectAll: () => void;
  onClearAll: () => void;
  visibleEmpty: boolean;
}

const ModelSelectOptionRow = React.memo(function ModelSelectOptionRow({
  stat,
  selected,
  highlighted,
  setHoveredModelId,
  toggleModel,
}: {
  stat: ModelLatencyStat;
  selected: boolean;
  highlighted: boolean;
  setHoveredModelId: ModelSelectDropdownProps['setHoveredModelId'];
  toggleModel: ModelSelectDropdownProps['toggleModel'];
}) {
  const label = modelDisplayName(stat);
  return (
    <button
      type="button"
      role="menuitemcheckbox"
      aria-checked={selected}
      onMouseEnter={() => setHoveredModelId(stat.modelId)}
      onMouseLeave={() => setHoveredModelId(null)}
      onClick={() => toggleModel(stat.modelId)}
      className="flex w-full cursor-pointer items-center justify-between gap-2 rounded-lg px-2 py-1.5 text-left text-xs transition-colors"
      style={{
        backgroundColor: highlighted
          ? 'color-mix(in srgb, var(--md-sys-color-primary) 12%, transparent)'
          : selected
            ? 'color-mix(in srgb, var(--md-sys-color-primary) 6%, transparent)'
            : 'transparent',
        color: selected ? 'var(--studio-text-primary)' : 'var(--studio-text-muted)',
        fontWeight: selected ? 600 : 500,
      }}
    >
      <span className="flex min-w-0 flex-1 items-center gap-2">
        <span
          aria-hidden="true"
          className="flex h-3.5 w-3.5 shrink-0 items-center justify-center rounded-[4px]"
          style={{
            backgroundColor: selected ? 'var(--md-sys-color-primary)' : 'transparent',
            border: selected
              ? '1px solid var(--md-sys-color-primary)'
              : '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 95%, transparent)',
          }}
        >
          {selected && <Check size={9.5} strokeWidth={3.2} color="var(--color-white)" />}
        </span>
        <span className="truncate" title={label}>
          {label}
        </span>
      </span>
      <span className="shrink-0 font-mono text-[11px] tabular-nums" style={{ color: 'var(--studio-text-muted)' }}>
        {stat.completedCount}
      </span>
    </button>
  );
});

function ModelSelectMenuHeader({
  showSearch,
  inputRef,
  innerQuery,
  setInnerQuery,
  triggerLabel,
  isFiltered,
  visibleEmpty,
  onSelectAll,
  onClearAll,
}: {
  showSearch: boolean;
  inputRef: React.RefObject<HTMLInputElement | null>;
  innerQuery: string;
  setInnerQuery: (val: string) => void;
  triggerLabel: string;
  isFiltered: boolean;
  visibleEmpty: boolean;
  onSelectAll: () => void;
  onClearAll: () => void;
}) {
  const { s } = useTranslation();
  return (
    <div
      className="shrink-0 space-y-1.5 border-b p-2"
      style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)' }}
    >
      {showSearch && (
        <div
          className="flex items-center gap-1.5 rounded-lg border px-2 py-1"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-container) 85%, transparent)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)',
          }}
        >
          <Search size={12} style={{ color: 'var(--studio-text-muted)' }} />
          <input
            ref={inputRef}
            type="text"
            value={innerQuery}
            onChange={(e) => setInnerQuery(e.target.value)}
            placeholder={s.activityModelLatencyFilterSearch}
            className="min-w-0 flex-1 bg-transparent text-xs outline-none placeholder:text-[var(--studio-text-muted)]"
          />
        </div>
      )}
      <div className="flex items-center justify-between px-1 text-[11px]">
        <span style={{ color: 'var(--studio-text-muted)' }}>{triggerLabel}</span>
        <div className="flex items-center gap-2.5">
          <button
            type="button"
            disabled={!isFiltered}
            onClick={onSelectAll}
            className="cursor-pointer font-semibold disabled:cursor-not-allowed disabled:opacity-40"
            style={{ color: 'var(--studio-text-accent)' }}
          >
            {s.activityModelLatencyFilterSelectAll}
          </button>
          <button
            type="button"
            disabled={visibleEmpty}
            onClick={onClearAll}
            className="cursor-pointer font-medium disabled:cursor-not-allowed disabled:opacity-40"
            style={{ color: 'var(--studio-text-tertiary)' }}
          >
            {s.activityModelLatencyFilterClear}
          </button>
        </div>
      </div>
    </div>
  );
}

function ModelFilterTrigger({ isFiltered, triggerLabel, open, onOpenChange, onSelectAll }:
  Pick<ModelSelectDropdownProps, 'isFiltered' | 'open' | 'onOpenChange' | 'onSelectAll'> & { triggerLabel: string }
) {
  const { s } = useTranslation();
  return (
    <StudioChipTrigger height={30} active={isFiltered} onClick={() => onOpenChange(!open)}>
      <Filter size={12} className="shrink-0 opacity-75" />
      <span className="truncate">{triggerLabel}</span>
      {isFiltered && (
        <span
          role="button"
          tabIndex={0}
          aria-label={s.activityModelLatencyFilterSelectAll}
          onClick={(e) => {
            e.stopPropagation();
            onSelectAll();
          }}
          onKeyDown={(e) => {
            if (e.key === 'Enter' || e.key === ' ') {
              e.preventDefault();
              e.stopPropagation();
              onSelectAll();
            }
          }}
          className="flex h-4 w-4 shrink-0 items-center justify-center rounded-full opacity-75 hover:bg-black/10 hover:opacity-100 dark:hover:bg-white/15"
        >
          <X size={11} strokeWidth={2.5} />
        </span>
      )}
    </StudioChipTrigger>
  );
}

export function ModelSelectDropdown({
  open,
  onOpenChange,
  allStats,
  selectedCount,
  isFiltered,
  excludedModels,
  hoveredModelId,
  setHoveredModelId,
  toggleModel,
  onSelectAll,
  onClearAll,
  visibleEmpty,
}: ModelSelectDropdownProps) {
  const { s } = useTranslation();
  const [innerQuery, setInnerQuery] = useState('');
  const inputRef = useRef<HTMLInputElement | null>(null);

  const filtered = useMemo(() => {
    const q = innerQuery.trim().toLowerCase();
    if (!q) return allStats;
    return allStats.filter((stat) => modelLatencySearchText(stat).includes(q));
  }, [allStats, innerQuery]);

  const triggerLabel = isFiltered
    ? fillTemplate(s.activityModelLatencyFilterSelectedModels, { selected: selectedCount, total: allStats.length })
    : formatMessage(s, 'activityModelLatencyFilterAllModels', { count: allStats.length });

  return (
    <div className="relative">
      <ModelFilterTrigger
        triggerLabel={triggerLabel}
        isFiltered={isFiltered}
        open={open}
        onOpenChange={onOpenChange}
        onSelectAll={onSelectAll}
      />

      <StudioDropdownMenu
        open={open}
        onClose={() => {
          onOpenChange(false);
          setInnerQuery('');
        }}
        align="left"
        minWidth={280}
        maxHeight={340}
        className="!overflow-hidden !py-0"
      >
        <ModelSelectMenuHeader
          showSearch={allStats.length >= 6}
          inputRef={inputRef}
          innerQuery={innerQuery}
          setInnerQuery={setInnerQuery}
          triggerLabel={triggerLabel}
          isFiltered={isFiltered}
          visibleEmpty={visibleEmpty}
          onSelectAll={onSelectAll}
          onClearAll={onClearAll}
        />

        <div className="max-h-[240px] space-y-0.5 overflow-y-auto p-1.5">
          {filtered.length === 0 ? (
            <div className="py-4 text-center text-xs" style={{ color: 'var(--studio-text-muted)' }}>
              {s.activityModelLatencyFilterNoMatch}
            </div>
          ) : (
            filtered.map((stat) => (
              <ModelSelectOptionRow
                key={stat.modelId}
                stat={stat}
                selected={!excludedModels.has(stat.modelId)}
                highlighted={hoveredModelId === stat.modelId}
                setHoveredModelId={setHoveredModelId}
                toggleModel={toggleModel}
              />
            ))
          )}
        </div>
      </StudioDropdownMenu>
    </div>
  );
}
