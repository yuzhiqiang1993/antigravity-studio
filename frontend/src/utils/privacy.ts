/**
 * 统一敏感信息脱敏工具库。
 */

/**
 * 邮箱脱敏：保留前缀首部字符，其余部分用掩码隐藏。
 * 兼容 null/undefined、空字符串与异常输入。
 */
export function maskEmail(email: string | null | undefined): string {
  const value = String(email ?? '').trim();
  if (!value) return '';
  const atIndex = value.indexOf('@');
  if (atIndex <= 0) return '***';
  const prefix = value.slice(0, atIndex);
  const domain = value.slice(atIndex);
  const visibleLength = prefix.length <= 3 ? 1 : 3;
  return `${prefix.slice(0, visibleLength)}***${domain}`;
}

/**
 * 幂等邮箱脱敏：非邮箱文本原样返回，已含 `*` 的脱敏邮箱不再二次打码。
 */
export function maskOverviewEmail(account: string): string {
  const value = String(account ?? '');
  if (!value.includes('@')) return value;
  if (value.slice(0, value.indexOf('@')).includes('*')) return value;
  return maskEmail(value);
}

/** 中枢播报还会收到单段域名和已脱敏的邮箱，同一条播报可多次经过展示层。 */
export function maskOverviewTextEmails(text: string, enabled: boolean): string {
  return enabled ? text.replace(/[A-Z0-9.!#$%&'*+/=?^_`{|}~-]+@[A-Z0-9-]+(?:\.[A-Z0-9-]+)*/gi, maskOverviewEmail) : text;
}

/**
 * 根据隐私模式开关决定是否展示脱敏邮箱
 */
export function displayMaskedEmail(
  email: string | null | undefined,
  isPrivacyMode: boolean,
  fallback: string = ''
): string {
  if (!email) return fallback;
  if (!isPrivacyMode) return email;
  return maskEmail(email);
}

/**
 * 对长文本中可能嵌入的邮箱地址进行批量正则脱敏
 */
export function maskTextEmails(text: string, enabled: boolean): string {
  if (!enabled || !text) return text;
  return text.replace(
    /[A-Z0-9.!#$%&'*+/=?^_`{|}~-]+@[A-Z0-9-]+(?:\.[A-Z0-9-]+)+/gi,
    (email) => maskEmail(email)
  );
}

/**
 * 隐私模式下，短名称全部遮盖，超过四个字符的工作区名保留首尾各两个字符。
 */
export function maskWorkspaceName(name: string, isPrivacyMode: boolean): string {
  if (!isPrivacyMode || !name) return name;
  const trimmed = name.trim();
  if (trimmed.length <= 4) return '***';
  return `${trimmed.slice(0, 2)}***${trimmed.slice(-2)}`;
}
