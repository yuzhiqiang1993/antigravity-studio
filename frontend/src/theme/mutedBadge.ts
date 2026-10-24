/**
 * 低饱和中性徽标：用于来源、端点、会话类型等"分类标签"。
 *
 * 这些标签只负责分类，不承担成功/失败等语义，因此不再各自使用高饱和品牌色，
 * 统一采用主题 surfaceVariant 浅底 + onSurfaceVariant 深色文字，随色板变化。
 */
export const MUTED_BADGE_CLASS =
  'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_65%,transparent)] ' +
  'bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_65%,transparent)] ' +
  'text-[var(--md-sys-color-on-surface-variant)]';
