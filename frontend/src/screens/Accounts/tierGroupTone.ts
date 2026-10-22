import type { TierFilterValue } from './tierResolver';

/**
 * 各订阅分组的强调色。
 *
 * 单独成文件，避免与组件文件混导出导致 Fast Refresh 失效。
 */
export function tierGroupTone(value: TierFilterValue): string {
  switch (value) {
    case 'ULTRA':
      return 'var(--studio-status-warning, #92400E)';
    case 'PRO':
      return 'var(--md-sys-color-primary, #0284C7)';
    case 'FREE':
      return 'var(--studio-text-secondary, #334155)';
    case 'UNAVAILABLE':
      return 'var(--studio-status-error, #B91C1C)';
    case 'UNKNOWN':
      return 'var(--studio-text-muted, #64748B)';
    default:
      return 'var(--md-sys-color-primary, #0284C7)';
  }
}
