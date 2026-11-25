import { useCallback, useMemo } from 'react';
import { StudioApi } from '../../../ipc/bindings';
import { notify } from '../../../stores/useNotificationStore';
import { useConfigStore } from '../../../stores/useConfigStore';
import { findOfficialCompressionAssignment } from '../../../domain/model/grouping';
import {
  defaultForCustomModel,
  hasCompressionPolicyChanged,
  resolveOfficialContextLimit,
} from '../../../domain/model/policyUtils';
import { resolveProviderBindingsForSave } from '../configMapper';
import type {
  AppConfig,
  CompressionPolicyTargetType,
  GroupedOfficialModel,
  ModelCompressionPolicy,
  Provider,
  ProviderModelBinding,
} from '../../../domain/model/types';

type ApplyConfig = ReturnType<typeof useConfigStore.getState>['applyConfig'];

interface ProviderActionsParams {
  activeConfig: AppConfig | null;
  providerModelBindings: ProviderModelBinding[];
  compressionPolicyAssignments: any[];
  groupedOfficial: GroupedOfficialModel[];
  editingSingleModel: ProviderModelBinding | null;
  policyEditingTarget: {
    targetType: CompressionPolicyTargetType;
    targetId: string;
  } | null;
  setPolicyEditingTarget: (
    target: {
      targetType: CompressionPolicyTargetType;
      targetId: string;
    } | null
  ) => void;
  setSelectedTabId: (id: string) => void;
  onSaveConfig?: (config: AppConfig) => void;
  s: Record<string, string>;
  t: (key: any, vars?: Record<string, any>) => string;
}

function useProviderChanges(params: ProviderActionsParams, applyConfig: ApplyConfig) {
  const { providerModelBindings, editingSingleModel, setSelectedTabId, onSaveConfig, s } = params;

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
    [onSaveConfig, applyConfig, providerModelBindings, editingSingleModel, setSelectedTabId]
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
    [s.modelsDeleteProviderConfirmTitle, s.commonDelete, onSaveConfig, applyConfig, setSelectedTabId]
  );

  return { handleSaveProvider, handleDeleteProvider };
}

function useBindingChanges(params: ProviderActionsParams, applyConfig: ApplyConfig) {
  const { activeConfig, providerModelBindings, s } = params;

  const patchConfig = useConfigStore((state) => state.patchConfig);
  const handleToggleCustomModel = useCallback(
    async (model: ProviderModelBinding) => {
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

  return { handleToggleCustomModel, handleDeleteSingleModel };
}

function usePolicyTargetMeta(params: ProviderActionsParams) {
  const {
    providerModelBindings, compressionPolicyAssignments, groupedOfficial, policyEditingTarget,
  } = params;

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

      const contextWindow =
        customModel?.token_limits?.context_window ??
        customModel?.token_limits?.input_token_limit ??
        null;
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

  return policyTargetMeta;
}

function useCompressionPolicySave(
  params: ProviderActionsParams,
  applyConfig: ApplyConfig,
  policyTargetMeta: ReturnType<typeof usePolicyTargetMeta>,
) {
  const { policyEditingTarget, setPolicyEditingTarget, onSaveConfig, s, t } = params;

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
      setPolicyEditingTarget,
    ]
  );

  return handleSavePolicy;
}

export function useProviderCrudActions(params: ProviderActionsParams) {
  const applyConfig = useConfigStore((state) => state.applyConfig);
  const provider = useProviderChanges(params, applyConfig);
  const bindings = useBindingChanges(params, applyConfig);
  const policyTargetMeta = usePolicyTargetMeta(params);
  const handleSavePolicy = useCompressionPolicySave(params, applyConfig, policyTargetMeta);
  return { ...provider, ...bindings, policyTargetMeta, handleSavePolicy };
}
