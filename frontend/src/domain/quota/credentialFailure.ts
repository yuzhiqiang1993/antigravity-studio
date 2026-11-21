import markers from '../../../../pkg/quota/credential_failure_markers.json' with { type: 'json' };

/** 与 quota.IsCredentialFailure 一样判读刷新错误原文；不据此写账号状态。 */
export function isCredentialFailureMessage(msg?: string | null): boolean {
  if (!msg) return false;
  const lower = msg.toLowerCase();
  return markers.some((marker) => lower.includes(marker));
}
