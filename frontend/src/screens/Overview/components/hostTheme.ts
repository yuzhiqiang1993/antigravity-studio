import type { HostKey } from '../../../domain/topology/types';

/** 未分配会话色时，光缆和会话卡片共用各宿主的回传色。未知来源沿用 IDE 橙色。 */
export function hostReturnColor(hostType: HostKey | null, isDark: boolean): string {
  switch (hostType) {
    case 'app':
      return isDark ? '#93C5FD' : '#1D4ED8';
    case 'extension':
      return isDark ? '#C084FC' : '#6D28D9';
    case 'cli':
      return isDark ? '#6EE7B7' : '#047857';
    case 'ide':
    default:
      return isDark ? '#FDBA74' : '#C2410C';
  }
}

/**
 * 计算比当前主题色更深一个层次的流光颜色
 * - 浅色模式：主题色加深至 70%，在浅底上呈现对比鲜明的高级流光线；
 * - 深色模式：保持纯正饱满的高亮主题色。
 */
export function deeperServingStreamerColor(primaryHex: string, isDark: boolean): string {
  if (isDark) return primaryHex;
  const normalized = primaryHex.replace('#', '');
  if (normalized.length !== 6) return primaryHex;
  const scale = (channel: number) => Math.max(0, Math.min(255, Math.round(channel * 0.7)));
  const r = scale(Number.parseInt(normalized.slice(0, 2), 16));
  const g = scale(Number.parseInt(normalized.slice(2, 4), 16));
  const b = scale(Number.parseInt(normalized.slice(4, 6), 16));
  return `#${[r, g, b].map((v) => v.toString(16).padStart(2, '0')).join('')}`;
}
