import { displayMaskedEmail, maskTextEmails, maskWorkspaceName } from '../../utils/privacy.ts';

/** 关闭隐私时展示原值，开启时脱敏。 */
export function displayActivityEmail(
  email: string | null | undefined,
  isPrivacyMode: boolean,
  fallback: string = ''
): string {
  return displayMaskedEmail(email, isPrivacyMode, fallback);
}

/** 工具调用摘要可能嵌有邮箱，按活动日志已有的邮箱脱敏口径展示。 */
export function maskActivityTextEmails(text: string, enabled: boolean): string {
  return maskTextEmails(text, enabled);
}

/** 活动日志沿用工作区名称的遮盖规则。 */
export function maskActivityProject(
  name: string | null | undefined,
  isPrivacyMode: boolean
): string | undefined {
  if (!name) return undefined;
  return maskWorkspaceName(name, isPrivacyMode);
}

/** 短标题全部遮盖，较长标题保留首尾各两个字符。 */
export function maskActivityTitle(
  title: string | null | undefined,
  isPrivacyMode: boolean
): string | undefined {
  if (!title) return undefined;
  if (!isPrivacyMode) return title;
  const trimmed = title.trim();
  if (trimmed.length <= 4) return '***';
  return `${trimmed.slice(0, 2)}***${trimmed.slice(-2)}`;
}

/** 较长的会话 ID 保留首尾各四个字符，便于区分记录。 */
export function maskActivitySessionId(
  id: string | null | undefined,
  isPrivacyMode: boolean
): string | undefined {
  if (!id) return undefined;
  if (!isPrivacyMode) return id;
  const trimmed = id.trim();
  if (trimmed.length <= 8) return '***';
  return `${trimmed.slice(0, 4)}***${trimmed.slice(-4)}`;
}
