import React, { useEffect, useState } from 'react';
import { Info, Sparkles, Terminal, ShieldCheck, RefreshCw, Download, ExternalLink } from 'lucide-react';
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
  const activeRelease = useUpdateStore((state) => state.activeRelease);
  const isChecking = useUpdateStore((state) => state.isChecking);
  const checkForUpdates = useUpdateStore((state) => state.checkForUpdates);
  const openUpdateDialog = useUpdateStore((state) => state.openUpdateDialog);

  useEffect(() => {
    let cancelled = false;
    StudioApi.getAppInfo()
      .then((info) => {
        if (cancelled) return;
        setAppVersion(info?.version || '');
        setGoVersion(info?.go_version || '');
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
          notify.success('🎉 开发者模式已激活！原始报文审查与调试端点已就绪。');
        } else {
          notify.info('开发者模式已停用。');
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

  return (
    <div className="flex w-full flex-col gap-4">
      <SettingsCard title={s.settingsAbout || '关于 Antigravity Studio'} icon={<Info size={18} />}>
        <div className="flex items-center justify-between p-2">
          <div className="flex items-center gap-4">
            <div
              onClick={handleLogoClick}
              className="w-14 h-14 rounded-2xl bg-gradient-to-tr from-sky-600 to-indigo-600 flex items-center justify-center text-white shadow-md cursor-pointer hover:scale-105 active:scale-95 transition-transform"
              title="连续点击 5 次激活开发者模式"
            >
              <Sparkles size={28} />
            </div>

            <div className="space-y-1">
              <div className="flex items-center gap-2">
                <h3 className="text-base font-bold text-slate-800 dark:text-slate-100">Antigravity Studio</h3>
                {appVersion && (
                  <span className="px-2 py-0.5 rounded-full bg-sky-50 dark:bg-sky-950/40 text-sky-600 dark:text-sky-400 text-[11px] font-mono font-bold border border-sky-200 dark:border-sky-800/60">
                    v{appVersion}
                  </span>
                )}
                {isDev && (
                  <span className="px-2 py-0.5 rounded-full bg-purple-50 dark:bg-purple-950/40 text-purple-600 dark:text-purple-400 text-[11px] font-mono font-bold border border-purple-200 dark:border-purple-800/60 flex items-center gap-1">
                    <Terminal size={11} />
                    <span>DEV MODE</span>
                  </span>
                )}
              </div>
              <p className="text-xs text-slate-500 dark:text-slate-400">
                面向 Google 官方 AI 生态的高性能本地桌面管理中枢
              </p>
            </div>
          </div>

          <div className="text-right text-xs text-slate-500 dark:text-slate-400 font-mono space-y-0.5">
            <div>{goVersion || 'Go'} · MyGo · React 19</div>
            <div className="text-[11px] text-slate-500 dark:text-slate-400">物理内存常驻约 35~65MB</div>
          </div>
        </div>

        {/* 检查更新：真实请求 GitHub latest.json 比对 SemVer */}
        <div className="mt-3 flex items-center justify-between gap-3 px-2 py-2 rounded-lg border border-slate-200/70 dark:border-slate-800">
          <div className="text-xs text-slate-600 dark:text-slate-400">
            <div className="font-medium text-slate-800 dark:text-slate-200">检查更新</div>
            <div className="text-[11px] text-slate-500 dark:text-slate-400 mt-0.5">
              对比 GitHub Releases 的 latest.json 元数据
            </div>
          </div>
          <button
            onClick={handleCheckUpdate}
            disabled={isChecking}
            className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-sky-600 text-white hover:bg-sky-700 disabled:opacity-60 disabled:cursor-not-allowed transition-colors"
          >
            <RefreshCw size={13} className={isChecking ? 'animate-spin' : ''} />
            <span>{isChecking ? '检查中…' : '检查更新'}</span>
          </button>
        </div>

        {activeRelease?.has_update && (
          <div className="mt-3 p-3 rounded-xl bg-sky-50/70 dark:bg-sky-950/30 border border-sky-200 dark:border-sky-800/60 text-xs space-y-2">
            <div className="font-bold text-sky-900 dark:text-sky-200">
              可用新版本：v{activeRelease.latest_version}（当前 v{activeRelease.current_version}）
            </div>
            {activeRelease.release_notes && (
              <pre className="max-h-32 overflow-auto whitespace-pre-wrap text-[11px] text-sky-800 dark:text-sky-200 bg-white/70 dark:bg-slate-900/60 rounded-lg p-2 border border-sky-100 dark:border-sky-900/40">
                {activeRelease.release_notes}
              </pre>
            )}
            <div className="flex items-center gap-2">
              <button
                onClick={openUpdateDialog}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-sky-600 text-white hover:bg-sky-700 transition-colors font-medium"
              >
                <Download size={13} />
                <span>下载并安装</span>
              </button>
              {activeRelease.release_url && (
                <button
                  onClick={() => void StudioApi.openExternalURL(activeRelease.release_url)}
                  className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-sky-300 dark:border-sky-700 text-sky-700 dark:text-sky-300 hover:bg-sky-100 dark:hover:bg-sky-900/40 transition-colors font-medium"
                >
                  <ExternalLink size={13} />
                  <span>发布页</span>
                </button>
              )}
            </div>
          </div>
        )}

        {isDev && (
          <div className="mt-4 p-3.5 rounded-xl bg-purple-50/60 dark:bg-purple-950/30 border border-purple-200/80 dark:border-purple-800/60 text-xs text-purple-900 dark:text-purple-200 space-y-1">
            <div className="font-bold flex items-center gap-1.5">
              <ShieldCheck size={14} className="text-purple-600 dark:text-purple-400" />
              <span>开发者模式特权已就绪</span>
            </div>
            <p className="text-[11px] text-purple-700">
              已开放模型中心【官方目录原始报文】与【修改后报文】审查入口，网络超时与重试日志将完整打印至标准输出。
            </p>
          </div>
        )}
      </SettingsCard>
    </div>
  );
};
