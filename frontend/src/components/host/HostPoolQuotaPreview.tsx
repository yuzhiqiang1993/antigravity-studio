import { ChevronDown, ChevronUp, RotateCcw, Settings, SlidersHorizontal } from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation } from '../../i18n';
import type { ComposerHUDSidebarConfig } from '../../types/ipc';
import { hasAnySidebarContent } from '../../domain/host/cdpLogic';

const DEMO_POOLS = {
  gemini: { name: 'Gemini', fiveHour: 211, weekly: 377, members: '3/9' },
  claude: { name: 'Claude', fiveHour: 86, weekly: 159, members: '2/4' },
};

function SidebarCollapsedSummary({ sidebar }: { sidebar: ComposerHUDSidebarConfig }) {
  const { s, t } = useTranslation();
  const fam = sidebar.pool_family === 'claude' ? 'claude' : 'gemini';
  const data = DEMO_POOLS[fam];
  return (
    <span className="inline-flex min-w-0 items-center gap-1.5 whitespace-nowrap">
      <span
        aria-hidden="true"
        className={clsx('size-1.5 shrink-0 rounded-full', fam === 'claude' ? 'bg-[var(--studio-brand-claude)]' : 'bg-[var(--studio-brand-gemini)]')}
      />
      <span className="font-semibold text-[var(--studio-text-primary)]">{t('composerHudPoolName', { name: data.name })}</span>
      {sidebar.pool_window !== 'weekly' && (
        <span>
          <span className="text-[var(--studio-text-muted)]">5h </span>
          <b className="font-semibold text-[var(--studio-status-error)]">{data.fiveHour}%</b>
        </span>
      )}
      {sidebar.pool_window !== '5h' && (
        <span>
          <span className="text-[var(--studio-text-muted)]">{s.composerHudPoolWeek} </span>
          <b className="font-semibold text-[var(--studio-status-warning)]">{data.weekly}%</b>
        </span>
      )}
      {sidebar.show_pool_members && (
        <span className="border-l border-[var(--md-sys-color-outline-variant)]/75 pl-1.5 text-[10px] text-[var(--studio-text-muted)]">
          {data.members}
        </span>
      )}
    </span>
  );
}

function SidebarPoolPreviewRows({ sidebar }: { sidebar: ComposerHUDSidebarConfig }) {
  const { s } = useTranslation();
  const families: Array<'gemini' | 'claude'> = sidebar.pool_family === 'claude'
    ? ['claude']
    : sidebar.pool_family === 'both'
      ? ['gemini', 'claude']
      : ['gemini'];
  const show5h = sidebar.pool_window !== 'weekly';
  const showWk = sidebar.pool_window !== '5h';

  return (
    <div className="flex flex-col gap-1">
      {families.map((fam) => {
        const d = DEMO_POOLS[fam];
        return (
          <div key={fam} className="flex items-center justify-between gap-2 whitespace-nowrap">
            <span className="inline-flex shrink-0 items-center gap-1.5 text-[10.5px] font-semibold text-[var(--studio-text-primary)]">
              <span className={clsx('size-1.5 rounded-full', fam === 'claude' ? 'bg-[var(--studio-brand-claude)]' : 'bg-[var(--studio-brand-gemini)]')} />
              <span>{d.name}</span>
            </span>
            <span className="inline-flex items-center gap-1.5 text-[10.5px] tabular-nums text-[var(--studio-text-secondary)]">
              {show5h && (
                <span>
                  <span className="text-[var(--studio-text-muted)]">5h </span>
                  <b className="font-semibold text-[var(--studio-status-error)]">{d.fiveHour}%</b>
                </span>
              )}
              {show5h && showWk && <span className="opacity-35">·</span>}
              {showWk && (
                <span>
                  <span className="text-[var(--studio-text-muted)]">{s.composerHudPoolWeek} </span>
                  <b className="font-semibold text-[var(--studio-status-warning)]">{d.weekly}%</b>
                </span>
              )}
              {sidebar.show_pool_members && (
                <span className="min-w-[26px] border-l border-[var(--md-sys-color-outline-variant)]/65 pl-1.5 text-right text-[10px] font-medium text-[var(--studio-status-warning)]">
                  {d.members}
                </span>
              )}
            </span>
          </div>
        );
      })}
    </div>
  );
}

function SidebarAccountPreviewRows({ sidebar }: { sidebar: ComposerHUDSidebarConfig }) {
  const { s } = useTranslation();
  return (
    <div className="flex flex-col gap-1">
      {sidebar.show_host_account && (
        <div className="flex items-center justify-between gap-2">
          <span className="shrink-0 text-[10px] text-[var(--studio-text-muted)]">{s.composerHudPoolHostTag}</span>
          <span className="truncate text-[10.5px] font-medium text-[var(--studio-text-primary)]">host@gmail.com</span>
        </div>
      )}
      {sidebar.show_account_quota && (
        <div className="flex items-center justify-between gap-2">
          <span className="shrink-0 text-[10px] text-[var(--studio-text-muted)]">{s.composerHudPoolSingleQuotaTag}</span>
          <span className="inline-flex items-center gap-1 text-[10.5px] tabular-nums text-[var(--studio-text-secondary)]">
            <span>5h <b className="font-semibold text-[var(--studio-status-success)]">68%</b></span>
            <span className="opacity-35">·</span>
            <span>{s.composerHudPoolWeek} <b className="font-semibold text-[var(--studio-status-success)]">73%</b></span>
          </span>
        </div>
      )}
    </div>
  );
}

/** 复刻 Antigravity App 左侧边栏底部（设置上方）紧凑单行双池常驻卡片。 */
export function SidebarPanelPreview({ sidebar, highlighted, onClick }: {
  sidebar: ComposerHUDSidebarConfig;
  highlighted?: boolean;
  onClick?: () => void;
}) {
  const { s } = useTranslation();
  const hasPool = Boolean(sidebar.show_pool_quota);
  const hasAcc = Boolean(sidebar.show_host_account || sidebar.show_account_quota);
  if (!sidebar.enabled || (!hasPool && !hasAcc)) return null;
  return (
    <div
      role={onClick ? 'button' : undefined}
      tabIndex={onClick ? 0 : undefined}
      aria-expanded={onClick ? Boolean(sidebar.expanded) : undefined}
      title={onClick ? (sidebar.expanded ? s.composerHudPoolCardCollapse : s.composerHudPoolCardExpand) : undefined}
      onClick={onClick}
      onKeyDown={onClick ? (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); onClick(); } } : undefined}
      className={clsx(
        'flex flex-col gap-1.5 rounded-xl border px-2.5 py-2 text-[10.5px] leading-tight tabular-nums transition-[border-color,background-color,box-shadow]',
        onClick && 'cursor-pointer hover:border-[var(--md-sys-color-primary)]/60',
        highlighted
          ? 'border-[var(--md-sys-color-primary)] bg-[color-mix(in_srgb,var(--md-sys-color-primary)_7%,var(--md-sys-color-surface))] ring-1 ring-[var(--md-sys-color-primary)]/30'
          : 'border-[var(--md-sys-color-outline-variant)]/75 bg-[var(--md-sys-color-surface)]/95',
      )}
    >
      <div className="flex items-center justify-between gap-2">
        {!sidebar.expanded && hasPool ? (
          <SidebarCollapsedSummary sidebar={sidebar} />
        ) : (
          <span className="inline-flex min-w-0 items-center gap-1.5">
            <span className="truncate text-[11px] font-semibold text-[var(--studio-text-primary)]">
              {hasPool ? s.composerHudPoolItemPoolQuota : s.composerHudPoolItemHostAccount}
            </span>
            {hasPool && (
              <>
                <span aria-hidden="true" className="size-1.5 shrink-0 rounded-full bg-emerald-500" />
                <span className="shrink-0 text-[10px] font-medium text-[var(--studio-text-muted)]">
                  {s.composerHudPoolStatusActive}
                </span>
              </>
            )}
          </span>
        )}
        <span className="inline-flex shrink-0 items-center gap-2 text-[var(--studio-text-muted)]" aria-hidden="true">
          {sidebar.expanded ? <ChevronDown size={12} /> : <ChevronUp size={12} />}
          <SlidersHorizontal size={11} />
        </span>
      </div>
      {sidebar.expanded && hasPool && <SidebarPoolPreviewRows sidebar={sidebar} />}
      {sidebar.expanded && hasPool && hasAcc && <div className="h-px bg-[var(--md-sys-color-outline-variant)]/55" />}
      {sidebar.expanded && hasAcc && <SidebarAccountPreviewRows sidebar={sidebar} />}
    </div>
  );
}

/** 左侧额度卡片独立配置弹窗顶部的实时预览舞台。 */
export function SidebarQuotaPreviewStage({
  sidebar,
  onToggleExpand,
  onRestoreDefault,
}: {
  sidebar: ComposerHUDSidebarConfig;
  onToggleExpand: () => void;
  onRestoreDefault: () => void;
}) {
  const { s } = useTranslation();
  const hasAny = sidebar.enabled && hasAnySidebarContent(sidebar);

  return (
    <div className="flex justify-center rounded-2xl bg-[var(--md-sys-color-surface-container-low)]/85 px-4 py-3.5">
      <div className="flex w-full max-w-[292px] flex-col gap-2 rounded-xl border border-[var(--md-sys-color-outline-variant)]/65 bg-[var(--md-sys-color-surface-container-lowest)]/90 px-2.5 pt-2.5 pb-2 shadow-xs">
        <div className="flex flex-col gap-1.5 px-1 pb-0.5 opacity-40" aria-hidden="true">
          <div className="h-2 w-20 rounded-full bg-[var(--md-sys-color-outline-variant)]/70" />
          <div className="h-2 w-36 rounded-full bg-[var(--md-sys-color-outline-variant)]/50" />
        </div>

        {hasAny ? (
          <SidebarPanelPreview sidebar={sidebar} onClick={onToggleExpand} />
        ) : (
          <button
            type="button"
            onClick={onRestoreDefault}
            className="flex cursor-pointer items-center justify-center gap-1.5 rounded-xl border border-dashed border-[var(--md-sys-color-outline-variant)] px-3 py-3 text-[11px] font-medium text-[var(--studio-text-muted)] transition-colors hover:border-[var(--md-sys-color-primary)]/60 hover:bg-[var(--studio-badge-active-bg)]/45 hover:text-[var(--studio-text-accent)]"
          >
            <RotateCcw size={12} />
            <span>{s.composerHudOptimizeResetBtn}</span>
          </button>
        )}

        <div className="flex items-center gap-1.5 px-1 pt-0.5 text-[11px] text-[var(--studio-text-muted)]">
          <Settings size={11.5} />
          <span>{s.composerHudPoolSettingsMock}</span>
        </div>
      </div>
    </div>
  );
}
