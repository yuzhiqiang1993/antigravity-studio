/** RPC 拒绝值也可能是普通对象；无 message 时由调用方选择原有的回退文案。 */
export function readErrorMessage(error: unknown): string | undefined {
  if (error == null || (typeof error !== 'object' && typeof error !== 'function') || !('message' in error)) return undefined;
  const message = error.message;
  return typeof message === 'string' ? message : message ? String(message) : undefined;
}

/** 提取非空错误信息；非对象或无 message 时支持字符串值与显式 fallback 兜底。 */
export function formatErrorMessage(error: unknown, fallback?: string): string {
  const msg = readErrorMessage(error)?.trim();
  if (msg) return msg;
  if (typeof error === 'string' && error.trim()) return error.trim();
  return fallback !== undefined ? fallback : String(error ?? '');
}
