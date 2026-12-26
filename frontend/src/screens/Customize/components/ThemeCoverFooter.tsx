import { ArrowUpCircle, ArrowUpRight, Check } from 'lucide-react';
import type { CommunityThemeItem, ThemePackSummary } from '../../../types';
import { useTranslation } from '../../../i18n';
import { parseHexColor, relativeLuminance } from '../../../theme/colorMath';

export function resolveCoverPalette(variants: ThemePackSummary['themes'] | CommunityThemeItem['variants'], background?: string) {
  const coverVariant =
    variants.find((t) => background && t.preview.background.toLowerCase() === background.toLowerCase()) ??
    variants.find((t) => t.mode === 'light') ??
    variants[0];
  const preview = coverVariant?.preview;
  const bg = background || preview?.background || '#0d111a';
  return {
    bg,
    primary: preview?.primary || '#38bdf8',
    fg: preview?.foreground || '#f8fafc',
    surface: preview?.surface || '#151b29',
    lightCover: coverVariant ? coverVariant.mode === 'light' : isLightHex(bg),
  };
}

function isLightHex(hex: string): boolean {
  const rgba = parseHexColor(hex);
  return rgba ? relativeLuminance(rgba) > 0.45 : false;
}

export function formatVersionBadge(version?: string): string {
  const clean = (version ?? '').trim().replace(/^v/i, '');
  return clean ? `v${clean}` : '';
}

export function ThemeCoverFooter({
  title,
  packId,
  version,
  updatedDate,
  themeUrl,
  fg,
  swatches,
  lightCover,
  onOpenExternal,
}: {
  title: string;
  packId: string;
  version: string;
  updatedDate: string;
  themeUrl: string;
  fg: string;
  swatches: string[];
  lightCover: boolean;
  onOpenExternal?: (url: string) => void;
}) {
  const { s, t } = useTranslation();
  const verLabel = formatVersionBadge(version);

  return (
    <div className="absolute right-4 bottom-3 left-4 flex items-end justify-between gap-3">
      <div className="min-w-0">
        <div className="flex items-center gap-1.5">
          <h3 className="truncate text-[15px] font-semibold tracking-tight" style={{ color: fg }}>
            {title}
          </h3>
          {verLabel && (
            <span
              className={
                lightCover
                  ? 'shrink-0 rounded-md border border-black/10 bg-white/65 px-1.5 py-0 font-mono text-[10px] leading-[16px] font-medium text-slate-700'
                  : 'shrink-0 rounded-md bg-black/35 px-1.5 py-0 font-mono text-[10px] leading-[16px] font-medium text-white/85'
              }
            >
              {verLabel}
            </span>
          )}
          {updatedDate && (
            <span
              title={t('hostThemeUpdatedAtTooltip', { date: updatedDate })}
              className="shrink-0 font-mono text-[10px] leading-[16px] opacity-70 tabular-nums"
              style={{ color: fg }}
            >
              {updatedDate}
            </span>
          )}
        </div>
        {themeUrl && onOpenExternal ? (
          <button
            type="button"
            title={s.hostThemeOpenThemeRepo}
            onClick={(e) => {
              e.stopPropagation();
              onOpenExternal(themeUrl);
            }}
            className="mt-0.5 inline-flex max-w-full cursor-pointer items-center gap-0.5 truncate font-mono text-[10.5px] opacity-75 transition-opacity hover:underline hover:opacity-100"
            style={{ color: fg }}
          >
            <span className="truncate">{packId}</span>
            <ArrowUpRight size={10} className="shrink-0" />
          </button>
        ) : (
          <div className="mt-0.5 truncate font-mono text-[10.5px] opacity-70" style={{ color: fg }}>
            {packId}
          </div>
        )}
      </div>
      <div
        className={
          lightCover
            ? 'flex shrink-0 items-center gap-1 rounded-full border border-black/10 bg-white/72 px-2 py-1 backdrop-blur-xs'
            : 'flex shrink-0 items-center gap-1 rounded-full bg-black/32 px-2 py-1 backdrop-blur-xs'
        }
      >
        {swatches.map((hex, i) => (
          <span
            key={i}
            className={
              lightCover
                ? 'h-2.5 w-2.5 rounded-full border border-black/15'
                : 'h-2.5 w-2.5 rounded-full border border-white/30'
            }
            style={{ backgroundColor: hex }}
          />
        ))}
      </div>
    </div>
  );
}

export function ThemeCoverStatus({ hasUpdate, updateTitle, active, installed, modeLabel, lightCover }: {
  hasUpdate?: boolean;
  updateTitle?: string;
  active?: boolean;
  installed?: boolean;
  modeLabel: string;
  lightCover: boolean;
}) {
  const { s } = useTranslation();
  return (
    <div className="absolute top-2.5 right-3 flex items-center gap-1.5">
      {hasUpdate ? (
        <span title={updateTitle} className="inline-flex items-center gap-1 rounded-full bg-amber-500/95 px-2 py-0.5 text-[10.5px] font-semibold text-white shadow-2xs backdrop-blur-xs">
          <ArrowUpCircle size={10} />
          {s.hostThemeUpdateBadge}
        </span>
      ) : active ? (
        <span className="inline-flex items-center gap-1 rounded-full bg-[var(--md-sys-color-primary)]/95 px-2 py-0.5 text-[10.5px] font-semibold text-white shadow-2xs backdrop-blur-xs">
          <Check size={10} strokeWidth={2.75} />
          {s.hostThemeActiveBadge}
        </span>
      ) : (
        installed && (
          <span className="inline-flex items-center gap-1 rounded-full bg-emerald-600/90 px-2 py-0.5 text-[10.5px] font-semibold text-white shadow-2xs backdrop-blur-xs">
            <Check size={10} />
            {s.hostThemeInstalledBadge}
          </span>
        )
      )}
      {modeLabel && (
        <span
          className={
            lightCover
              ? 'rounded-full border border-black/10 bg-white/75 px-2.5 py-0.5 text-[10.5px] font-medium text-slate-800 backdrop-blur-xs'
              : 'rounded-full bg-black/50 px-2.5 py-0.5 text-[10.5px] font-medium text-white/95 backdrop-blur-xs'
          }
        >
          {modeLabel}
        </span>
      )}
    </div>
  );
}
