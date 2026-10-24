import React, { useEffect, useState } from 'react';
import {
  Info,
  Sparkles,
  Terminal,
  ShieldCheck,
  RefreshCw,
  Download,
  ExternalLink,
  Code2,
  MessageSquareWarning,
  FolderCog,
  ClipboardCopy,
} from 'lucide-react';
import type { AppConfig } from '../../../types';
import { StudioApi } from '../../../ipc/bindings';
import { useTranslation } from '../../../i18n';
import { SettingsCard } from '../components/SettingRow';
import { notify } from '../../../stores/useNotificationStore';
import { useUpdateStore } from '../../../stores/useUpdateStore';

export interface AboutSettingsSectionProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => Promise<boolean>;
}

export const AboutSettingsSection: React.FC<AboutSettingsSectionProps> = ({
  config,
  onUpdateConfig,
}) => {
  const { s } = useTranslation();
  const [clickCount, setClickCount] = useState(0);
  const [lastClickTime, setLastClickTime] = useState(0);

  // 真实版本：来自后端 GetAppInfo（唯一事实源 model.AppVersion），不再硬编码
  const [appVersion, setAppVersion] = useState('');
  const [goVersion, setGoVersion] = useState('');
  const [buildTime, setBuildTime] = useState('');
  const [platformInfo, setPlatformInfo] = useState('');
  const [dataDir, setDataDir] = useState('');
  const [repoURL, setRepoURL] = useState('');
  const [issuesURL, setIssuesURL] = useState('');
  const activeRelease = useUpdateStore((state) => state.activeRelease);
  const isChecking = useUpdateStore((state) => state.isChecking);
  const checkForUpdates = useUpdateStore((state) => state.checkForUpdates);
  const openUpdateDialog = useUpdateStore((state) => state.openUpdateDialog);

  useEffect(() => {
    let cancelled = false;
    StudioApi.getAppInfo()
      .then((info) => {
        if (cancelled || !info) return;
        setAppVersion(info.version || '');
        setGoVersion(info.go_version || '');
        setBuildTime(info.build_time || '');
        setPlatformInfo(
          [info.platform, info.architecture].filter(Boolean).join(' / '),
        );
        setDataDir(info.data_dir || '');
        setRepoURL(info.repo_url || '');
        setIssuesURL(info.issues_url || '');
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, []);

  const isDev = Boolean(config?.developer_mode);

  const handleLogoClick = async () => {
    const now = Date.now();
    if (now - lastClickTime < 600) {
      const nextCount = clickCount + 1;
      setClickCount(nextCount);
      if (nextCount >= 5) {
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

  const handleCheckUpdate = async () => {
    if (isChecking) return;
    await checkForUpdates(true);
  };

  const handleCopyRuntimeInfo = async () => {
    const lines = [
      `App: Antigravity Studio v${appVersion}`,
      `Platform: ${platformInfo || '--'}`,
      `Go: ${goVersion || '--'}`,
      `Data dir: ${dataDir || '--'}`,
      `Proxy port: ${config?.go_proxy_port ?? '--'}`,
    ];
    try {
      await navigator.clipboard.writeText(lines.join('\n'));
      notify.success(s.settingsAboutCopied || '运行时信息已复制到剪贴板');
    } catch {
      notify.error(s.commonCopyFailed || '复制失败');
    }
  };

  const actionCards: Array<{
    key: string;
    icon: React.ReactNode;
    title: string;
    subtitle: string;
    onClick: () => void;
    disabled?: boolean;
  }> = [
    {
      key: 'repo',
      icon: <Code2 size={16} />,
      title: s.settingsRepo || '开源仓库',
      subtitle: repoURL ? repoURL.replace('https://', '') : 'GitHub',
      onClick: () => void StudioApi.openExternalURL(repoURL),
      disabled: !repoURL,
    },
    {
      key: 'feedback',
      icon: <MessageSquareWarning size={16} />,
      title: s.settingsFeedback || '反馈建议',
      subtitle: s.settingsFeedbackDesc || '提交 Issue 或加入交流群',
      onClick: () => void StudioApi.openExternalURL(issuesURL),
      disabled: !issuesURL,
    },
    {
      key: 'config-dir',
      icon: <FolderCog size={16} />,
      title: s.settingsConfigDir || '配置目录',
      subtitle: s.settingsOpenConfigDir || '打开数据与模型配置文件',
      onClick: () => void StudioApi.revealInFileManager(dataDir),
      disabled: !dataDir,
    },
    {
      key: 'copy-runtime',
      icon: <ClipboardCopy size={16} />,
      title: s.settingsAboutCopyRuntimeInfo || '复制诊断信息',
      subtitle: s.settingsAboutRuntimeDesc || '当前进程与宿主环境的实时元数据',
      onClick: () => void handleCopyRuntimeInfo(),
    },
  ];

  return (
    <div className="flex w-full flex-col gap-4">
      <SettingsCard title={s.settingsAbout || '关于 Antigravity Studio'} icon={<Info size={18} />}>
        <div className="flex items-center justify-between p-2">
          <div className="flex items-center gap-4">
            <div
              onClick={handleLogoClick}
              className="w-14 h-14 rounded-2xl bg-gradient-to-tr from-sky-600 to-indigo-600 flex items-center justify-center text-white shadow-md cursor-pointer hover:scale-105 active:scale-95 transition-transform"
              title={s.settingsDeveloperHint || '连续点击 5 次激活开发者模式'}
            >
              <Sparkles size={28} />
            </div>

            <div className="space-y-1">
              <div className="flex items-center gap-2">
                <h3 className="text-base font-bold text-[var(--md-sys-color-on-surface)]">Antigravity Studio</h3>
                {appVersion && (
                  <span className="px-2 py-0.5 rounded-full text-[11px] font-mono font-bold border"
                    style={{
                      backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 10%, transparent)',
                      color: 'var(--md-sys-color-primary)',
                      borderColor: 'color-mix(in srgb, var(--md-sys-color-primary) 35%, transparent)',
                    }}
                  >
                    v{appVersion}
                  </span>
                )}
                {isDev && (
                  <span className="px-2 py-0.5 rounded-full text-[11px] font-mono font-bold border flex items-center gap-1"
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
              <p className="text-xs text-[var(--md-sys-color-on-surface-variant)]">
                {s.settingsAboutRuntimeDesc || '面向 Google 官方 AI 生态的高性能本地桌面管理中枢'}
              </p>
            </div>
          </div>

          <div className="text-right text-xs text-[var(--md-sys-color-on-surface-variant)] font-mono space-y-0.5">
            <div>{[goVersion || 'Go', platformInfo || 'MyGo', 'React 19'].filter(Boolean).join(' · ')}</div>
            {buildTime && <div className="text-[11px]">{s.settingsAboutBuildTime || '构建时间'}: {buildTime}</div>}
          </div>
        </div>

        {/* 检查更新：真实请求 GitHub latest.json 比对 SemVer */}
        <div className="mt-3 flex items-center justify-between gap-3 px-2 py-2 rounded-lg border"
          style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)' }}
        >
          <div className="text-xs text-[var(--md-sys-color-on-surface-variant)]">
            <div className="font-medium text-[var(--md-sys-color-on-surface)]">
              {s.settingsAboutCheckUpdate || '检查更新'}
            </div>
            <div className="text-[11px] mt-0.5">
              {s.settingsAboutLatestJsonSource || '对比 GitHub Releases 的 latest.json 元数据'}
            </div>
          </div>
          <button
            onClick={handleCheckUpdate}
            disabled={isChecking}
            className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium transition-colors disabled:opacity-60 disabled:cursor-not-allowed"
            style={{
              backgroundColor: 'var(--md-sys-color-primary)',
              color: 'var(--md-sys-color-on-primary)',
            }}
          >
            <RefreshCw size={13} className={isChecking ? 'animate-spin' : ''} />
            <span>{isChecking ? (s.settingsAboutChecking || '检查中…') : (s.settingsAboutCheckUpdate || '检查更新')}</span>
          </button>
        </div>

        {activeRelease?.has_update && (
          <div className="mt-3 p-3 rounded-xl text-xs space-y-2"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 8%, transparent)',
              border: '1px solid color-mix(in srgb, var(--md-sys-color-primary) 30%, transparent)',
            }}
          >
            <div className="font-bold text-[var(--md-sys-color-primary)]">
              {s.updateDialogAvailableTitle?.replace('$version', activeRelease.latest_version)
                || `可用新版本：v${activeRelease.latest_version}（当前 v${activeRelease.current_version}）`}
            </div>
            {activeRelease.release_notes && (
              <pre className="max-h-32 overflow-auto whitespace-pre-wrap text-[11px] rounded-lg p-2"
                style={{
                  backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface) 70%, transparent)',
                  border: '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 60%, transparent)',
                  color: 'var(--md-sys-color-on-surface)',
                }}
              >
                {activeRelease.release_notes}
              </pre>
            )}
            <div className="flex items-center gap-2">
              <button
                onClick={openUpdateDialog}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg font-medium"
                style={{
                  backgroundColor: 'var(--md-sys-color-primary)',
                  color: 'var(--md-sys-color-on-primary)',
                }}
              >
                <Download size={13} />
                <span>{s.updateDialogDownloadNow || '下载并安装'}</span>
              </button>
              {activeRelease.release_url && (
                <button
                  onClick={() => void StudioApi.openExternalURL(activeRelease.release_url!)}
                  className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg border font-medium"
                  style={{
                    borderColor: 'color-mix(in srgb, var(--md-sys-color-primary) 45%, transparent)',
                    color: 'var(--md-sys-color-primary)',
                  }}
                >
                  <ExternalLink size={13} />
                  <span>{s.settingsAboutReleases || '发布页'}</span>
                </button>
              )}
            </div>
          </div>
        )}

        {/* 底部快捷操作卡片（开源仓库 / 反馈建议 / 配置目录 / 复制诊断信息） */}
        <div className="mt-3 grid grid-cols-1 gap-2 md:grid-cols-2">
          {actionCards.map((card) => (
            <button
              key={card.key}
              type="button"
              onClick={card.onClick}
              disabled={card.disabled}
              className="flex items-center gap-2.5 rounded-xl border px-3 py-2.5 text-left transition-colors disabled:cursor-not-allowed disabled:opacity-50"
              style={{
                borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 60%, transparent)',
                backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 28%, transparent)',
              }}
            >
              <span
                className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg"
                style={{
                  backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 12%, transparent)',
                  color: 'var(--md-sys-color-primary)',
                }}
              >
                {card.icon}
              </span>
              <span className="min-w-0">
                <span className="block truncate text-xs font-semibold text-[var(--md-sys-color-on-surface)]">
                  {card.title}
                </span>
                <span className="block truncate text-[11px] text-[var(--md-sys-color-on-surface-variant)]">
                  {card.subtitle}
                </span>
              </span>
            </button>
          ))}
        </div>

        {isDev && (
          <div className="mt-4 p-3.5 rounded-xl text-xs space-y-1"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-tertiary) 8%, transparent)',
              border: '1px solid color-mix(in srgb, var(--md-sys-color-tertiary) 30%, transparent)',
              color: 'var(--md-sys-color-on-surface)',
            }}
          >
            <div className="font-bold flex items-center gap-1.5 text-[var(--md-sys-color-tertiary)]">
              <ShieldCheck size={14} />
              <span>开发者模式特权已就绪</span>
            </div>
            <p className="text-[11px] text-[var(--md-sys-color-on-surface-variant)]">
              已开放模型中心【官方目录原始报文】与【修改后报文】审查入口，网络超时与重试日志将完整打印至标准输出。
            </p>
          </div>
        )}
      </SettingsCard>
    </div>
  );
};
