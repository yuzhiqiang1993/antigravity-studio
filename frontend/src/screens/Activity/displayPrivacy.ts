/** 对齐 CMP ActivityLogRowUiModel：关闭隐私时展示原值，开启时脱敏。 */
export function displayActivityEmail(
  email: string | null | undefined,
  isPrivacyMode: boolean,
  fallback: string = ''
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
  if (!enabled || !text) return text;
  return text.replace(
    /[A-Z0-9.!#$%&'*+/=?^_`{|}~-]+@[A-Z0-9-]+(?:\.[A-Z0-9-]+)+/gi,
    (email) => displayActivityEmail(email, true, email),
  );
}

/** 对项目/工作区名称进行脱敏，例如 antigravity-studio-core -> an***re，方便截图分享。 */
export function maskActivityProject(
  name: string | null | undefined,
  isPrivacyMode: boolean
): string | undefined {
  if (!name) return undefined;
  if (!isPrivacyMode) return name;
  const trimmed = name.trim();
  if (trimmed.length <= 4) return '***';
  return `${trimmed.slice(0, 2)}***${trimmed.slice(-2)}`;
}

/** 对会话标题进行脱敏，例如 模型额度与配置分析 -> 模***析，方便截图分享。 */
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

/** 对会话 ID 进行脱敏，例如 e0992ac6-ca9a-453b-b93d-2ecc993ae551 -> e099***e551 */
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
