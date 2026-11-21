/** 紧凑 Token 展示（如 1.2M / 12.5k / 800），空值回退 `'0'`。 */
export function formatTokensCompact(tokens?: number | null): string {
  if (tokens === undefined || tokens === null) return '0';
  if (tokens >= 1_000_000) {
    return (tokens / 1_000_000).toFixed(1) + 'M';
  }
  if (tokens >= 1_000) {
    return (tokens / 1_000).toFixed(1) + 'k';
  }
  return tokens.toLocaleString();
}

/** 精确千分位 Token 展示（空值或负值返回 `'—'`）。 */
export function formatTokensExact(value?: number | null): string {
  return value == null || value < 0 ? '—' : value.toLocaleString('en-US');
}

/** 紧凑 Token 展示默认别名（兼容既有调用方）。 */
export const formatTokens = formatTokensCompact;

export function formatDuration(ms?: number | null): string {
  if (ms === undefined || ms === null) return '-';
  if (ms < 1000) return `${ms}ms`;
  return `${(ms / 1000).toFixed(2)}s`;
}

export function formatDateTime(timestampMs?: number | null): string {
  if (!timestampMs) return '-';
  const d = new Date(timestampMs);
  return `${d.getMonth() + 1}/${d.getDate()} ${d.toLocaleTimeString('zh-CN', { hour12: false })}`;
}

export function formatBytes(bytes?: number | null): string {
  if (bytes === undefined || bytes === null || !Number.isFinite(bytes) || bytes <= 0) {
    return '0 B';
  }
  if (bytes < 1024) return `${bytes.toFixed(0)} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}
