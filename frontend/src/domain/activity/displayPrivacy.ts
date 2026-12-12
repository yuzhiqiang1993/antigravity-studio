import { maskWorkspaceName } from '../../utils/privacy.ts';

export {
  displayMaskedEmail as displayActivityEmail,
  maskTextEmails as maskActivityTextEmails,
} from '../../utils/privacy.ts';

/** 工作区、会话标题和子任务沿用相同的首尾遮盖规则。空值不生成标签。 */
export function maskActivityLabel(value: string | null | undefined, isPrivacyMode: boolean): string | undefined {
  return value ? maskWorkspaceName(value, isPrivacyMode) : undefined;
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
