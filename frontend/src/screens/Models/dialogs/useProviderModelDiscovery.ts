import { useCallback, useMemo, useState } from 'react';
import { isMissingTokenLimit, MAX_AUTO_SELECTED_MODELS } from '../../../domain/model/providerUtils';
import { StudioApi } from '../../../ipc/bindings';
import { readErrorMessage } from '../../../utils/errorMessage';
import { notify } from '../../../stores/useNotificationStore';
import { fillTemplate } from '../../../i18n/interpolate';
import {
  createManualCatalogConfigs,
  mergeDiscoveredCatalogModels,
} from '../lib/configMapper';
import type {
  CatalogModelConfig,
  Provider,
  ProviderModelBinding,
  ProviderProtocol,
} from '../../../domain/model/types';
import type { ProviderEditStep } from './ProviderEditorChrome';

interface DiscoveryParams {
  initialModels: ProviderModelBinding[];
  editingSingleModel: ProviderModelBinding | null;
  baseUrl: string;
  protocol: ProviderProtocol;
  buildDraftProvider: (target?: 'models' | 'generate') => Provider;
  markDirty: () => void;
  setCurrentStep: (step: ProviderEditStep) => void;
  selectionHintTemplate: string;
  onViewModelCatalog?: (rawBody: string) => void;
}

function useCatalogSelectionDraft(params: DiscoveryParams) {
  const { initialModels, editingSingleModel } = params;

  const [fetchedModelConfigs, setFetchedModelConfigs] = useState<CatalogModelConfig[]>(() =>
    createManualCatalogConfigs(initialModels)
  );
  const [selectedModelIds, setSelectedModelIds] = useState<string[]>(() => {
    if (editingSingleModel) {
      return [editingSingleModel.provider_model_id];
    }
    return initialModels.map((m) => m.provider_model_id);
  });

  const [isFetching, setIsFetching] = useState<boolean>(false);
  const [fetchError, setFetchError] = useState<string | null>(null);
  const [isDebugFetching, setIsDebugFetching] = useState<boolean>(false);

  const hasIncompleteSelected = useMemo(() => {
    const selected = new Set(selectedModelIds);
    return fetchedModelConfigs.some((config) => selected.has(config.id) &&
      (isMissingTokenLimit(config.inputTokenLimit) || isMissingTokenLimit(config.outputTokenLimit)));
  }, [fetchedModelConfigs, selectedModelIds]);

  return {
    fetchedModelConfigs, setFetchedModelConfigs, selectedModelIds, setSelectedModelIds,
    isFetching, setIsFetching, fetchError, setFetchError, isDebugFetching, setIsDebugFetching,
    hasIncompleteSelected,
  };
}

function useFetchCatalogModels(params: DiscoveryParams, draft: ReturnType<typeof useCatalogSelectionDraft>) {
  const {
    initialModels, baseUrl, protocol, buildDraftProvider, markDirty, setCurrentStep,
    selectionHintTemplate,
  } = params;
  const {
    fetchedModelConfigs, setFetchedModelConfigs, selectedModelIds, setSelectedModelIds,
    setIsFetching, setFetchError,
  } = draft;

  const handleSkipFetch = useCallback(() => {
    markDirty();
    const configs = createManualCatalogConfigs(initialModels);
    setFetchedModelConfigs(configs);
    setSelectedModelIds(initialModels.map((m) => m.provider_model_id));
    setFetchError(null);
    setCurrentStep('SELECT_MODELS');
  }, [initialModels, markDirty, setCurrentStep]);

  const handleFetchModels = useCallback(async () => {
    if (!baseUrl.trim()) {
      setFetchError('请输入基础接口地址 (Base URL)');
      return;
    }
    setIsFetching(true);
    setFetchError(null);
    try {
      const tempProvider = buildDraftProvider('models');
      const result = await StudioApi.fetchProviderModels(tempProvider);
      if (result?.error_message) {
        setFetchError(
          `${result.error_message}${result.endpoint ? `（${result.endpoint}）` : ''}` +
            (result.error_hint ? ` — ${result.error_hint}` : '')
        );
        return;
      }

      const discovered = (result?.models || []).filter((item) => item.id);
      if (discovered.length === 0) {
        setFetchError('上游未返回任何模型，可点击「跳过」手动添加');
        return;
      }

      const { models, preservedCount } = mergeDiscoveredCatalogModels(
        discovered,
        fetchedModelConfigs,
        protocol,
      );
      setFetchedModelConfigs(models);
      const hasExistingSelection = selectedModelIds.length > 0;
      const needsManualSelection = !hasExistingSelection && discovered.length > MAX_AUTO_SELECTED_MODELS;
      if (hasExistingSelection) {
        const available = new Set(models.map((model) => model.id));
        setSelectedModelIds(selectedModelIds.filter((id) => available.has(id)));
      } else {
        setSelectedModelIds(needsManualSelection ? [] : discovered.map((item) => item.id));
      }
      if (needsManualSelection) {
        notify.info(
          fillTemplate(selectionHintTemplate, { total: discovered.length })
        );
      } else {
        notify.success(
          `已从上游拉取 ${discovered.length} 个模型` +
            (preservedCount > 0 ? `，保留 ${preservedCount} 个本地模型` : '')
        );
      }
      markDirty();
      setCurrentStep('SELECT_MODELS');
    } catch (err: unknown) {
      setFetchError(readErrorMessage(err) || '拉取模型失败，请检查网络或地址');
    } finally {
      setIsFetching(false);
    }
  }, [
    baseUrl,
    buildDraftProvider,
    fetchedModelConfigs,
    protocol,
    selectedModelIds,
    selectionHintTemplate,
    markDirty,
    setCurrentStep,
  ]);

  return { handleSkipFetch, handleFetchModels };
}

function useCatalogProbes(params: DiscoveryParams, draft: ReturnType<typeof useCatalogSelectionDraft>) {
  const { buildDraftProvider, onViewModelCatalog } = params;
  const { setIsDebugFetching } = draft;

  const handleDebugCatalog = useCallback(async () => {
    if (!onViewModelCatalog) return;
    setIsDebugFetching(true);
    try {
      const result = await StudioApi.fetchProviderModels(buildDraftProvider('models'));
      const raw = result?.raw_body;
      onViewModelCatalog(
        raw && String(raw).trim() !== ''
          ? String(raw)
          : `无法获取模型列表原始响应：${result?.error_message || '未知错误'}`,
      );
    } catch (err: unknown) {
      onViewModelCatalog(readErrorMessage(err) || '无法获取模型列表原始响应');
    } finally {
      setIsDebugFetching(false);
    }
  }, [buildDraftProvider, onViewModelCatalog]);

  const handleTestModel = useCallback(
    async (modelId: string) => {
      const startTime = performance.now();
      try {
        const res = await StudioApi.testProviderModelInline(buildDraftProvider('generate'), modelId);
        const elapsed = Math.round(performance.now() - startTime);
        const success = res?.status === 'success';
        return {
          success,
          latencyMs: res?.latency_ms || elapsed,
          error: res?.error,
          statusCode: res?.status_code || null,
        };
      } catch (err: unknown) {
        return {
          success: false,
          latencyMs: Math.round(performance.now() - startTime),
          error: readErrorMessage(err) || '连通性测试超时',
        };
      }
    },
    [buildDraftProvider],
  );

  return { handleDebugCatalog, handleTestModel };
}

function useCatalogSelectionChanges(params: DiscoveryParams, draft: ReturnType<typeof useCatalogSelectionDraft>) {
  const { markDirty } = params;
  const { setFetchedModelConfigs, setSelectedModelIds } = draft;

  const handleUpdateModelConfig = useCallback(
    (cfg: CatalogModelConfig) => {
      setFetchedModelConfigs((prev) => prev.map((item) => (item.id === cfg.id ? cfg : item)));
      markDirty();
    },
    [markDirty],
  );

  const handleUpdateModelTest = useCallback(
    (modelId: string, state: Partial<CatalogModelConfig>) => {
      setFetchedModelConfigs((prev) =>
        prev.map((item) => (item.id === modelId ? { ...item, ...state } : item))
      );
      markDirty();
    },
    [markDirty],
  );

  const handleBatchUpdateModelConfigs = useCallback(
    (cfgs: CatalogModelConfig[]) => {
      const map = new Map(cfgs.map((c) => [c.id, c]));
      setFetchedModelConfigs((prev) => prev.map((item) => map.get(item.id) || item));
      markDirty();
    },
    [markDirty],
  );

  const handleAddNewModel = useCallback(
    (newCfg: CatalogModelConfig) => {
      setFetchedModelConfigs((prev) => [...prev, newCfg]);
      setSelectedModelIds((prev) => [...prev, newCfg.id]);
      markDirty();
    },
    [markDirty],
  );

  const handleRemoveModel = useCallback(
    (modelId: string) => {
      setFetchedModelConfigs((prev) => prev.filter((item) => item.id !== modelId));
      setSelectedModelIds((prev) => prev.filter((id) => id !== modelId));
      markDirty();
    },
    [markDirty],
  );

  const handleConfirmReasoning = useCallback(
    (modelId: string, draft: NonNullable<CatalogModelConfig['reasoningDraft']>) => {
      setFetchedModelConfigs((prev) =>
        prev.map((config) =>
          config.id === modelId
            ? { ...config, isReasoning: draft.enabled, reasoningDraft: draft }
            : config,
        ),
      );
      markDirty();
    },
    [markDirty],
  );

  return {
    handleUpdateModelConfig, handleUpdateModelTest, handleBatchUpdateModelConfigs,
    handleAddNewModel, handleRemoveModel, handleConfirmReasoning,
  };
}

export function useProviderModelDiscovery(params: DiscoveryParams) {
  const { markDirty } = params;

  const draft = useCatalogSelectionDraft(params);
  const {
    fetchedModelConfigs, selectedModelIds, setSelectedModelIds, isFetching, fetchError,
    setFetchError, isDebugFetching, hasIncompleteSelected,
  } = draft;
  const catalog = useFetchCatalogModels(params, draft);
  const probes = useCatalogProbes(params, draft);
  const changes = useCatalogSelectionChanges(params, draft);
  return {
    fetchedModelConfigs,
    selectedModelIds,
    setSelectedModelIds: (ids: string[]) => {
      setSelectedModelIds(ids);
      markDirty();
    },
    isFetching,
    fetchError,
    setFetchError,
    isDebugFetching,
    hasIncompleteSelected,
    ...catalog,
    ...probes,
    ...changes,
  };
}
