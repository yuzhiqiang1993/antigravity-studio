import React, { useMemo, useState } from 'react';
import {
  Search,
  SearchX,
  Plus,
  ChevronDown,
  Info,
  X,
} from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { StudioSegmented } from '../../../components/StudioSegmented';
import {
  StudioDropdownMenu,
  StudioDropdownMenuItem,
  StudioMenuDivider,
} from '../../../components/StudioMenu';
import { fillTemplate, INPUT_TOKEN_LIMIT_OPTIONS, OUTPUT_TOKEN_LIMIT_OPTIONS } from '../providerUtils';
import { createManualCatalogModel } from '../configMapper';
import type { CatalogModelConfig, ModelSelectionFilter, ProviderProtocol } from '../types';
import { CatalogModelRowCard } from './CatalogModelRowCard';
import { CustomTokenInputDialog } from './CustomTokenInputDialog';
import { ManualAddModelDialog } from './ManualAddModelDialog';

export interface ProviderModelSelectionStepProps {
  fetchedModelConfigs: CatalogModelConfig[];
  selectedModelIds: string[];
  onSelectedModelIdsChange: (ids: string[]) => void;
  isSingleModelMode: boolean;
  protocol: ProviderProtocol;
  onConfigureReasoning: (modelId: string) => void;
  onUpdateModelConfig: (config: CatalogModelConfig) => void;
  onUpdateModelTest: (modelId: string, state: Pick<CatalogModelConfig,
    'isTesting' | 'isTestSuccess' | 'testStatusText' | 'testErrorMessage' | 'testStatusCode' | 'testLatencyMs'>) => void;
  onBatchUpdateModelConfigs: (configs: CatalogModelConfig[]) => void;
  onAddNewModel: (config: CatalogModelConfig) => void;
  /** 从列表中彻底移除一个模型（并取消选中） */
  onRemoveModel: (modelId: string) => void;
  /** 手动添加弹窗的厂商预填值（来自预设/协议推断） */
  defaultVendor?: string;
  /** 单个模型连通性测试；返回错误文案表示失败，null 表示成功 */
  onTestModel: (modelId: string) => Promise<{ success: boolean; latencyMs: number; error?: string | null; statusCode?: number | null }>;
  className?: string;
}

/**
 * Provider 模型选择步骤（1:1 对齐 CMP `ProviderModelSelectionStep.kt`）。
 *
 * - 顶部：搜索框 + 4 种过滤器（全部 / 已选 / 未选 / 待完善）+ 全选 + 手动添加；
 * - 待完善告警条：选中但缺上下文或输出上限的模型数量与快捷跳转；
 * - 批量工具条：批量设置上下文 / 批量设置最大输出（含自定义数值弹窗）；
 * - 列表：每行可勾选、可测试连通性、可切换多模态 / 工具调用、可配置推理档位与 Token 上限。
 */
export const ProviderModelSelectionStep: React.FC<ProviderModelSelectionStepProps> = ({
  fetchedModelConfigs,
  selectedModelIds,
  onSelectedModelIdsChange,
  isSingleModelMode,
  protocol,
  onConfigureReasoning,
  onUpdateModelConfig,
  onUpdateModelTest,
  onBatchUpdateModelConfigs,
  onAddNewModel,
  onRemoveModel,
  defaultVendor,
  onTestModel,
  className,
}) => {
  const { s } = useTranslation();
  const [query, setQuery] = useState('');
  const [filterTab, setFilterTab] = useState<ModelSelectionFilter>('ALL');
  const [showAddDialog, setShowAddDialog] = useState(false);
  const [addDialogInitialId, setAddDialogInitialId] = useState('');
  const [batchContextOpen, setBatchContextOpen] = useState(false);
  const [batchOutputOpen, setBatchOutputOpen] = useState(false);
  const [customBatchTarget, setCustomBatchTarget] = useState<'context' | 'output' | null>(null);
  const [customBatchValue, setCustomBatchValue] = useState('');
  // 批量连通性测试进度（顺序执行，避免同时打满上游）
  const [batchTest, setBatchTest] = useState<{ running: boolean; done: number; total: number }>({
    running: false,
    done: 0,
    total: 0,
  });

  const selectedSet = useMemo(() => new Set(selectedModelIds), [selectedModelIds]);

  const runModelTest = async (modelId: string) => {
    onUpdateModelTest(modelId, {
      isTesting: true,
      testStatusText: null,
      testErrorMessage: null,
      testStatusCode: null,
      testLatencyMs: null,
    });
    const result = await onTestModel(modelId);
    onUpdateModelTest(modelId, {
      isTesting: false,
      isTestSuccess: result.success,
      testStatusText: result.success ? `${result.latencyMs}ms` : s.providerTestFailed,
      testErrorMessage: result.error ?? null,
      testStatusCode: result.statusCode ?? null,
      testLatencyMs: result.latencyMs,
    });
    return result;
  };

  const handleBatchTest = async () => {
    if (batchTest.running) return;
    const targets = fetchedModelConfigs.filter((model) => selectedSet.has(model.id));
    if (targets.length === 0) return;

    setBatchTest({ running: true, done: 0, total: targets.length });
    for (let index = 0; index < targets.length; index += 1) {
      await runModelTest(targets[index].id);
      setBatchTest((prev) => ({ ...prev, done: index + 1 }));
    }
    setBatchTest({ running: false, done: 0, total: 0 });
  };

  const incompleteModels = useMemo(
    () =>
      fetchedModelConfigs.filter(
        (model) =>
          selectedSet.has(model.id) &&
          (model.inputTokenLimit === null ||
            model.inputTokenLimit === undefined ||
            model.inputTokenLimit <= 0 ||
            model.outputTokenLimit === null ||
            model.outputTokenLimit === undefined ||
            model.outputTokenLimit <= 0),
      ),
    [fetchedModelConfigs, selectedSet],
  );

  const filteredModels = useMemo(() => {
    const lower = query.trim().toLowerCase();
    return fetchedModelConfigs.filter((model) => {
      const matchSearch =
        lower === '' || model.name.toLowerCase().includes(lower) || model.id.toLowerCase().includes(lower);
      const isSelected = selectedSet.has(model.id);
      const isIncomplete =
        isSelected &&
        (model.inputTokenLimit === null ||
          model.inputTokenLimit === undefined ||
          model.inputTokenLimit <= 0 ||
          model.outputTokenLimit === null ||
          model.outputTokenLimit === undefined ||
          model.outputTokenLimit <= 0);

      const matchFilter = (() => {
        switch (filterTab) {
          case 'SELECTED':
            return isSelected;
          case 'UNSELECTED':
            return !isSelected;
          case 'INCOMPLETE':
            return isIncomplete;
          default:
            return true;
        }
      })();

      return matchSearch && matchFilter;
    });
  }, [fetchedModelConfigs, query, filterTab, selectedSet]);

  const visibleIds = filteredModels.map((model) => model.id);
  const isAllVisibleSelected = visibleIds.length > 0 && visibleIds.every((id) => selectedSet.has(id));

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

  const filterTabs: { filter: ModelSelectionFilter; label: string; isWarning?: boolean }[] = [
    { filter: 'ALL', label: fillTemplate(s.providerFilterAll, { count: fetchedModelConfigs.length }) },
    { filter: 'SELECTED', label: fillTemplate(s.providerFilterSelected, { count: selectedModelIds.length }) },
    {
      filter: 'UNSELECTED',
      label: fillTemplate(s.providerFilterUnselected, { count: fetchedModelConfigs.length - selectedModelIds.length }),
    },
  ];
  if (incompleteModels.length > 0) {
    filterTabs.push({
      filter: 'INCOMPLETE',
      label: fillTemplate(s.providerFilterIncomplete, { count: incompleteModels.length }),
      isWarning: true,
    });
  }

  return (
    <div className={`flex min-h-0 w-full flex-col gap-2.5 px-6 py-3.5 ${className ?? ''}`}>
      {/* 工具栏 */}
      {!isSingleModelMode && (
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
                  className="flex h-4 w-4 shrink-0 cursor-pointer items-center justify-center rounded-full text-slate-400 transition-colors hover:bg-black/5 hover:text-slate-600 dark:hover:bg-white/10 dark:hover:text-slate-200"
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
                  ? 'var(--studio-status-warning, #92400E)'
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
      )}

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
            backgroundColor: 'color-mix(in srgb, var(--studio-status-warning-container, #FEF3C7) 50%, transparent)',
            borderColor: 'color-mix(in srgb, var(--studio-status-warning, #92400E) 45%, transparent)',
          }}
        >
          <div className="flex min-w-0 flex-1 items-center gap-2">
            <Info size={16} className="shrink-0" style={{ color: 'var(--studio-status-warning, #92400E)' }} />
            <span className="text-[12px]" style={{ color: 'var(--studio-status-on-warning-container, #78350F)' }}>
              {fillTemplate(s.providerIncompleteWarningMessage, { count: incompleteModels.length })}
            </span>
          </div>
          <button
            type="button"
            onClick={() => setFilterTab('INCOMPLETE')}
            className="h-[26px] shrink-0 cursor-pointer rounded px-2 text-[12px] font-bold transition-colors hover:bg-black/5 dark:hover:bg-white/10"
            style={{ color: 'var(--studio-status-warning, #92400E)' }}
          >
            {fillTemplate(s.providerFilterIncomplete, { count: incompleteModels.length })}
          </button>
        </div>
      )}

      {/* 批量工具条 */}
      {!isSingleModelMode && selectedModelIds.length > 0 && (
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
                color: 'var(--md-sys-color-primary, #0284C7)',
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
                  color: 'var(--md-sys-color-primary, #0284C7)',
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

            <div className="relative">
              <button
                type="button"
                onClick={() => setBatchOutputOpen((open) => !open)}
                className="inline-flex h-7 cursor-pointer items-center gap-1 rounded-md border px-2.5 text-[12px] font-medium transition-colors hover:bg-black/5 dark:hover:bg-white/10"
                style={{
                  borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 80%, transparent)',
                  color: 'var(--md-sys-color-primary, #0284C7)',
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
          </div>
        </div>
      )}

      {/* 模型列表 */}
      {filteredModels.length === 0 ? (
        <div className="flex flex-1 flex-col items-center justify-center gap-2.5">
          <SearchX size={36} style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 40%, transparent)' }} />
          <span className="text-[14px]" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
            {query.trim() !== ''
              ? fillTemplate(s.providerNoModelsFound, { query })
              : filterTab !== 'ALL'
                ? s.providerNoModelsEmpty
                : s.providerNoModelsEmptyPrompt}
          </span>
          {query.trim() !== '' && filterTab === 'ALL' ? (
            <button
              type="button"
              onClick={() => {
                setAddDialogInitialId(query.trim());
                setShowAddDialog(true);
              }}
              className="mt-1 inline-flex cursor-pointer items-center gap-1.5 rounded-lg border px-3.5 py-1.5 text-[12px] font-semibold transition-colors hover:bg-black/5 dark:hover:bg-white/10"
              style={{
                borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
                color: 'var(--md-sys-color-primary, #0284C7)',
              }}
            >
              <Plus size={15} />
              <span>{fillTemplate(s.providerManualAddWithQuery, { query: query.trim() })}</span>
            </button>
          ) : (
            fetchedModelConfigs.length === 0 && (
              <button
                type="button"
                onClick={() => {
                  setAddDialogInitialId('');
                  setShowAddDialog(true);
                }}
                className="mt-1 inline-flex cursor-pointer items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-[12px] font-semibold transition-all hover:brightness-[1.05] active:scale-[0.98]"
                style={{
                  backgroundColor: 'var(--md-sys-color-primary, #0284C7)',
                  color: 'var(--md-sys-color-on-primary, #FFFFFF)',
                }}
              >
                <Plus size={16} />
                <span>{s.providerAddNewModel}</span>
              </button>
            )
          )}
        </div>
      ) : (
        <div className="flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto pb-1">
          {filteredModels.map((model) => (
            <CatalogModelRowCard
              key={model.id}
              config={model}
              isChecked={selectedSet.has(model.id)}
              isSingleMode={isSingleModelMode}
              protocol={protocol}
              onToggleCheck={() =>
                onSelectedModelIdsChange(
                  selectedSet.has(model.id)
                    ? selectedModelIds.filter((id) => id !== model.id)
                    : [...selectedModelIds, model.id],
                )
              }
              onConfigureReasoning={() => onConfigureReasoning(model.id)}
              onUpdateModelConfig={onUpdateModelConfig}
              onRemoveModel={() => onRemoveModel(model.id)}
              onTestModel={() => runModelTest(model.id)}
            />
          ))}
        </div>
      )}

      {/* 手动添加模型弹窗 */}
      {showAddDialog && (
        <ManualAddModelDialog
          existingIds={fetchedModelConfigs.map((model) => model.id)}
          initialId={addDialogInitialId}
          defaultVendor={defaultVendor}
          onDismiss={() => setShowAddDialog(false)}
          onConfirm={(id, name, vendor) => {
            const created = createManualCatalogModel(id, name, vendor);
            onAddNewModel(created);
            onSelectedModelIdsChange(Array.from(new Set([...selectedModelIds, id])));
            setShowAddDialog(false);
          }}
        />
      )}

      {/* 自定义批量数值弹窗 */}
      {customBatchTarget !== null && (
        <CustomTokenInputDialog
          title={customBatchTarget === 'context' ? s.providerBatchContextTitle : s.providerBatchOutputTitle}
          initialValue={customBatchTarget === 'context' ? 131_072 : 8_192}
          value={customBatchValue}
          onValueChange={setCustomBatchValue}
          onConfirm={(parsed) => {
            if (parsed !== null) {
              applyBatchTokenLimits(
                customBatchTarget === 'context' ? parsed : undefined,
                customBatchTarget === 'output' ? parsed : undefined,
              );
            }
            setCustomBatchTarget(null);
          }}
          onDismiss={() => setCustomBatchTarget(null)}
        />
      )}
    </div>
  );
};
