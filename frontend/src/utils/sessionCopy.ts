import { useSessionStore } from '../stores/useSessionStore';

/**
 * 格式化会话 ID 复制文本（与会话管理卡片 100% 对齐）
 * 示例: e0992ac6-ca9a-453b-b93d-2ecc993ae551 (路径: /Users/fixture/.gemini/antigravity/brain/e0992ac6-ca9a-453b-b93d-2ecc993ae551)
 */
export function formatSessionCopyText(sessionId: string): string {
  if (!sessionId) return '';
  const trimmed = sessionId.trim();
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
