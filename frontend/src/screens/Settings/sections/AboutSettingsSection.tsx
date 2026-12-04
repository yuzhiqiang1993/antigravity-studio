import type { UpdateCheckResult } from '../../../types/ipc';
import React, { useEffect, useState } from 'react';
import {
  Terminal,
  ShieldCheck,
  RefreshCw,
  RotateCw,
  Download,
  Code2,
  BookOpen,
  MessageSquareWarning,
  FolderCog,
} from 'lucide-react';
import type { AppConfig } from '../../../types';
import { StudioApi } from '../../../ipc/bindings';
import { useTranslation } from '../../../i18n';
import { StudioBrandMark } from '../../../components/StudioBrandMark';
import { notify } from '../../../stores/useNotificationStore';
import { useUpdateStore } from '../../../stores/useUpdateStore';
import { useInFlightSessionStore } from '../../../stores/useInFlightSessionStore';
import {
  countLiveInFlightSessions,
  getDownloadProgressInfo,
  getUpdateAssetPresentation,
} from '../../../utils/updatePresentation';

export interface AboutSettingsSectionProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => Promise<boolean>;
}

const BRAND_CLICKS_TO_UNLOCK = 8;

interface AboutActionCardProps {
  icon: React.ReactNode;
  title: string;
  subtitle: string;
  onClick: () => void;
  disabled?: boolean;
}

/**
 * 关于页快捷操作卡片。
 *
 * 悬停：容器底色由 `surface` 提升到 `surface-variant` 的半透明层，
 * 边框转为 primary 45%，图标底板同步换成 primary 容器色。
 * 过渡曲线复用全局 `--md-sys-motion-*` 令牌，不在此处另起一套时长。
 */
const AboutActionCard: React.FC<AboutActionCardProps> = ({
  icon,
  title,
  subtitle,
  onClick,
  disabled = false,
}) => (
  <button
    type="button"
    onClick={onClick}
    disabled={disabled}
    className={[
      'group flex w-full items-center gap-3 rounded-xl border px-4 py-3 text-left',
      'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)]',
      'bg-[var(--md-sys-color-surface)]',
      'transition-[background-color,border-color] duration-200 ease-[cubic-bezier(0.2,0,0,1)]',
      'hover:border-[color-mix(in_srgb,var(--md-sys-color-primary)_45%,transparent)]',
      'hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_55%,transparent)]',
      'active:scale-[0.995]',
      'disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)] disabled:hover:bg-[var(--md-sys-color-surface)]',
    ].join(' ')}
  >
    <span
      className={[
        'flex h-9 w-9 shrink-0 items-center justify-center rounded-lg',
        'bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_70%,transparent)]',
        'text-[var(--md-sys-color-primary)]',
        'transition-colors duration-200 ease-[cubic-bezier(0.2,0,0,1)]',
        'group-hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_14%,transparent)]',
      ].join(' ')}
    >
      {icon}
    </span>
    <span className="min-w-0">
      <span className="block truncate text-[13px] font-semibold leading-tight text-[var(--md-sys-color-on-surface)]">
        {title}
      </span>
      <span className="mt-0.5 block truncate text-[11px] leading-snug text-[var(--md-sys-color-on-surface-variant)]">
        {subtitle}
      </span>
    </span>
  </button>
);

/**
 * 关于页。
 *
 * 结构：品牌头部（Logo + 名称 + 版本胶囊 + 更新状态徽章 + 副标题 + 检查更新按钮），
 * 下方 2×2 快捷操作卡片。刻意不展示 Go 版本、平台、构建时间等进程元数据——
 * 这些是诊断信息，不属于用户视角的「关于我装了什么版本」。
 */
function useAboutUpdateState() {
  const activeRelease = useUpdateStore((state) => state.activeRelease);
  const downloadState = useUpdateStore((state) => state.downloadState);
  const isChecking = useUpdateStore((state) => state.isChecking);
  const installing = useUpdateStore((state) => state.installing);
  const checkForUpdates = useUpdateStore((state) => state.checkForUpdates);
  const openUpdateDialog = useUpdateStore((state) => state.openUpdateDialog);
  const autoInstall = useUpdateStore((state) => state.autoInstall);

  const hasUpdate = Boolean(activeRelease?.has_update);
  const isDownloading = hasUpdate && downloadState.status === 'downloading';
  const downloadProgress = getDownloadProgressInfo(downloadState);
  const isUpdateReady = Boolean(
    hasUpdate &&
      activeRelease &&
      downloadState.status === 'completed' &&
      getUpdateAssetPresentation(activeRelease, downloadState).matchesDownload,
  );
  const canAutoInstallReady = Boolean(isUpdateReady && activeRelease?.can_auto_install);

  const handlePrimaryAction = async () => {
    if (isChecking || installing) return;
    if (canAutoInstallReady) {
      const currentLive = countLiveInFlightSessions(
        useInFlightSessionStore.getState().activeSessions,
      );
      if (currentLive > 0) {
        openUpdateDialog();
        return;
      }
      await autoInstall();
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

export const AboutSettingsSection: React.FC<AboutSettingsSectionProps> = ({
  config,
  onUpdateConfig,
}) => {
  const { s } = useTranslation();
  const { handleLogoClick, isDev } = useDeveloperModeGesture({ config, onUpdateConfig });
  const { appVersion, repoURL, issuesURL, dataDir } = useAppInfo();
  const update = useAboutUpdateState();

  // 最近 7 天内检查过更新，才显示"最新版本"徽章；未检查过时不误导用户
  const hasCheckedRecently = Boolean(
    config?.last_check_update_timestamp &&
    Date.now() - config.last_check_update_timestamp < 7 * 24 * 60 * 60 * 1000,
  );

  return (
    <div className="flex w-full flex-col gap-4">
      <section className="w-full rounded-2xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] px-5 py-5 shadow-xs">
        <div className="flex items-center gap-4">
          {/* 品牌标识：连续点击 8 次切换开发者模式 */}
          <button
            type="button"
            onClick={handleLogoClick}
            aria-label={s.settingsDeveloperHint || '连续点击应用图标 8 次可打开开发者模式入口'}
            title={s.settingsDeveloperHint || '连续点击应用图标 8 次可打开开发者模式入口'}
            className="shrink-0 cursor-pointer rounded-xl p-0.5 transition-transform duration-200 ease-[cubic-bezier(0.2,0,0,1)] hover:scale-[1.04] active:scale-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--md-sys-color-primary)]"
          >
            <StudioBrandMark className="h-12 w-12" />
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

          <AboutUpdateAction
            handlePrimaryAction={update.handlePrimaryAction}
            isChecking={update.isChecking}
            isDownloading={update.isDownloading}
            installing={update.installing}
            canAutoInstallReady={update.canAutoInstallReady}
            hasUpdate={update.hasUpdate}
          />
        </div>

        {isDev && (
          <div
            className="mt-4 space-y-1 rounded-xl p-3.5 text-xs"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-tertiary) 8%, transparent)',
              border: '1px solid color-mix(in srgb, var(--md-sys-color-tertiary) 30%, transparent)',
              color: 'var(--md-sys-color-on-surface)',
            }}
          >
            <div className="flex items-center gap-1.5 font-bold text-[var(--md-sys-color-tertiary)]">
              <ShieldCheck size={14} />
              <span>开发者模式已开启</span>
            </div>
            <p className="text-[11px] text-[var(--md-sys-color-on-surface-variant)]">
              可在「模型」页查看官方原始 JSON 与改写后的 JSON，并记录完整请求与响应报文。
            </p>
          </div>
        )}
      </section>

      <AboutLinks
        repoURL={repoURL}
        issuesURL={issuesURL}
        dataDir={dataDir}
      />
    </div>
  );
};

interface AboutLinksProps {
  repoURL: string;
  issuesURL: string;
  dataDir: string;
}

function deriveUserGuideURL(repoURL: string): string {
  const trimmed = repoURL.trim().replace(/\/+$/, '');
  if (!trimmed) return '';
  const match = trimmed.match(/^https?:\/\/github\.com\/([^/]+)\/([^/]+)$/i);
  if (match) {
    return `https://${match[1].toLowerCase()}.github.io/${match[2]}/`;
  }
  return `${trimmed}/blob/main/docs/README.md`;
}

function AboutLinks({ repoURL, issuesURL, dataDir }: AboutLinksProps) {
  const { t, s } = useTranslation();
  const guideURL = deriveUserGuideURL(repoURL);
  const actionCards: AboutActionCardProps[] = [
    {
      icon: <BookOpen size={16} />,
      title: s.settingsUserGuide || '使用说明',
      subtitle: s.settingsUserGuideDesc || '查看功能说明、配置方法与常见问题',
      onClick: () => void StudioApi.openExternalURL(guideURL),
      disabled: !guideURL,
    },
    {
      icon: <Code2 size={16} />,
      title: s.settingsRepo || '开源仓库',
      subtitle: repoURL ? repoURL.replace(/^https?:\/\//, '') : 'GitHub',
      onClick: () => void StudioApi.openExternalURL(repoURL),
      disabled: !repoURL,
    },
    {
      icon: <MessageSquareWarning size={16} />,
      title: s.settingsFeedback || '反馈建议',
      subtitle: s.settingsFeedbackDesc || '提交 Issue 或加入交流群',
      onClick: () => void StudioApi.openExternalURL(issuesURL),
      disabled: !issuesURL,
    },
    {
      icon: <FolderCog size={16} />,
      title: s.settingsConfigDir || '配置目录',
      subtitle: s.settingsOpenConfigDir || '打开数据与模型配置文件',
      onClick: () => {
        void StudioApi.revealInFileManager(dataDir).catch((err: unknown) => {
          const message = err instanceof Error ? err.message : s.commonUnknownError;
          notify.error(t('settingsDataOpenDirFailed', { error: message || s.commonUnknownError }));
        });
      },
      disabled: !dataDir,
    },
  ];

  return (
    <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
      {actionCards.map((card) => (
        <AboutActionCard
          key={card.title}
          icon={card.icon}
          title={card.title}
          subtitle={card.subtitle}
          onClick={card.onClick}
          disabled={card.disabled}
        />
      ))}
    </div>
  );
}

function useAppInfo() {
  // 版本来自后端 GetAppInfo（唯一事实源 model.AppVersion）；其余字段仅用于说明链接
  const [appVersion, setAppVersion] = useState('');
  const [dataDir, setDataDir] = useState('');
  const [repoURL, setRepoURL] = useState('');
  const [issuesURL, setIssuesURL] = useState('');

  useEffect(() => {
    let cancelled = false;
    StudioApi.getAppInfo()
      .then((info) => {
        if (cancelled || !info) return;
        setAppVersion(info.version || '');
        setDataDir(info.data_dir || '');
        setRepoURL(info.repo_url || '');
        setIssuesURL(info.issues_url || '');
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, []);

  return { appVersion, repoURL, issuesURL, dataDir };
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
    if (now - lastClickTime < 600) {
      const nextCount = clickCount + 1;
      setClickCount(nextCount);
      if (nextCount >= BRAND_CLICKS_TO_UNLOCK) {
        const nextDev = !isDev;
        setClickCount(0);
        if (!await onUpdateConfig({ developer_mode: nextDev })) return;
        if (nextDev) {
          notify.success(s.settingsDeveloperEnabled || '开发者模式已启用');
        } else {
          notify.info(s.settingsDeveloperDisabled || '开发者模式已关闭');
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
  const { s } = useTranslation();

  return (
    <div className="min-w-0 flex-1">
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="text-base font-bold leading-tight text-[var(--md-sys-color-on-surface)]">
          Antigravity Studio
        </h3>
        {appVersion && (
          <span
            className="studio-badge-neutral rounded-full border px-2 py-0.5 font-mono text-[11px] font-bold leading-none"
          >
            v{appVersion}
          </span>
        )}
        {hasUpdate && activeRelease ? (
          <button
            type="button"
            onClick={openUpdateDialog}
            className={`${isUpdateReady ? 'studio-badge-success' : 'studio-badge-active'} rounded-full border px-2 py-0.5 font-mono text-[11px] font-bold leading-none transition-opacity hover:opacity-85 cursor-pointer`}
          >
            {isUpdateReady
              ? `${s.settingsUpdateReadyBadge || '已就绪'} v${activeRelease.latest_version}`
              : isDownloading
                ? `${s.settingsUpdateDownloadingBadge || '下载中'}${downloadPercent !== null ? ` ${downloadPercent}%` : '…'}`
                : `${s.settingsNewVersionBadge || '可更新'} v${activeRelease.latest_version}`}
          </button>
        ) : config?.ignored_version ? (
          !isChecking && (
            <button
              type="button"
              onClick={async () => {
                await StudioApi.clearIgnoredVersion();
                notify.info('已取消忽略，正在重新检查…');
                void checkForUpdates(true);
              }}
              className="rounded-full px-2 py-0.5 text-[11px] leading-none transition-opacity hover:opacity-80 cursor-pointer"
              style={{
                backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline) 15%, transparent)',
                color: 'var(--md-sys-color-on-surface-variant)',
              }}
            >
              {`已忽略 v${config.ignored_version}`}
            </button>
          )
        ) : (
          !isChecking && appVersion && hasCheckedRecently && (
            <span className="rounded-full bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_80%,transparent)] px-2 py-0.5 text-[11px] leading-none text-[var(--md-sys-color-on-surface-variant)]">
              {s.settingsLatestVersionBadge || '最新版本'}
            </span>
          )
        )}
        {isDev && (
          <span
            className="flex items-center gap-1 rounded-full border px-2 py-0.5 font-mono text-[11px] font-bold leading-none"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-tertiary) 12%, transparent)',
              color: 'var(--md-sys-color-tertiary)',
              borderColor: 'color-mix(in srgb, var(--md-sys-color-tertiary) 35%, transparent)',
            }}
          >
            <Terminal size={11} />
            <span>DEV MODE</span>
          </span>
        )}
      </div>
      <p className="mt-1 truncate text-xs leading-snug text-[var(--md-sys-color-on-surface-variant)]">
        {s.appSubtitle || 'Antigravity 账号管理、本地代理与自定义模型工具'}
      </p>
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
      className="flex shrink-0 items-center gap-1.5 rounded-lg px-3.5 py-2 text-xs font-semibold transition-[opacity,transform] duration-200 ease-[cubic-bezier(0.2,0,0,1)] hover:opacity-90 active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-60 cursor-pointer"
      style={{
        backgroundColor: 'var(--md-sys-color-primary)',
        color: 'var(--md-sys-color-on-primary)',
      }}
    >
      {isChecking || isDownloading ? (
        <RefreshCw size={13} className="animate-spin" />
      ) : canAutoInstallReady ? (
        <RotateCw size={13} className={installing ? 'animate-spin' : undefined} />
      ) : hasUpdate ? (
        <Download size={13} />
      ) : (
        <RefreshCw size={13} />
      )}
      <span>
        {isChecking
          ? (s.settingsCheckingUpdate || '正在检测...')
          : installing
            ? (s.updateDialogInstalling || '正在安装…')
            : isDownloading
              ? (s.settingsViewDownloadProgress || '查看进度')
              : canAutoInstallReady
                ? (s.updateDialogAutoInstall || '安装并重启')
                : hasUpdate
                  ? (s.updateBeaconReview || '查看更新')
                  : (s.settingsCheckUpdateBtn || '检查更新')}
      </span>
    </button>
  );
}
