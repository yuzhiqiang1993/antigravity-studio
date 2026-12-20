import { useEffect, useState } from 'react';
import { clsx } from 'clsx';

const AVATAR_PALETTES = [
  'bg-sky-500/15 text-sky-700 dark:text-sky-300 border-sky-500/25',
  'bg-emerald-500/15 text-emerald-700 dark:text-emerald-300 border-emerald-500/25',
  'bg-amber-500/15 text-amber-700 dark:text-amber-300 border-amber-500/25',
  'bg-rose-500/15 text-rose-700 dark:text-rose-300 border-rose-500/25',
  'bg-violet-500/15 text-violet-700 dark:text-violet-300 border-violet-500/25',
];

function hashName(name: string): number {
  let h = 0;
  for (let i = 0; i < name.length; i++) h = (h * 31 + name.charCodeAt(i)) | 0;
  return Math.abs(h);
}

export function AuthorAvatar({
  name,
  avatarUrl,
  size = 'sm',
}: {
  name: string;
  avatarUrl?: string;
  size?: 'xs' | 'sm';
}) {
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    setFailed(false);
  }, [avatarUrl]);

  const sizeCls = size === 'xs' ? 'h-5 w-5 text-[10px]' : 'h-6 w-6 text-[11px]';
  const initial = (name.trim()[0] || '?').toUpperCase();
  const palette = AVATAR_PALETTES[hashName(name) % AVATAR_PALETTES.length];

  if (avatarUrl && !failed) {
    return (
      <img
        src={avatarUrl}
        alt=""
        loading="lazy"
        draggable={false}
        onError={() => setFailed(true)}
        className={clsx(
          sizeCls,
          'shrink-0 rounded-full border border-[var(--md-sys-color-outline-variant)]/80 bg-[var(--md-sys-color-surface-container)] object-cover',
        )}
      />
    );
  }

  return (
    <span
      aria-hidden="true"
      className={clsx(
        sizeCls,
        palette,
        'inline-flex shrink-0 items-center justify-center rounded-full border font-semibold',
      )}
    >
      {initial}
    </span>
  );
}

export function CreatorRankBadge({ rank, compact = false }: { rank?: number; compact?: boolean }) {
  if (!rank || rank <= 0) return null;

  const toneCls =
    rank === 1
      ? 'border-amber-500/35 bg-amber-500/15 text-amber-700 dark:text-amber-300'
      : rank === 2
        ? 'border-slate-400/40 bg-slate-400/15 text-slate-700 dark:text-slate-300'
        : rank === 3
          ? 'border-orange-500/35 bg-orange-500/15 text-orange-700 dark:text-orange-300'
          : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container)] text-[var(--studio-text-muted)]';

  return (
    <span
      className={clsx(
        'inline-flex shrink-0 items-center rounded-full border font-mono font-semibold tabular-nums',
        compact ? 'px-1.5 py-0 text-[10px] leading-[17px]' : 'px-1.5 py-0.5 text-[10.5px] leading-none',
        toneCls,
      )}
    >
      #{rank}
    </span>
  );
}

export function formatCompactCount(n?: number): string {
  if (!n || n <= 0) return '0';
  if (n >= 10000) return `${(n / 1000).toFixed(0)}k`;
  if (n >= 1000) return `${(n / 1000).toFixed(1)}k`;
  return String(n);
}
