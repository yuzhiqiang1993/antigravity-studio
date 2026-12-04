import type { TierFilterValue } from '../../domain/quota/tierResolver';

/**
 * 各订阅分组的强调色。
 *
 * 单独成文件，避免与组件文件混导出导致 Fast Refresh 失效。
 */
export function tierGroupTone(value: TierFilterValue): string {
  switch (value) {
    case 'POOL':
      return 'var(--studio-status-success, #065F46)';
    case 'ULTRA':
      return 'var(--studio-tier-ultra-accent, #B45309)';
    case 'PRO':
      return 'var(--studio-tier-pro-accent, #4338CA)';
    case 'FREE':
      return 'var(--studio-text-secondary, #334155)';
    case 'UNAVAILABLE':
      return 'var(--studio-text-error, #7F1D1D)';
    case 'UNKNOWN':
      return 'var(--studio-text-muted, #4B5B70)';
    default:
      return 'var(--studio-text-accent, #075985)';
  }
}
