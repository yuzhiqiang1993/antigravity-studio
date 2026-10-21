/** 对齐 CMP ActivityLogRowUiModel：关闭隐私时展示原值，开启时脱敏。 */
export function displayActivityEmail(
  email: string | null | undefined,
  isPrivacyMode: boolean,
  fallback: string
): string {
  if (!email) return fallback;
  if (!isPrivacyMode) return email;
  const at = email.indexOf('@');
  if (at <= 3) return email;
  return email.slice(0, 3) + '***' + email.slice(at);
}
