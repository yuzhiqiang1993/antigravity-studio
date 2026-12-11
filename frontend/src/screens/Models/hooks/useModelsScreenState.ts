import { useCallback, useEffect, useMemo, useState } from 'react';
import { useShallow } from 'zustand/react/shallow';
import type {
  AppConfig,
  CompressionPolicyTargetType,
  ModelMetaInfo,
  Provider,
  ProviderModelBinding,
  ProviderTabItem,
} from '../../../domain/model/types';
import { StudioApi } from '../../../ipc/bindings';
import { notify } from '../../../stores/useNotificationStore';
import { useConfigStore } from '../../../stores/useConfigStore';
import { useAccountStore } from '../../../stores/useAccountStore';
import { useOverviewStore } from '../../../stores/useOverviewStore';
import { usePrivacyStore } from '../../../stores/usePrivacyStore';
import { useTranslation } from '../../../i18n';
import { useTabContentTransition } from '../../../components/motion/motionPrimitives';
import { resolveGatewayPort } from '../../../utils/gatewayPort';
import { useModelConnectionTests } from './useModelConnectionTests';
import { useOfficialCatalogSource } from './useOfficialCatalogSource';
import { useProviderCrudActions } from './useProviderCrudActions';

export interface ModelsScreenProps {
  config?: AppConfig | null;
  onSaveConfig?: (config: AppConfig) => void;
  onNavigateToAccounts?: () => void;
  onOpenNetworkSettings?: () => void;
}

function useModelsConfig(props: ModelsScreenProps) {
  const { config: externalConfig } = props;

  const { s, t } = useTranslation();

  const storeConfig = useConfigStore(
    useShallow((state) =>
      state.config
        ? {
            developer_mode: state.config.developer_mode,
            go_proxy_port: state.config.go_proxy_port,
            outbound_proxy: state.config.outbound_proxy,
            providers: state.config.providers,
            provider_model_bindings: state.config.provider_model_bindings,
            disabled_official_catalog_model_ids: state.config.disabled_official_catalog_model_ids,
            compression_policy_assignments: state.config.compression_policy_assignments,
            official_catalog_host: state.config.official_catalog_host,
            official_catalog_account_id: state.config.official_catalog_account_id,
          }
        : null
    )
  );
  const activeConfig = externalConfig || storeConfig;
  const accounts = useAccountStore((state) => state.accounts);
  const quotas = useAccountStore((state) => state.quotas);
  const hosts = useOverviewStore((state) => state.hosts);
  const hostsLoaded = useOverviewStore((state) => state.hostsLoaded);
  const isPrivacyMode = usePrivacyStore((state) => state.isPrivacyMode);
  const hasStoreConfig = Boolean(storeConfig);
  const hasAccounts = accounts.length > 0;

  useEffect(() => {
    if (!hasStoreConfig) {
      void useConfigStore.getState().fetchConfig();
    }
    if (!hasAccounts) {
      void useAccountStore.getState().fetchAccounts();
    }
    if (!hostsLoaded) {
      void useOverviewStore.getState().fetchHosts();
    }
  }, [hasStoreConfig, hasAccounts, hostsLoaded]);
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

  return {
    s, t, activeConfig, accounts, quotas, hosts, hostsLoaded, isPrivacyMode, selectedTabId,
    setSelectedTabId, providers, providerModelBindings, disabledCatalogModelIds,
    compressionPolicyAssignments,
  };
}

function useModelsDialogs(s: ReturnType<typeof useTranslation>['s']) {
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

  return {
    showProviderEditor, setShowProviderEditor, editingProvider, setEditingProvider,
    editingSingleModel, setEditingSingleModel, policyEditingTarget, setPolicyEditingTarget,
    debugJsonState, setDebugJsonState, activeReasoningModelInfo, setActiveReasoningModelInfo,
    activeMultimodalModelInfo, setActiveMultimodalModelInfo, activeModelMetaInfo,
    setActiveModelMetaInfo, handleViewRawJson, handleViewModifiedJson,
  };
}

function useProviderTabs(
  config: ReturnType<typeof useModelsConfig>,
  officialGroupCount: number,
  pendingBindingEnabled: Record<string, boolean>,
) {
  const { s, selectedTabId, providers, providerModelBindings } = config;

  const tabItems: ProviderTabItem[] = useMemo(() => {
    const list: ProviderTabItem[] = [
      {
        id: 'official',
        title: s.modelsOfficialDefault || '官方默认',
        iconKind: 'official',
        count: officialGroupCount,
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
  }, [s.modelsOfficialDefault, officialGroupCount, providers, providerModelBindings]);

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
    return providerModelBindings
      .filter((b) => b.provider_config_id === currentProvider.id)
      .map((binding) =>
        binding.binding_id in pendingBindingEnabled
          ? { ...binding, enabled: pendingBindingEnabled[binding.binding_id] }
          : binding
      );
  }, [currentProvider, providerModelBindings, pendingBindingEnabled]);

  return { tabItems, totalModelsCount, tabContentRef, currentProvider, currentProviderModels };
}

export function useModelsScreenState(props: ModelsScreenProps) {
  const config = useModelsConfig(props);
  const actualPort = useOverviewStore((state) => state.summary?.proxy_port);
  const gatewayPort = resolveGatewayPort(actualPort, config.activeConfig?.go_proxy_port);
  const tests = useModelConnectionTests(config.s, config.activeConfig, gatewayPort);
  const source = useOfficialCatalogSource({ ...config, setOfficialTestSummaryText: tests.setOfficialTestSummaryText });
  const dialogs = useModelsDialogs(config.s);
  const changes = useProviderCrudActions({
    ...config,
    groupedOfficial: source.groupedOfficial,
    editingSingleModel: dialogs.editingSingleModel,
    policyEditingTarget: dialogs.policyEditingTarget,
    setPolicyEditingTarget: dialogs.setPolicyEditingTarget,
    onSaveConfig: props.onSaveConfig,
  });
  const tabs = useProviderTabs(config, source.groupedOfficial.length, changes.pendingBindingEnabled);
  return { config, tests, source, dialogs, changes, tabs };
}

export type ModelsScreenState = ReturnType<typeof useModelsScreenState>;
