import type { TierFilterValue } from './tierResolver';

/**
 * 各订阅分组的强调色。
 *
 * 单独成文件，避免与组件文件混导出导致 Fast Refresh 失效。
 */
export function tierGroupTone(value: TierFilterValue): string {
  switch (value) {
    case 'POOL':
      return 'var(--studio-status-success)';
    case 'ULTRA':
      return 'var(--studio-tier-ultra-accent)';
    case 'PRO':
      return 'var(--studio-tier-pro-accent)';
    case 'FREE':
      return 'var(--studio-text-secondary)';
    case 'UNAVAILABLE':
      return 'var(--studio-text-error)';
    case 'UNKNOWN':
      return 'var(--studio-text-muted)';
    default:
      return 'var(--studio-text-accent)';
  }
}
