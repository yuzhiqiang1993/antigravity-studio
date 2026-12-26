import React, { useEffect, useState } from 'react';
import {
  ArrowUpRight,
  Download,
  RefreshCw,
  RotateCw,
  ShieldCheck,
  Star,
  Terminal,
} from 'lucide-react';
import type { UpdateCheckResult } from '../../../types/ipc';
import type { AppConfig } from '../../../types';
import {
  CREATOR_GITHUB_HANDLE,
  CREATOR_GITHUB_URL,
  DEFAULT_ISSUES_URL,
  DEFAULT_REPO_URL,
  RELEASES_PAGE_URL,
} from '../../../domain/update/projectLinks';
import { StudioApi } from '../../../ipc/bindings';
import { useTranslation } from '../../../i18n';
import { StudioBrandMark } from '../../../components/ui/StudioBrandMark';
import { notify } from '../../../stores/useNotificationStore';
import { useUpdateStore } from '../../../stores/useUpdateStore';
import { installReadyUpdateWhenIdle } from '../../../hooks/useStableInFlightGuard';
import {
  getDownloadProgressInfo,
  updateAvailability,
} from '../../../domain/update/updatePresentation';
import { AboutEcosystemSection } from './AboutEcosystemSection';

interface AboutSettingsSectionProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => Promise<boolean>;
}

const BRAND_CLICKS_TO_UNLOCK = 8;
const BRAND_CLICK_INTERVAL_MS = 600;
const UPDATE_BADGE_FRESHNESS_MS = 7 * 24 * 60 * 60 * 1000;

function useAboutUpdateState() {
  const activeRelease = useUpdateStore((state) => state.activeRelease);
  const downloadState = useUpdateStore((state) => state.downloadState);
  const isChecking = useUpdateStore((state) => state.isChecking);
  const installing = useUpdateStore((state) => state.installing);
  const checkForUpdates = useUpdateStore((state) => state.checkForUpdates);
  const openUpdateDialog = useUpdateStore((state) => state.openUpdateDialog);
  const autoInstall = useUpdateStore((state) => state.autoInstall);

  const hasUpdate = Boolean(activeRelease?.has_update);
  const release = hasUpdate && activeRelease ? updateAvailability(activeRelease, downloadState) : null;
  const isDownloading = release?.downloading ?? false;
  const downloadProgress = getDownloadProgressInfo(downloadState);
  const isUpdateReady = release?.completed ?? false;
  const canAutoInstallReady = Boolean(isUpdateReady && activeRelease?.can_auto_install);

  const handlePrimaryAction = async () => {
    if (isChecking || installing) return;
    if (canAutoInstallReady) {
      await installReadyUpdateWhenIdle(openUpdateDialog, autoInstall);
      return;
    }
    if (hasUpdate) {
      openUpdateDialog();
      return;
    }
    await checkForUpdates(true);
  };

  return {
    activeRelease,
    isChecking,
    installing,
    checkForUpdates,
    openUpdateDialog,
    hasUpdate,
    isDownloading,
    downloadPercent: downloadProgress.percent,
    isUpdateReady,
    canAutoInstallReady,
    handlePrimaryAction,
  };
}

function AboutStarButton({ repoURL }: { repoURL: string }) {
  const { s } = useTranslation();
  return (
    <button
      type="button"
      onClick={() => void StudioApi.openExternalURL(repoURL)}
      title={s.aboutStarSupportHint}
      className="studio-badge-active inline-flex h-9 shrink-0 cursor-pointer items-center gap-1.5 rounded-xl border px-3.5 text-[13px] font-semibold transition-[background-color,border-color,transform] duration-150 hover:bg-[var(--studio-badge-active-hover-bg)] active:scale-[0.98]"
    >
      <Star size={14} className="fill-current" />
      <span>{s.aboutStarAction}</span>
      <ArrowUpRight size={13} className="opacity-75" />
    </button>
  );
}

function AboutDeveloperBanner() {
  const { s } = useTranslation();
  return (
    <div
      className="mt-4 space-y-1 rounded-xl p-3.5 text-[12px]"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-tertiary) 8%, transparent)',
        border: '1px solid color-mix(in srgb, var(--md-sys-color-tertiary) 30%, transparent)',
        color: 'var(--md-sys-color-on-surface)',
      }}
    >
      <div className="flex items-center gap-1.5 font-semibold text-[var(--md-sys-color-tertiary)]">
        <ShieldCheck size={14} />
        <span>{s.settingsDeveloperActiveTitle}</span>
      </div>
      <p className="text-[12px] text-[var(--md-sys-color-on-surface-variant)]">
        {s.settingsDeveloperActiveHint}
      </p>
    </div>
  );
}

/**
 * 关于页：品牌主舞台（版本 / Star 支持 / 检查更新）+ 开源双仓库（主程序 & 社区主题库）+ 文档与快捷入口。
 */
export const AboutSettingsSection: React.FC<AboutSettingsSectionProps> = ({
  config,
  onUpdateConfig,
}) => {
  const { s } = useTranslation();
  const { handleLogoClick, isDev } = useDeveloperModeGesture({ config, onUpdateConfig });
  const { appVersion, repoURL, releasesURL, issuesURL, dataDir } = useAppInfo();
  const update = useAboutUpdateState();

  // 最近 7 天内检查过更新，才显示"最新版本"徽章；未检查过时不误导用户
  const hasCheckedRecently = Boolean(
    config?.last_check_update_timestamp &&
    Date.now() - config.last_check_update_timestamp < UPDATE_BADGE_FRESHNESS_MS,
  );

  return (
    <div className="flex w-full flex-col gap-4">
      <section
        className="relative w-full overflow-hidden rounded-2xl border bg-[var(--md-sys-color-surface)] px-6 py-5"
        style={{
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)',
          backgroundImage:
            'radial-gradient(640px circle at 0% 0%, color-mix(in srgb, var(--md-sys-color-primary) 9%, transparent), transparent 62%)',
        }}
      >
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="flex min-w-0 flex-1 items-center gap-4">
            {/* 品牌标识：连续点击 8 次切换开发者模式 */}
            <button
              type="button"
              onClick={handleLogoClick}
              aria-label={s.settingsDeveloperHint}
              title={s.settingsDeveloperHint}
              className="flex h-14 w-14 shrink-0 cursor-pointer items-center justify-center rounded-2xl border transition-transform duration-200 ease-[cubic-bezier(0.22,1,0.36,1)] hover:scale-[1.04] active:scale-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--md-sys-color-primary)]"
              style={{
                backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary-container) 36%, var(--md-sys-color-surface))',
                borderColor: 'color-mix(in srgb, var(--md-sys-color-primary) 26%, transparent)',
              }}
            >
              <StudioBrandMark className="h-9 w-9" />
            </button>

            <AboutVersionDetails
              appVersion={appVersion}
              hasUpdate={update.hasUpdate}
              activeRelease={update.activeRelease}
              openUpdateDialog={update.openUpdateDialog}
              isDownloading={update.isDownloading}
              downloadPercent={update.downloadPercent}
              isUpdateReady={update.isUpdateReady}
              config={config}
              isChecking={update.isChecking}
              checkForUpdates={update.checkForUpdates}
              hasCheckedRecently={hasCheckedRecently}
              isDev={isDev}
            />
          </div>

          <div className="flex flex-wrap items-center gap-2.5">
            <AboutStarButton repoURL={repoURL} />
            <AboutUpdateAction
              handlePrimaryAction={update.handlePrimaryAction}
              isChecking={update.isChecking}
              isDownloading={update.isDownloading}
              installing={update.installing}
              canAutoInstallReady={update.canAutoInstallReady}
              hasUpdate={update.hasUpdate}
            />
          </div>
        </div>

        {isDev && <AboutDeveloperBanner />}
      </section>

      <AboutEcosystemSection
        repoURL={repoURL}
        releasesURL={releasesURL}
        issuesURL={issuesURL}
        dataDir={dataDir}
      />
    </div>
  );
};

function useAppInfo() {
  // 版本来自后端 GetAppInfo（唯一事实源 model.AppVersion）；其余链接提供默认值以防首帧空态
  const [appVersion, setAppVersion] = useState('');
  const [dataDir, setDataDir] = useState('');
  const [repoURL, setRepoURL] = useState(DEFAULT_REPO_URL);
  const [releasesURL, setReleasesURL] = useState(RELEASES_PAGE_URL);
  const [issuesURL, setIssuesURL] = useState(DEFAULT_ISSUES_URL);

  useEffect(() => {
    let cancelled = false;
    StudioApi.getAppInfo()
      .then((info) => {
        if (cancelled || !info) return;
        setAppVersion(info.version || '');
        setDataDir(info.data_dir || '');
        if (info.repo_url) setRepoURL(info.repo_url);
        if (info.releases_url) setReleasesURL(info.releases_url);
        if (info.issues_url) setIssuesURL(info.issues_url);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, []);

  return { appVersion, repoURL, releasesURL, issuesURL, dataDir };
}

interface UseDeveloperModeGestureProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => Promise<boolean>;
}

function useDeveloperModeGesture({ config, onUpdateConfig }: UseDeveloperModeGestureProps) {
  const { s } = useTranslation();
  const [clickCount, setClickCount] = useState(0);
  const [lastClickTime, setLastClickTime] = useState(0);

  const isDev = Boolean(config?.developer_mode);

  const handleLogoClick = async () => {
    const now = Date.now();
    if (now - lastClickTime < BRAND_CLICK_INTERVAL_MS) {
      const nextCount = clickCount + 1;
      setClickCount(nextCount);
      if (nextCount >= BRAND_CLICKS_TO_UNLOCK) {
        const nextDev = !isDev;
        setClickCount(0);
        if (!await onUpdateConfig({ developer_mode: nextDev })) return;
        if (nextDev) {
          notify.success(s.settingsDeveloperEnabled);
        } else {
          notify.info(s.settingsDeveloperDisabled);
        }
      }
    } else {
      setClickCount(1);
    }
    setLastClickTime(now);
  };

  return { handleLogoClick, isDev };
}

interface AboutVersionDetailsProps {
  appVersion: string;
  hasUpdate: boolean;
  activeRelease: UpdateCheckResult | null;
  openUpdateDialog: () => void;
  isDownloading: boolean;
  downloadPercent: number | null;
  isUpdateReady: boolean;
  config: AppConfig | null;
  isChecking: boolean;
  checkForUpdates: (isManual: boolean) => Promise<void>;
  hasCheckedRecently: boolean;
  isDev: boolean;
}

function AboutVersionDetails({
  appVersion,
  hasUpdate,
  activeRelease,
  openUpdateDialog,
  isDownloading,
  downloadPercent,
  isUpdateReady,
  config,
  isChecking,
  checkForUpdates,
  hasCheckedRecently,
  isDev,
}: AboutVersionDetailsProps) {
  const { s, t } = useTranslation();

  return (
    <div className="min-w-0 flex-1">
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="text-[17px] font-bold leading-tight tracking-tight text-[var(--studio-text-primary)]">
          Antigravity Studio
        </h3>
        {appVersion && (
          <span className="studio-badge-neutral rounded-full border px-2.5 py-0.5 font-mono text-[11px] font-bold leading-none">
            v{appVersion}
          </span>
        )}
        {hasUpdate && activeRelease ? (
          <button
            type="button"
            onClick={openUpdateDialog}
            className={`${isUpdateReady ? 'studio-badge-success' : 'studio-badge-active'} rounded-full border px-2.5 py-0.5 font-mono text-[11px] font-bold leading-none transition-opacity hover:opacity-85 cursor-pointer`}
          >
            {isUpdateReady
              ? `${s.settingsUpdateReadyBadge} v${activeRelease.latest_version}`
              : isDownloading
                ? `${s.settingsUpdateDownloadingBadge}${downloadPercent !== null ? ` ${downloadPercent}%` : '…'}`
                : `${s.settingsNewVersionBadge} v${activeRelease.latest_version}`}
          </button>
        ) : config?.ignored_version ? (
          !isChecking && (
            <button
              type="button"
              onClick={async () => {
                await StudioApi.clearIgnoredVersion();
                notify.info(s.settingsClearIgnoredVersionNotice);
                void checkForUpdates(true);
              }}
              className="rounded-full px-2.5 py-0.5 text-[11px] leading-none transition-opacity hover:opacity-80 cursor-pointer"
              style={{
                backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline) 15%, transparent)',
                color: 'var(--md-sys-color-on-surface-variant)',
              }}
            >
              {t('settingsIgnoredVersionBadge', { version: config.ignored_version })}
            </button>
          )
        ) : (
          !isChecking && appVersion && hasCheckedRecently && (
            <span className="rounded-full bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_80%,transparent)] px-2.5 py-0.5 text-[11px] leading-none text-[var(--md-sys-color-on-surface-variant)]">
              {s.settingsLatestVersionBadge}
            </span>
          )
        )}
        {isDev && (
          <span
            className="flex items-center gap-1 rounded-full border px-2.5 py-0.5 font-mono text-[11px] font-bold leading-none"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-tertiary) 12%, transparent)',
              color: 'var(--md-sys-color-tertiary)',
              borderColor: 'color-mix(in srgb, var(--md-sys-color-tertiary) 35%, transparent)',
            }}
          >
            <Terminal size={11} />
            <span>{s.settingsDeveloperBadge}</span>
          </span>
        )}
      </div>

      <p className="mt-1 text-[13px] leading-snug text-[var(--md-sys-color-on-surface-variant)]">
        {s.appSubtitle}
      </p>

      <div className="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[12px] text-[var(--md-sys-color-on-surface-variant)]">
        <button
          type="button"
          onClick={() => void StudioApi.openExternalURL(CREATOR_GITHUB_URL)}
          className="cursor-pointer font-mono font-medium text-[var(--studio-text-accent)] hover:underline"
        >
          @{CREATOR_GITHUB_HANDLE}
        </button>
        <span aria-hidden="true" className="opacity-45">·</span>
        <span>{s.aboutStarSupportHint}</span>
      </div>
    </div>
  );
}

interface AboutUpdateActionProps {
  handlePrimaryAction: () => Promise<void>;
  isChecking: boolean;
  isDownloading: boolean;
  installing: boolean;
  canAutoInstallReady: boolean;
  hasUpdate: boolean;
}

function AboutUpdateAction({
  handlePrimaryAction,
  isChecking,
  isDownloading,
  installing,
  canAutoInstallReady,
  hasUpdate,
}: AboutUpdateActionProps) {
  const { s } = useTranslation();

  return (
    <button
      type="button"
      onClick={handlePrimaryAction}
      disabled={isChecking || installing}
      className="flex h-9 shrink-0 items-center gap-1.5 rounded-xl px-4 text-[13px] font-semibold transition-[opacity,transform] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)] hover:opacity-90 active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-60 cursor-pointer"
      style={{
        backgroundColor: 'var(--md-sys-color-primary)',
        color: 'var(--md-sys-color-on-primary)',
      }}
    >
      {isChecking || isDownloading ? (
        <RefreshCw size={14} className="animate-spin" />
      ) : canAutoInstallReady ? (
        <RotateCw size={14} className={installing ? 'animate-spin' : undefined} />
      ) : hasUpdate ? (
        <Download size={14} />
      ) : (
        <RefreshCw size={14} />
      )}
      <span>
        {isChecking
          ? s.settingsCheckingUpdate
          : installing
            ? s.updateDialogInstalling
            : isDownloading
              ? s.settingsViewDownloadProgress
              : canAutoInstallReady
                ? s.updateDialogAutoInstall
                : hasUpdate
                  ? s.updateBeaconReview
                  : s.settingsCheckUpdateBtn}
      </span>
    </button>
  );
}
