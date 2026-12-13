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
  const bindingsByProvider = useMemo(() => {
    const groups = new Map<string, ProviderModelBinding[]>();
    for (const binding of providerModelBindings) {
      const id = binding.provider_config_id;
      const group = groups.get(id);
      if (group) group.push(binding);
      else groups.set(id, [binding]);
    }
    return groups;
  }, [providerModelBindings]);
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
    setSelectedTabId, providers, providerModelBindings, bindingsByProvider, disabledCatalogModelIds,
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
  const viewCatalogJson = useCallback(async (kind: 'raw' | 'modified') => {
    const raw = kind === 'raw';
    try {
      const json = await (raw ? StudioApi.getOfficialCatalogRaw() : StudioApi.getOfficialCatalogModified());
      setDebugJsonState({
        title: raw ? s.modelsRawJsonTitle : s.modelsModifiedJsonTitle,
        json: json || '{\n  "models": []\n}',
      });
    } catch {
      notify.error(raw ? s.modelsReadRawJsonFailed : s.modelsReadModifiedJsonFailed);
    }
  }, [s]);
  const handleViewRawJson = useCallback(() => viewCatalogJson('raw'), [viewCatalogJson]);
  const handleViewModifiedJson = useCallback(() => viewCatalogJson('modified'), [viewCatalogJson]);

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
  pendingBindingFast: Record<string, boolean>,
) {
  const { s, selectedTabId, providers, bindingsByProvider } = config;

  const tabItems: ProviderTabItem[] = useMemo(() => {
    const list: ProviderTabItem[] = [
      {
        id: 'official',
        title: s.modelsOfficialDefault,
        iconKind: 'official',
        count: officialGroupCount,
      },
    ];
    providers.forEach((provider) => {
      list.push({
        id: provider.id,
        title: provider.name,
        iconKind: 'provider',
        count: bindingsByProvider.get(provider.id)?.length ?? 0,
      });
    });
    return list;
  }, [s.modelsOfficialDefault, officialGroupCount, providers, bindingsByProvider]);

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
    const bindings = bindingsByProvider.get(currentProvider.id) ?? [];
    return bindings.map((binding) => {
      const hasEnabled = binding.binding_id in pendingBindingEnabled;
      const hasFast = binding.binding_id in pendingBindingFast;
      if (!hasEnabled && !hasFast) return binding;
      return {
        ...binding,
        ...(hasEnabled ? { enabled: pendingBindingEnabled[binding.binding_id] } : {}),
        ...(hasFast ? { show_fast: pendingBindingFast[binding.binding_id] ? true : undefined } : {}),
      };
    });
  }, [currentProvider, bindingsByProvider, pendingBindingEnabled, pendingBindingFast]);

  return { tabItems, totalModelsCount, tabContentRef, currentProvider, currentProviderModels };
}

export function useModelsScreenState(props: ModelsScreenProps) {
  const config = useModelsConfig(props);
  const tests = useModelConnectionTests(config.s, config.activeConfig);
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
  const tabs = useProviderTabs(
    config,
    source.groupedOfficial.length,
    changes.pendingBindingEnabled,
    changes.pendingBindingFast,
  );
  return { config, tests, source, dialogs, changes, tabs };
}

export type ModelsScreenState = ReturnType<typeof useModelsScreenState>;
