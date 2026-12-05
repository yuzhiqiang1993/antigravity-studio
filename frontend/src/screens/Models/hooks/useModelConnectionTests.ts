import { useCallback, useState } from 'react';
import type { I18nDictionary } from '../../../i18n';
import { StudioApi } from '../../../ipc/bindings';
import type { ModelTestResult } from '../../../types/ipc';
import { useModelStore } from '../../../stores/useModelStore';
import { readErrorMessage } from '../../../utils/errorMessage';
import { notify } from '../../../stores/useNotificationStore';
import { usePrivacyStore } from '../../../stores/usePrivacyStore';
import { maskTextEmails } from '../../../utils/privacy';
import { fillTemplate } from '../../../domain/model/providerUtils';
import type { ModelTestStatus, ProviderModelBinding } from '../../../domain/model/types';

function toModelTestStatus(
  bindingId: string,
  result: ModelTestResult | null | undefined,
  elapsed?: number,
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
      : isSuccess ? undefined : result?.error || '测试未返回明确成功结果',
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
          notify.success(`服务商全部 ${total} 款模型连通性测试通过！`);
        } else {
          notify.warning(`测试完成：${successCount} 款成功，${total - successCount} 款异常`);
        }
      } catch (err: unknown) {
        notify.error(`批量测试失败: ${readErrorMessage(err) || '未知错误'}`);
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
          notify.error(`模型「${modelLabel}」连通失败: ${error}`);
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
        notify.error(`测试异常: ${readErrorMessage(err) || '网络中断'}`);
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

  return handleRetryFailedModels;
}

export function useModelConnectionTests(
  s: Pick<I18nDictionary, 'modelsTestSuccess' | 'modelsTestFailed'>,
) {
  const probes = useProviderProbeState();
  const official = useOfficialConnectionTest(s);
  const testProvider = useProviderBatchTest(probes);
  const single = useSingleModelTest(probes);
  const retryFailedModels = useFailedModelRetry(probes);
  return {
    modelTestStatuses: probes.modelTestStatuses,
    providerTestingIds: probes.providerTestingIds,
    providerRetryProgress: probes.providerRetryProgress,
    ...official,
    ...single,
    handleTestProvider: testProvider,
    handleRetryFailedModels: retryFailedModels,
  };
}
