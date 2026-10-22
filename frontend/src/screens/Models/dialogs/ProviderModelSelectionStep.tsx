import React, { useMemo, useState } from 'react';
import {
  Search,
  SearchX,
  Plus,
  ChevronDown,
  Info,
  Trash2,
} from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { StudioModalBackdrop } from '../../../components/StudioModalBackdrop';
import { fillTemplate, formatTokenDisplay, INPUT_TOKEN_LIMIT_OPTIONS, OUTPUT_TOKEN_LIMIT_OPTIONS } from '../providerUtils';
import { createManualCatalogModel } from '../configMapper';
import type { CatalogModelConfig, ModelSelectionFilter, ProviderProtocol } from '../types';

export interface ProviderModelSelectionStepProps {
  fetchedModelConfigs: CatalogModelConfig[];
  selectedModelIds: string[];
  onSelectedModelIdsChange: (ids: string[]) => void;
  isSingleModelMode: boolean;
  protocol: ProviderProtocol;
  onConfigureReasoning: (modelId: string) => void;
  onUpdateModelConfig: (config: CatalogModelConfig) => void;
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

  const runModelTest = async (model: CatalogModelConfig) => {
    onUpdateModelConfig({
      ...model,
      isTesting: true,
      testStatusText: null,
      testErrorMessage: null,
      testStatusCode: null,
      testLatencyMs: null,
    });
    const result = await onTestModel(model.id);
    onUpdateModelConfig({
      ...model,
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
      await runModelTest(targets[index]);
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
              className="flex h-8 w-[200px] items-center gap-2 rounded-lg border px-2.5"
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
            </div>

            <div
              className="flex items-center gap-0.5 rounded-full p-0.5"
              style={{
                backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 60%, transparent)',
              }}
            >
              {filterTabs.map((tab) => {
                const active = filterTab === tab.filter;
                return (
                  <button
                    key={tab.filter}
                    type="button"
                    onClick={() => setFilterTab(tab.filter)}
                    className={`cursor-pointer rounded-full px-2 py-1 text-[10px] transition-colors ${
                      active ? 'font-bold' : 'font-normal'
                    }`}
                    style={{
                      backgroundColor: active
                        ? tab.isWarning
                          ? 'var(--studio-status-warning-container, #FEF3C7)'
                          : 'var(--md-sys-color-surface, #FFFFFF)'
                        : 'transparent',
                      color: active
                        ? tab.isWarning
                          ? 'var(--studio-status-on-warning-container, #78350F)'
                          : 'var(--md-sys-color-primary, #0284C7)'
                        : tab.isWarning
                          ? 'var(--studio-status-warning, #92400E)'
                          : 'var(--md-sys-color-on-surface-variant, #475569)',
                    }}
                  >
                    {tab.label}
                  </button>
                );
              })}
            </div>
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
              onClick={() => setShowAddDialog(true)}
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

              {batchContextOpen && (
                <>
                  <div className="fixed inset-0 z-[60]" onClick={() => setBatchContextOpen(false)} />
                  <div
                    className="absolute left-0 top-[calc(100%+6px)] z-[70] min-w-[150px] overflow-hidden rounded-lg border py-1 shadow-lg"
                    style={{
                      backgroundColor: 'var(--md-sys-color-surface-container-high, #FFFFFF)',
                      borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
                    }}
                  >
                    {INPUT_TOKEN_LIMIT_OPTIONS.map((option) => (
                      <button
                        key={option.limit}
                        type="button"
                        onClick={() => {
                          setBatchContextOpen(false);
                          applyBatchTokenLimits(option.limit, undefined);
                        }}
                        className="flex w-full cursor-pointer items-center px-3 py-1.5 text-left text-[12px] transition-colors hover:bg-black/5 dark:hover:bg-white/10"
                      >
                        {option.label}
                      </button>
                    ))}
                    <div className="my-1 h-px" style={{ backgroundColor: 'var(--md-sys-color-outline-variant, #CBD5E1)' }} />
                    <button
                      type="button"
                      onClick={() => {
                        setBatchContextOpen(false);
                        setCustomBatchTarget('context');
                        setCustomBatchValue('');
                      }}
                      className="flex w-full cursor-pointer items-center px-3 py-1.5 text-left text-[12px] transition-colors hover:bg-black/5 dark:hover:bg-white/10"
                    >
                      {s.providerCustomTokenOption}
                    </button>
                  </div>
                </>
              )}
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

              {batchOutputOpen && (
                <>
                  <div className="fixed inset-0 z-[60]" onClick={() => setBatchOutputOpen(false)} />
                  <div
                    className="absolute left-0 top-[calc(100%+6px)] z-[70] min-w-[150px] overflow-hidden rounded-lg border py-1 shadow-lg"
                    style={{
                      backgroundColor: 'var(--md-sys-color-surface-container-high, #FFFFFF)',
                      borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
                    }}
                  >
                    {OUTPUT_TOKEN_LIMIT_OPTIONS.map((option) => (
                      <button
                        key={option.limit}
                        type="button"
                        onClick={() => {
                          setBatchOutputOpen(false);
                          applyBatchTokenLimits(undefined, option.limit);
                        }}
                        className="flex w-full cursor-pointer items-center px-3 py-1.5 text-left text-[12px] transition-colors hover:bg-black/5 dark:hover:bg-white/10"
                      >
                        {option.label}
                      </button>
                    ))}
                    <div className="my-1 h-px" style={{ backgroundColor: 'var(--md-sys-color-outline-variant, #CBD5E1)' }} />
                    <button
                      type="button"
                      onClick={() => {
                        setBatchOutputOpen(false);
                        setCustomBatchTarget('output');
                        setCustomBatchValue('');
                      }}
                      className="flex w-full cursor-pointer items-center px-3 py-1.5 text-left text-[12px] transition-colors hover:bg-black/5 dark:hover:bg-white/10"
                    >
                      {s.providerCustomTokenOption}
                    </button>
                  </div>
                </>
              )}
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
          {fetchedModelConfigs.length === 0 && (
            <button
              type="button"
              onClick={() => setShowAddDialog(true)}
              className="mt-1 inline-flex cursor-pointer items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-[12px] font-semibold transition-all hover:brightness-[1.05] active:scale-[0.98]"
              style={{
                backgroundColor: 'var(--md-sys-color-primary, #0284C7)',
                color: 'var(--md-sys-color-on-primary, #FFFFFF)',
              }}
            >
              <Plus size={16} />
              <span>{s.providerAddNewModel}</span>
            </button>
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
              onTestModel={() => runModelTest(model)}
            />
          ))}
        </div>
      )}

      {/* 手动添加模型弹窗 */}
      {showAddDialog && (
        <ManualAddModelDialog
          existingIds={fetchedModelConfigs.map((model) => model.id)}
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

/** 模型目录行卡片（对齐 CMP `CatalogModelRowCard.kt`，额外提供删除操作）。 */
const CatalogModelRowCard: React.FC<{
  config: CatalogModelConfig;
  isChecked: boolean;
  isSingleMode: boolean;
  protocol: ProviderProtocol;
  onToggleCheck: () => void;
  onConfigureReasoning: () => void;
  onUpdateModelConfig: (config: CatalogModelConfig) => void;
  onRemoveModel: () => void;
  onTestModel: () => void;
}> = ({
  config,
  isChecked,
  isSingleMode,
  protocol,
  onToggleCheck,
  onConfigureReasoning,
  onUpdateModelConfig,
  onRemoveModel,
  onTestModel,
}) => {
  const { s } = useTranslation();
  const [inputMenuOpen, setInputMenuOpen] = useState(false);
  const [outputMenuOpen, setOutputMenuOpen] = useState(false);
  const [tokenDialogTarget, setTokenDialogTarget] = useState<'input' | 'output' | null>(null);
  const [customValue, setCustomValue] = useState('');

  const isInputMissing = isChecked && (!config.inputTokenLimit || config.inputTokenLimit <= 0);
  const isOutputMissing = isChecked && (!config.outputTokenLimit || config.outputTokenLimit <= 0);

  const reasoningLabel = (() => {
    if (!config.isReasoning) return s.modelsReasoningConfig;
    const ordered = (['LOW', 'MEDIUM', 'HIGH', 'X_HIGH', 'MAX', 'ADAPTIVE'] as const).filter((level) =>
      config.reasoningDraft.levels.includes(level),
    );
    const levelsStr =
      ordered.length > 0
        ? ordered
            .map((level) =>
              level === 'X_HIGH' ? 'X-High' : level.charAt(0) + level.slice(1).toLowerCase(),
            )
            .join(' · ')
        : config.reasoningDraft.customValue ?? null;
    return levelsStr ? `${s.modelsReasoning} · ${levelsStr}` : s.modelsReasoning;
  })();

  return (
    <div
      className="flex w-full flex-col gap-2.5 rounded-xl border px-3.5 py-3 transition-colors duration-150"
      style={{
        backgroundColor: isChecked
          ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 4%, transparent)'
          : 'var(--md-sys-color-surface, #FFFFFF)',
        borderColor: isChecked
          ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 45%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)',
      }}
    >
      {/* 顶行 */}
      <div className="flex w-full items-center justify-between gap-2.5">
        <div className="flex min-w-0 flex-1 items-center gap-2.5">
          {!isSingleMode && (
            <button
              type="button"
              onClick={onToggleCheck}
              className="flex h-[22px] w-[22px] shrink-0 cursor-pointer items-center justify-center rounded-lg border-2 transition-all"
              style={{
                backgroundColor: isChecked ? 'var(--md-sys-color-primary, #0284C7)' : 'var(--md-sys-color-surface, #FFFFFF)',
                borderColor: isChecked
                  ? 'var(--md-sys-color-primary, #0284C7)'
                  : 'color-mix(in srgb, var(--md-sys-color-outline, #94A3B8) 75%, transparent)',
                borderWidth: isChecked ? 1 : 2,
              }}
              aria-label={config.name}
            >
              {isChecked && <span className="text-[12px] font-bold leading-none" style={{ color: 'var(--md-sys-color-on-primary, #FFFFFF)' }}>✓</span>}
            </button>
          )}

          {config.vendor && config.vendor.trim() !== '' && (
            <span
              className="h-[26px] shrink-0 truncate rounded-lg border px-2 text-[10px] leading-[24px] font-medium"
              style={{
                backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 60%, transparent)',
                borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)',
                color: 'var(--md-sys-color-on-surface-variant, #475569)',
                maxWidth: 120,
              }}
            >
              {config.vendor}
            </span>
          )}

          <div className="flex min-w-0 flex-1 flex-col gap-0.5">
            <div className="flex min-w-0 items-center gap-1.5">
              <span
                className="min-w-0 flex-1 truncate text-[14px] font-semibold"
                style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
                title={config.name}
              >
                {config.name}
              </span>
              {config.isUnavailable && (
                <span
                  className="shrink-0 rounded px-1.5 py-px text-[10px]"
                  style={{
                    backgroundColor: 'color-mix(in srgb, var(--studio-status-warning, #92400E) 12%, transparent)',
                    color: 'var(--studio-status-warning, #92400E)',
                  }}
                >
                  {s.providerUnprobedCatalog}
                </span>
              )}
            </div>
            <span
              className="truncate font-mono text-[12px]"
              style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 70%, transparent)' }}
              title={config.id}
            >
              {config.id}
            </span>
          </div>
        </div>

        {/* 测试状态 / 测试按钮 / 删除 */}
        <div className="flex shrink-0 items-center gap-1.5">
          {!isSingleMode && (
            <button
              type="button"
              onClick={onRemoveModel}
              className="flex h-[26px] w-[26px] shrink-0 cursor-pointer items-center justify-center rounded-md text-slate-400 transition-colors hover:bg-rose-50 hover:text-rose-500 dark:hover:bg-rose-950/40 dark:hover:text-rose-400"
              title={s.commonDelete}
            >
              <Trash2 size={13} />
            </button>
          )}
          {config.isTesting ? (
            <span
              className="inline-flex h-[26px] items-center gap-1.5 rounded-md px-2 text-[10px]"
              style={{
                backgroundColor: 'var(--md-sys-color-surface-variant, #E2E8F0)',
                color: 'var(--md-sys-color-on-surface-variant, #475569)',
              }}
            >
              <span className="h-3 w-3 animate-spin rounded-full border-2 border-current border-t-transparent" />
              {s.providerTesting}
            </span>
          ) : config.testStatusText ? (
            <button
              type="button"
              disabled={!isChecked || config.isUnavailable}
              onClick={() => {
                if (config.isTestSuccess) onTestModel();
              }}
              className="inline-flex h-[26px] items-center gap-1 rounded-md px-2 text-[10px] font-semibold transition-all enabled:cursor-pointer enabled:hover:brightness-[1.04] disabled:cursor-default"
              style={{
                backgroundColor: config.isTestSuccess
                  ? 'var(--studio-status-success-container, #DCFCE7)'
                  : 'var(--md-sys-color-error-container, #FEE2E2)',
                color: config.isTestSuccess
                  ? 'var(--studio-status-on-success-container, #064E3B)'
                  : 'var(--md-sys-color-on-error-container, #7F1D1D)',
              }}
            >
              <span
                className="h-1.5 w-1.5 rounded-full"
                style={{
                  backgroundColor: config.isTestSuccess
                    ? 'var(--studio-status-success, #047857)'
                    : 'var(--md-sys-color-error, #B91C1C)',
                }}
              />
              {config.testStatusText}
            </button>
          ) : (
            <button
              type="button"
              disabled={!isChecked || config.isUnavailable}
              onClick={onTestModel}
              className="h-[26px] rounded-md border px-2.5 text-[12px] transition-colors enabled:cursor-pointer enabled:hover:bg-black/5 disabled:cursor-not-allowed disabled:opacity-40 dark:enabled:hover:bg-white/10"
              style={{
                borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 80%, transparent)',
                color: 'var(--md-sys-color-primary, #0284C7)',
              }}
            >
              {s.providerTestBtn}
            </button>
          )}
        </div>
      </div>

      {/* 底行：Token 上限 + 能力开关 */}
      <div className="flex w-full flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-1.5">
          {/* 上下文上限 */}
          <div className="relative">
            <button
              type="button"
              onClick={() => setInputMenuOpen((open) => !open)}
              className="inline-flex h-6 cursor-pointer items-center gap-1 rounded-md border px-2 text-[10px] transition-colors hover:brightness-[1.03]"
              style={{
                backgroundColor: isInputMissing
                  ? 'color-mix(in srgb, var(--studio-status-warning, #92400E) 12%, transparent)'
                  : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 50%, transparent)',
                borderColor: isInputMissing
                  ? 'color-mix(in srgb, var(--studio-status-warning, #92400E) 85%, transparent)'
                  : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)',
                color: isInputMissing ? 'var(--studio-status-warning, #92400E)' : 'var(--md-sys-color-on-surface, #0F172A)',
                fontWeight: isInputMissing ? 600 : 400,
              }}
            >
              {`${s.providerInputTokenPrefix.replace('$label', formatTokenDisplay(config.inputTokenLimit, s.commonNotSet))}${isInputMissing ? ' *' : ''}`}
              <ChevronDown size={14} />
            </button>

            {inputMenuOpen && (
              <>
                <div className="fixed inset-0 z-[60]" onClick={() => setInputMenuOpen(false)} />
                <div
                  className="absolute left-0 top-[calc(100%+6px)] z-[70] min-w-[140px] overflow-hidden rounded-lg border py-1 shadow-lg"
                  style={{
                    backgroundColor: 'var(--md-sys-color-surface-container-high, #FFFFFF)',
                    borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
                  }}
                >
                  {INPUT_TOKEN_LIMIT_OPTIONS.map((option) => (
                    <button
                      key={option.limit}
                      type="button"
                      onClick={() => {
                        setInputMenuOpen(false);
                        onUpdateModelConfig({
                          ...config,
                          inputTokenLimit: option.limit,
                          inputTokenLimitSource: 'configured',
                        });
                      }}
                      className="flex w-full cursor-pointer items-center px-3 py-1.5 text-left text-[12px] transition-colors hover:bg-black/5 dark:hover:bg-white/10"
                    >
                      {option.label}
                    </button>
                  ))}
                  <div className="my-1 h-px" style={{ backgroundColor: 'var(--md-sys-color-outline-variant, #CBD5E1)' }} />
                  <button
                    type="button"
                    onClick={() => {
                      setInputMenuOpen(false);
                      setTokenDialogTarget('input');
                      setCustomValue('');
                    }}
                    className="flex w-full cursor-pointer items-center px-3 py-1.5 text-left text-[12px] transition-colors hover:bg-black/5 dark:hover:bg-white/10"
                  >
                    {s.providerCustomTokenOption}
                  </button>
                  {config.inputTokenLimit !== null && config.inputTokenLimit !== undefined && (
                    <button
                      type="button"
                      onClick={() => {
                        setInputMenuOpen(false);
                        onUpdateModelConfig({
                          ...config,
                          inputTokenLimit: null,
                          inputTokenLimitSource: 'unknown',
                        });
                      }}
                      className="flex w-full cursor-pointer items-center gap-2 px-3 py-1.5 text-left text-[12px] transition-colors hover:bg-black/5 dark:hover:bg-white/10"
                      style={{ color: 'var(--md-sys-color-error, #B91C1C)' }}
                    >
                      <Trash2 size={14} />
                      {s.providerClearTokenOption}
                    </button>
                  )}
                </div>
              </>
            )}
          </div>

          {/* 输出上限 */}
          <div className="relative">
            <button
              type="button"
              onClick={() => setOutputMenuOpen((open) => !open)}
              className="inline-flex h-6 cursor-pointer items-center gap-1 rounded-md border px-2 text-[10px] transition-colors hover:brightness-[1.03]"
              style={{
                backgroundColor: isOutputMissing
                  ? 'color-mix(in srgb, var(--studio-status-warning, #92400E) 12%, transparent)'
                  : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 50%, transparent)',
                borderColor: isOutputMissing
                  ? 'color-mix(in srgb, var(--studio-status-warning, #92400E) 85%, transparent)'
                  : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)',
                color: isOutputMissing ? 'var(--studio-status-warning, #92400E)' : 'var(--md-sys-color-on-surface, #0F172A)',
                fontWeight: isOutputMissing ? 600 : 400,
              }}
            >
              {`${s.providerOutputTokenPrefix.replace('$label', formatTokenDisplay(config.outputTokenLimit, s.commonNotSet))}${isOutputMissing ? ' *' : ''}`}
              <ChevronDown size={14} />
            </button>

            {outputMenuOpen && (
              <>
                <div className="fixed inset-0 z-[60]" onClick={() => setOutputMenuOpen(false)} />
                <div
                  className="absolute left-0 top-[calc(100%+6px)] z-[70] min-w-[140px] overflow-hidden rounded-lg border py-1 shadow-lg"
                  style={{
                    backgroundColor: 'var(--md-sys-color-surface-container-high, #FFFFFF)',
                    borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
                  }}
                >
                  {OUTPUT_TOKEN_LIMIT_OPTIONS.map((option) => (
                    <button
                      key={option.limit}
                      type="button"
                      onClick={() => {
                        setOutputMenuOpen(false);
                        onUpdateModelConfig({
                          ...config,
                          outputTokenLimit: option.limit,
                          outputTokenLimitSource: 'configured',
                        });
                      }}
                      className="flex w-full cursor-pointer items-center px-3 py-1.5 text-left text-[12px] transition-colors hover:bg-black/5 dark:hover:bg-white/10"
                    >
                      {option.label}
                    </button>
                  ))}
                  <div className="my-1 h-px" style={{ backgroundColor: 'var(--md-sys-color-outline-variant, #CBD5E1)' }} />
                  <button
                    type="button"
                    onClick={() => {
                      setOutputMenuOpen(false);
                      setTokenDialogTarget('output');
                      setCustomValue('');
                    }}
                    className="flex w-full cursor-pointer items-center px-3 py-1.5 text-left text-[12px] transition-colors hover:bg-black/5 dark:hover:bg-white/10"
                  >
                    {s.providerCustomTokenOption}
                  </button>
                  {config.outputTokenLimit !== null && config.outputTokenLimit !== undefined && (
                    <button
                      type="button"
                      onClick={() => {
                        setOutputMenuOpen(false);
                        onUpdateModelConfig({
                          ...config,
                          outputTokenLimit: null,
                          outputTokenLimitSource: 'unknown',
                        });
                      }}
                      className="flex w-full cursor-pointer items-center gap-2 px-3 py-1.5 text-left text-[12px] transition-colors hover:bg-black/5 dark:hover:bg-white/10"
                      style={{ color: 'var(--md-sys-color-error, #B91C1C)' }}
                    >
                      <Trash2 size={14} />
                      {s.providerClearTokenOption}
                    </button>
                  )}
                </div>
              </>
            )}
          </div>
        </div>

        {/* 能力开关 */}
        <div className="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            onClick={() => onUpdateModelConfig({ ...config, isVision: !config.isVision })}
            className="h-6 cursor-pointer rounded-md border px-2 text-[10px] transition-all hover:brightness-[1.04]"
            style={{
              backgroundColor: config.isVision
                ? 'var(--studio-feature-vision-bg, #F0F6FA)'
                : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 40%, transparent)',
              borderColor: config.isVision
                ? 'var(--studio-feature-border, #CBD5E1)'
                : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)',
              color: config.isVision
                ? 'var(--studio-feature-vision-fg, #0369A1)'
                : 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 65%, transparent)',
              fontWeight: config.isVision ? 600 : 400,
            }}
          >
            {s.modelsVision}
          </button>

          <button
            type="button"
            onClick={() => onUpdateModelConfig({ ...config, isTools: !config.isTools })}
            className="h-6 cursor-pointer rounded-md border px-2 text-[10px] transition-all hover:brightness-[1.04]"
            style={{
              backgroundColor: config.isTools
                ? 'var(--studio-feature-tools-bg, #F0F7F6)'
                : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 40%, transparent)',
              borderColor: config.isTools
                ? 'var(--studio-feature-border, #CBD5E1)'
                : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)',
              color: config.isTools
                ? 'var(--studio-feature-tools-fg, #0F766E)'
                : 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 65%, transparent)',
              fontWeight: config.isTools ? 600 : 400,
            }}
          >
            {s.modelsTools}
          </button>

          <button
            type="button"
            onClick={onConfigureReasoning}
            className="h-6 cursor-pointer rounded-md border px-2 text-[10px] transition-all hover:brightness-[1.04]"
            style={{
              backgroundColor: config.isReasoning
                ? 'var(--studio-feature-reasoning-bg, #F7F3FA)'
                : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 40%, transparent)',
              borderColor: config.isReasoning
                ? 'var(--studio-feature-border, #CBD5E1)'
                : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)',
              color: config.isReasoning
                ? 'var(--studio-feature-reasoning-fg, #6B21A8)'
                : 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 65%, transparent)',
              fontWeight: config.isReasoning ? 600 : 400,
            }}
            title={protocol}
          >
            {reasoningLabel}
          </button>
        </div>
      </div>

      {tokenDialogTarget !== null && (
        <CustomTokenInputDialog
          title={
            tokenDialogTarget === 'input'
              ? fillTemplate(s.providerCustomInputTokenTitle, { model: config.name })
              : fillTemplate(s.providerCustomOutputTokenTitle, { model: config.name })
          }
          initialValue={tokenDialogTarget === 'input' ? config.inputTokenLimit ?? null : config.outputTokenLimit ?? null}
          value={customValue}
          onValueChange={setCustomValue}
          onConfirm={(parsed) => {
            if (tokenDialogTarget === 'input') {
              onUpdateModelConfig({
                ...config,
                inputTokenLimit: parsed,
                inputTokenLimitSource: parsed !== null ? 'configured' : 'unknown',
              });
            } else {
              onUpdateModelConfig({
                ...config,
                outputTokenLimit: parsed,
                outputTokenLimitSource: parsed !== null ? 'configured' : 'unknown',
              });
            }
            setTokenDialogTarget(null);
          }}
          onDismiss={() => setTokenDialogTarget(null)}
        />
      )}
    </div>
  );
};

/** 自定义 Token 输入弹窗（1:1 对齐 CMP `CustomTokenInputDialog`）。 */
const CustomTokenInputDialog: React.FC<{
  title: string;
  initialValue: number | null;
  value: string;
  onValueChange: (value: string) => void;
  onConfirm: (parsed: number | null) => void;
  onDismiss: () => void;
}> = ({ title, initialValue, value, onValueChange, onConfirm, onDismiss }) => {
  const { s } = useTranslation();
  const [text, setText] = useState(() => (initialValue !== null ? formatTokenDisplay(initialValue, '') : ''));

  const parsed = useMemo(() => {
    const current = value !== '' ? value : text;
    if (current.trim() === '') return null;
    const clean = current.trim().toLowerCase().replace(/,/g, '').replace(/_/g, '');
    if (clean.endsWith('m')) {
      const num = Number.parseFloat(clean.slice(0, -1));
      return Number.isFinite(num) ? Math.trunc(num * 1_048_576) : null;
    }
    if (clean.endsWith('k')) {
      const num = Number.parseFloat(clean.slice(0, -1));
      return Number.isFinite(num) ? Math.trunc(num * 1024) : null;
    }
    return /^\d+$/.test(clean) ? Number.parseInt(clean, 10) : null;
  }, [value, text]);

  const currentValue = value !== '' ? value : text;

  return (
    <StudioModalBackdrop onDismiss={onDismiss} zIndex={10100}>
      <div
        className="flex w-[420px] max-w-[92vw] flex-col gap-4 rounded-3xl border p-6 shadow-2xl transition-all duration-200 ease-out"
        style={{
          backgroundColor: 'var(--md-sys-color-surface-container-high, #FFFFFF)',
          borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
          boxShadow:
            '0 25px 50px -12px rgba(0, 0, 0, 0.28), 0 0 0 1px color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
        }}
        role="dialog"
        aria-modal="true"
      >
        <span className="text-[16px] font-bold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
          {title}
        </span>

        <div className="flex flex-col gap-1.5">
          <input
            value={currentValue}
            onChange={(event) => {
              setText(event.target.value);
              onValueChange(event.target.value);
            }}
            placeholder={s.providerCustomTokenPlaceholder}
            className="h-10 w-full rounded-lg border px-3 text-[13px] outline-none"
            style={{
              backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
              borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
              color: 'var(--md-sys-color-on-surface, #0F172A)',
            }}
          />
          <div className="flex w-full items-center justify-between gap-2">
            <span className="text-[12px]" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
              {s.providerCustomTokenHint}
            </span>
            {parsed !== null && parsed > 0 && (
              <span className="text-[12px] font-medium" style={{ color: 'var(--md-sys-color-primary, #0284C7)' }}>
                {fillTemplate(s.providerCustomTokenParsed, { tokens: parsed })}
              </span>
            )}
          </div>
        </div>

        <div className="flex w-full items-center justify-end gap-2">
          <button
            type="button"
            onClick={onDismiss}
            className="h-9 cursor-pointer rounded-lg px-4 text-[13px] font-medium transition-colors hover:bg-black/5 dark:hover:bg-white/10"
            style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
          >
            {s.commonCancel}
          </button>
          <button
            type="button"
            disabled={currentValue.trim() !== '' && (parsed === null || parsed <= 0)}
            onClick={() => {
              onConfirm(currentValue.trim() === '' ? null : parsed);
              onDismiss();
            }}
            className="h-9 cursor-pointer rounded-lg px-4 text-[13px] font-semibold transition-all hover:brightness-[1.05] disabled:cursor-not-allowed disabled:opacity-50"
            style={{
              backgroundColor: 'var(--md-sys-color-primary, #0284C7)',
              color: 'var(--md-sys-color-on-primary, #FFFFFF)',
            }}
          >
            {s.commonConfirm}
          </button>
        </div>
      </div>
    </StudioModalBackdrop>
  );
};

/** 手动添加模型弹窗（对齐 CMP `ManualAddModelDialog`，厂商名称支持从上一阶段预填）。 */
const ManualAddModelDialog: React.FC<{
  existingIds: string[];
  defaultVendor?: string;
  onDismiss: () => void;
  onConfirm: (id: string, name: string, vendor: string) => void;
}> = ({ existingIds, defaultVendor, onDismiss, onConfirm }) => {
  const { s } = useTranslation();
  const [inputId, setInputId] = useState('');
  const [inputName, setInputName] = useState('');
  const [inputVendor, setInputVendor] = useState(defaultVendor ?? '');
  const [errorMessage, setErrorMessage] = useState<string | null>(null);

  const trySubmit = () => {
    const trimmedId = inputId.trim();
    if (trimmedId === '') {
      setErrorMessage(s.providerModelIdRequired);
      return;
    }
    if (existingIds.includes(trimmedId)) {
      setErrorMessage(s.providerModelAlreadyExists);
      return;
    }
    onConfirm(trimmedId, inputName.trim(), inputVendor.trim());
  };

  const fieldClass =
    'h-10 w-full rounded-lg border px-3 text-[13px] outline-none';

  return (
    <StudioModalBackdrop onDismiss={onDismiss} zIndex={10100}>
      <div
        className="flex w-[420px] max-w-[92vw] flex-col gap-3.5 rounded-3xl border p-6 shadow-2xl transition-all duration-200 ease-out"
        style={{
          backgroundColor: 'var(--md-sys-color-surface-container-high, #FFFFFF)',
          borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
          boxShadow:
            '0 25px 50px -12px rgba(0, 0, 0, 0.28), 0 0 0 1px color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
        }}
        role="dialog"
        aria-modal="true"
      >
        <span className="text-[16px] font-bold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
          {s.providerManualAddModelTitle}
        </span>

        <div className="flex flex-col gap-1.5">
          <span className="text-[12px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
            Model ID <span style={{ color: 'var(--md-sys-color-error, #B91C1C)' }}>*</span>
          </span>
          <input
            value={inputId}
            onChange={(event) => {
              setInputId(event.target.value);
              if (errorMessage !== null) setErrorMessage(null);
            }}
            placeholder={s.providerModelIdPlaceholder}
            className={fieldClass}
            style={{
              backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
              borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
              color: 'var(--md-sys-color-on-surface, #0F172A)',
            }}
          />
        </div>

        <div className="flex flex-col gap-1.5">
          <span className="text-[12px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
            {s.providerModelNamePlaceholder}
          </span>
          <input
            value={inputName}
            onChange={(event) => setInputName(event.target.value)}
            placeholder={s.providerModelNamePlaceholder}
            className={fieldClass}
            style={{
              backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
              borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
              color: 'var(--md-sys-color-on-surface, #0F172A)',
            }}
          />
        </div>

        <div className="flex flex-col gap-1.5">
          <span className="text-[12px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
            {s.providerModelVendorPlaceholder}
          </span>
          <input
            value={inputVendor}
            onChange={(event) => setInputVendor(event.target.value)}
            placeholder={s.providerModelVendorPlaceholder}
            className={fieldClass}
            style={{
              backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
              borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
              color: 'var(--md-sys-color-on-surface, #0F172A)',
            }}
          />
        </div>

        {errorMessage && (
          <span className="text-[12px]" style={{ color: 'var(--md-sys-color-error, #B91C1C)' }}>
            {errorMessage}
          </span>
        )}

        <div className="flex w-full items-center justify-end gap-2">
          <button
            type="button"
            onClick={onDismiss}
            className="h-9 cursor-pointer rounded-lg px-4 text-[13px] font-medium transition-colors hover:bg-black/5 dark:hover:bg-white/10"
            style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
          >
            {s.commonCancel}
          </button>
          <button
            type="button"
            disabled={inputId.trim() === ''}
            onClick={trySubmit}
            className="h-9 cursor-pointer rounded-lg px-4 text-[13px] font-semibold transition-all hover:brightness-[1.05] disabled:cursor-not-allowed disabled:opacity-50"
            style={{
              backgroundColor: 'var(--md-sys-color-primary, #0284C7)',
              color: 'var(--md-sys-color-on-primary, #FFFFFF)',
            }}
          >
            {s.providerAddAndSelect}
          </button>
        </div>
      </div>
    </StudioModalBackdrop>
  );
};
