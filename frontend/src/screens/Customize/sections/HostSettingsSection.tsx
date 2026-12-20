import React from 'react';
import { clsx } from 'clsx';
import { ChevronRight, FolderCog, Monitor, Terminal } from 'lucide-react';
import type { AppConfig } from '../../../types';
import { useTranslation } from '../../../i18n';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { HostComposerCdpPanel } from '../../../components/host/HostComposerCdpPanel';
import { CDP_HOST_ICON_SRC } from '../../../domain/host/cdpLogic';

/** 宿主路径键。 */
const HOST_PATH_KEYS = ['ide', 'app', 'extension', 'cli'] as const;

export type HostPathKey = (typeof HOST_PATH_KEYS)[number];

interface HostSettingsSectionProps {
  config: AppConfig | null;
  onConfigureHostPath?: (key: HostPathKey, dialogTitle: string) => void;
}

function HostPathIcon({ hostKey }: { hostKey: HostPathKey }) {
  if (hostKey === 'cli') {
    return <Terminal size={15} className="text-[var(--studio-text-secondary)]" />;
  }
  const src = CDP_HOST_ICON_SRC[hostKey];
  return <img src={src} alt="" className="h-4 w-4 object-contain opacity-90 dark:invert" />;
}

function HostPathCard({
  hostKey,
  dialogTitle,
  customPath,
  customArgs,
  onClick,
}: {
  hostKey: HostPathKey;
  dialogTitle: string;
  customPath: string;
  customArgs: string;
  onClick: () => void;
}) {
  const { s } = useTranslation();
  const hasCustom = customPath !== '' || customArgs !== '';
  const statusLabel = hasCustom ? s.settingsHostPathStatusCustom : s.settingsHostPathStatusAuto;
  const displayName = hostKey === 'extension' ? 'VS Code' : dialogTitle;
  const tooltipParts: string[] = [];
  if (customPath) tooltipParts.push(customPath);
  if (customArgs) tooltipParts.push(`${s.settingsHostLaunchArgsTooltipPrefix}: ${customArgs}`);
  const tooltipText = tooltipParts.length > 0 ? tooltipParts.join(' · ') : `${displayName} · ${statusLabel}`;
  const summaryText = customPath || (customArgs ? `${s.settingsHostLaunchArgsTooltipPrefix}: ${customArgs}` : s.settingsHostPathPlaceholder);

  return (
    <StudioTooltip text={tooltipText} position="above" delay={260}>
      <button
        type="button"
        onClick={onClick}
        className={clsx(
          'group flex w-full cursor-pointer items-center justify-between gap-3 rounded-2xl border p-3.5 text-left transition-[border-color,box-shadow,background-color] duration-150',
          hasCustom
            ? 'border-[var(--md-sys-color-primary)]/45 bg-[color-mix(in_srgb,var(--md-sys-color-primary)_5%,var(--md-sys-color-surface))] shadow-2xs hover:border-[var(--md-sys-color-primary)]/70'
            : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] shadow-2xs hover:border-[var(--md-sys-color-outline)] hover:shadow-xs',
        )}
      >
        <div className="flex min-w-0 flex-1 items-center gap-3">
          <span
            className={clsx(
              'flex h-8 w-8 shrink-0 items-center justify-center rounded-xl border',
              hasCustom
                ? 'border-[var(--md-sys-color-primary)]/35 bg-[var(--md-sys-color-primary-container)]/50'
                : 'border-[var(--md-sys-color-outline-variant)]/75 bg-[var(--md-sys-color-surface-container-low)]',
            )}
          >
            <HostPathIcon hostKey={hostKey} />
          </span>

          <div className="min-w-0 flex-1">
            <div className="flex items-center gap-2">
              <span className="truncate text-[13px] font-semibold text-[var(--studio-text-primary)]">
                {displayName}
              </span>
              <span
                className={clsx(
                  'shrink-0 rounded-full px-2 py-0.5 text-[10.5px] font-medium',
                  hasCustom
                    ? 'bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)]'
                    : 'bg-[var(--md-sys-color-surface-container-low)] text-[var(--studio-text-muted)]',
                )}
              >
                {statusLabel}
              </span>
            </div>
            <div className="mt-0.5 truncate text-[11.5px] text-[var(--studio-text-muted)]">
              {summaryText}
            </div>
          </div>
        </div>

        <ChevronRight size={14} className="shrink-0 text-[var(--studio-text-muted)] transition-transform group-hover:translate-x-0.5" />
      </button>
    </StudioTooltip>
  );
}

function HostPathSettingsSection({
  config,
  onConfigureHostPath,
}: {
  config: AppConfig | null;
  onConfigureHostPath: ((key: HostPathKey, dialogTitle: string) => void) | undefined;
}) {
  const { s } = useTranslation();
  if (!onConfigureHostPath) return null;
  const customHostPaths = (config?.custom_host_paths ?? {}) as Record<string, string | undefined>;
  const customHostLaunchArgs = (config?.custom_host_launch_args ?? {}) as Record<string, string | undefined>;

  return (
    <section className="space-y-3">
      <div className="flex flex-wrap items-end justify-between gap-2">
        <div className="min-w-0">
          <h2 className="flex items-center gap-2 text-[14px] font-semibold text-[var(--studio-text-primary)]">
            <FolderCog size={15} className="shrink-0 text-[var(--studio-text-accent)]" />
            <span>{s.settingsHostPathsTitle}</span>
          </h2>
          <p className="mt-0.5 flex items-center gap-1.5 text-[12px] text-[var(--studio-text-muted)]">
            <Monitor size={12} className="shrink-0 opacity-75" />
            <span>{s.settingsHostPathsDesc}</span>
          </p>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-3 @xl:grid-cols-2 @5xl:grid-cols-4">
        {HOST_PATH_KEYS.map((key) => {
          const customPath = (customHostPaths[key] || '').trim();
          const customArgs =
            key === 'cli'
              ? ''
              : (customHostLaunchArgs[key] || (key === 'extension' ? customHostLaunchArgs.vscode : '') || '').trim();
          const dialogTitle =
            key === 'extension'
              ? s.settingsHostPathDialogTitleExtension
              : key === 'ide'
                ? s.settingsHostPathDialogTitleIde
                : key === 'app'
                  ? s.settingsHostPathDialogTitleApp
                  : s.settingsHostPathDialogTitleCli;
          return (
            <HostPathCard
              key={key}
              hostKey={key}
              dialogTitle={dialogTitle}
              customPath={customPath}
              customArgs={customArgs}
              onClick={() => onConfigureHostPath(key, dialogTitle)}
            />
          );
        })}
      </div>
    </section>
  );
}

/**
 * 宿主配置分页：与「宿主主题」保持同一套无嵌套大框的清爽层级，宽窄屏自适应。
 */
export const HostSettingsSection: React.FC<HostSettingsSectionProps> = ({
  config,
  onConfigureHostPath,
}) => (
  <div className="flex w-full flex-col gap-6">
    <HostComposerCdpPanel />
    <HostPathSettingsSection config={config} onConfigureHostPath={onConfigureHostPath} />
  </div>
);
