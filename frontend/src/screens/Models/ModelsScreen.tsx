import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Plus, AlertTriangle } from 'lucide-react';
import type {
  AppConfig,
  CompressionPolicyTargetType,
  ModelMetaInfo,
  Provider,
  ProviderModelBinding,
  ProviderTabItem,
} from '../../domain/model/types';
import { StudioApi } from '../../ipc/bindings';
import { notify } from '../../stores/useNotificationStore';
import { useModelStore } from '../../stores/useModelStore';
import { useAccountStore } from '../../stores/useAccountStore';
import { useOverviewStore } from '../../stores/useOverviewStore';
import { usePrivacyStore } from '../../stores/usePrivacyStore';
import { useTranslation } from '../../i18n';
import { PageHeader } from '../../components/PageHeader';
import { StudioGlassSurface } from '../../components/StudioGlassSurface';
import { useTabContentTransition } from '../../components/motion/gsapMotion';
import { SegmentedTab } from './components/SegmentedTab';
import { OfficialModelsView } from './components/OfficialModelsView';
import { CustomProviderView } from './components/CustomProviderView';
import { useModelConnectionTests } from './useModelConnectionTests';
import { ModelsDialogsHost } from './dialogs/ModelsDialogsHost';
import { useOfficialCatalogSource } from './hooks/useOfficialCatalogSource';
import { useProviderCrudActions } from './hooks/useProviderCrudActions';

export interface ModelsScreenProps {
  config?: AppConfig | null;
  onSaveConfig?: (config: AppConfig) => void;
  onNavigateToAccounts?: () => void;
}

export const ModelsScreen: React.FC<ModelsScreenProps> = ({
  config: externalConfig,
  onSaveConfig,
  onNavigateToAccounts,
}) => {
  const { s, t } = useTranslation();

  // 1. 系统配置与外部 Store
  const storeConfig = useModelStore((state) => state.config);
  const activeConfig = externalConfig || storeConfig;
  const accounts = useAccountStore((state) => state.accounts);
  const hosts = useOverviewStore((state) => state.hosts);
  const hostsLoaded = useOverviewStore((state) => state.hostsLoaded);
  const isPrivacyMode = usePrivacyStore((state) => state.isPrivacyMode);

  useEffect(() => {
    if (!storeConfig) {
      void useModelStore.getState().fetchConfig();
    }
    if (accounts.length === 0) {
      void useAccountStore.getState().fetchAccounts();
    }
    if (!hostsLoaded) {
      void useOverviewStore.getState().fetchHosts();
    }
  }, [storeConfig, accounts.length, hostsLoaded]);

  // 2. Tab 选中状态与配置切片
  const [selectedTabId, setSelectedTabId] = useState<string>('official');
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

  // 3. 测速与连通性测试
  const {
    modelTestStatuses,
    providerTestingIds,
    providerRetryProgress,
    isTestingOfficial,
    officialTestSummaryText,
    setOfficialTestSummaryText,
    isOfficialTestSuccess,
    failureDetail,
    setFailureDetail,
    handleTestOfficialConnection,
    handleTestProvider,
    handleTestSingleModel,
    handleRetryFailedModels,
    handleOpenTestFailure,
  } = useModelConnectionTests(s);

  // 4. 官方目录来源、同步与模型分组
  const {
    groupedOfficial,
    isFetchingOfficial,
    isUpdatingOfficialHost,
    officialHostResolution,
    selectedAccountID,
    accountOptions,
    sourceReady,
    unavailableSourceError,
    resolvedFetchError,
    setOfficialModelsError,
    handleRefreshOfficial,
    handleSelectOfficialHost,
    handleSelectOfficialAccount,
    handleToggleOfficialGroup,
  } = useOfficialCatalogSource({
    activeConfig,
    accounts,
    hosts,
    hostsLoaded,
    isPrivacyMode,
    disabledCatalogModelIds,
    setOfficialTestSummaryText,
    s,
  });

  // 5. 弹窗状态
  const [showProviderEditor, setShowProviderEditor] = useState(false);
  const [editingProvider, setEditingProvider] = useState<Provider | null>(null);
  const [editingSingleModel, setEditingSingleModel] = useState<ProviderModelBinding | null>(null);
  const [policyEditingTarget, setPolicyEditingTarget] = useState<{
    targetType: CompressionPolicyTargetType;
    targetId: string;
  } | null>(null);
  const [debugJsonState, setDebugJsonState] = useState<{ title: string; json: string } | null>(null);
  const [activeReasoningModelInfo, setActiveReasoningModelInfo] = useState<{
    name: string;
    levels: string[];
  } | null>(null);
  const [activeMultimodalModelInfo, setActiveMultimodalModelInfo] = useState<{
    name: string;
    supportsVision: boolean;
  } | null>(null);
  const [activeModelMetaInfo, setActiveModelMetaInfo] = useState<ModelMetaInfo | null>(null);

  // 6. 自定义服务商与压缩策略 CRUD
  const {
    handleSaveProvider,
    handleDeleteProvider,
    handleToggleCustomModel,
    handleDeleteSingleModel,
    policyTargetMeta,
    handleSavePolicy,
  } = useProviderCrudActions({
    activeConfig,
    providerModelBindings,
    compressionPolicyAssignments,
    groupedOfficial,
    editingSingleModel,
    policyEditingTarget,
    setPolicyEditingTarget,
    setSelectedTabId,
    onSaveConfig,
    s,
    t,
  });

  const handleViewRawJson = useCallback(async () => {
    try {
      const raw = await StudioApi.getOfficialCatalogRaw();
      setDebugJsonState({
        title: s.modelsRawJsonTitle || '官方模型列表原始 JSON',
        json: raw || '{\n  "models": []\n}',
      });
    } catch {
      notify.error('读取原始 JSON 失败');
    }
  }, [s.modelsRawJsonTitle]);

  const handleViewModifiedJson = useCallback(async () => {
    try {
      const modified = await StudioApi.getOfficialCatalogModified();
      setDebugJsonState({
        title: s.modelsModifiedJsonTitle || '下发给客户端的模型列表 JSON',
        json: modified || '{\n  "models": []\n}',
      });
    } catch {
      notify.error('读取修改后 JSON 失败');
    }
  }, [s.modelsModifiedJsonTitle]);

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
      const count = providerModelBindings.filter((b) => b.provider_config_id === provider.id).length;
      list.push({
        id: provider.id,
        title: provider.name,
        iconKind: 'provider',
        count,
      });
    });
    return list;
  }, [s.modelsOfficialDefault, groupedOfficial.length, providers, providerModelBindings]);

  const totalModelsCount = useMemo(
    () => tabItems.reduce((acc, cur) => acc + cur.count, 0),
    [tabItems]
  );
  const tabOrderKeys = useMemo(() => tabItems.map((item) => item.id), [tabItems]);
  const tabContentRef = useTabContentTransition<HTMLDivElement>(selectedTabId, tabOrderKeys);

  const currentProvider = useMemo(() => {
    if (selectedTabId === 'official') return null;
    return providers.find((p) => p.id === selectedTabId) || null;
  }, [selectedTabId, providers]);

  const currentProviderModels = useMemo(() => {
    if (!currentProvider) return [];
    return providerModelBindings.filter((b) => b.provider_config_id === currentProvider.id);
  }, [currentProvider, providerModelBindings]);

  return (
    <div className="flex h-full w-full flex-col gap-3.5 overflow-hidden p-6 select-none bg-transparent">
      <PageHeader
        title={s.modelsTitle || '模型管理'}
        badge={
          <span className="rounded-full px-2 py-0.5 text-xs font-bold border font-mono transition-colors studio-badge-active">
            {totalModelsCount}
          </span>
        }
      />

      <StudioGlassSurface className="w-full shrink-0 rounded-2xl border px-4 py-2" variant="card">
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

      <div ref={tabContentRef} className="flex-1 overflow-y-auto pr-1">
        {selectedTabId === 'official' ? (
          <OfficialModelsView
            groupedModels={groupedOfficial}
            isFetching={isFetchingOfficial}
            disabledCatalogModelIds={disabledCatalogModelIds}
            compressionPolicyAssignments={compressionPolicyAssignments as any}
            testSummary={officialTestSummaryText}
            isTestSuccess={isOfficialTestSuccess}
            fetchError={resolvedFetchError}
            isTesting={isTestingOfficial}
            hasAccounts={accounts.length > 0}
            isDebugMode={Boolean(activeConfig?.developer_mode)}
            modelTestStatuses={modelTestStatuses}
            hostResolution={officialHostResolution}
            isUpdatingHost={isUpdatingOfficialHost}
            onSelectHost={handleSelectOfficialHost}
            selectedAccountID={selectedAccountID}
            accountOptions={accountOptions}
            onSelectAccount={handleSelectOfficialAccount}
            onTestConnection={() => {
              if (!sourceReady || unavailableSourceError) {
                setOfficialModelsError(unavailableSourceError || s.modelsOfficialWaitingSync);
                return;
              }
              void handleTestOfficialConnection();
            }}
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

      <ModelsDialogsHost
        showProviderEditor={showProviderEditor}
        editingProvider={editingProvider}
        editingSingleModel={editingSingleModel}
        providerModelBindings={providerModelBindings}
        isDebugMode={Boolean(activeConfig?.developer_mode)}
        onDismissProviderEditor={() => {
          setShowProviderEditor(false);
          setEditingProvider(null);
          setEditingSingleModel(null);
        }}
        onSaveProvider={handleSaveProvider}
        policyEditingTarget={policyEditingTarget}
        policyTargetMeta={policyTargetMeta}
        onDismissPolicyEditor={() => setPolicyEditingTarget(null)}
        onSavePolicy={handleSavePolicy}
        debugJsonState={debugJsonState}
        setDebugJsonState={setDebugJsonState}
        activeReasoningModelInfo={activeReasoningModelInfo}
        setActiveReasoningModelInfo={setActiveReasoningModelInfo}
        activeMultimodalModelInfo={activeMultimodalModelInfo}
        setActiveMultimodalModelInfo={setActiveMultimodalModelInfo}
        activeModelMetaInfo={activeModelMetaInfo}
        setActiveModelMetaInfo={setActiveModelMetaInfo}
        failureDetail={failureDetail}
        setFailureDetail={setFailureDetail}
      />
    </div>
  );
};
