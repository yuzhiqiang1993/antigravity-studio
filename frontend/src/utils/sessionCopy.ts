import { useSessionStore } from '../stores/useSessionStore';
import { useThemeStore } from '../stores/useThemeStore';

/** 优先使用给定路径，再尝试从会话索引取值；找不到路径时只复制 ID。 */
export function formatSessionCopyText(sessionId: string, explicitPath?: string): string {
  if (!sessionId) return '';
  const trimmed = sessionId.trim();
  const pathLabel = useThemeStore.getState().language === 'en-US' ? 'Path' : '路径';
  const explicit = explicitPath?.trim();
  if (explicit) {
    return `${trimmed} (${pathLabel}: ${explicit})`;
  }
  const sessions = useSessionStore.getState().sessions;
  const match = sessions.find((s) => s.id === trimmed);
  if (match?.brain_path) {
    return `${trimmed} (${pathLabel}: ${match.brain_path})`;
  }
  // 若内存中尚未命中该会话，尝试根据其他会话的 brain_path 根目录推导完整路径
  const sampleWithBrain = sessions.find((s) => s.brain_path && s.brain_path.includes(s.id));
  if (sampleWithBrain?.brain_path) {
    const idx = sampleWithBrain.brain_path.lastIndexOf(sampleWithBrain.id);
    const baseDir = sampleWithBrain.brain_path.substring(0, idx);
    return `${trimmed} (${pathLabel}: ${baseDir}${trimmed})`;
  }
  return trimmed;
}
