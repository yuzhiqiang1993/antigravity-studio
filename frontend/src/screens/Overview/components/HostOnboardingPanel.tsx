import React, { useState } from 'react';
import { Rocket, Download, Compass, FolderSearch, Copy, Check } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { notify } from '../../../stores/useNotificationStore';

interface HostOnboardingPanelProps {
  onExploreAll: () => void;
  onConfigurePath: () => void;
  className?: string;
}

export const HostOnboardingPanel: React.FC<HostOnboardingPanelProps> = ({
  onExploreAll,
  onConfigurePath,
  className,
}) => {
  const { s } = useTranslation();
  const [copied, setCopied] = useState(false);

  const handleCopyCli = () => {
    navigator.clipboard.writeText('agy-studio --dangerously-skip-permissions');
    setCopied(true);
    notify.success('CLI 启动接管命令已复制至剪贴板');
    setTimeout(() => setCopied(false), 2000);
  };

  return (
    <div
      className={`rounded-2xl border p-7 transition-all duration-300 shadow-xs hover:shadow-md bg-white dark:bg-slate-900/80 border-slate-200/90 dark:border-slate-800 ${
        className ?? ''
      }`}
    >
      <div className="flex items-start gap-4">
        <div className="w-12 h-12 rounded-xl flex items-center justify-center shrink-0 bg-sky-50 dark:bg-sky-500/15 border border-sky-200 dark:border-sky-500/30 text-sky-600 dark:text-sky-400">
          <Rocket size={26} />
        </div>

        <div className="min-w-0 flex-1">
          <h3 className="text-lg font-bold text-slate-800 dark:text-slate-100">
            {s.hostOnboardingTitle || '未检测到任何 Antigravity 宿主客户端'}
          </h3>
          <p className="text-sm text-slate-500 dark:text-slate-400 mt-1">
            {s.hostOnboardingDesc ||
              '安装官方桌面客户端、VS Code 原生扩展、CLI 或全功能 IDE 即可享受本地透明网关调度加速'}
          </p>

          <div className="flex flex-wrap items-center gap-3 mt-5">
            <a
              href="https://antigravity.google/download"
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-2 px-4 py-2 rounded-xl bg-sky-500 hover:bg-sky-600 text-white text-xs font-bold shadow-xs transition-colors cursor-pointer"
            >
              <Download size={14} />
              <span>{s.hostDownloadOfficial || '前往官方下载'}</span>
            </a>

            <button
              type="button"
              onClick={onExploreAll}
              className="inline-flex items-center gap-2 px-4 py-2 rounded-xl border border-slate-200 dark:border-slate-700 hover:bg-slate-50 dark:hover:bg-slate-800 text-slate-700 dark:text-slate-300 text-xs font-bold transition-colors cursor-pointer"
            >
              <Compass size={14} />
              <span>{s.hostDiscoverMoreAction || '查看接入生态'}</span>
            </button>

            <button
              type="button"
              onClick={onConfigurePath}
              className="inline-flex items-center gap-2 px-4 py-2 rounded-xl border border-slate-200 dark:border-slate-700 hover:bg-slate-50 dark:hover:bg-slate-800 text-slate-700 dark:text-slate-300 text-xs font-bold transition-colors cursor-pointer"
            >
              <FolderSearch size={14} />
              <span>{s.hostConfigurePath || '配置自定义路径'}</span>
            </button>

            <button
              type="button"
              onClick={handleCopyCli}
              className="inline-flex items-center gap-2 px-4 py-2 rounded-xl border border-slate-200 dark:border-slate-700 hover:bg-slate-50 dark:hover:bg-slate-800 text-slate-700 dark:text-slate-300 text-xs font-bold transition-colors cursor-pointer"
            >
              {copied ? <Check size={14} className="text-emerald-500" /> : <Copy size={14} />}
              <span>{copied ? '已复制命令' : '复制 CLI 启动命令'}</span>
            </button>
          </div>
        </div>
      </div>
    </div>
  );
};
