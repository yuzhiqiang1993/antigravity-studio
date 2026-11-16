/**
 * 首个有效输出的耗时：优先首字，缺失时回退首文本。
 *
 * 1:1 对齐 CMP `ActivityLogRowUiModel.kt:238`（`firstTokenMs ?: firstTextMs`）。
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
 * 1:1 对齐 CMP `ActivityMetrics.kt:99-103`，避免把历史 v4 口径或缓冲倾泻值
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
