/**
 * GCP / Vertex AI 服务账号 JSON 客户端摘要解析（不向表单明文回显私钥）。
 */

export interface ParsedServiceAccountJson {
  clientEmail: string;
  projectId: string;
}

/** 仅在客户端解析拖入的服务账号 JSON 摘要，不在表单中明文回显私钥。 */
export function parseServiceAccountJson(raw: string): ParsedServiceAccountJson | null {
  const trimmed = raw.trim();
  if (!trimmed.startsWith('{')) return null;
  try {
    const parsed = JSON.parse(trimmed) as {
      type?: unknown;
      client_email?: unknown;
      private_key?: unknown;
      project_id?: unknown;
    };
    if (
      parsed.type !== 'service_account' ||
      typeof parsed.client_email !== 'string' ||
      !parsed.client_email.trim() ||
      typeof parsed.private_key !== 'string' ||
      !parsed.private_key.trim()
    ) {
      return null;
    }
    return {
      clientEmail: parsed.client_email.trim(),
      projectId: typeof parsed.project_id === 'string' ? parsed.project_id.trim() : '',
    };
  } catch {
    return null;
  }
}
