/** 对齐 CMP ActivityLogRowUiModel：关闭隐私时展示原值，开启时脱敏。 */
export function displayActivityEmail(
  email: string | null | undefined,
  isPrivacyMode: boolean,
  fallback: string
): string {
  if (!email) return fallback;
  if (!isPrivacyMode) return email;
  const at = email.indexOf('@');
  if (at <= 0) return '***';
  const prefix = email.slice(0, at);
  const maskedPrefix = prefix.length <= 3 ? `${prefix.slice(0, 1)}***` : `${prefix.slice(0, 3)}***`;
  return maskedPrefix + email.slice(at);
}

/** 工具调用摘要可能嵌有邮箱，按活动日志已有的邮箱脱敏口径展示。 */
export function maskActivityTextEmails(text: string, enabled: boolean): string {
  if (!enabled) return text;
  return text.replace(
    /[A-Z0-9.!#$%&'*+/=?^_`{|}~-]+@[A-Z0-9-]+(?:\.[A-Z0-9-]+)+/gi,
    (email) => displayActivityEmail(email, true, email),
  );
}
