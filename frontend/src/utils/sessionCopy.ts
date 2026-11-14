import { useSessionStore } from '../stores/useSessionStore';
import { copyTextToClipboard } from './clipboard';

/**
 * 格式化会话 ID 复制文本（与会话管理卡片 100% 对齐）
 * 示例: e0992ac6-ca9a-453b-b93d-2ecc993ae551 (路径: /Users/fixture/.gemini/antigravity/brain/e0992ac6-ca9a-453b-b93d-2ecc993ae551)
 */
export function formatSessionCopyText(sessionId: string, explicitPath?: string): string {
  if (!sessionId) return '';
  const trimmed = sessionId.trim();
  const explicit = explicitPath?.trim();
  if (explicit) {
    return `${trimmed} (路径: ${explicit})`;
  }
  const sessions = useSessionStore.getState().sessions;
  const match = sessions.find((s) => s.id === trimmed);
  if (match?.brain_path) {
    return `${trimmed} (路径: ${match.brain_path})`;
  }
  // 若内存中尚未命中该会话，尝试根据其他会话的 brain_path 根目录推导完整路径
  const sampleWithBrain = sessions.find((s) => s.brain_path && s.brain_path.includes(s.id));
  if (sampleWithBrain?.brain_path) {
    const idx = sampleWithBrain.brain_path.lastIndexOf(sampleWithBrain.id);
    const baseDir = sampleWithBrain.brain_path.substring(0, idx);
    return `${trimmed} (路径: ${baseDir}${trimmed})`;
  }
  return trimmed;
}

/**
 * 统一复制会话 ID（及归属目录路径）到剪贴板，供会话卡片、中枢拓扑栏与调用日志共同复用。
 */
export async function copySessionIdToClipboard(
  sessionId: string,
  options?: {
    explicitPath?: string;
    en?: boolean;
    notifySuccess?: boolean;
  },
): Promise<boolean> {
  const copyText = formatSessionCopyText(sessionId, options?.explicitPath);
  const successNotice =
    options?.notifySuccess === false
      ? undefined
      : options?.en
        ? 'Session ID and path copied to clipboard'
        : '已复制会话 ID 与路径到剪贴板';
  return copyTextToClipboard(copyText, successNotice);
}
