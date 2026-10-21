export function formatTokens(tokens?: number | null): string {
  if (tokens === undefined || tokens === null) return '0';
  if (tokens >= 1_000_000) {
    return (tokens / 1_000_000).toFixed(1) + 'M';
  }
  if (tokens >= 1_000) {
    return (tokens / 1_000).toFixed(1) + 'k';
  }
  return tokens.toLocaleString();
}

export function formatDuration(ms?: number | null): string {
  if (ms === undefined || ms === null) return '-';
  if (ms < 1000) return `${ms}ms`;
  return `${(ms / 1000).toFixed(2)}s`;
}

export function formatTimestamp(timestampMs?: number | null): string {
  if (!timestampMs) return '-';
  const d = new Date(timestampMs);
  return d.toLocaleTimeString('zh-CN', { hour12: false }) + '.' + String(d.getMilliseconds()).padStart(3, '0');
}

export function formatDateTime(timestampMs?: number | null): string {
  if (!timestampMs) return '-';
  const d = new Date(timestampMs);
  return `${d.getMonth() + 1}/${d.getDate()} ${d.toLocaleTimeString('zh-CN', { hour12: false })}`;
}

export function formatResetCountdown(resetTimeMs?: number | null): string {
  if (!resetTimeMs) return '额度正常';
  const diff = resetTimeMs - Date.now();
  if (diff <= 0) return '已重置';
  const hours = Math.floor(diff / (1000 * 60 * 60));
  const minutes = Math.floor((diff % (1000 * 60 * 60)) / (1000 * 60));
  return `${hours}h ${minutes}m 后重置`;
}
