/** RPC 拒绝值也可能是普通对象；无 message 时由调用方选择原有的回退文案。 */
export function readErrorMessage(error: unknown): string | undefined {
  if (error == null || (typeof error !== 'object' && typeof error !== 'function') || !('message' in error)) return undefined;
  const message = error.message;
  return typeof message === 'string' ? message : message ? String(message) : undefined;
}
