import { useCallback, useState } from 'react';
import type { I18nDictionary } from '../../../i18n';
import { StudioApi } from '../../../ipc/bindings';
import type { ModelTestResult } from '../../../types/ipc';
import { useModelStore } from '../../../stores/useModelStore';
import { readErrorMessage } from '../../../utils/errorMessage';
import { notify } from '../../../stores/useNotificationStore';
import { usePrivacyStore } from '../../../stores/usePrivacyStore';
import { maskTextEmails } from '../../../utils/privacy';
import { fillTemplate } from '../../../i18n/interpolate';
import {
  sameFastProbeInput,
  sameProbeInput,
  useProviderProbeState,
  type ProbeConfig,
  type ProbeState,
} from './useProviderProbeState';
import type {
  ModelTestStatus,
  ProviderModelBinding,
} from '../../../domain/model/types';

function maskTestNotice(message: string) {
  return maskTextEmails(message, usePrivacyStore.getState().isPrivacyMode);
}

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
    message: result?.message,
    requestedServiceTier: result?.requested_service_tier,
    responseServiceTier: result?.response_service_tier,
    serviceTierStatus: result?.service_tier_status,
    error: elapsed === undefined
      ? result?.error
      : isSuccess ? undefined : result?.error || fallbackError,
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
      notify.error(maskTestNotice(`${failedText}: ${readErrorMessage(err) || '未知异常'}`));
    } finally {
      setIsTestingOfficial(false);
    }
  }, [s.modelsTestSuccess, s.modelsTestFailed]);

  return {
    isTestingOfficial, officialTestSummaryText, setOfficialTestSummaryText,
    isOfficialTestSuccess, handleTestOfficialConnection,
  };
}

function useProviderBatchTest(probes: ProbeState) {
  const { setModelTestStatuses, setProviderTestingIds } = probes;

  const handleTestProvider = useCallback(async (providerId: string, pendingBindingIds: string[] = []) => {
    let acquired = false;
    setProviderTestingIds((prev) => {
      if (prev.has(providerId)) return prev;
      acquired = true;
      return new Set(prev).add(providerId);
    });
    if (!acquired) return;

    const previousStatuses: Record<string, ModelTestStatus> = {};
    const pendingMarkers = new Map<string, ModelTestStatus>();
    if (pendingBindingIds.length > 0) {
      setModelTestStatuses((prev) => {
        const next = { ...prev };
        pendingBindingIds.forEach((id) => {
          if (prev[id]) previousStatuses[id] = prev[id];
          const pending: ModelTestStatus = { bindingId: id, status: 'PENDING' };
          pendingMarkers.set(id, pending);
          next[id] = pending;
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
      let successCount = 0;
      let appliedCount = 0;
      setModelTestStatuses((prev) => {
        let changed = false;
        const next = { ...prev };
        results.forEach((r) => {
          returnedIds.add(r.binding_id);
          const marker = pendingMarkers.get(r.binding_id);
          if (marker && prev[r.binding_id] !== marker) return;
          const status = toModelTestStatus(r.binding_id, r);
          if (status.status === 'SUCCESS') successCount++;
          next[r.binding_id] = status;
          appliedCount++;
          changed = true;
        });
        return changed ? next : prev;
      });
      if (appliedCount > 0) {
        if (successCount === appliedCount) {
          notify.success(`服务商全部 ${appliedCount} 款模型连通测试通过`);
        } else {
          notify.warning(`测试完成：${successCount} 款成功，${appliedCount - successCount} 款异常`);
        }
      }
    } catch (err: unknown) {
      notify.error(maskTestNotice(`批量测试失败：${readErrorMessage(err) || '未知错误'}`));
    } finally {
      if (pendingMarkers.size > 0) {
        setModelTestStatuses((prev) => {
          let changed = false;
          const next = { ...prev };
          pendingMarkers.forEach((marker, id) => {
            if (!returnedIds.has(id) && next[id] === marker) {
              if (previousStatuses[id]) next[id] = previousStatuses[id];
              else delete next[id];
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
  }, [setModelTestStatuses, setProviderTestingIds]);

  return handleTestProvider;
}

function useSingleModelTest(probes: ProbeState) {
  const { modelStatusesRef, setModelTestStatuses, setFailureDetail } = probes;

  const handleTestSingleModel = useCallback(async (model: ProviderModelBinding) => {
    const bindingId = model.binding_id;
    let pending: ModelTestStatus | null = null;
    setModelTestStatuses((prev) => {
      if (prev[bindingId]?.status === 'PENDING') return prev;
      pending = { bindingId, status: 'PENDING' };
      return { ...prev, [bindingId]: pending };
    });
    if (!pending) return;

    const modelLabel = model.display_name || model.provider_model_id;
    setFailureDetail(null);
    const startTime = performance.now();
    let status: ModelTestStatus;
    try {
      const res = await StudioApi.testModelConnection({
        binding_id: bindingId,
        model_id: model.provider_model_id,
      });
      const elapsed = Math.round(performance.now() - startTime);
      status = toModelTestStatus(bindingId, res, elapsed);
    } catch (err: unknown) {
      status = {
        bindingId,
        status: 'ERROR',
        latencyMs: Math.round(performance.now() - startTime),
        error: readErrorMessage(err) || '网络连接中断',
      };
    }

    let applied = false;
    setModelTestStatuses((prev) => {
      if (prev[bindingId] !== pending) return prev;
      applied = true;
      return { ...prev, [bindingId]: status };
    });
    if (!applied) return;

    if (status.status === 'SUCCESS') {
      const latencyMs = status.latencyMs ?? 0;
      const latencyLabel = latencyMs < 1000 ? `${latencyMs}ms` : `${(latencyMs / 1000).toFixed(2)}s`;
      notify.success(maskTestNotice(`模型「${modelLabel}」连通正常 (${latencyLabel})`));
    } else {
      const errorMessage = status.error || '测试未返回明确结果';
      setFailureDetail({
        bindingId,
        modelName: modelLabel,
        errorMessage,
        statusCode: status.statusCode ?? undefined,
        latencyMs: status.latencyMs ?? undefined,
        onRetry: () => handleTestSingleModel(model),
      });
      notify.error(maskTestNotice(`模型「${modelLabel}」连通失败：${errorMessage}`));
    }
  }, [setFailureDetail, setModelTestStatuses]);

  const handleOpenTestFailure = useCallback((model: ProviderModelBinding, status: ModelTestStatus) => {
    const bindingId = model.binding_id;
    if (status.status !== 'ERROR' || modelStatusesRef.current[bindingId] !== status) return;
    setFailureDetail({
      bindingId,
      modelName: model.display_name || model.provider_model_id,
      errorMessage: status.error ?? '测试未返回明确成功结果',
      statusCode: status.statusCode ?? undefined,
      latencyMs: status.latencyMs ?? undefined,
      onRetry: () => {
        if (modelStatusesRef.current[bindingId] === status) return handleTestSingleModel(model);
      },
    });
  }, [handleTestSingleModel, modelStatusesRef, setFailureDetail]);

  return { handleTestSingleModel, handleOpenTestFailure };
}

function useToolCallTest(
  s: Pick<I18nDictionary, 'modelsToolTestNoResult'> & Partial<Pick<I18nDictionary, 'modelsToolTestFailed'>>,
  probes: ProbeState,
) {
  const { inputs, currentInputsRef, toolStatusesRef, setToolTestStatuses, failureDetailRef, setFailureDetail } = probes;

  const handleTestTools = useCallback(async (model: ProviderModelBinding) => {
    const bindingId = model.binding_id;
    if (
      !sameProbeInput(inputs, currentInputsRef.current, bindingId) ||
      toolStatusesRef.current[bindingId]?.status === 'PENDING'
    ) {
      return;
    }
    if (failureDetailRef.current?.bindingId === bindingId && failureDetailRef.current.isToolTest) {
      setFailureDetail(null);
    }
    const pending: ModelTestStatus = { bindingId, status: 'PENDING' };
    setToolTestStatuses((prev) => ({ ...prev, [bindingId]: pending }));

    const startTime = performance.now();
    let status: ModelTestStatus;
    try {
      const result = await StudioApi.testModelConnection({
        binding_id: bindingId,
        check_tools: true,
        tool_probe_stream: true,
      });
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

    if (toolStatusesRef.current[bindingId] !== pending) return;
    setToolTestStatuses((prev) => ({ ...prev, [bindingId]: status }));
    if (status.status === 'ERROR') {
      const modelLabel = model.display_name || model.provider_model_id;
      const failedLabel = s.modelsToolTestFailed || '工具调用失败';
      notify.error(maskTestNotice(`${modelLabel} · ${failedLabel}：${status.error || s.modelsToolTestNoResult}`));
    }
  }, [currentInputsRef, failureDetailRef, inputs, s.modelsToolTestFailed, s.modelsToolTestNoResult, setFailureDetail, setToolTestStatuses, toolStatusesRef]);

  const handleOpenToolTestFailure = useCallback((model: ProviderModelBinding, status: ModelTestStatus) => {
    const bindingId = model.binding_id;
    if (status.status !== 'ERROR' || toolStatusesRef.current[bindingId] !== status) return;
    setFailureDetail({
      bindingId,
      modelName: model.display_name || model.provider_model_id,
      errorMessage: status.error || s.modelsToolTestNoResult,
      statusCode: status.statusCode ?? undefined,
      latencyMs: status.latencyMs ?? undefined,
      isToolTest: true,
      onRetry: () => {
        if (toolStatusesRef.current[bindingId] === status) return handleTestTools(model);
      },
    });
  }, [handleTestTools, s.modelsToolTestNoResult, setFailureDetail, toolStatusesRef]);

  return { handleTestTools, handleOpenToolTestFailure };
}

function useFastModelTest(
  s: Partial<Pick<I18nDictionary, 'modelsFastTestFailed' | 'modelsFastTestNoResult'>>,
  probes: ProbeState,
) {
  const { inputs, currentInputsRef, fastStatusesRef, setFastTestStatuses, failureDetailRef, setFailureDetail } = probes;

  const handleTestFast = useCallback(async (model: ProviderModelBinding) => {
    const bindingId = model.binding_id;
    if (
      !sameFastProbeInput(inputs, currentInputsRef.current, bindingId) ||
      fastStatusesRef.current[bindingId]?.status === 'PENDING'
    ) {
      return;
    }
    if (failureDetailRef.current?.bindingId === bindingId && failureDetailRef.current.isFastTest) {
      setFailureDetail(null);
    }
    const pending: ModelTestStatus = { bindingId, status: 'PENDING' };
    setFastTestStatuses((prev) => ({ ...prev, [bindingId]: pending }));

    const fallbackError = s.modelsFastTestNoResult || 'Fast 档位测试未返回明确结果。';
    const startTime = performance.now();
    let status: ModelTestStatus;
    try {
      const res = await StudioApi.testModelConnection({
        binding_id: bindingId,
        check_fast: true,
      });
      const elapsed = Math.round(performance.now() - startTime);
      status = toModelTestStatus(bindingId, res, elapsed, res?.message || fallbackError);
    } catch (err: unknown) {
      status = {
        bindingId,
        status: 'ERROR',
        latencyMs: Math.round(performance.now() - startTime),
        error: readErrorMessage(err) || fallbackError,
      };
    }

    if (fastStatusesRef.current[bindingId] !== pending) return;
    setFastTestStatuses((prev) => ({ ...prev, [bindingId]: status }));
    const modelLabel = model.display_name || model.provider_model_id;
    if (status.status === 'SUCCESS') {
      const summary = status.message || 'Fast 已确认';
      if (status.serviceTierStatus === 'confirmed') {
        notify.success(maskTestNotice(`${modelLabel} · ${summary}`));
      } else {
        notify.warning(maskTestNotice(`${modelLabel} · ${summary}`));
      }
      return;
    }
    const failedLabel = s.modelsFastTestFailed || 'Fast 测试失败';
    notify.error(maskTestNotice(`${modelLabel} · ${failedLabel}：${status.error || fallbackError}`));
  }, [
    currentInputsRef,
    failureDetailRef,
    inputs,
    fastStatusesRef,
    s.modelsFastTestFailed,
    s.modelsFastTestNoResult,
    setFailureDetail,
    setFastTestStatuses,
  ]);

  const handleOpenFastTestFailure = useCallback((model: ProviderModelBinding, status: ModelTestStatus) => {
    const bindingId = model.binding_id;
    if (status.status !== 'ERROR' || fastStatusesRef.current[bindingId] !== status) return;
    const fallbackError = s.modelsFastTestNoResult || 'Fast 档位测试未返回明确结果。';
    setFailureDetail({
      bindingId,
      modelName: model.display_name || model.provider_model_id,
      errorMessage: status.error || fallbackError,
      statusCode: status.statusCode ?? undefined,
      latencyMs: status.latencyMs ?? undefined,
      isFastTest: true,
      onRetry: () => {
        if (fastStatusesRef.current[bindingId] === status) return handleTestFast(model);
      },
    });
  }, [fastStatusesRef, handleTestFast, s.modelsFastTestNoResult, setFailureDetail]);

  return { handleTestFast, handleOpenFastTestFailure };
}

function useFailedModelRetry(probes: ProbeState) {
  const { modelStatusesRef, setModelTestStatuses, setProviderTestingIds, setProviderRetryProgress } = probes;

  const handleRetryFailedModels = useCallback(async (providerId: string, failedModels: ProviderModelBinding[]) => {
    if (failedModels.length === 0) return;
    let acquired = false;
    setProviderTestingIds((prev) => {
      if (prev.has(providerId)) return prev;
      acquired = true;
      return new Set(prev).add(providerId);
    });
    if (!acquired) return;

    const total = failedModels.length;
    setProviderRetryProgress((prev) => ({ ...prev, [providerId]: { done: 0, total } }));
    const pendingMarkers = new Map<string, ModelTestStatus>();
    setModelTestStatuses((prev) => {
      const next = { ...prev };
      failedModels.forEach((model) => {
        const pending: ModelTestStatus = { bindingId: model.binding_id, status: 'PENDING' };
        pendingMarkers.set(model.binding_id, pending);
        next[model.binding_id] = pending;
      });
      return next;
    });

    try {
      const results = await Promise.allSettled(failedModels.map(async (model) => {
        const startTime = performance.now();
        let status: ModelTestStatus;
        try {
          const res = await StudioApi.testModelConnection({
            binding_id: model.binding_id,
            model_id: model.provider_model_id,
          });
          const elapsed = Math.round(performance.now() - startTime);
          status = toModelTestStatus(model.binding_id, res, elapsed);
        } catch (err: unknown) {
          status = {
            bindingId: model.binding_id,
            status: 'ERROR',
            latencyMs: Math.round(performance.now() - startTime),
            error: readErrorMessage(err) || '网络连接中断',
          };
        } finally {
          setProviderRetryProgress((prev) => {
            const cur = prev[providerId];
            if (!cur) return prev;
            return { ...prev, [providerId]: { done: Math.min(cur.done + 1, cur.total), total: cur.total } };
          });
        }
        setModelTestStatuses((prev) => {
          if (prev[model.binding_id] !== pendingMarkers.get(model.binding_id)) return prev;
          return { ...prev, [model.binding_id]: status };
        });
        return status;
      }));

      // 先完成的结果也可能已因改配置或重新测试而失效，整批仍有效才汇总。
      let recoveredCount = 0;
      for (const result of results) {
        if (result.status === 'rejected' || modelStatusesRef.current[result.value.bindingId] !== result.value) return;
        if (result.value.status === 'SUCCESS') recoveredCount++;
      }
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
  }, [modelStatusesRef, setModelTestStatuses, setProviderRetryProgress, setProviderTestingIds]);

  return handleRetryFailedModels;
}

export function useModelConnectionTests(
  s: Pick<I18nDictionary, 'modelsTestSuccess' | 'modelsTestFailed' | 'modelsToolTestNoResult'>
    & Partial<Pick<I18nDictionary, 'modelsToolTestFailed' | 'modelsFastTestFailed' | 'modelsFastTestNoResult'>>,
  config: ProbeConfig | null,
) {
  const probes = useProviderProbeState(config);
  const official = useOfficialConnectionTest(s);
  const testProvider = useProviderBatchTest(probes);
  const single = useSingleModelTest(probes);
  const toolCall = useToolCallTest(s, probes);
  const fastTest = useFastModelTest(s, probes);
  const retryFailedModels = useFailedModelRetry(probes);

  return {
    modelTestStatuses: probes.modelTestStatuses,
    toolTestStatuses: probes.toolTestStatuses,
    fastTestStatuses: probes.fastTestStatuses,
    providerTestingIds: probes.providerTestingIds,
    providerRetryProgress: probes.providerRetryProgress,
    failureDetail: probes.failureDetail,
    setFailureDetail: probes.setFailureDetail,
    ...official,
    ...single,
    ...toolCall,
    ...fastTest,
    handleTestProvider: testProvider,
    handleRetryFailedModels: retryFailedModels,
  };
}
