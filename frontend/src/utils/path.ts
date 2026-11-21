/**
 * 工作区与文件路径归一化工具（全仓共享纯函数，不依赖业务 Screen）。
 */

export const UNCATEGORIZED_WORKSPACE_KEY = '__uncategorized__';

/**
 * 归一化工作区路径：去掉尾部斜杠、统一分隔符。
 */
export function sanitizeWorkspacePath(raw: string): string {
  if (!raw) return '';
  let p = raw.trim().replace(/\\/g, '/');
  // Windows 盘符统一为大写
  if (/^[a-z]:\//.test(p)) {
    p = p[0].toUpperCase() + p.slice(1);
  }
  // 去掉尾部斜杠（保留根路径 `/`）
  while (p.length > 1 && p.endsWith('/')) {
    p = p.slice(0, -1);
  }
  return p;
}

/**
 * 归一化工作区分组 key。空路径归入未归类工作区。
 */
export function normalizeWorkspaceKey(raw: string): string {
  const cleaned = sanitizeWorkspacePath(raw);
  return cleaned === '' ? UNCATEGORIZED_WORKSPACE_KEY : cleaned;
}

/**
 * 取工作区路径最后一段作为展示名。
 */
export function workspaceFileName(path: string): string {
  const cleaned = sanitizeWorkspacePath(path);
  if (cleaned === '' || cleaned === UNCATEGORIZED_WORKSPACE_KEY) return '';
  const segments = cleaned.split('/').filter(Boolean);
  return segments.length > 0 ? segments[segments.length - 1] : cleaned;
}
