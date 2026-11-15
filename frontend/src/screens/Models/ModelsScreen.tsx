import React, { useState, useEffect, useMemo, useCallback, useRef } from 'react';
import { Plus, AlertTriangle } from 'lucide-react';
import type { AppConfig, Provider, ProviderModelBinding } from './types';
import { StudioApi } from '../../ipc/bindings';
import { StudioEvents } from '../../ipc/events';
import { notify } from '../../stores/useNotificationStore';
import { copyTextToClipboard } from '../../utils/clipboard';
import { useModelStore } from '../../stores/useModelStore';
import { useAccountStore } from '../../stores/useAccountStore';
import { useOverviewStore } from '../../stores/useOverviewStore';
import { useTranslation } from '../../i18n';
import {
  resolveOfficialCatalogHostState,
  type OfficialCatalogHostPreference,
} from './officialHost';
import { toFrontendOfficialModel } from './catalogModelMapper';
import { PageHeader } from '../../components/PageHeader';
import { StudioGlassSurface } from '../../components/StudioGlassSurface';
import { useTabContentTransition } from '../../components/motion/gsapMotion';
import { SegmentedTab } from './components/SegmentedTab';
import { OfficialModelsView } from './components/OfficialModelsView';
import { CustomProviderView } from './components/CustomProviderView';
import { findOfficialCompressionAssignment, groupOfficialModels } from './grouping';
import {
  defaultForCustomModel,
  hasCompressionPolicyChanged,
  resolveOfficialContextLimit,
} from './policyUtils';
import { resolveProviderBindingsForSave } from './configMapper';
import { fillTemplate } from './providerUtils';

// 弹窗群
import { ProviderEditorDialog } from './dialogs/ProviderEditorDialog';
import { PolicyEditorDialog } from './dialogs/PolicyEditorDialog';
import { DebugJsonDialog } from './dialogs/OfficialCatalogDebugDialog';
import {
  ReasoningDetailDialog,
  MultimodalDetailDialog,
  ModelInfoDialog,
} from './dialogs/ModelCapabilityDialogs';
import { ModelTestFailureDetailDialog } from './dialogs/ModelTestFailureDetailDialog';

import type {
  GroupedOfficialModel,
  ModelMetaInfo,
  ModelTestStatus,
  OfficialCatalogModel,
  ProviderTabItem,
  CompressionPolicyTargetType,
  ModelCompressionPolicy,
} from './types';

export interface ModelsScreenProps {
  config?: AppConfig | null;
  onSaveConfig?: (config: AppConfig) => void;
  onNavigateToAccounts?: () => void;
}

/**
 * Antigravity Studio 模型管理主屏 (ModelsScreen)
 * （1:1 深度对齐 CMP `ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/screens/ModelsScreen.kt`）。
 */
export const ModelsScreen: React.FC<ModelsScreenProps> = ({
  config: externalConfig,
  onSaveConfig,
  onNavigateToAccounts,
}) => {
  const { s, t } = useTranslation();

  // 1. 系统配置：以 App 传入的 config 为准，缺省时回落到全局 store（避免局部副本被外部值覆盖而失效）
  const storeConfig = useModelStore((state) => state.config);
  const applyConfig = useModelStore((state) => state.applyConfig);
  const patchConfig = useModelStore((state) => state.patchConfig);
  const activeConfig = externalConfig || storeConfig;

  // 2. 账号与官方模型数据：直接复用全局 Store
  const accounts = useAccountStore((state) => state.accounts);
  const hosts = useOverviewStore((state) => state.hosts);
  const hostsLoaded = useOverviewStore((state) => state.hostsLoaded);
  const storeCatalog = useModelStore((state) => state.officialCatalog);
  const officialCatalogModels = useMemo<OfficialCatalogModel[]>(() => {
    if (!storeCatalog?.models || storeCatalog.models.length === 0) return [];
    return (storeCatalog.models as any[]).map(toFrontendOfficialModel);
  }, [storeCatalog]);
  const [isFetchingOfficial, setIsFetchingOfficial] = useState(false);
  const [isUpdatingOfficialHost, setIsUpdatingOfficialHost] = useState(false);
  const [officialModelsError, setOfficialModelsError] = useState<string | null>(null);

  // 3. Tab 选中状态（'official' 或 provider.id）
  const [selectedTabId, setSelectedTabId] = useState<string>('official');

  // 4. 测速与连通性测试状态
  const [modelTestStatuses, setModelTestStatuses] = useState<Record<string, ModelTestStatus>>({});
  const [providerTestingIds, setProviderTestingIds] = useState<Set<string>>(new Set());
  const [providerRetryProgress, setProviderRetryProgress] = useState<
    Record<string, { done: number; total: number }>
  >({});
  const [isTestingOfficial, setIsTestingOfficial] = useState(false);
  const [officialTestSummaryText, setOfficialTestSummaryText] = useState<string | null>(null);
  const [isOfficialTestSuccess, setIsOfficialTestSuccess] = useState(true);

  // 5. 弹窗控制状态
  const [showProviderEditor, setShowProviderEditor] = useState(false);
  const [editingProvider, setEditingProvider] = useState<Provider | null>(null);
  const [editingSingleModel, setEditingSingleModel] = useState<ProviderModelBinding | null>(null);
  const [failureDetail, setFailureDetail] = useState<{
    modelName: string;
    errorMessage: string;
    statusCode?: number;
    latencyMs?: number;
    onRetry?: () => void;
  } | null>(null);

  const [policyEditingTarget, setPolicyEditingTarget] = useState<{
    targetType: CompressionPolicyTargetType;
    targetId: string;
  } | null>(null);

  const [debugJsonState, setDebugJsonState] = useState<{
    title: string;
    json: string;
  } | null>(null);

  /** JSON 弹窗复制成功的短暂回显状态 */
  const [jsonCopied, setJsonCopied] = useState(false);
  const jsonCopyTimerRef = useRef<number | null>(null);

  useEffect(() => {
    return () => {
      if (jsonCopyTimerRef.current !== null) {
        window.clearTimeout(jsonCopyTimerRef.current);
        jsonCopyTimerRef.current = null;
      }
    };
  }, []);

  const [activeReasoningModelInfo, setActiveReasoningModelInfo] = useState<{
    name: string;
    levels: string[];
  } | null>(null);

  const [activeMultimodalModelInfo, setActiveMultimodalModelInfo] = useState<{
    name: string;
    supportsVision: boolean;
  } | null>(null);

  const [activeModelMetaInfo, setActiveModelMetaInfo] = useState<ModelMetaInfo | null>(null);

  // ── 数据拉取与同步 ──

  useEffect(() => {
    if (!storeConfig) {
      void useModelStore.getState().fetchConfig();
    }
    if (!storeCatalog) {
      void useModelStore.getState().fetchOfficialCatalog();
    }
    if (accounts.length === 0) {
      void useAccountStore.getState().fetchAccounts();
    }
    if (!hostsLoaded) {
      void useOverviewStore.getState().fetchHosts();
    }
  }, [storeConfig, storeCatalog, accounts.length, hostsLoaded]);

  useEffect(() => {
    // 若有已录入账号但官方目录仍为空，触发一次官方模型拉取
    if (accounts.length > 0 && (!storeCatalog?.models || storeCatalog.models.length === 0)) {
      setIsFetchingOfficial(true);
      StudioApi.syncOfficialModels()
        .then(() => useModelStore.getState().fetchOfficialCatalog())
        .catch(() => {})
        .finally(() => setIsFetchingOfficial(false));
    }
  }, [accounts.length, storeCatalog]);

  useEffect(() => {
    // 模型目录更新事件（复用全局 StudioEvents 并支持正常清理）
    const unbind = StudioEvents.onModelCatalogUpdated(() => {
      void useModelStore.getState().fetchOfficialCatalog();
    });
    return () => {
      unbind();
    };
  }, []);

  // ── 模型分组与 Tab 计算 ──

  const officialHostResolution = useMemo(
    () => resolveOfficialCatalogHostState(activeConfig?.official_catalog_host, hosts),
    [activeConfig?.official_catalog_host, hosts]
  );

  const groupedOfficial = useMemo(
    () => groupOfficialModels(officialCatalogModels),
    [officialCatalogModels]
  );

  const providers = useMemo(() => activeConfig?.providers || [], [activeConfig?.providers]);
  const providerModelBindings = useMemo(
    () => activeConfig?.provider_model_bindings || [],
    [activeConfig?.provider_model_bindings]
  );
  const disabledCatalogModelIds = useMemo(
    () => activeConfig?.disabled_official_catalog_model_ids || [],
    [activeConfig?.disabled_official_catalog_model_ids]
  );
  const compressionPolicyAssignments = useMemo(
    () => activeConfig?.compression_policy_assignments || [],
    [activeConfig?.compression_policy_assignments]
  );

  const tabItems: ProviderTabItem[] = useMemo(() => {
    const list: ProviderTabItem[] = [
      {
        id: 'official',
        title: s.modelsOfficialDefault || '官方默认',
        iconKind: 'official',
        count: groupedOfficial.length,
      },
    ];

    providers.forEach((provider) => {
      const count = providerModelBindings.filter(
        (b) => b.provider_config_id === provider.id
      ).length;
      list.push({
        id: provider.id,
        title: provider.name,
        iconKind: 'provider',
        count,
      });
    });

    return list;
  }, [s.modelsOfficialDefault, groupedOfficial.length, providers, providerModelBindings]);

  const totalModelsCount = useMemo(() => {
    return tabItems.reduce((acc, cur) => acc + cur.count, 0);
  }, [tabItems]);

  const tabOrderKeys = useMemo(() => tabItems.map((item) => item.id), [tabItems]);
  const tabContentRef = useTabContentTransition<HTMLDivElement>(selectedTabId, tabOrderKeys);

  // ── 官方模型操作处理 ──

  const handleTestOfficialConnection = useCallback(async () => {
    setIsTestingOfficial(true);
    setOfficialTestSummaryText(null);
    const startTime = performance.now();
    try {
      setIsOfficialTestSuccess(false);
      // 1:1 对齐 CMP：拉取上游官方目录并测试网络往返延迟
      await StudioApi.syncOfficialModels();
      await useModelStore.getState().fetchOfficialCatalog();
      const elapsed = Math.round(performance.now() - startTime);
      const duration = `${elapsed}ms`;
      const summary = fillTemplate(s.modelsTestSuccess, { latency: duration }) || `测试成功 (${duration})`;
      setOfficialTestSummaryText(summary);
      setIsOfficialTestSuccess(true);
      notify.success(summary);
    } catch (err: any) {
      const failedText = s.modelsTestFailed || '测试失败';
      setOfficialTestSummaryText(failedText);
      setIsOfficialTestSuccess(false);
      notify.error(`${failedText}: ${err?.message || '未知异常'}`);
    } finally {
      setIsTestingOfficial(false);
    }
  }, [s.modelsTestSuccess, s.modelsTestFailed]);

  const handleRefreshOfficial = useCallback(async () => {
    setIsFetchingOfficial(true);
    setOfficialModelsError(null);
    try {
      await StudioApi.syncOfficialModels();
      await useModelStore.getState().fetchOfficialCatalog();
      notify.success('官方模型列表已更新');
    } catch (err: any) {
      setOfficialModelsError(err?.message || '同步官方模型失败');
      notify.error(err?.message || '同步官方模型失败');
    } finally {
      setIsFetchingOfficial(false);
    }
  }, []);

  const handleSelectOfficialHost = useCallback(
    async (nextHost: OfficialCatalogHostPreference) => {
      setIsUpdatingOfficialHost(true);
      patchConfig({ official_catalog_host: nextHost });
      try {
        await StudioApi.setOfficialCatalogHost(nextHost);
        const hostName = (() => {
          switch (nextHost) {
            case 'auto':
              return s.modelsOfficialHostAuto;
            case 'app':
              return s.modelsOfficialHostApp;
            case 'cli':
              return s.modelsOfficialHostCli;
            case 'extension':
              return s.modelsOfficialHostExtension;
            case 'ide':
              return s.modelsOfficialHostIde;
          }
        })();
        notify.success(fillTemplate(s.modelsOfficialHostUpdated, { host: hostName }));
        if (accounts.length > 0) {
          await handleRefreshOfficial();
        }
      } catch (err: any) {
        try {
          const cfg = await StudioApi.getConfig();
          if (cfg) applyConfig(cfg);
        } catch {
          // 忽略回滚拉取异常，保留后续 config_updated 事件同步
        }
        notify.error(fillTemplate(s.modelsOfficialHostUpdateFailed, { error: err?.message || '未知错误' }));
      } finally {
        setIsUpdatingOfficialHost(false);
      }
    },
    [
      accounts.length,
      applyConfig,
      handleRefreshOfficial,
      patchConfig,
      s.modelsOfficialHostApp,
      s.modelsOfficialHostAuto,
      s.modelsOfficialHostCli,
      s.modelsOfficialHostExtension,
      s.modelsOfficialHostIde,
      s.modelsOfficialHostUpdated,
      s.modelsOfficialHostUpdateFailed,
    ]
  );

  const handleViewRawJson = useCallback(async () => {
    try {
      const raw = await StudioApi.getOfficialCatalogRaw();
      setJsonCopied(false);
      setDebugJsonState({
        title: s.modelsRawJsonTitle || '官方目录原始报文',
        json: raw || '{\n  "models": []\n}',
      });
    } catch (err) {
      notify.error('读取原始 JSON 失败');
    }
  }, [s.modelsRawJsonTitle]);

  const handleViewModifiedJson = useCallback(async () => {
    try {
      const modified = await StudioApi.getOfficialCatalogModified();
      setJsonCopied(false);
      setDebugJsonState({
        title: s.modelsModifiedJsonTitle || '代理修改后报文',
        json: modified || '{\n  "models": []\n}',
      });
    } catch (err) {
      notify.error('读取修改后 JSON 失败');
    }
  }, [s.modelsModifiedJsonTitle]);

  const handleToggleOfficialGroup = useCallback(
    async (group: GroupedOfficialModel) => {
      const allIds = group.variants.map((v) => v.model.catalogModelId);
      const isCurrentlyDisabled = allIds.some((id) =>
        disabledCatalogModelIds.includes(id)
      );

      // 乐观更新：先本地翻转禁用名单，保证开关点击即时回显（1:1 对齐 CMP 响应式配置流），
      // 后端持久化成功后还会推送 configUpdated 做最终对账。
      const nextDisabled = isCurrentlyDisabled
        ? disabledCatalogModelIds.filter((id) => !allIds.includes(id))
        : Array.from(new Set([...disabledCatalogModelIds, ...allIds]));
      patchConfig({ disabled_official_catalog_model_ids: nextDisabled });

      try {
        await StudioApi.toggleOfficialModelGroup(allIds, isCurrentlyDisabled);
        notify.success(
          isCurrentlyDisabled
            ? `已启用模型「${group.baseName}」`
            : `已停用模型「${group.baseName}」`
        );
      } catch (err: any) {
        // 失败时回滚为后端真实状态
        try {
          const cfg = await StudioApi.getConfig();
          if (cfg) applyConfig(cfg);
        } catch {
          // 回滚拉取失败时保留乐观结果，由后续事件对账
        }
        notify.error(`切换模型状态失败: ${err?.message || '未知错误'}`);
      }
    },
    [disabledCatalogModelIds, patchConfig, applyConfig]
  );

  // ── 自定义服务商与模型操作 ──

  const handleSaveProvider = useCallback(
    async (provider: Provider, bindings: ProviderModelBinding[]) => {
      try {
        const providerBindings = resolveProviderBindingsForSave(
          provider.id, bindings, providerModelBindings, editingSingleModel
        );
        await StudioApi.saveProviderWithBindings(provider, providerBindings);
        const cfg = await StudioApi.getConfig();
        if (cfg) {
          applyConfig(cfg);
          if (onSaveConfig) onSaveConfig(cfg);
        }
        setSelectedTabId(provider.id);
        return null;
      } catch (err: any) {
        return err?.message || '保存服务商失败';
      }
    },
    [onSaveConfig, applyConfig, providerModelBindings, editingSingleModel]
  );

  const handleDeleteProvider = useCallback(
    (provider: Provider) => {
      notify.confirm({
        title: s.modelsDeleteProviderConfirmTitle || '删除服务商确认',
        message: `确定要删除服务商「${provider.name}」吗？其绑定的模型及路由配置将被彻底移除。`,
        confirmLabel: s.commonDelete || '删除',
        isDestructive: true,
        onConfirm: async () => {
          try {
            await StudioApi.deleteProviderConfig(provider.id);
            const cfg = await StudioApi.getConfig();
            if (cfg) {
              applyConfig(cfg);
              if (onSaveConfig) onSaveConfig(cfg);
            }
            setSelectedTabId('official');
            notify.success(`已删除服务商「${provider.name}」`);
          } catch (err: any) {
            notify.error(`删除服务商失败: ${err?.message || '未知错误'}`);
          }
        },
      });
    },
    [s.modelsDeleteProviderConfirmTitle, s.commonDelete, onSaveConfig, applyConfig]
  );

  const handleTestProvider = useCallback(
    async (providerId: string, pendingBindingIds: string[] = []) => {
      setProviderTestingIds((prev) => new Set(prev).add(providerId));
      const previousStatuses: Record<string, ModelTestStatus> = {};
      if (pendingBindingIds.length > 0) {
        setModelTestStatuses((prev) => {
          const next = { ...prev };
          pendingBindingIds.forEach((id) => {
            if (prev[id]) previousStatuses[id] = prev[id];
            next[id] = { bindingId: id, status: 'PENDING' };
          });
          return next;
        });
      }
      notify.info('正在并发测试该服务商下的所有模型连通性...');
      const returnedIds = new Set<string>();
      try {
        const results = await StudioApi.testProviderModels(providerId);
        if (!results?.length) {
          notify.info('无可测试模型');
          return;
        }
        const newStatuses: Record<string, ModelTestStatus> = {};
        let successCount = 0;
        results.forEach((r) => {
          returnedIds.add(r.binding_id);
          const isSuccess = r.status === 'success';
          if (isSuccess) successCount++;
          newStatuses[r.binding_id] = {
            bindingId: r.binding_id,
            status: isSuccess ? 'SUCCESS' : 'ERROR',
            latencyMs: r.latency_ms,
            statusCode: r.status_code,
            error: r.error,
          };
        });
        setModelTestStatuses((prev) => ({ ...prev, ...newStatuses }));

        const total = results.length;
        if (successCount === total) {
          notify.success(`服务商全部 ${total} 款模型连通性测试通过！`);
        } else {
          notify.warning(`测试完成：${successCount} 款成功，${total - successCount} 款异常`);
        }
      } catch (err: any) {
        notify.error(`批量测试失败: ${err?.message || '未知错误'}`);
      } finally {
        if (pendingBindingIds.length > 0) {
          setModelTestStatuses((prev) => {
            let changed = false;
            const next = { ...prev };
            pendingBindingIds.forEach((id) => {
              if (!returnedIds.has(id) && next[id]?.status === 'PENDING') {
                if (previousStatuses[id]) {
                  next[id] = previousStatuses[id];
                } else {
                  delete next[id];
                }
                changed = true;
              }
            });
            return changed ? next : prev;
          });
        }
        setProviderTestingIds((prev) => {
          const next = new Set(prev);
          next.delete(providerId);
          return next;
        });
      }
    },
    []
  );

  const handleTestSingleModel = useCallback(
    async (model: ProviderModelBinding) => {
      const modelLabel = model.display_name || model.provider_model_id;
      setFailureDetail(null);
      setModelTestStatuses((prev) => ({
        ...prev,
        [model.binding_id]: {
          bindingId: model.binding_id,
          status: 'PENDING',
        },
      }));

      const startTime = performance.now();
      try {
        const res = await StudioApi.testModelConnection({
          binding_id: model.binding_id,
          model_id: model.provider_model_id,
        });
        const elapsed = Math.round(performance.now() - startTime);
        const isSuccess = res?.status === 'success';
        const latencyMs = res?.latency_ms || elapsed;
        const error = isSuccess ? undefined : res?.error || '测试未返回明确成功结果';

        setModelTestStatuses((prev) => ({
          ...prev,
          [model.binding_id]: {
            bindingId: model.binding_id,
            status: isSuccess ? 'SUCCESS' : 'ERROR',
            latencyMs,
            statusCode: res?.status_code,
            error,
          },
        }));

        if (isSuccess) {
          const latencyLabel = latencyMs < 1000 ? `${latencyMs}ms` : `${(latencyMs / 1000).toFixed(2)}s`;
          notify.success(`模型「${modelLabel}」连通成功 (${latencyLabel})`);
        } else {
          setFailureDetail({
            modelName: modelLabel,
            errorMessage: error ?? '测试未返回明确成功结果',
            statusCode: res?.status_code,
            latencyMs,
            onRetry: () => handleTestSingleModel(model),
          });
          notify.error(`模型「${modelLabel}」测试失败: ${error}`);
        }
      } catch (err: any) {
        setModelTestStatuses((prev) => ({
          ...prev,
          [model.binding_id]: {
            bindingId: model.binding_id,
            status: 'ERROR',
            latencyMs: Math.round(performance.now() - startTime),
            error: err?.message || '测试失败',
          },
        }));
        setFailureDetail({
          modelName: modelLabel,
          errorMessage: err?.message || '网络连接中断',
          onRetry: () => handleTestSingleModel(model),
        });
        notify.error(`测试异常: ${err?.message || '网络中断'}`);
      }
    },
    []
  );

  const handleRetryFailedModels = useCallback(
    async (providerId: string, failedModels: ProviderModelBinding[]) => {
      if (failedModels.length === 0) return;
      const total = failedModels.length;
      setProviderTestingIds((prev) => new Set(prev).add(providerId));
      setProviderRetryProgress((prev) => ({
        ...prev,
        [providerId]: { done: 0, total },
      }));
      setModelTestStatuses((prev) => {
        const next = { ...prev };
        failedModels.forEach((model) => {
          next[model.binding_id] = {
            bindingId: model.binding_id,
            status: 'PENDING',
          };
        });
        return next;
      });

      let recoveredCount = 0;
      try {
        await Promise.allSettled(
          failedModels.map(async (model) => {
            const startTime = performance.now();
            try {
              const res = await StudioApi.testModelConnection({
                binding_id: model.binding_id,
                model_id: model.provider_model_id,
              });
              const elapsed = Math.round(performance.now() - startTime);
              const isSuccess = res?.status === 'success';
              const latencyMs = res?.latency_ms || elapsed;
              if (isSuccess) recoveredCount += 1;
              setModelTestStatuses((prev) => ({
                ...prev,
                [model.binding_id]: {
                  bindingId: model.binding_id,
                  status: isSuccess ? 'SUCCESS' : 'ERROR',
                  latencyMs,
                  statusCode: res?.status_code,
                  error: isSuccess ? undefined : res?.error || '测试未返回明确成功结果',
                },
              }));
            } catch (err: any) {
              setModelTestStatuses((prev) => ({
                ...prev,
                [model.binding_id]: {
                  bindingId: model.binding_id,
                  status: 'ERROR',
                  latencyMs: Math.round(performance.now() - startTime),
                  error: err?.message || '网络连接中断',
                },
              }));
            } finally {
              setProviderRetryProgress((prev) => {
                const cur = prev[providerId];
                if (!cur) return prev;
                return {
                  ...prev,
                  [providerId]: { done: Math.min(cur.done + 1, cur.total), total: cur.total },
                };
              });
            }
          })
        );

        if (recoveredCount === total) {
          notify.success(`全部 ${total} 款异常模型已恢复连通！`);
        } else {
          notify.warning(`重试完成：${recoveredCount} 款恢复，${total - recoveredCount} 款仍异常`);
        }
      } finally {
        setProviderRetryProgress((prev) => {
          const next = { ...prev };
          delete next[providerId];
          return next;
        });
        setProviderTestingIds((prev) => {
          const next = new Set(prev);
          next.delete(providerId);
          return next;
        });
      }
    },
    []
  );

  const handleOpenTestFailure = useCallback(
    (model: ProviderModelBinding, status: ModelTestStatus) => {
      const modelLabel = model.display_name || model.provider_model_id;
      setFailureDetail({
        modelName: modelLabel,
        errorMessage: status.error ?? '测试未返回明确成功结果',
        statusCode: status.statusCode ?? undefined,
        latencyMs: status.latencyMs ?? undefined,
        onRetry: () => handleTestSingleModel(model),
      });
    },
    [handleTestSingleModel]
  );

  const handleToggleCustomModel = useCallback(
    async (model: ProviderModelBinding) => {
      // 乐观更新：本地立即翻转启用态，消除点击后的可感知延迟。
      const nextEnabled = !model.enabled;
      patchConfig({
        provider_model_bindings: providerModelBindings.map((binding) =>
          binding.binding_id === model.binding_id ? { ...binding, enabled: nextEnabled } : binding
        ),
        model_route_variants: (activeConfig?.model_route_variants || []).map((variant) =>
          variant.binding_id === model.binding_id ? { ...variant, enabled: nextEnabled } : variant
        ),
      });

      try {
        await StudioApi.toggleCustomModel(model.binding_id);
      } catch (err: any) {
        // 失败时回滚为后端真实状态
        try {
          const cfg = await StudioApi.getConfig();
          if (cfg) applyConfig(cfg);
        } catch {
          // 回滚拉取失败时保留乐观结果，由后续事件对账
        }
        notify.error(`切换模型状态失败: ${err?.message || '未知错误'}`);
      }
    },
    [providerModelBindings, activeConfig?.model_route_variants, patchConfig, applyConfig]
  );

  const handleDeleteSingleModel = useCallback(
    (model: ProviderModelBinding) => {
      notify.confirm({
        title: s.modelsDeleteModelConfirmTitle || '删除模型确认',
        message: `确定要从当前服务商中删除模型「${model.display_name}」吗？`,
        confirmLabel: s.commonDelete || '删除',
        isDestructive: true,
        onConfirm: async () => {
          try {
            await StudioApi.deleteSingleModel(model.binding_id);
            const cfg = await StudioApi.getConfig();
            if (cfg) applyConfig(cfg);
            notify.success(`已删除模型「${model.display_name}」`);
          } catch (err: any) {
            notify.error(`删除模型失败: ${err?.message || '未知错误'}`);
          }
        },
      });
    },
    [s.modelsDeleteModelConfirmTitle, s.commonDelete, applyConfig]
  );

  // ── 压缩策略编辑处理 ──

  const policyTargetMeta = useMemo(() => {
    if (!policyEditingTarget) return null;
    const { targetType, targetId } = policyEditingTarget;

    if (targetType === 'official_catalog_model') {
      const match = groupedOfficial.find(
        (g) =>
          g.baseItem.catalogModelId === targetId ||
          g.variants.some((v) => v.model.catalogModelId === targetId)
      );
      const variant = match?.variants.find((v) => v.model.catalogModelId === targetId);
      const model = variant?.model || match?.baseItem;

      const currentAssignment = findOfficialCompressionAssignment(
        [
          targetId,
          ...(match
            ? [match.baseItem.catalogModelId, ...match.variants.map((v) => v.model.catalogModelId)]
            : []),
        ],
        compressionPolicyAssignments,
      );
      const currentPolicy = currentAssignment?.policy;
      const officialCatalogPolicy =
        model?.compressionPolicy ??
        match?.baseItem.compressionPolicy ??
        match?.variants.find((v) => v.model.compressionPolicy)?.model.compressionPolicy ??
        null;

      const contextWindow = model ? resolveOfficialContextLimit(model) : null;
      const outputLimit = model?.outputTokenLimit ?? null;

      return {
        displayName: model?.displayName || match?.baseName || targetId,
        contextWindow,
        outputLimit,
        isCustomModel: false,
        initialPolicy: currentPolicy || officialCatalogPolicy || null,
        defaultPolicy: officialCatalogPolicy ?? defaultForCustomModel(contextWindow, outputLimit),
        hasDefaultPolicy: officialCatalogPolicy !== null,
      };
    } else {
      const customModel = providerModelBindings.find((b) => b.binding_id === targetId);
      const currentPolicy = compressionPolicyAssignments.find(
        (a) => a.target_type === targetType && a.target_id === targetId
      )?.policy;

      const contextWindow = customModel?.token_limits?.context_window ?? customModel?.token_limits?.input_token_limit ?? null;
      const outputLimit = customModel?.token_limits?.output_token_limit ?? null;

      return {
        displayName: customModel?.display_name || targetId,
        contextWindow,
        outputLimit,
        isCustomModel: true,
        initialPolicy: currentPolicy || customModel?.compression_policy || null,
        defaultPolicy: defaultForCustomModel(contextWindow, outputLimit),
        hasDefaultPolicy: true,
      };
    }
  }, [policyEditingTarget, groupedOfficial, providerModelBindings, compressionPolicyAssignments]);

  const handleSavePolicy = useCallback(
    async (policy: ModelCompressionPolicy | null) => {
      if (!policyEditingTarget) return true;
      const changed = policyTargetMeta
        ? hasCompressionPolicyChanged({
            nextPolicy: policy,
            initialPolicy: policyTargetMeta.initialPolicy,
            defaultPolicy: policyTargetMeta.defaultPolicy,
            isCustomModel: policyTargetMeta.isCustomModel,
            hasDefaultPolicy: policyTargetMeta.hasDefaultPolicy,
          })
        : true;
      try {
        await StudioApi.saveCompressionPolicy(
          policyEditingTarget.targetType,
          policyEditingTarget.targetId,
          policy
        );
        const cfg = await StudioApi.getConfig();
        if (cfg) {
          applyConfig(cfg);
          if (onSaveConfig) onSaveConfig(cfg);
        }
        if (changed) {
          notify.warning(s.policySavedRestartRequired, 6000);
        } else {
          notify.success(s.policySavedSuccess);
        }
        setPolicyEditingTarget(null);
        return true;
      } catch (err: any) {
        notify.error(t('policySaveFailed', { error: err?.message || s.commonUnknownError }));
        return false;
      }
    },
    [
      policyEditingTarget,
      policyTargetMeta,
      onSaveConfig,
      applyConfig,
      s.policySavedRestartRequired,
      s.policySavedSuccess,
      s.commonUnknownError,
      t,
    ]
  );

  // 找到当前选中的自定义 Provider
  const currentProvider = useMemo(() => {
    if (selectedTabId === 'official') return null;
    return providers.find((p) => p.id === selectedTabId) || null;
  }, [selectedTabId, providers]);

  const currentProviderModels = useMemo(() => {
    if (!currentProvider) return [];
    return providerModelBindings.filter(
      (b) => b.provider_config_id === currentProvider.id
    );
  }, [currentProvider, providerModelBindings]);

  return (
    <div className="flex h-full w-full flex-col gap-3.5 overflow-hidden p-6 select-none bg-transparent">
      {/* 1. 顶部大标题与 Badge 计数 */}
      <PageHeader
        title={s.modelsTitle || '模型管理'}
        badge={
          <span className="rounded-full px-2 py-0.5 text-xs font-bold border font-mono transition-colors studio-badge-active">
            {totalModelsCount}
          </span>
        }
      />

      {/* 2. 毛玻璃浮岛顶栏操作栏 (集成 SegmentedTab + 添加服务商按钮) */}
      <StudioGlassSurface
        className="w-full shrink-0 rounded-2xl border px-4 py-2"
        variant="card"
      >
        <SegmentedTab
          items={tabItems}
          selectedId={selectedTabId}
          onSelect={(id) => {
            setSelectedTabId(id);
            if (id === 'official') {
              setOfficialTestSummaryText(null);
            }
          }}
          trailingAction={
            <button
              type="button"
              onClick={() => {
                setEditingProvider(null);
                setEditingSingleModel(null);
                setShowProviderEditor(true);
              }}
              className="inline-flex h-[34px] shrink-0 items-center gap-1.5 rounded-lg px-3.5 text-xs font-semibold shadow-xs cursor-pointer transition-all duration-150 hover:opacity-90 active:scale-[0.98]"
              style={{
                backgroundColor: 'var(--md-sys-color-primary, #0284C7)',
                color: 'var(--md-sys-color-on-primary, #FFFFFF)',
              }}
            >
              <Plus size={16} />
              <span>{s.modelsAddProvider || '添加服务商'}</span>
            </button>
          }
        />
      </StudioGlassSurface>

      {/* 3. 独立可滚动模型列表区域 */}
      <div ref={tabContentRef} className="flex-1 overflow-y-auto pr-1">
        {selectedTabId === 'official' ? (
          <OfficialModelsView
            groupedModels={groupedOfficial}
            isFetching={isFetchingOfficial}
            disabledCatalogModelIds={disabledCatalogModelIds}
            compressionPolicyAssignments={compressionPolicyAssignments as any}
            testSummary={officialTestSummaryText}
            isTestSuccess={isOfficialTestSuccess}
            fetchError={officialModelsError}
            isTesting={isTestingOfficial}
            hasAccounts={accounts.length > 0}
            isDebugMode={Boolean(activeConfig?.developer_mode)}
            modelTestStatuses={modelTestStatuses}
            hostResolution={officialHostResolution}
            isUpdatingHost={isUpdatingOfficialHost}
            onSelectHost={handleSelectOfficialHost}
            onTestConnection={handleTestOfficialConnection}
            onRefresh={handleRefreshOfficial}
            onViewRawJson={handleViewRawJson}
            onViewModifiedJson={handleViewModifiedJson}
            onToggleGroup={handleToggleOfficialGroup}
            onEditPolicy={(catalogModelId) => {
              setPolicyEditingTarget({
                targetType: 'official_catalog_model',
                targetId: catalogModelId,
              });
            }}
            onOpenVisionDetail={(name, supportsVision) => {
              setActiveMultimodalModelInfo({ name, supportsVision });
            }}
            onOpenReasoningDetail={(name, levels) => {
              setActiveReasoningModelInfo({ name, levels });
            }}
            onOpenInfoDetail={(meta) => {
              setActiveModelMetaInfo(meta);
            }}
            onNavigateToAccounts={onNavigateToAccounts}
          />
        ) : currentProvider ? (
          <CustomProviderView
            provider={currentProvider}
            models={currentProviderModels}
            modelTestStatuses={modelTestStatuses}
            isProviderTesting={providerTestingIds.has(currentProvider.id)}
            retryProgress={providerRetryProgress[currentProvider.id] ?? null}
            compressionPolicyAssignments={compressionPolicyAssignments as any}
            onEditProvider={() => {
              setEditingProvider(currentProvider);
              setEditingSingleModel(null);
              setShowProviderEditor(true);
            }}
            onDeleteProvider={() => handleDeleteProvider(currentProvider)}
            onTestProvider={() =>
              handleTestProvider(
                currentProvider.id,
                currentProviderModels.map((model) => model.binding_id)
              )
            }
            onRetryFailedModels={(failedModels) =>
              handleRetryFailedModels(currentProvider.id, failedModels)
            }
            onEditSingleModel={(model) => {
              setEditingProvider(currentProvider);
              setEditingSingleModel(model);
              setShowProviderEditor(true);
            }}
            onDeleteSingleModel={handleDeleteSingleModel}
            onTestSingleModel={handleTestSingleModel}
            onOpenTestFailure={handleOpenTestFailure}
            onToggleModelEnabled={handleToggleCustomModel}
            onEditPolicy={(bindingId) => {
              setPolicyEditingTarget({
                targetType: 'provider_model_binding',
                targetId: bindingId,
              });
            }}
            onOpenVisionDetail={(name, supportsVision) => {
              setActiveMultimodalModelInfo({ name, supportsVision });
            }}
            onOpenReasoningDetail={(name, levels) => {
              setActiveReasoningModelInfo({ name, levels });
            }}
            onOpenInfoDetail={(meta) => {
              setActiveModelMetaInfo(meta);
            }}
            onCopyNotice={(msg) => notify.info(msg)}
          />
        ) : (
          <div className="flex h-64 flex-col items-center justify-center gap-2 text-[var(--studio-text-muted)]">
            <AlertTriangle size={32} />
            <span className="text-xs">未找到该服务商配置</span>
          </div>
        )}
      </div>

      {/* 4. 全套业务弹窗群 */}

      {/* 服务商与模型向导 */}
      {showProviderEditor && (
        <ProviderEditorDialog
          initialProvider={editingProvider}
          initialModels={
            editingProvider
              ? providerModelBindings.filter(
                  (b) => b.provider_config_id === editingProvider.id
                )
              : []
          }
          editingSingleModel={editingSingleModel}
          isDebugMode={Boolean(activeConfig?.developer_mode)}
          onDismiss={() => {
            setShowProviderEditor(false);
            setEditingProvider(null);
            setEditingSingleModel(null);
          }}
          onSave={handleSaveProvider}
          onViewModelCatalog={(rawBody) => {
            setJsonCopied(false);
            setDebugJsonState({ title: s.providerViewModelsResponse, json: rawBody });
          }}
        />
      )}

      {/* 压缩/截断策略配置 */}
      {policyEditingTarget && policyTargetMeta && (
        <PolicyEditorDialog
          modelId={policyEditingTarget.targetId}
          modelDisplayName={policyTargetMeta.displayName}
          initialPolicy={policyTargetMeta.initialPolicy}
          defaultPolicy={policyTargetMeta.defaultPolicy}
          hasDefaultPolicy={policyTargetMeta.hasDefaultPolicy}
          contextWindow={policyTargetMeta.contextWindow}
          outputTokenLimit={policyTargetMeta.outputLimit}
          isCustomModel={policyTargetMeta.isCustomModel}
          onDismiss={() => setPolicyEditingTarget(null)}
          onSave={handleSavePolicy}
        />
      )}

      {/* 原始 / 修改后 JSON 查看 */}
      {debugJsonState && (
        <DebugJsonDialog
          title={debugJsonState.title}
          jsonContent={debugJsonState.json}
          copied={jsonCopied}
          onDismiss={() => {
            setDebugJsonState(null);
            setJsonCopied(false);
          }}
          onCopy={() => {
            void copyTextToClipboard(
              debugJsonState.json,
              s.modelsCopiedJson || '报文已复制至剪贴板',
            ).then((ok) => {
              if (!ok) return;
              setJsonCopied(true);
              if (jsonCopyTimerRef.current !== null) {
                window.clearTimeout(jsonCopyTimerRef.current);
              }
              jsonCopyTimerRef.current = window.setTimeout(() => {
                jsonCopyTimerRef.current = null;
                setJsonCopied(false);
              }, 2000);
            });
          }}
        />
      )}

      {/* 推理档位详情 */}
      {activeReasoningModelInfo && (
        <ReasoningDetailDialog
          modelName={activeReasoningModelInfo.name}
          reasoningLevels={activeReasoningModelInfo.levels}
          onDismiss={() => setActiveReasoningModelInfo(null)}
        />
      )}

      {/* 多模态视觉详情 */}
      {activeMultimodalModelInfo && (
        <MultimodalDetailDialog
          modelName={activeMultimodalModelInfo.name}
          supportsVision={activeMultimodalModelInfo.supportsVision}
          onDismiss={() => setActiveMultimodalModelInfo(null)}
        />
      )}

      {/* 模型元规格详情 */}
      {activeModelMetaInfo && (
        <ModelInfoDialog
          meta={activeModelMetaInfo}
          onDismiss={() => setActiveModelMetaInfo(null)}
        />
      )}

      {/* 模型探测失败诊断弹窗 */}
      {failureDetail && (
        <ModelTestFailureDetailDialog
          modelName={failureDetail.modelName}
          errorMessage={failureDetail.errorMessage}
          statusCode={failureDetail.statusCode}
          latencyMs={failureDetail.latencyMs}
          onDismiss={() => setFailureDetail(null)}
          onRetryTest={failureDetail.onRetry}
        />
      )}
    </div>
  );
};
