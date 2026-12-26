import { formatMessage } from '../../../i18n/lookup.ts';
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
  fallbackError?: string,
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

function useOfficialConnectionTest(s: I18nDictionary) {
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
      const summary = fillTemplate(s.modelsTestSuccess, { latency: duration });
      setOfficialTestSummaryText(summary);
      setIsOfficialTestSuccess(true);
      notify.success(summary);
    } catch (err: unknown) {
      if (source !== useModelStore.getState().catalogSource) return;
      const failedText = s.modelsTestFailed;
      setOfficialTestSummaryText(failedText);
      setIsOfficialTestSuccess(false);
      notify.error(maskTestNotice(fillTemplate(s.modelsLabelValue, { label: failedText, value: readErrorMessage(err) || s.modelsOfficialTestUnknown })));
    } finally {
      setIsTestingOfficial(false);
    }
  }, [s]);

  return {
    isTestingOfficial, officialTestSummaryText, setOfficialTestSummaryText,
    isOfficialTestSuccess, handleTestOfficialConnection,
  };
}

// 批量连通测试与失败重试互斥，结束时只移除本次占用的服务商。
function beginProviderTest(providerId: string, update: ProbeState['setProviderTestingIds']) {
  let acquired = false;
  update((prev) => {
    if (prev.has(providerId)) return prev;
    acquired = true;
    return new Set(prev).add(providerId);
  });
  if (!acquired) return null;
  return () => update((prev) => {
    const next = new Set(prev);
    next.delete(providerId);
    return next;
  });
}

function useProviderBatchTest(s: I18nDictionary, probes: ProbeState) {
  const { setModelTestStatuses, setProviderTestingIds } = probes;

  const handleTestProvider = useCallback(async (providerId: string, pendingBindingIds: string[] = []) => {
    const finish = beginProviderTest(providerId, setProviderTestingIds);
    if (!finish) return;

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
    notify.info(s.modelsTestingProvider);
    const returnedIds = new Set<string>();
    try {
      const results = await StudioApi.testProviderModels(providerId);
      if (!results?.length) {
        notify.info(s.modelsNoTestableModels);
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
          notify.success(formatMessage(s, 'modelsBatchPassed', { count: appliedCount }));
        } else {
          notify.warning(fillTemplate(s.modelsBatchSummary, { passed: successCount, failed: appliedCount - successCount }));
        }
      }
    } catch (err: unknown) {
      notify.error(maskTestNotice(fillTemplate(s.modelsBatchError, { error: readErrorMessage(err) || s.commonUnknownError })));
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
      finish();
    }
  }, [s, setModelTestStatuses, setProviderTestingIds]);

  return handleTestProvider;
}

// 手动测试与失败重试共用同一请求和耗时回退。批量 API 的原始结果单独保留。
async function testModelBinding(s: I18nDictionary, model: ProviderModelBinding): Promise<ModelTestStatus> {
  const bindingId = model.binding_id;
  const startTime = performance.now();
  try {
    const result = await StudioApi.testModelConnection({
      binding_id: bindingId,
      model_id: model.provider_model_id,
    });
    return toModelTestStatus(bindingId, result, Math.round(performance.now() - startTime), s.modelsTestNoResult);
  } catch (err: unknown) {
    return {
      bindingId,
      status: 'ERROR',
      latencyMs: Math.round(performance.now() - startTime),
      error: readErrorMessage(err) || s.modelsTestInterrupted,
    };
  }
}

function useSingleModelTest(s: I18nDictionary, probes: ProbeState) {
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
    const status = await testModelBinding(s, model);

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
      notify.success(maskTestNotice(fillTemplate(s.modelsConnectionPassed, { model: modelLabel, latency: latencyLabel })));
    } else {
      const errorMessage = status.error || s.modelsTestNoResult;
      setFailureDetail({
        bindingId,
        modelName: modelLabel,
        errorMessage,
        statusCode: status.statusCode ?? undefined,
        latencyMs: status.latencyMs ?? undefined,
        onRetry: () => handleTestSingleModel(model),
      });
      notify.error(maskTestNotice(fillTemplate(s.modelsConnectionError, { model: modelLabel, error: errorMessage })));
    }
  }, [s, setFailureDetail, setModelTestStatuses]);

  const handleOpenTestFailure = useCallback((model: ProviderModelBinding, status: ModelTestStatus) => {
    const bindingId = model.binding_id;
    if (status.status !== 'ERROR' || modelStatusesRef.current[bindingId] !== status) return;
    setFailureDetail({
      bindingId,
      modelName: model.display_name || model.provider_model_id,
      errorMessage: status.error ?? s.modelsTestNoResult,
      statusCode: status.statusCode ?? undefined,
      latencyMs: status.latencyMs ?? undefined,
      onRetry: () => {
        if (modelStatusesRef.current[bindingId] === status) return handleTestSingleModel(model);
      },
    });
  }, [handleTestSingleModel, modelStatusesRef, s.modelsTestNoResult, setFailureDetail]);

  return { handleTestSingleModel, handleOpenTestFailure };
}

function useCapabilityTest(kind: 'tools' | 'fast', s: I18nDictionary, probes: ProbeState) {
  const { inputs, currentInputsRef, failureDetailRef, setFailureDetail } = probes;
  const fast = kind === 'fast';
  const statuses = fast ? probes.fastStatusesRef : probes.toolStatusesRef;
  const update = fast ? probes.setFastTestStatuses : probes.setToolTestStatuses;
  const isValid = fast ? sameFastProbeInput : sameProbeInput;
  const failureFlag = fast ? 'isFastTest' : 'isToolTest';
  const fallbackError = fast ? s.modelsFastTestNoResult : s.modelsToolTestNoResult;
  const failedLabel = fast ? s.modelsFastTestFailed : s.modelsToolTestFailed;

  const run = useCallback(async (model: ProviderModelBinding) => {
    const bindingId = model.binding_id;
    if (!isValid(inputs, currentInputsRef.current, bindingId) || statuses.current[bindingId]?.status === 'PENDING') {
      return;
    }
    const detail = failureDetailRef.current;
    if (detail?.bindingId === bindingId && detail[failureFlag]) setFailureDetail(null);
    const pending: ModelTestStatus = { bindingId, status: 'PENDING' };
    update((prev) => ({ ...prev, [bindingId]: pending }));

    const startTime = performance.now();
    let status: ModelTestStatus;
    try {
      const result = await StudioApi.testModelConnection(fast
        ? { binding_id: bindingId, check_fast: true }
        : { binding_id: bindingId, check_tools: true, tool_probe_stream: true });
      const elapsed = Math.round(performance.now() - startTime);
      status = toModelTestStatus(bindingId, result, elapsed, result?.message || fallbackError);
    } catch (err: unknown) {
      status = {
        bindingId,
        status: 'ERROR',
        latencyMs: Math.round(performance.now() - startTime),
        error: readErrorMessage(err) || fallbackError,
      };
    }

    if (statuses.current[bindingId] !== pending) return;
    update((prev) => ({ ...prev, [bindingId]: status }));
    const label = model.display_name || model.provider_model_id;
    if (status.status === 'ERROR') {
      notify.error(maskTestNotice(fillTemplate(s.modelsCapabilityTestError, {
        model: label, test: failedLabel, error: status.error || fallbackError,
      })));
    } else if (fast) {
      const tierSummary = status.serviceTierStatus === 'confirmed'
        ? s.modelsFastTestConfirmed
        : status.serviceTierStatus === 'default'
          ? s.modelsFastTestDefaultEcho
          : status.serviceTierStatus === 'other' && status.responseServiceTier
            ? fillTemplate(s.modelsFastTestOtherTier, { tier: status.responseServiceTier })
            : status.serviceTierStatus === 'unreported'
              ? s.modelsFastTestUnreported
              : status.message || s.modelsFastTestConfirmed;
      const tier = status.responseServiceTier;
      const detail = tier && !tierSummary.toLowerCase().includes(tier.toLowerCase())
        ? `${tierSummary} (${tier})`
        : tierSummary;
      const message = maskTestNotice(`${label} · ${detail}`);
      if (status.serviceTierStatus === 'confirmed') notify.success(message);
      else notify.warning(message);
    }
  }, [currentInputsRef, failedLabel, failureDetailRef, failureFlag, fallbackError, fast, inputs, isValid, s, setFailureDetail, statuses, update]);

  const openFailure = useCallback((model: ProviderModelBinding, status: ModelTestStatus) => {
    const bindingId = model.binding_id;
    if (status.status !== 'ERROR' || statuses.current[bindingId] !== status) return;
    setFailureDetail({
      bindingId,
      modelName: model.display_name || model.provider_model_id,
      errorMessage: status.error || fallbackError,
      statusCode: status.statusCode ?? undefined,
      latencyMs: status.latencyMs ?? undefined,
      [failureFlag]: true,
      onRetry: () => {
        if (statuses.current[bindingId] === status) return run(model);
      },
    });
  }, [failureFlag, fallbackError, run, setFailureDetail, statuses]);

  return { run, openFailure };
}

function useFailedModelRetry(s: I18nDictionary, probes: ProbeState) {
  const { modelStatusesRef, setModelTestStatuses, setProviderTestingIds, setProviderRetryProgress } = probes;

  const handleRetryFailedModels = useCallback(async (providerId: string, failedModels: ProviderModelBinding[]) => {
    if (failedModels.length === 0) return;
    const finish = beginProviderTest(providerId, setProviderTestingIds);
    if (!finish) return;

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
        let status: ModelTestStatus;
        try {
          status = await testModelBinding(s, model);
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
        notify.success(formatMessage(s, 'modelsRetryRecovered', { count: total }));
      } else {
        notify.warning(fillTemplate(s.modelsRetrySummary, { passed: recoveredCount, failed: total - recoveredCount }));
      }
    } finally {
      setProviderRetryProgress((prev) => {
        const next = { ...prev };
        delete next[providerId];
        return next;
      });
      finish();
    }
  }, [modelStatusesRef, s, setModelTestStatuses, setProviderRetryProgress, setProviderTestingIds]);

  return handleRetryFailedModels;
}

export function useModelConnectionTests(
  s: I18nDictionary,
  config: ProbeConfig | null,
) {
  const probes = useProviderProbeState(config);
  const official = useOfficialConnectionTest(s);
  const testProvider = useProviderBatchTest(s, probes);
  const single = useSingleModelTest(s, probes);
  const toolCall = useCapabilityTest('tools', s, probes);
  const fastTest = useCapabilityTest('fast', s, probes);
  const retryFailedModels = useFailedModelRetry(s, probes);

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
    handleTestTools: toolCall.run,
    handleOpenToolTestFailure: toolCall.openFailure,
    handleTestFast: fastTest.run,
    handleOpenFastTestFailure: fastTest.openFailure,
    handleTestProvider: testProvider,
    handleRetryFailedModels: retryFailedModels,
  };
}
