/**
 * 首个有效输出的耗时：优先首字，缺失时回退首文本。
 *
 * 238`（`firstTokenMs ?: firstTextMs`）。
 * 0 仍是 Go 历史数据的“未观测”哨兵，所以只有 >0 才视为有效值。
 */
export function activityFirstOutputMs(log: {
  first_token_ms?: number | null;
  first_text_ms?: number | null;
}): number | null {
  if (log.first_token_ms != null && log.first_token_ms > 0) return log.first_token_ms;
  if (log.first_text_ms != null && log.first_text_ms > 0) return log.first_text_ms;
  return null;
}

/**
 * 可信的生成速率：只接受 Version 5 且无不可测原因的样本。
 *
 * 99-103`，避免把历史 v4 口径或缓冲倾泻值
 * 当成当前生成速率展示。
 */
export function activityGenerationTps(log: {
  tokens_per_second?: number | null;
  speed_metrics_version?: number | null;
  speed_unmeasurable_reason?: string | null;
}): number | null {
  const tps = log.tokens_per_second;
  if (tps == null || !Number.isFinite(tps) || tps <= 0) return null;
  if (log.speed_metrics_version !== 5) return null;
  if (log.speed_unmeasurable_reason) return null;
  return tps;
}

export function parseActivitySpeedMeta(raw?: string | null): {
  speedPrecision: string;
  usageComplete: boolean | null;
} {
  if (!raw || raw.trim() === '') return { speedPrecision: '', usageComplete: null };
  try {
    const parsed = JSON.parse(raw) as Record<string, unknown>;
    const speedPrecision =
      typeof parsed.speed_precision === 'string' ? parsed.speed_precision.trim() : '';
    const usageComplete =
      typeof parsed.usage_complete === 'boolean' ? parsed.usage_complete : null;
    return { speedPrecision, usageComplete };
  } catch {
    return { speedPrecision: '', usageComplete: null };
  }
}

/**
 * 判断有效 V5 速率样本是否属于成块交付估算（需展示 `≈` 前缀）。
 * 与后端 store.IsActivitySpeedEstimated 严格同源。
 */
export function isActivitySpeedEstimated(log: {
  extra_metadata_json?: string | null;
  reasoning_tokens?: number | null;
  first_chunk_performance_tokens?: number | null;
  is_official_passthrough?: boolean | null;
  tool_call_name?: string | null;
}): boolean {
  const { speedPrecision, usageComplete } = parseActivitySpeedMeta(log.extra_metadata_json);
  if (speedPrecision === 'exact') return false;
  if (speedPrecision === 'estimated') return true;
  if (usageComplete !== true) return true;
  if ((log.reasoning_tokens ?? 0) > 0) return true;
  const fc = log.first_chunk_performance_tokens;
  if (fc == null || fc < 1 || fc > 2) return true;
  if (log.is_official_passthrough && Boolean(log.tool_call_name?.trim())) return true;
  return false;
}

/**
 * 端到端有效速率：上游总生成 Token（output + reasoning）÷ 请求总耗时。
 * 显式标记 usage_complete=false 的残缺/估算记录不参与计算。
 */
export function activityThroughputTps(log: {
  output_tokens?: number | null;
  reasoning_tokens?: number | null;
  duration_ms?: number | null;
  extra_metadata_json?: string | null;
}): number | null {
  const duration = log.duration_ms;
  if (duration == null || !Number.isFinite(duration) || duration <= 0) return null;
  const { usageComplete } = parseActivitySpeedMeta(log.extra_metadata_json);
  if (usageComplete === false) return null;
  const out = log.output_tokens != null && log.output_tokens > 0 ? log.output_tokens : 0;
  const reas = log.reasoning_tokens != null && log.reasoning_tokens > 0 ? log.reasoning_tokens : 0;
  const totalGenerated = out + reas;
  if (totalGenerated <= 0) return null;
  const tps = (totalGenerated * 1000) / duration;
  return Number.isFinite(tps) && tps > 0 ? tps : null;
}

/** 标准数学中位数（P50），与后端 store.MedianSortedFloat64 一致。 */
export function medianOfNumbers(values: readonly number[]): number | null {
  if (values.length === 0) return null;
  const sorted = [...values].sort((a, b) => a - b);
  const mid = Math.floor(sorted.length / 2);
  return sorted.length % 2 === 1 ? sorted[mid] : (sorted[mid - 1] + sorted[mid]) / 2;
}

/** 在精确桶与估算桶之间选出样本数占优的主展示 P50（同样本数时精确优先）。 */
export function pickPrimarySplitP50Tps(
  exactP50?: number | null,
  exactSamples = 0,
  estimatedP50?: number | null,
  estimatedSamples = 0,
): { value: number; isEstimated: boolean; sampleCount: number } | null {
  const hasExact = exactSamples > 0 && exactP50 != null && Number.isFinite(exactP50) && exactP50 > 0;
  const hasEst =
    estimatedSamples > 0 && estimatedP50 != null && Number.isFinite(estimatedP50) && estimatedP50 > 0;
  if (hasExact && (!hasEst || exactSamples >= estimatedSamples)) {
    return { value: exactP50!, isEstimated: false, sampleCount: exactSamples };
  }
  if (hasEst) {
    return { value: estimatedP50!, isEstimated: true, sampleCount: estimatedSamples };
  }
  return null;
}

export function selectionReason(raw: string, target: string, en: boolean): string {
  switch (raw.trim()) {
    case 'Selected by earliest weekly reset priority':
      return en ? `Assigned to ${target} by weekly reset order` : `按周额度刷新时间，分配给 ${target}`;
    case 'Reused sticky session binding':
    case 'Reused existing sticky session binding':
    case 'Auxiliary task reused existing sticky session binding':
    case 'Auxiliary task reused session binding from another family':
      return en ? `Keeping the session account: ${target}` : `沿用当前绑定的账号：${target}`;
    case 'Bound new sticky session to account':
      return en ? `Session bound to ${target}` : `已为当前会话绑定账号：${target}`;
    case 'Selected primary host account':
      return en ? `Using host account: ${target}` : `优先使用客户端登录账号：${target}`;
    case 'Relay disabled or single account':
      return en ? `Using account directly: ${target}` : `直接使用账号：${target}`;
    case 'Relay disabled; keep host account':
      return en ? `Relay disabled, using host account: ${target}` : `未开启账号轮换，使用客户端账号：${target}`;
    case 'Primary unavailable; failover relayed to optimal backup account':
      // Selecting a backup proves neither quota exhaustion nor a particular failure cause.
      return en ? `Backup account selected: ${target}` : `主账号暂不可用，切至备用账号：${target}`;
    case 'Keep current relay serving account':
    case 'Keep current relay serving account after failure':
      return en ? `Continuing with backup account: ${target}` : `继续使用备用账号：${target}`;
    case 'Failover relayed to next optimal backup account':
      return en ? `Retrying with backup account: ${target}` : `遇到错误自动重试，改用备用账号：${target}`;
    case 'Restored primary host account after failure':
      return en ? `Returned to host account: ${target}` : `主账号已恢复，切回客户端账号：${target}`;
    case 'Auxiliary task selected without occupying a new session binding':
      return en ? `Auxiliary request assigned to ${target}` : `辅助轻量请求，分配给 ${target}`;
    case 'Fallback to first eligible candidate':
      return en ? `Eligible account selected: ${target}` : `分配给可用账号：${target}`;
    case 'Last-gasp fallback while all accounts are cooling down or circuit-open':
    case 'Last-gasp fallback to host account with remaining 5h quota':
    case 'Last-gasp fallback to backup with largest remaining 5h quota':
      return en ? `Fallback account selected: ${target}` : `所有账号均在冷却中，使用保底账号：${target}`;
  }
  if (raw.startsWith('Inherited parent sticky session binding: ')) {
    return en ? `Following the parent session account: ${target}` : `继承父会话绑定的账号：${target}`;
  }
  if (/^Selected by SWRR \(weight=\d+\)$/.test(raw)) {
    return en ? `Round-robin account: ${target}` : `按负载均衡分配给 ${target}`;
  }
  if (/^Selected by SWRR after failure \(weight=\d+\)$/.test(raw)) {
    return en ? `Retry assigned by round robin: ${target}` : `遇到错误重试，按负载均衡分配给 ${target}`;
  }
  return en ? `Serving account: ${target}` : `由账号 ${target} 处理`;
}
