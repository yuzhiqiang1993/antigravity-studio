import { useSelectionTokenLimits, renderSelectionToolbar, renderSelectionWarnings, renderBatchTools } from './CatalogSelectionToolbar';
import React, { useMemo, useState } from 'react';
import {
  SearchX,
  Plus,
} from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { fillTemplate } from '../../../domain/model/providerUtils';
import { createManualCatalogModel } from '../lib/configMapper';
import type { CatalogModelConfig, ModelSelectionFilter, ProviderProtocol } from '../../../domain/model/types';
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
 * Provider 模型选择步骤。
 *
 * - 顶部：搜索框 + 4 种过滤器（全部 / 已选 / 未选 / 待完善）+ 全选 + 手动添加；
 * - 待完善告警条：选中但缺上下文或输出上限的模型数量与快捷跳转；
 * - 批量工具条：批量设置上下文 / 批量设置最大输出（含自定义数值弹窗）；
 * - 列表：每行可勾选、可测试连通性、可切换多模态 / 工具调用、可配置推理档位与 Token 上限。
 */

export function useModelSelectionFilter(props: ProviderModelSelectionStepProps) {
  const { fetchedModelConfigs, selectedModelIds } = props;

  const { s } = useTranslation();
  const [query, setQuery] = useState('');
  const [filterTab, setFilterTab] = useState<ModelSelectionFilter>('ALL');
  const selectedSet = useMemo(() => new Set(selectedModelIds), [selectedModelIds]);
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

  return {
    s, query, setQuery, filterTab, setFilterTab, selectedSet, incompleteModels,
    filteredModels, visibleIds, isAllVisibleSelected, filterTabs,
  };
}

export function useCatalogAddDialog() {
  const [showAddDialog, setShowAddDialog] = useState(false);
  const [addDialogInitialId, setAddDialogInitialId] = useState('');

  return { showAddDialog, setShowAddDialog, addDialogInitialId, setAddDialogInitialId };
}

export function useSelectionProbes(
  props: ProviderModelSelectionStepProps,
  filter: ReturnType<typeof useModelSelectionFilter>,
) {
  const { fetchedModelConfigs, onUpdateModelTest, onTestModel } = props;
  const { s, selectedSet } = filter;

  // 批量连通性测试进度（顺序执行，避免同时打满上游）
  const [batchTest, setBatchTest] = useState<{ running: boolean; done: number; total: number }>({
    running: false,
    done: 0,
    total: 0,
  });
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

  return { batchTest, runModelTest, handleBatchTest };
}

function renderSelectionResults(
  props: ProviderModelSelectionStepProps,
  filter: ReturnType<typeof useModelSelectionFilter>,
  manual: ReturnType<typeof useCatalogAddDialog>,
  probes: ReturnType<typeof useSelectionProbes>,
) {
  const {
    fetchedModelConfigs, selectedModelIds, onSelectedModelIdsChange, isSingleModelMode,
    protocol, onConfigureReasoning, onUpdateModelConfig, onRemoveModel,
  } = props;
  const { s, query, filterTab, selectedSet, filteredModels } = filter;
  const { setShowAddDialog, setAddDialogInitialId } = manual;
  const { runModelTest } = probes;

  return (
    <>
      {filteredModels.length === 0 ? (
        <div className="flex flex-1 flex-col items-center justify-center gap-2.5">
          <SearchX size={36} style={{ color: 'var(--studio-icon-muted, #4B5B70)' }} />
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
                color: 'var(--studio-text-accent, #075985)',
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
    </>
  );
}

export const ProviderModelSelectionStep: React.FC<ProviderModelSelectionStepProps> = (props) => {
  const {
    fetchedModelConfigs, selectedModelIds, onSelectedModelIdsChange, isSingleModelMode,
    onAddNewModel, defaultVendor, className,
  } = props;

  const filter = useModelSelectionFilter(props);
  const { s } = filter;
  const manual = useCatalogAddDialog();
  const { showAddDialog, setShowAddDialog, addDialogInitialId } = manual;
  const limits = useSelectionTokenLimits(props, filter);
  const {
    customBatchTarget, setCustomBatchTarget, customBatchValue, setCustomBatchValue,
    applyBatchTokenLimits,
  } = limits;
  const probes = useSelectionProbes(props, filter);
  return (
    <div className={`flex min-h-0 w-full flex-col gap-2.5 px-6 py-3.5 ${className ?? ''}`}>
      {/* 工具栏 */}
      {!isSingleModelMode && (
        renderSelectionToolbar(props, filter, manual)
      )}

      {renderSelectionWarnings(props, filter)}
      {/* 批量工具条 */}
      {!isSingleModelMode && selectedModelIds.length > 0 && (
        renderBatchTools(props, filter, limits, probes)
      )}

      {/* 模型列表 */}
      {renderSelectionResults(props, filter, manual, probes)}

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
