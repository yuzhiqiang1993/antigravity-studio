import { useState, type Dispatch, type SetStateAction } from 'react';
import {
  Search, Plus,
  ChevronDown,
  Info,
  X,
} from 'lucide-react';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import {
  StudioDropdownMenu,
  StudioDropdownMenuItem,
  StudioMenuDivider,
} from '../../../components/ui/StudioMenu';
import type { I18nDictionary } from '../../../i18n';
import { fillTemplate } from '../../../i18n/interpolate';
import { INPUT_TOKEN_LIMIT_OPTIONS, OUTPUT_TOKEN_LIMIT_OPTIONS } from '../../../domain/model/providerUtils';
import type { CatalogModelConfig, ModelSelectionFilter } from '../../../domain/model/types';

interface SelectionToolbarProps {
  fetchedModelConfigs: CatalogModelConfig[];
  selectedModelIds: string[];
  onSelectedModelIdsChange: (ids: string[]) => void;
  isSingleModelMode: boolean;
  onBatchUpdateModelConfigs: (configs: CatalogModelConfig[]) => void;
}

interface SelectionToolbarFilter {
  s: I18nDictionary;
  query: string;
  setQuery: Dispatch<SetStateAction<string>>;
  filterTab: ModelSelectionFilter;
  setFilterTab: Dispatch<SetStateAction<ModelSelectionFilter>>;
  selectedSet: Set<string>;
  incompleteModels: CatalogModelConfig[];
  visibleIds: string[];
  isAllVisibleSelected: boolean;
  filterTabs: { filter: ModelSelectionFilter; label: string; isWarning?: boolean }[];
}

interface SelectionManualAddState {
  setShowAddDialog: Dispatch<SetStateAction<boolean>>;
  setAddDialogInitialId: Dispatch<SetStateAction<string>>;
}

interface SelectionProbesState {
  batchTest: { running: boolean; done: number; total: number };
  handleBatchTest: () => void | Promise<void>;
}

export function useSelectionTokenLimits(
  props: SelectionToolbarProps,
  filter: SelectionToolbarFilter,
) {
  const { fetchedModelConfigs, onBatchUpdateModelConfigs } = props;
  const { selectedSet } = filter;

  const [batchContextOpen, setBatchContextOpen] = useState(false);
  const [batchOutputOpen, setBatchOutputOpen] = useState(false);
  const [customBatchTarget, setCustomBatchTarget] = useState<'context' | 'output' | null>(null);
  const [customBatchValue, setCustomBatchValue] = useState('');
  const applyBatchTokenLimits = (inputLimit?: number | null, outputLimit?: number | null) => {
    const updated = fetchedModelConfigs.map((model) => {
      if (!selectedSet.has(model.id)) return model;
      return {
        ...model,
        inputTokenLimit: inputLimit ?? model.inputTokenLimit,
        inputTokenLimitSource: inputLimit != null ? ('configured' as const) : model.inputTokenLimitSource,
        outputTokenLimit: outputLimit ?? model.outputTokenLimit,
        outputTokenLimitSource: outputLimit != null ? ('configured' as const) : model.outputTokenLimitSource,
      };
    });
    onBatchUpdateModelConfigs(updated);
  };

  return {
    batchContextOpen, setBatchContextOpen, batchOutputOpen, setBatchOutputOpen,
    customBatchTarget, setCustomBatchTarget, customBatchValue, setCustomBatchValue,
    applyBatchTokenLimits,
  };
}

export function renderSelectionToolbar(
  props: SelectionToolbarProps,
  filter: SelectionToolbarFilter,
  manual: SelectionManualAddState,
) {
  const { selectedModelIds, onSelectedModelIdsChange } = props;
  const {
    s, query, setQuery, filterTab, setFilterTab, visibleIds, isAllVisibleSelected, filterTabs,
  } = filter;
  const { setShowAddDialog, setAddDialogInitialId } = manual;

  return (
    <div className="flex w-full flex-wrap items-center justify-between gap-3">
      <div className="flex flex-wrap items-center gap-2.5">
        <div
          className="flex h-8 w-[220px] items-center gap-1.5 rounded-lg border px-2.5"
          style={{
            backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
            borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
          }}
        >
          <Search size={14} className="shrink-0" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }} />
          <input
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder={s.providerSearchModelsPlaceholder}
            className="min-w-0 flex-1 bg-transparent text-[12px] outline-none"
            style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
          />
          {query.length > 0 && (
            <button
              type="button"
              onClick={() => setQuery('')}
              title={s.commonClear}
              aria-label={s.commonClear}
              className="flex h-4 w-4 shrink-0 cursor-pointer items-center justify-center rounded-full text-[var(--studio-icon-muted)] transition-colors hover:bg-black/5 hover:text-[var(--studio-text-primary)] dark:hover:bg-white/10"
            >
              <X size={12} />
            </button>
          )}
        </div>

        <StudioSegmented<ModelSelectionFilter>
          size="xs"
          value={filterTab}
          onChange={setFilterTab}
          options={filterTabs.map((tab) => ({
            value: tab.filter,
            label: tab.label,
            activeColor: tab.isWarning
              ? 'var(--studio-text-warning, #78350F)'
              : undefined,
          }))}
        />
      </div>

      <div className="flex items-center gap-2">
        <button
          type="button"
          onClick={() =>
            onSelectedModelIdsChange(
              isAllVisibleSelected
                ? selectedModelIds.filter((id) => !visibleIds.includes(id))
                : Array.from(new Set([...selectedModelIds, ...visibleIds])),
            )
          }
          className="h-[30px] cursor-pointer rounded-lg border px-2.5 text-[12px] transition-colors hover:bg-black/5 dark:hover:bg-white/10"
          style={{
            borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
            color: 'var(--md-sys-color-on-surface, #0F172A)',
          }}
        >
          {isAllVisibleSelected ? s.providerUnselectAll : fillTemplate(s.providerSelectAll, { count: visibleIds.length })}
        </button>

        <button
          type="button"
          onClick={() => {
            setAddDialogInitialId('');
            setShowAddDialog(true);
          }}
          className="inline-flex h-[30px] cursor-pointer items-center gap-1 rounded-lg px-2.5 text-[12px] font-semibold transition-all hover:brightness-[1.05] active:scale-[0.98]"
          style={{
            backgroundColor: 'var(--md-sys-color-primary, #0284C7)',
            color: 'var(--md-sys-color-on-primary, #FFFFFF)',
          }}
        >
          <Plus size={14} />
          <span>{s.providerAddNewModel}</span>
        </button>
      </div>
    </div>
  );
}

export function renderSelectionWarnings(
  props: SelectionToolbarProps,
  filter: SelectionToolbarFilter,
) {
  const { fetchedModelConfigs, selectedModelIds, isSingleModelMode } = props;
  const { s, setFilterTab, incompleteModels } = filter;

  return (
    <>
      {/* 大量模型未预选时给出轻量提示 */}
      {!isSingleModelMode && fetchedModelConfigs.length > 8 && selectedModelIds.length === 0 && (
        <div
          className="flex w-full items-center gap-2 rounded-lg border px-3 py-1.5"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 8%, transparent)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 25%, transparent)',
          }}
        >
          <Info size={15} className="shrink-0" style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />
          <span className="text-[12px]" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
            {fillTemplate(s.providerModelSelectionHint, { total: fetchedModelConfigs.length })}
          </span>
        </div>
      )}

      {/* 待完善告警条 */}
      {!isSingleModelMode && incompleteModels.length > 0 && (
        <div
          className="flex w-full items-center justify-between gap-3 rounded-lg border px-3 py-2"
          style={{
            backgroundColor: 'var(--studio-badge-warning-bg, #FBF0D9)',
            borderColor: 'var(--studio-badge-warning-border)',
          }}
        >
          <div className="flex min-w-0 flex-1 items-center gap-2">
            <Info size={16} className="shrink-0" style={{ color: 'var(--studio-badge-warning-dot, #92400E)' }} />
            <span className="text-[12px]" style={{ color: 'var(--studio-badge-warning-fg, #78350F)' }}>
              {fillTemplate(s.providerIncompleteWarningMessage, { count: incompleteModels.length })}
            </span>
          </div>
          <button
            type="button"
            onClick={() => setFilterTab('INCOMPLETE')}
            className="h-[26px] shrink-0 cursor-pointer rounded px-2 text-[12px] font-bold transition-colors hover:bg-black/5 dark:hover:bg-white/10"
            style={{ color: 'var(--studio-badge-warning-fg, #78350F)' }}
          >
            {fillTemplate(s.providerFilterIncomplete, { count: incompleteModels.length })}
          </button>
        </div>
      )}
    </>
  );
}

function renderOutputLimitMenu(
  filter: SelectionToolbarFilter,
  limits: ReturnType<typeof useSelectionTokenLimits>,
) {
  const { s } = filter;
  const {
    batchOutputOpen, setBatchOutputOpen, setCustomBatchTarget, setCustomBatchValue,
    applyBatchTokenLimits,
  } = limits;

  return (
    <div className="relative">
      <button
        type="button"
        onClick={() => setBatchOutputOpen((open) => !open)}
        className="inline-flex h-7 cursor-pointer items-center gap-1 rounded-md border px-2.5 text-[12px] font-medium transition-colors hover:bg-black/5 dark:hover:bg-white/10"
        style={{
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 80%, transparent)',
          color: 'var(--studio-text-accent, #075985)',
        }}
      >
        <span>{s.providerBatchSetOutput}</span>
        <ChevronDown size={14} />
      </button>

      <StudioDropdownMenu
        open={batchOutputOpen}
        onClose={() => setBatchOutputOpen(false)}
        minWidth={150}
      >
        {OUTPUT_TOKEN_LIMIT_OPTIONS.map((option) => (
          <StudioDropdownMenuItem
            key={option.limit}
            text={option.label}
            onClick={() => {
              setBatchOutputOpen(false);
              applyBatchTokenLimits(undefined, option.limit);
            }}
          />
        ))}
        <StudioMenuDivider />
        <StudioDropdownMenuItem
          text={s.providerCustomTokenOption}
          onClick={() => {
            setBatchOutputOpen(false);
            setCustomBatchTarget('output');
            setCustomBatchValue('');
          }}
        />
      </StudioDropdownMenu>
    </div>
  );
}

export function renderBatchTools(
  props: SelectionToolbarProps,
  filter: SelectionToolbarFilter,
  limits: ReturnType<typeof useSelectionTokenLimits>,
  probes: SelectionProbesState,
) {
  const { selectedModelIds } = props;
  const { s } = filter;
  const {
    batchContextOpen, setBatchContextOpen, setCustomBatchTarget, setCustomBatchValue,
    applyBatchTokenLimits,
  } = limits;
  const { batchTest, handleBatchTest } = probes;

  return (
    <div
      className="flex w-full flex-wrap items-center justify-between gap-2 rounded-lg border px-2.5 py-1.5"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 35%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 40%, transparent)',
      }}
    >
      <span className="text-[12px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
        {fillTemplate(s.providerFilterSelected, { count: selectedModelIds.length })}
      </span>

      <div className="flex items-center gap-2">
        <button
          type="button"
          onClick={handleBatchTest}
          disabled={batchTest.running}
          className="inline-flex h-7 cursor-pointer items-center gap-1 rounded-md border px-2.5 text-[12px] font-medium transition-colors hover:bg-black/5 disabled:cursor-not-allowed disabled:opacity-60 dark:hover:bg-white/10"
          style={{
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 80%, transparent)',
            color: 'var(--studio-text-accent, #075985)',
          }}
        >
          <span>
            {batchTest.running
              ? fillTemplate(s.providerTestingProgress, { done: batchTest.done, total: batchTest.total })
              : s.providerTestAll}
          </span>
        </button>

        <div className="relative">
          <button
            type="button"
            onClick={() => setBatchContextOpen((open) => !open)}
            className="inline-flex h-7 cursor-pointer items-center gap-1 rounded-md border px-2.5 text-[12px] font-medium transition-colors hover:bg-black/5 dark:hover:bg-white/10"
            style={{
              borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 80%, transparent)',
              color: 'var(--studio-text-accent, #075985)',
            }}
          >
            <span>{s.providerBatchSetContext}</span>
            <ChevronDown size={14} />
          </button>

          <StudioDropdownMenu
            open={batchContextOpen}
            onClose={() => setBatchContextOpen(false)}
            minWidth={150}
          >
            {INPUT_TOKEN_LIMIT_OPTIONS.map((option) => (
              <StudioDropdownMenuItem
                key={option.limit}
                text={option.label}
                onClick={() => {
                  setBatchContextOpen(false);
                  applyBatchTokenLimits(option.limit, undefined);
                }}
              />
            ))}
            <StudioMenuDivider />
            <StudioDropdownMenuItem
              text={s.providerCustomTokenOption}
              onClick={() => {
                setBatchContextOpen(false);
                setCustomBatchTarget('context');
                setCustomBatchValue('');
              }}
            />
          </StudioDropdownMenu>
        </div>

        {renderOutputLimitMenu(filter, limits)}
      </div>
    </div>
  );
}
