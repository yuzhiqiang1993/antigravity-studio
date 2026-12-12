import { useCallback, useLayoutEffect, useRef, useState } from 'react';
import type { I18nDictionary } from '../../../i18n';
import { StudioApi } from '../../../ipc/bindings';
import { notify } from '../../../stores/useNotificationStore';
import { usePrivacyStore } from '../../../stores/usePrivacyStore';
import { readErrorMessage } from '../../../utils/errorMessage';
import { maskTextEmails } from '../../../utils/privacy';
import type {
  FastTestStatuses,
  ModelTestFailureDetail,
  ModelTestStatus,
  ProviderModelBinding,
} from '../../../domain/model/types';
import type { ModelTestResult } from '../../../types/ipc';

export interface FastProbeBridge<TInputs> {
  inputs: TInputs;
  currentInputsRef: React.MutableRefObject<TInputs>;
  isFastInputValid: (prev: TInputs, next: TInputs, bindingId: string) => boolean;
  toStatus: (
    bindingId: string,
    result: ModelTestResult | null | undefined,
    elapsed?: number,
    fallbackError?: string,
  ) => ModelTestStatus;
  failureDetailRef: React.MutableRefObject<ModelTestFailureDetail | null>;
  setFailureDetail: (detail: ModelTestFailureDetail | null) => void;
}

function maskNotice(message: string) {
  return maskTextEmails(message, usePrivacyStore.getState().isPrivacyMode);
}

export function useFastModelTest<TInputs>(
  s: Partial<Pick<I18nDictionary, 'modelsFastTestFailed' | 'modelsFastTestNoResult'>>,
  bridge: FastProbeBridge<TInputs>,
) {
  const { inputs, currentInputsRef, isFastInputValid, toStatus, failureDetailRef, setFailureDetail } = bridge;
  const [fastTestStatuses, setFastTestStatusesState] = useState<FastTestStatuses>({});
  const fastStatusesRef = useRef(fastTestStatuses);
  const previousInputsRef = useRef(inputs);

  const setFastTestStatuses = useCallback((updater: (prev: FastTestStatuses) => FastTestStatuses) => {
    const next = updater(fastStatusesRef.current);
    if (next !== fastStatusesRef.current) {
      fastStatusesRef.current = next;
      setFastTestStatusesState(next);
    }
  }, []);

  useLayoutEffect(() => {
    const previous = previousInputsRef.current;
    if (previous === inputs) return;
    previousInputsRef.current = inputs;
    const entries = Object.entries(fastStatusesRef.current);
    const kept = entries.filter(([bindingId]) => isFastInputValid(previous, inputs, bindingId));
    if (kept.length !== entries.length) {
      const next = Object.fromEntries(kept);
      fastStatusesRef.current = next;
      setFastTestStatusesState(next);
    }
    const detail = failureDetailRef.current;
    if (detail?.isFastTest && !isFastInputValid(previous, inputs, detail.bindingId)) {
      setFailureDetail(null);
    }
  }, [failureDetailRef, inputs, isFastInputValid, setFailureDetail]);

  const handleTestFast = useCallback(async (model: ProviderModelBinding) => {
    const bindingId = model.binding_id;
    if (
      !isFastInputValid(inputs, currentInputsRef.current, bindingId) ||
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
      status = toStatus(bindingId, res, elapsed, res?.message || fallbackError);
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
        notify.success(maskNotice(`${modelLabel} · ${summary}`));
      } else {
        notify.warning(maskNotice(`${modelLabel} · ${summary}`));
      }
      return;
    }
    const failedLabel = s.modelsFastTestFailed || 'Fast 测试失败';
    notify.error(maskNotice(`${modelLabel} · ${failedLabel}：${status.error || fallbackError}`));
  }, [
    currentInputsRef,
    failureDetailRef,
    inputs,
    isFastInputValid,
    s.modelsFastTestFailed,
    s.modelsFastTestNoResult,
    setFailureDetail,
    setFastTestStatuses,
    toStatus,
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
  }, [handleTestFast, s.modelsFastTestNoResult, setFailureDetail]);

  return { fastTestStatuses, handleTestFast, handleOpenFastTestFailure };
}
