import type { NodeCheckResultGroup } from '../../domain/network/nodeCheckPresentation';

export const GROUP_DOT_COLOR: Record<NodeCheckResultGroup, string> = {
  passed: 'var(--studio-badge-success-dot)',
  failed: 'var(--studio-badge-error-dot)',
  region: 'var(--studio-badge-warning-dot)',
  pending: 'var(--studio-badge-neutral-dot)',
  unsupported: 'var(--md-sys-color-outline)',
  component: 'var(--studio-badge-warning-dot)',
};

const warningBadge = 'border-[var(--studio-badge-warning-border)] bg-[var(--studio-badge-warning-bg)] text-[var(--studio-badge-warning-fg)]';
const GROUP_STATUS_BADGE: Record<NodeCheckResultGroup, string> = {
  passed: 'border-[var(--studio-badge-success-border)] bg-[var(--studio-badge-success-bg)] text-[var(--studio-badge-success-fg)]',
  failed: 'border-[var(--studio-badge-error-border)] bg-[var(--studio-badge-error-bg)] text-[var(--studio-badge-error-fg)]',
  region: warningBadge,
  pending: 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)]',
  unsupported: 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-muted)]',
  component: warningBadge,
};

export function nodeGroupBadge(group: NodeCheckResultGroup, onContainer = false): string {
  if (onContainer) {
    if (group === 'pending') return 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container)] text-[var(--studio-text-secondary)]';
    if (group === 'unsupported') return 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container)] text-[var(--studio-text-muted)]';
  }
  return GROUP_STATUS_BADGE[group];
}
