import { useCallback, useMemo, useRef, useState } from 'react';
import type { TranslationContext } from '../../../i18n';
import type { ModelCompressionPolicyAssignment } from '../../../types/ipc';
import { StudioApi } from '../../../ipc/bindings';
import { readErrorMessage } from '../../../utils/errorMessage';
import { notify } from '../../../stores/useNotificationStore';
import { useConfigStore } from '../../../stores/useConfigStore';
import { findOfficialCompressionAssignment, resolveGroupCatalogPolicy } from '../../../domain/model/grouping';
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
  const { providerModelBindings, editingSingleModel, setSelectedTabId, onSaveConfig, s, t } = params;

  const handleSaveProvider = useCallback(
    async (provider: Provider, bindings: ProviderModelBinding[]) => {
      try {
        if (editingSingleModel) {
          const matchesTarget = (binding: ProviderModelBinding) =>
            binding.binding_id === editingSingleModel.binding_id &&
            binding.provider_config_id === provider.id &&
            binding.provider_model_id === editingSingleModel.provider_model_id;
          const updated = bindings.find(matchesTarget);
          if (editingSingleModel.provider_config_id !== provider.id || !updated || !providerModelBindings.some(matchesTarget)) {
            throw new Error(s.providerModelChanged);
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
        return readErrorMessage(err) || s.providerSaveFailed;
      }
    },
    [onSaveConfig, applyConfig, providerModelBindings, editingSingleModel, setSelectedTabId, s]
  );

  const handleDeleteProvider = useCallback(
    (provider: Provider) => {
      notify.confirm({
        title: s.modelsDeleteProviderConfirmTitle,
        message: t('modelsRemoveProviderMessage', { name: provider.name }),
        confirmLabel: s.commonDelete,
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
            notify.success(t('modelsProviderDeleted', { name: provider.name }));
          } catch (err: unknown) {
            notify.error(t('modelsDeleteProviderFailed', { error: readErrorMessage(err) || s.commonUnknownError }));
          }
        },
      });
    },
    [s, t, onSaveConfig, applyConfig, setSelectedTabId]
  );

  return { handleSaveProvider, handleDeleteProvider };
}

function useBindingChanges(params: ProviderActionsParams, applyConfig: ApplyConfig) {
  const { s, t, onSaveConfig } = params;
  const [pendingBindingEnabled, setPendingBindingEnabled] = useState<Record<string, boolean>>({});
  const [pendingBindingFast, setPendingBindingFast] = useState<Record<string, boolean>>({});
  const [savingFastBindingIds, setSavingFastBindingIds] = useState<ReadonlySet<string>>(() => new Set());
  const toggleSeqRef = useRef<Record<string, number>>({});
  const fastToggleInFlightRef = useRef<Set<string>>(new Set());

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
        notify.error(t('modelsToggleFailed', { error: readErrorMessage(err) || s.commonUnknownError }));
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
    [applyConfig, s.commonUnknownError, t]
  );

  const handleDeleteSingleModel = useCallback(
    (model: ProviderModelBinding) => {
      notify.confirm({
        title: s.modelsDeleteModelConfirmTitle,
        message: t('modelsRemoveModelMessage', { name: model.display_name }),
        confirmLabel: s.commonDelete,
        isDestructive: true,
        onConfirm: async () => {
          try {
            await StudioApi.deleteSingleModel(model.binding_id);
            const cfg = await StudioApi.getConfig();
            if (cfg) applyConfig(cfg);
            notify.success(t('modelsModelDeleted', { name: model.display_name }));
          } catch (err: unknown) {
            notify.error(t('modelsDeleteModelFailed', { error: readErrorMessage(err) || s.commonUnknownError }));
          }
        },
      });
    },
    [s, t, applyConfig]
  );

  const handleToggleCustomModelFast = useCallback(
    async (model: ProviderModelBinding) => {
      const bindingId = model.binding_id;
      if (fastToggleInFlightRef.current.has(bindingId)) return;
      fastToggleInFlightRef.current.add(bindingId);
      const nextFast = !model.show_fast;
      setPendingBindingFast((prev) => ({ ...prev, [bindingId]: nextFast }));
      setSavingFastBindingIds((prev) => new Set(prev).add(bindingId));

      try {
        const updated: ProviderModelBinding = {
          ...model,
          show_fast: nextFast ? true : undefined,
        };
        await StudioApi.saveSingleProviderModel(updated);
        const cfg = await StudioApi.getConfig();
        if (cfg) {
          applyConfig(cfg);
          if (onSaveConfig) onSaveConfig(cfg);
        }
        const label = model.display_name?.trim() || model.provider_model_id;
        notify.success(t(nextFast ? 'modelsFastToggleOn' : 'modelsFastToggleOff', { name: label }));
      } catch (err: unknown) {
        notify.error(t('modelsFastToggleFailed', { error: readErrorMessage(err) || s.commonUnknownError }));
      } finally {
        fastToggleInFlightRef.current.delete(bindingId);
        setSavingFastBindingIds((prev) => {
          if (!prev.has(bindingId)) return prev;
          const next = new Set(prev);
          next.delete(bindingId);
          return next;
        });
        setPendingBindingFast((prev) => {
          if (!(bindingId in prev)) return prev;
          const next = { ...prev };
          delete next[bindingId];
          return next;
        });
      }
    },
    [applyConfig, onSaveConfig, s.commonUnknownError, t]
  );

  return {
    handleToggleCustomModel,
    handleToggleCustomModelFast,
    handleDeleteSingleModel,
    pendingBindingEnabled,
    pendingBindingFast,
    savingFastBindingIds,
  };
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
      const officialCatalogPolicy = model?.compressionPolicy ?? resolveGroupCatalogPolicy(match);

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
