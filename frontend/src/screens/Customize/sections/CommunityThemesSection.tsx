import React from 'react';
import type { CommunityThemeItem, ThemePackSummary } from '../../../types';
import { useTranslation } from '../../../i18n';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioInlineAlert } from '../../../components/ui/StudioInlineAlert';
import { HostThemeCard } from '../components/HostThemeCard';
import { CommunityThemeCard } from '../components/CommunityThemeCard';
import type { ThemeWorkbenchController } from '../workbench/hooks/useThemeWorkbench';

interface DiscoverThemesViewProps {
  builtinPacks: ThemePackSummary[];
  communityThemes: CommunityThemeItem[];
  hasAnyCommunity: boolean;
  loading: boolean;
  errorMsg: string;
  hasFilter: boolean;
  controller: ThemeWorkbenchController;
  onRetry: () => void;
  onResetFilters: () => void;
}

function SkeletonCards({ count }: { count: number }) {
  return (
    <>
      {Array.from({ length: count }).map((_, idx) => (
        <div
          key={`skeleton-${idx}`}
          className="overflow-hidden rounded-2xl border border-[var(--md-sys-color-outline-variant)]/70 bg-[var(--md-sys-color-surface)]"
        >
          <div className="h-[140px] w-full animate-pulse bg-[var(--md-sys-color-surface-container)]" />
          <div className="space-y-2.5 p-3.5">
            <div className="h-3.5 w-3/4 animate-pulse rounded-md bg-[var(--md-sys-color-surface-container)]" />
            <div className="h-3 w-1/2 animate-pulse rounded-md bg-[var(--md-sys-color-surface-container)]" />
          </div>
        </div>
      ))}
    </>
  );
}

/**
 * 主题广场视图：将 Studio 内置品牌主题置顶与 antigravity-themes 社区主题合并在同一网格内，
 * 支持统一筛选、远程懒加载、离线容灾与一键预览/安装。
 */
export const DiscoverThemesView: React.FC<DiscoverThemesViewProps> = ({
  builtinPacks,
  communityThemes,
  hasAnyCommunity,
  loading,
  errorMsg,
  hasFilter,
  controller,
  onRetry,
  onResetFilters,
}) => {
  const { s } = useTranslation();
  const totalVisible = builtinPacks.length + communityThemes.length;
  const showSkeletons = loading && !hasAnyCommunity;

  return (
    <div className="space-y-4">
      {errorMsg && (
        <StudioInlineAlert
          variant={hasAnyCommunity ? 'warning' : 'error'}
          title={hasAnyCommunity ? s.hostThemeCommunityOfflineNotice : s.hostThemeCommunityLoadFailed}
          action={
            <StudioButton size="xs" variant="outlined" onClick={onRetry}>
              {s.hostThemeCommunityRetryBtn}
            </StudioButton>
          }
        >
          <span className="break-all opacity-90">{errorMsg}</span>
        </StudioInlineAlert>
      )}

      {totalVisible > 0 || showSkeletons ? (
        <div className="grid grid-cols-1 gap-4 @2xl:grid-cols-2 @5xl:grid-cols-3">
          {builtinPacks.map((pack) => (
            <HostThemeCard
              key={`${pack.source}:${pack.pack_id}`}
              pack={pack}
              busyKey={controller.busyKey}
              onPreview={(p) => void controller.openPackInWorkbench(p)}
              onInstallToHost={(p) => void controller.installPackToHost(p)}
              onExportArchive={(p) => void controller.exportPackArchive(p)}
              onRevealDir={controller.revealDirectory}
              onUninstall={controller.uninstallHostTheme}
            />
          ))}

          {communityThemes.map((item) => (
            <CommunityThemeCard
              key={item.id}
              item={item}
              busyKey={controller.busyKey}
              onPreview={(target) => void controller.previewCommunityTheme(target)}
              onInstall={(target) => void controller.installCommunityTheme(target)}
              onOpenExternal={controller.openExternalUrl}
            />
          ))}

          {showSkeletons && <SkeletonCards count={Math.max(2, 6 - builtinPacks.length)} />}
        </div>
      ) : (
        <div className="flex flex-col items-center justify-center gap-3 rounded-2xl border border-dashed border-[var(--md-sys-color-outline-variant)] px-6 py-12 text-center">
          <p className="text-[13px] text-[var(--studio-text-muted)]">{s.hostThemeFilterEmpty}</p>
          {hasFilter && (
            <StudioButton size="xs" variant="outlined" onClick={onResetFilters}>
              {s.hostThemeClearFilterBtn}
            </StudioButton>
          )}
        </div>
      )}
    </div>
  );
};
