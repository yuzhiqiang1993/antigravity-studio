import { useCallback, useMemo, useRef, useState } from 'react';
import type { TranslationContext } from '../../../i18n';
import type { ModelCompressionPolicyAssignment } from '../../../types/ipc';
import { StudioApi } from '../../../ipc/bindings';
import { readErrorMessage } from '../../../utils/errorMessage';
import { notify } from '../../../stores/useNotificationStore';
import { useConfigStore } from '../../../stores/useConfigStore';
import { findOfficialCompressionAssignment } from '../../../domain/model/grouping';
import {
  defaultForCustomModel,
  hasCompressionPolicyChanged,
  resolveOfficialContextLimit,
} from '../../../domain/model/policyUtils';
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
  activeConfig: Pick<AppConfig, 'developer_mode'> | null;
  providerModelBindings: ProviderModelBinding[];
  compressionPolicyAssignments: ModelCompressionPolicyAssignment[];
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
  s: TranslationContext['s'];
  t: TranslationContext['t'];
}

function useProviderChanges(params: ProviderActionsParams, applyConfig: ApplyConfig) {
  const { providerModelBindings, editingSingleModel, setSelectedTabId, onSaveConfig, s } = params;

  const handleSaveProvider = useCallback(
    async (provider: Provider, bindings: ProviderModelBinding[]) => {
      try {
        if (editingSingleModel) {
          const updated = bindings.find(
            (binding) =>
              binding.binding_id === editingSingleModel.binding_id &&
              binding.provider_config_id === provider.id &&
              binding.provider_model_id === editingSingleModel.provider_model_id,
          );
          const targetExists = providerModelBindings.some(
            (binding) =>
              binding.provider_config_id === provider.id &&
              binding.binding_id === editingSingleModel.binding_id,
          );
          if (editingSingleModel.provider_config_id !== provider.id || !updated || !targetExists) {
            throw new Error('待编辑模型不存在或编辑结果不匹配，请关闭编辑器后重试');
          }
          // 单模型保存走后端锁内原子更新，未编辑的兄弟绑定沿用后端当前已提交状态。
          await StudioApi.saveSingleProviderModel(updated);
        } else {
          await StudioApi.saveProviderWithBindings(provider, bindings);
        }
        const cfg = await StudioApi.getConfig();
        if (cfg) {
          applyConfig(cfg);
          if (onSaveConfig) onSaveConfig(cfg);
        }
        setSelectedTabId(provider.id);
        return null;
      } catch (err: unknown) {
        return readErrorMessage(err) || '保存服务商失败';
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
          } catch (err: unknown) {
            notify.error(`删除服务商失败: ${readErrorMessage(err) || '未知错误'}`);
          }
        },
      });
    },
    [s.modelsDeleteProviderConfirmTitle, s.commonDelete, onSaveConfig, applyConfig, setSelectedTabId]
  );

  return { handleSaveProvider, handleDeleteProvider };
}

function useBindingChanges(params: ProviderActionsParams, applyConfig: ApplyConfig) {
  const { s } = params;
  const [pendingBindingEnabled, setPendingBindingEnabled] = useState<Record<string, boolean>>({});
  const toggleSeqRef = useRef<Record<string, number>>({});

  const handleToggleCustomModel = useCallback(
    async (model: ProviderModelBinding) => {
      const bindingId = model.binding_id;
      const nextEnabled = !model.enabled;
      const seq = (toggleSeqRef.current[bindingId] || 0) + 1;
      toggleSeqRef.current[bindingId] = seq;
      // 待确认状态仅保存在局部展示草稿中，绝不写入 useConfigStore.config 污染全量保存底稿。
      setPendingBindingEnabled((prev) => ({ ...prev, [bindingId]: nextEnabled }));

      try {
        await StudioApi.toggleCustomModel(bindingId);
        try {
          const cfg = await StudioApi.getConfig();
          if (cfg) applyConfig(cfg);
        } catch {
          // 后端已提交，后续 config_changed 事件仍会完成对账。
        }
      } catch (err: unknown) {
        notify.error(`切换模型状态失败: ${readErrorMessage(err) || '未知错误'}`);
      } finally {
        if (toggleSeqRef.current[bindingId] === seq) {
          setPendingBindingEnabled((prev) => {
            if (!(bindingId in prev)) return prev;
            const next = { ...prev };
            delete next[bindingId];
            return next;
          });
        }
      }
    },
    [applyConfig]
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
          } catch (err: unknown) {
            notify.error(`删除模型失败: ${readErrorMessage(err) || '未知错误'}`);
          }
        },
      });
    },
    [s.modelsDeleteModelConfirmTitle, s.commonDelete, applyConfig]
  );

  return { handleToggleCustomModel, handleDeleteSingleModel, pendingBindingEnabled };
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
      } catch (err: unknown) {
        notify.error(t('policySaveFailed', { error: readErrorMessage(err) || s.commonUnknownError }));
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
