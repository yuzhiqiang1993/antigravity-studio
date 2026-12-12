import { useCallback, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { shallow } from 'zustand/shallow';
import { stripContextWindowSuffix } from '../../../domain/model/grouping';
import type {
  AppConfig,
  FastTestStatuses,
  ModelTestFailureDetail,
  ModelTestStatus,
  ToolTestStatuses,
} from '../../../domain/model/types';

export type ProbeConfig = Pick<AppConfig, 'providers' | 'provider_model_bindings' | 'outbound_proxy'>;

function buildProbeInputs(config: ProbeConfig | null) {
  const proxy = config?.outbound_proxy;
  const outboundKey = JSON.stringify({
    mode: proxy?.mode || 'auto',
    protocol: proxy?.protocol || '',
    host: proxy?.host?.trim() || '',
    port: proxy?.port ?? 0,
    username: proxy?.auth?.username?.trim() || '',
    password: proxy?.auth?.password ?? '',
    fallback: Boolean(proxy?.fallback_to_direct),
  });
  const providerMap = new Map((config?.providers ?? []).map((provider) => [provider.id, {
    fields: [
      provider.protocol,
      provider.base_url.trim().replace(/\/+$/, ''),
      provider.generate_endpoint?.trim() || '',
      provider.api_key?.trim() || '',
      provider.credentials_file?.trim() || '',
      provider.gcp_project_id?.trim() || '',
      provider.gcp_location?.trim() || '',
      provider.request_timeout_ms ?? 0,
    ],
    headers: provider.headers ?? {},
    headerOverrides: provider.header_overrides ?? {},
  }]));
  const byBinding = new Map((config?.provider_model_bindings ?? []).flatMap((binding) => {
    const provider = providerMap.get(binding.provider_config_id);
    return provider ? [[binding.binding_id, {
      providerId: binding.provider_config_id,
      modelId: stripContextWindowSuffix(binding.provider_model_id),
      showFast: Boolean(binding.show_fast),
      provider,
    }] as const] : [];
  }));
  return { byBinding, outboundKey };
}

type ProbeInputs = ReturnType<typeof buildProbeInputs>;

export function sameProbeInput(before: ProbeInputs, after: ProbeInputs, bindingId: string): boolean {
  const prev = before.byBinding.get(bindingId);
  const next = after.byBinding.get(bindingId);
  return Boolean(
    prev && next &&
    before.outboundKey === after.outboundKey &&
    prev.providerId === next.providerId &&
    prev.modelId === next.modelId &&
    shallow(prev.provider.fields, next.provider.fields) &&
    shallow(prev.provider.headers, next.provider.headers) &&
    shallow(prev.provider.headerOverrides, next.provider.headerOverrides),
  );
}

export function sameFastProbeInput(before: ProbeInputs, after: ProbeInputs, bindingId: string): boolean {
  const next = after.byBinding.get(bindingId);
  return Boolean(next?.showFast && sameProbeInput(before, after, bindingId));
}

// 同一轮渲染内可能连续发起多个探测。先同步更新 ref，让下一次调用能看到刚登记的 PENDING。
function useProbeValue<T extends object>(initial: T | (() => T)) {
  const [value, setValue] = useState<T>(initial);
  const current = useRef(value);
  const update = useCallback((updater: (prev: T) => T) => {
    const next = updater(current.current);
    if (next !== current.current) {
      current.current = next;
      setValue(next);
    }
  }, []);
  return [value, current, update] as const;
}

function filterValidStatuses(
  statuses: Record<string, ModelTestStatus>,
  previous: ProbeInputs,
  next: ProbeInputs,
  isValid = sameProbeInput,
): Record<string, ModelTestStatus> {
  const entries = Object.entries(statuses);
  const kept = entries.filter(([bindingId]) => isValid(previous, next, bindingId));
  return kept.length === entries.length ? statuses : Object.fromEntries(kept);
}

export function useProviderProbeState(config: ProbeConfig | null) {
  const hasConfig = Boolean(config);
  const providers = config?.providers;
  const bindings = config?.provider_model_bindings;
  const proxy = config?.outbound_proxy;
  const inputs = useMemo(
    () => buildProbeInputs(hasConfig ? { providers: providers ?? [], provider_model_bindings: bindings ?? [], outbound_proxy: proxy! } : null),
    [hasConfig, providers, bindings, proxy],
  );
  const currentInputsRef = useRef(inputs);

  const [modelTestStatuses, modelStatusesRef, setModelTestStatuses] = useProbeValue<Record<string, ModelTestStatus>>({});
  const [toolTestStatuses, toolStatusesRef, setToolTestStatuses] = useProbeValue<ToolTestStatuses>({});
  const [fastTestStatuses, fastStatusesRef, setFastTestStatuses] = useProbeValue<FastTestStatuses>({});
  const [providerTestingIds, , setProviderTestingIds] = useProbeValue(() => new Set<string>());
  const [providerRetryProgress, setProviderRetryProgress] = useState<Record<string, { done: number; total: number }>>({});
  const [failureDetail, setFailureDetailState] = useState<ModelTestFailureDetail | null>(null);
  const failureDetailRef = useRef<ModelTestFailureDetail | null>(null);
  const setFailureDetail = useCallback((detail: ModelTestFailureDetail | null) => {
    failureDetailRef.current = detail;
    setFailureDetailState(detail);
  }, []);

  useLayoutEffect(() => {
    const previous = currentInputsRef.current;
    if (previous === inputs) return;
    currentInputsRef.current = inputs;

    setModelTestStatuses((prev) => filterValidStatuses(prev, previous, inputs));
    setToolTestStatuses((prev) => filterValidStatuses(prev, previous, inputs));
    setFastTestStatuses((prev) => filterValidStatuses(prev, previous, inputs, sameFastProbeInput));

    const detail = failureDetailRef.current;
    const isValid = detail?.isFastTest ? sameFastProbeInput : sameProbeInput;
    if (detail && !isValid(previous, inputs, detail.bindingId)) {
      setFailureDetail(null);
    }
  }, [inputs, setModelTestStatuses, setToolTestStatuses, setFastTestStatuses, setFailureDetail]);

  return {
    inputs, currentInputsRef,
    modelTestStatuses, modelStatusesRef, setModelTestStatuses,
    toolTestStatuses, toolStatusesRef, setToolTestStatuses,
    fastTestStatuses, fastStatusesRef, setFastTestStatuses,
    providerTestingIds, setProviderTestingIds,
    providerRetryProgress, setProviderRetryProgress,
    failureDetail, failureDetailRef, setFailureDetail,
  };
}

export type ProbeState = ReturnType<typeof useProviderProbeState>;
