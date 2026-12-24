import { useEffect, useState } from 'react';
import { clsx } from 'clsx';

const LEGACY_STUDIO_GITHUB = 'yuzhiqiang1993';
const GITHUB_HANDLE_RE = /^[a-z0-9](?:[a-z0-9-]{0,37}[a-z0-9])?$/i;

export interface ResolvedThemeAuthor {
  displayName: string;
  githubHandle: string;
  avatarUrl: string;
  profileUrl: string;
}

export function extractGitHubHandle(rawUrl?: string): string {
  const match = (rawUrl ?? '')
    .trim()
    .match(/^https?:\/\/(?:www\.)?github\.com\/([a-z0-9](?:[a-z0-9-]{0,37}[a-z0-9])?)(?:\/|$|\?)/i);
  return match ? match[1] : '';
}

function extractHandleFromUid(uid?: string): string {
  const prefix = (uid ?? '').trim().split('/')[0]?.trim() ?? '';
  if (!prefix || !GITHUB_HANDLE_RE.test(prefix) || /-[0-9a-f]{6,}$/i.test(prefix)) {
    return '';
  }
  return prefix;
}

/**
 * 统一解析主题作者的 GitHub 用户名、头像与主页链接。
 */
export function resolveThemeAuthorIdentity(input: {
  authorName?: string;
  authorGithub?: string;
  authorUrl?: string;
  authorAvatar?: string;
  repository?: string;
  uid?: string;
}): ResolvedThemeAuthor {
  const rawName = (input.authorName ?? '').trim();
  const explicitGithub = (input.authorGithub ?? '').trim().replace(/^@/, '');
  const isLegacyOfficial = rawName.toLowerCase() === 'antigravity studio';
  const githubHandle =
    explicitGithub ||
    extractGitHubHandle(input.authorUrl) ||
    extractGitHubHandle(input.repository) ||
    extractHandleFromUid(input.uid) ||
    (isLegacyOfficial ? LEGACY_STUDIO_GITHUB : '');

  const displayName = githubHandle ? `@${githubHandle}` : rawName;
  const avatarUrl =
    (input.authorAvatar ?? '').trim() ||
    (githubHandle ? `https://avatars.githubusercontent.com/${githubHandle}?s=64` : '');
  const profileUrl =
    (input.authorUrl ?? '').trim() ||
    (githubHandle ? `https://github.com/${githubHandle}` : (input.repository ?? '').trim());

  return {
    displayName,
    githubHandle,
    avatarUrl,
    profileUrl,
  };
}

const AVATAR_PALETTES = [
  'bg-slate-200/85 text-slate-700 dark:bg-slate-700/80 dark:text-slate-200',
  'bg-sky-100/85 text-sky-800 dark:bg-sky-900/55 dark:text-sky-200',
  'bg-zinc-200/85 text-zinc-700 dark:bg-zinc-700/80 dark:text-zinc-200',
  'bg-stone-200/85 text-stone-700 dark:bg-stone-700/80 dark:text-stone-200',
  'bg-cyan-100/75 text-cyan-800 dark:bg-cyan-900/50 dark:text-cyan-200',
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
  ringClassName,
}: {
  name: string;
  avatarUrl?: string;
  size?: 'xs' | 'sm' | 'md' | 'lg';
  ringClassName?: string;
}) {
  const [failed, setFailed] = useState(false);
  const [loaded, setLoaded] = useState(false);

  useEffect(() => {
    setFailed(false);
    setLoaded(false);
  }, [avatarUrl]);

  const sizeCls =
    size === 'xs'
      ? 'h-5 w-5 text-[10px]'
      : size === 'md'
        ? 'h-9 w-9 text-[13px]'
        : size === 'lg'
          ? 'h-11 w-11 text-[15px]'
          : 'h-6 w-6 text-[11px]';
  const initial = (name.trim()[0] || '?').toUpperCase();
  const palette = AVATAR_PALETTES[hashName(name) % AVATAR_PALETTES.length];
  const showImage = Boolean(avatarUrl && !failed);

  return (
    <span
      className={clsx(
        sizeCls,
        'relative inline-flex shrink-0 items-center justify-center overflow-hidden rounded-full',
        !showImage || !loaded ? palette : 'bg-[var(--md-sys-color-surface-container)]',
        ringClassName,
      )}
    >
      {(!showImage || !loaded) && (
        <span aria-hidden="true" className="font-medium leading-none select-none">
          {initial}
        </span>
      )}
      {showImage && (
        <img
          src={avatarUrl}
          alt=""
          loading="lazy"
          draggable={false}
          onLoad={() => setLoaded(true)}
          onError={() => setFailed(true)}
          className={clsx(
            'absolute inset-0 h-full w-full object-cover transition-opacity duration-150',
            loaded ? 'opacity-100' : 'opacity-0',
          )}
        />
      )}
      <span
        aria-hidden="true"
        className="pointer-events-none absolute inset-0 rounded-full ring-1 ring-inset ring-black/[0.09] dark:ring-white/[0.14]"
      />
    </span>
  );
}

export function CreatorRankBadge({ rank, compact = false }: { rank?: number; compact?: boolean }) {
  if (!rank || rank <= 0) return null;

  const toneCls =
    rank === 1
      ? 'border-amber-600/35 bg-amber-500/15 text-amber-800 dark:border-amber-400/40 dark:bg-amber-400/18 dark:text-amber-200'
      : rank === 2
        ? 'border-slate-500/35 bg-slate-500/14 text-slate-800 dark:border-slate-300/35 dark:bg-slate-400/18 dark:text-slate-200'
        : rank === 3
          ? 'border-orange-600/35 bg-orange-500/15 text-orange-800 dark:border-orange-400/40 dark:bg-orange-400/18 dark:text-orange-200'
          : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container)] text-[var(--studio-text-secondary)]';

  return (
    <span
      className={clsx(
        'inline-flex shrink-0 items-center rounded-full border font-mono font-semibold tabular-nums',
        compact ? 'px-1.5 py-0 text-[11px] leading-[18px]' : 'px-1.5 py-0.5 text-[11px] leading-none',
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
