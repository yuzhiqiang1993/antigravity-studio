import { useCallback, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { shallow } from 'zustand/shallow';
import type { I18nDictionary } from '../../../i18n';
import { StudioApi } from '../../../ipc/bindings';
import type { ModelTestResult } from '../../../types/ipc';
import { useModelStore } from '../../../stores/useModelStore';
import { readErrorMessage } from '../../../utils/errorMessage';
import { notify } from '../../../stores/useNotificationStore';
import { usePrivacyStore } from '../../../stores/usePrivacyStore';
import { maskTextEmails } from '../../../utils/privacy';
import { stripContextWindowSuffix } from '../../../domain/model/grouping';
import { fillTemplate } from '../../../domain/model/providerUtils';
import type { AppConfig, ModelTestStatus, ProviderModelBinding, ToolTestMode, ToolTestStatuses } from '../../../domain/model/types';

function toModelTestStatus(
  bindingId: string,
  result: ModelTestResult | null | undefined,
  elapsed?: number,
  fallbackError = '测试未返回明确成功结果',
): ModelTestStatus {
  const isSuccess = result?.status === 'success';
  // 批量测试保留上游字段，单模型测试与重试才补本地耗时和失败说明。
  return {
    bindingId,
    status: isSuccess ? 'SUCCESS' : 'ERROR',
    latencyMs: elapsed === undefined ? result?.latency_ms : result?.latency_ms || elapsed,
    statusCode: result?.status_code,
    error: elapsed === undefined
      ? result?.error
      : isSuccess ? undefined : result?.error || fallbackError,
  };
}

function useProviderProbeState() {
  const [modelTestStatuses, setModelTestStatuses] = useState<Record<string, ModelTestStatus>>({});
  const [providerTestingIds, setProviderTestingIds] = useState<Set<string>>(new Set());
  const [providerRetryProgress, setProviderRetryProgress] = useState<
    Record<string, { done: number; total: number }>
  >({});

  return {
    modelTestStatuses, setModelTestStatuses, providerTestingIds, setProviderTestingIds,
    providerRetryProgress, setProviderRetryProgress,
  };
}

function useOfficialConnectionTest(s: Pick<I18nDictionary, 'modelsTestSuccess' | 'modelsTestFailed'>) {

  const [isTestingOfficial, setIsTestingOfficial] = useState(false);
  const [officialTestSummaryText, setOfficialTestSummaryText] = useState<string | null>(null);
  const [isOfficialTestSuccess, setIsOfficialTestSuccess] = useState(true);
  const handleTestOfficialConnection = useCallback(async () => {
    setIsTestingOfficial(true);
    setOfficialTestSummaryText(null);
    const startTime = performance.now();
    const source = useModelStore.getState().catalogSource;
    try {
      setIsOfficialTestSuccess(false);
      // 拉取上游官方目录并测试网络往返延迟
      await useModelStore.getState().refreshOfficialCatalog();
      if (source !== useModelStore.getState().catalogSource) return;
      const elapsed = Math.round(performance.now() - startTime);
      const duration = `${elapsed}ms`;
      const summary = fillTemplate(s.modelsTestSuccess, { latency: duration }) || `连通正常 (${duration})`;
      setOfficialTestSummaryText(summary);
      setIsOfficialTestSuccess(true);
      notify.success(summary);
    } catch (err: unknown) {
      if (source !== useModelStore.getState().catalogSource) return;
      const failedText = s.modelsTestFailed || '连通失败';
      setOfficialTestSummaryText(failedText);
      setIsOfficialTestSuccess(false);
      notify.error(maskTextEmails(`${failedText}: ${readErrorMessage(err) || '未知异常'}`, usePrivacyStore.getState().isPrivacyMode));
    } finally {
      setIsTestingOfficial(false);
    }
  }, [s.modelsTestSuccess, s.modelsTestFailed]);

  return {
    isTestingOfficial, officialTestSummaryText, setOfficialTestSummaryText,
    isOfficialTestSuccess, handleTestOfficialConnection,
  };
}

function useProviderBatchTest(probes: ReturnType<typeof useProviderProbeState>) {
  const { setModelTestStatuses, setProviderTestingIds } = probes;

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
      notify.info('正在测试该服务商下的模型连通性…');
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
          const status = toModelTestStatus(r.binding_id, r);
          if (status.status === 'SUCCESS') successCount++;
          newStatuses[r.binding_id] = status;
        });
        setModelTestStatuses((prev) => ({ ...prev, ...newStatuses }));

        const total = results.length;
        if (successCount === total) {
          notify.success(`服务商全部 ${total} 款模型连通测试通过`);
        } else {
          notify.warning(`测试完成：${successCount} 款成功，${total - successCount} 款异常`);
        }
      } catch (err: unknown) {
        notify.error(`批量测试失败：${readErrorMessage(err) || '未知错误'}`);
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

  return handleTestProvider;
}

function useSingleModelTest(probes: ReturnType<typeof useProviderProbeState>) {
  const { setModelTestStatuses } = probes;

  const [failureDetail, setFailureDetail] = useState<{
    modelName: string;
    errorMessage: string;
    statusCode?: number;
    latencyMs?: number;
    toolTestMode?: ToolTestMode;
    toolStatus?: ModelTestStatus;
    onRetry?: () => void;
  } | null>(null);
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
        const status = toModelTestStatus(model.binding_id, res, elapsed);
        const isSuccess = status.status === 'SUCCESS';
        const latencyMs = status.latencyMs ?? elapsed;
        const error = status.error;

        setModelTestStatuses((prev) => ({ ...prev, [model.binding_id]: status }));

        if (isSuccess) {
          const latencyLabel = latencyMs < 1000 ? `${latencyMs}ms` : `${(latencyMs / 1000).toFixed(2)}s`;
          notify.success(`模型「${modelLabel}」连通正常 (${latencyLabel})`);
        } else {
          setFailureDetail({
            modelName: modelLabel,
            errorMessage: error ?? '测试未返回明确结果',
            statusCode: res?.status_code,
            latencyMs,
            onRetry: () => handleTestSingleModel(model),
          });
          notify.error(`模型「${modelLabel}」连通失败：${error}`);
        }
      } catch (err: unknown) {
        setModelTestStatuses((prev) => ({
          ...prev,
          [model.binding_id]: {
            bindingId: model.binding_id,
            status: 'ERROR',
            latencyMs: Math.round(performance.now() - startTime),
            error: readErrorMessage(err) || '测试失败',
          },
        }));
        setFailureDetail({
          modelName: modelLabel,
          errorMessage: readErrorMessage(err) || '网络连接中断',
          onRetry: () => handleTestSingleModel(model),
        });
        notify.error(`测试异常：${readErrorMessage(err) || '网络中断'}`);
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

  return { failureDetail, setFailureDetail, handleTestSingleModel, handleOpenTestFailure };
}

type ToolProbeConfig = Pick<AppConfig, 'providers' | 'provider_model_bindings' | 'outbound_proxy'>;

function toolProbeInputs(
  providers: ToolProbeConfig['providers'] | undefined,
  bindings: ToolProbeConfig['provider_model_bindings'] | undefined,
  proxy: ToolProbeConfig['outbound_proxy'] | undefined,
  gatewayPort: number,
) {
  // 只比较实际探测使用的已保存字段。凭据仅参与内存中的值比较。
  const providerInputs = new Map(providers?.map((provider) => [provider.id, {
    fields: [
      provider.protocol,
      provider.base_url.trim().replace(/\/+$/, ''),
      provider.generate_endpoint?.trim() || '',
      provider.api_key?.trim() || '',
      provider.credentials_file?.trim() || '',
      provider.gcp_project_id?.trim() || '',
      provider.gcp_location?.trim() || '',
      provider.request_timeout_ms >= 3000 ? Math.min(provider.request_timeout_ms, 30000) : 10000,
    ],
    headers: provider.headers ?? {},
    headerOverrides: provider.header_overrides ?? {},
  }]));
  const byBinding = new Map((bindings ?? []).flatMap((binding) => {
    const provider = providerInputs.get(binding.provider_config_id);
    return provider ? [[binding.binding_id, {
      providerId: binding.provider_config_id,
      modelId: stripContextWindowSuffix(binding.provider_model_id),
      provider,
    }] as const] : [];
  }));
  const mode = proxy?.mode || 'auto';
  const username = proxy?.auth?.username?.trim() || '';
  const outbound = mode === 'direct' ? [mode] : [
    mode, username, username ? proxy?.auth?.password ?? '' : '',
    ...(mode === 'manual'
      ? [proxy?.protocol, proxy?.host?.trim(), proxy?.port, proxy?.port === gatewayPort, Boolean(proxy?.fallback_to_direct)]
      : [gatewayPort, mode === 'system' && Boolean(proxy?.fallback_to_direct)]),
  ];
  return { byBinding, outbound };
}

function sameToolProbeInputs(
  before: ReturnType<typeof toolProbeInputs>,
  after: ReturnType<typeof toolProbeInputs>,
  bindingId: string,
) {
  const previous = before.byBinding.get(bindingId);
  const next = after.byBinding.get(bindingId);
  return previous && next && previous.providerId === next.providerId && previous.modelId === next.modelId
    && shallow(before.outbound, after.outbound) && shallow(previous.provider.fields, next.provider.fields)
    && shallow(previous.provider.headers, next.provider.headers)
    && shallow(previous.provider.headerOverrides, next.provider.headerOverrides);
}

function useToolCallTest(
  s: Pick<I18nDictionary, 'modelsToolTestNoResult'>,
  config: ToolProbeConfig | null,
  gatewayPort: number,
  setFailureDetail: ReturnType<typeof useSingleModelTest>['setFailureDetail'],
) {
  const providers = config?.providers;
  const bindings = config?.provider_model_bindings;
  const proxy = config?.outbound_proxy;
  const inputs = useMemo(() => toolProbeInputs(providers, bindings, proxy, gatewayPort), [providers, bindings, proxy, gatewayPort]);
  const currentInputs = useRef(inputs);
  const [toolTestStatuses, setToolTestStatuses] = useState<ToolTestStatuses>({});
  const currentStatuses = useRef(toolTestStatuses);
  const publish = useCallback((next: ToolTestStatuses) => {
    currentStatuses.current = next;
    setToolTestStatuses(next);
  }, []);

  useLayoutEffect(() => {
    const previous = currentInputs.current;
    if (previous === inputs) return;
    currentInputs.current = inputs;
    const entries = Object.entries(currentStatuses.current);
    const kept = entries.filter(([bindingId]) => sameToolProbeInputs(previous, inputs, bindingId));
    if (kept.length !== entries.length) publish(Object.fromEntries(kept));
  }, [inputs, publish]);

  const handleTestTools = useCallback(async (model: ProviderModelBinding, mode: ToolTestMode) => {
    const bindingId = model.binding_id;
    const previous = currentStatuses.current[bindingId];
    if (!sameToolProbeInputs(inputs, currentInputs.current, bindingId) || previous?.[mode]?.status === 'PENDING') return;
    const pending: ModelTestStatus = { bindingId, status: 'PENDING' };
    publish({ ...currentStatuses.current, [bindingId]: { ...previous, [mode]: pending } });

    const startTime = performance.now();
    let status: ModelTestStatus;
    try {
      const request = { binding_id: bindingId, check_tools: true };
      const result = await StudioApi.testModelConnection(
        mode === 'streaming' ? { ...request, tool_probe_stream: true } : request,
      );
      const elapsed = Math.round(performance.now() - startTime);
      status = toModelTestStatus(bindingId, result, elapsed, result?.message || s.modelsToolTestNoResult);
    } catch (err: unknown) {
      status = {
        bindingId,
        status: 'ERROR',
        latencyMs: Math.round(performance.now() - startTime),
        error: readErrorMessage(err) || s.modelsToolTestNoResult,
      };
    }
    const current = currentStatuses.current[bindingId];
    if (current?.[mode] === pending) {
      publish({ ...currentStatuses.current, [bindingId]: { ...current, [mode]: status } });
    }
  }, [inputs, publish, s.modelsToolTestNoResult]);

  const handleOpenToolTestFailure = useCallback((model: ProviderModelBinding, mode: ToolTestMode, status: ModelTestStatus) => {
    const bindingId = model.binding_id;
    if (status.status !== 'ERROR' || currentStatuses.current[bindingId]?.[mode] !== status) return;
    setFailureDetail({
      modelName: model.display_name || model.provider_model_id,
      errorMessage: status.error || s.modelsToolTestNoResult,
      statusCode: status.statusCode ?? undefined,
      latencyMs: status.latencyMs ?? undefined,
      toolTestMode: mode,
      toolStatus: status,
      onRetry: () => {
        if (currentStatuses.current[bindingId]?.[mode] === status) return handleTestTools(model, mode);
      },
    });
  }, [handleTestTools, s.modelsToolTestNoResult, setFailureDetail]);

  return { toolTestStatuses, handleTestTools, handleOpenToolTestFailure };
}

function useFailedModelRetry(probes: ReturnType<typeof useProviderProbeState>) {
  const { setModelTestStatuses, setProviderTestingIds, setProviderRetryProgress } = probes;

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
              const status = toModelTestStatus(model.binding_id, res, elapsed);
              if (status.status === 'SUCCESS') recoveredCount += 1;
              setModelTestStatuses((prev) => ({ ...prev, [model.binding_id]: status }));
            } catch (err: unknown) {
              setModelTestStatuses((prev) => ({
                ...prev,
                [model.binding_id]: {
                  bindingId: model.binding_id,
                  status: 'ERROR',
                  latencyMs: Math.round(performance.now() - startTime),
                  error: readErrorMessage(err) || '网络连接中断',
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
          notify.success(`全部 ${total} 款异常模型已恢复连通`);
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

  return handleRetryFailedModels;
}

export function useModelConnectionTests(
  s: Pick<I18nDictionary, 'modelsTestSuccess' | 'modelsTestFailed' | 'modelsToolTestNoResult'>,
  config: ToolProbeConfig | null,
  gatewayPort: number,
) {
  const probes = useProviderProbeState();
  const official = useOfficialConnectionTest(s);
  const testProvider = useProviderBatchTest(probes);
  const single = useSingleModelTest(probes);
  const toolCall = useToolCallTest(s, config, gatewayPort, single.setFailureDetail);
  const { toolStatus, toolTestMode } = single.failureDetail ?? {};
  const failureDetail = toolStatus && toolTestMode && toolCall.toolTestStatuses[toolStatus.bindingId]?.[toolTestMode] !== toolStatus
    ? null : single.failureDetail;
  const retryFailedModels = useFailedModelRetry(probes);
  return {
    modelTestStatuses: probes.modelTestStatuses,
    providerTestingIds: probes.providerTestingIds,
    providerRetryProgress: probes.providerRetryProgress,
    ...official,
    ...single,
    ...toolCall,
    failureDetail,
    handleTestProvider: testProvider,
    handleRetryFailedModels: retryFailedModels,
  };
}
