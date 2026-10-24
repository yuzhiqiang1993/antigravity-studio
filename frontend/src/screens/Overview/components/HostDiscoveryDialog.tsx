import React from 'react';
import { Compass, Download, Folder, CheckCircle2, Circle } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import type { HostDetailedStatus } from '../../../types';
import type { HostKey } from '../types';
import { HOST_ICON_SRC } from '../types';

export interface HostDiscoveryDialogProps {
  hosts: HostDetailedStatus[];
  onDismiss: () => void;
  onConfigurePath: (hostKey: HostKey, title: string) => void;
}

interface HostDiscoveryMeta {
  key: HostKey;
  title: string;
  subtitle: string;
  downloadUrl: string;
}

const DISCOVERY_HOSTS: HostDiscoveryMeta[] = [
  {
    key: 'app',
    title: 'Antigravity App',
    subtitle: '新一代 AI 原生独立桌面应用环境',
    downloadUrl: 'https://antigravity.google/download#antigravity-2',
  },
  {
    key: 'extension',
    title: 'Antigravity for VS Code',
    subtitle: 'VS Code 官方原生插件，支持代码流式补全与行间交互',
    downloadUrl: 'https://marketplace.visualstudio.com/items?itemName=Google.antigravity',
  },
  {
    key: 'cli',
    title: 'Antigravity CLI',
    subtitle: '命令行开发工具，为终端交互注入完整多账号能力',
    downloadUrl: 'https://antigravity.google/download#cli',
  },
  {
    key: 'ide',
    title: 'Antigravity IDE',
    subtitle: '官方定制独立集成开发环境，深度适配上下文压缩协议',
    downloadUrl: 'https://antigravity.google/download#ide',
  },
];

/**
 * 宿主生态全景发现对话框 (HostDiscoveryDialog):
 * 1:1 对齐 CMP `ui/.../dialogs/HostDiscoveryDialog.kt`。
 */
export const HostDiscoveryDialog: React.FC<HostDiscoveryDialogProps> = ({
  hosts,
  onDismiss,
  onConfigurePath,
}) => {
  const { s } = useTranslation();

  const isHostInstalled = (key: HostKey) => {
    return hosts.some((h) => (h.type === key || (key === 'extension' && h.type === 'vscode') || (key === 'app' && h.type === 'standalone_app')) && h.is_installed);
  };

  return (
    <StudioDialogScaffold
      title={(s as any).hostDiscoveryDialogTitle || '宿主开发工具生态'}
      subtitle={(s as any).hostDiscoveryDialogSubtitle || '探索并接入 Antigravity 官方全套客户端生态'}
      icon={<Compass size={18} className="text-sky-500" />}
      maxWidth={620}
      onDismiss={onDismiss}
      actions={
        <div className="flex justify-end">
          <button
            type="button"
            onClick={onDismiss}
            className="px-4 py-1.5 rounded-xl border border-[var(--md-sys-color-outline-variant,#CBD5E1)] hover:bg-black/5 dark:hover:bg-white/10 text-xs font-semibold text-[var(--studio-text-secondary,#334155)] cursor-pointer transition-colors"
          >
            {(s as any).commonClose || '关闭'}
          </button>
        </div>
      }
    >
      <div className="space-y-4 pt-1">
        {/* 官方下载指引提示横幅 */}
        <div className="flex items-center justify-between p-3.5 rounded-xl bg-sky-50/70 dark:bg-sky-950/40 border border-sky-100 dark:border-sky-900/60 text-xs">
          <span className="text-[var(--studio-text-secondary,#334155)] font-medium">
            官方提供全套桌面、IDE 与终端工具，已安装工具由 Studio 自动纳管并接管流量。
          </span>
          <a
            href="https://antigravity.google"
            target="_blank"
            rel="noreferrer"
            className="px-3 py-1.5 rounded-lg bg-[var(--md-sys-color-primary)] hover:brightness-95 text-[var(--md-sys-color-on-primary)] font-bold flex items-center gap-1.5 shrink-0 shadow-2xs cursor-pointer ml-3 transition-colors"
          >
            <Download size={13} />
            <span>访问官网</span>
          </a>
        </div>

        {/* 宿主列表 */}
        <div className="space-y-3 max-h-[380px] overflow-y-auto pr-1">
          {DISCOVERY_HOSTS.map((item) => {
            const installed = isHostInstalled(item.key);
            const iconSrc = HOST_ICON_SRC[item.key];

            return (
              <div
                key={item.key}
                className="p-4 rounded-xl bg-slate-50 dark:bg-slate-900/60 border border-slate-200/80 dark:border-slate-800 flex items-center justify-between gap-3 hover:border-slate-300 dark:hover:border-slate-700 transition-colors"
              >
                <div className="flex items-center gap-3 min-w-0">
                  <div className="w-10 h-10 rounded-xl bg-white dark:bg-slate-800 border border-slate-200 dark:border-slate-700 flex items-center justify-center shrink-0">
                    <img src={iconSrc} alt={item.title} className="w-5 h-5 object-contain" />
                  </div>
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <h4 className="text-xs font-bold text-[var(--studio-text-primary,#0F172A)] truncate">{item.title}</h4>
                      <span
                        className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[10px] font-semibold ${
                          installed
                            ? 'bg-emerald-50 dark:bg-emerald-950/60 text-emerald-600 dark:text-emerald-400 border border-emerald-200 dark:border-emerald-800'
                            : 'bg-slate-200/60 dark:bg-slate-800 text-[var(--studio-text-muted)]'
                        }`}
                      >
                        {installed ? <CheckCircle2 size={10} /> : <Circle size={10} />}
                        <span>{installed ? '已安装' : '未检测到'}</span>
                      </span>
                    </div>
                    <p className="text-[11px] text-[var(--studio-text-muted,#64748B)] mt-0.5 truncate">{item.subtitle}</p>
                  </div>
                </div>

                <div className="flex items-center gap-2 shrink-0">
                  <button
                    type="button"
                    onClick={() => {
                      onDismiss();
                      onConfigurePath(item.key, item.title);
                    }}
                    className="flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-[var(--md-sys-color-outline-variant,#CBD5E1)] bg-white dark:bg-slate-800 hover:bg-slate-100 dark:hover:bg-slate-700 text-xs text-[var(--studio-text-secondary,#334155)] font-medium transition-colors cursor-pointer"
                  >
                    <Folder size={12} />
                    <span>配置路径</span>
                  </button>

                  <a
                    href={item.downloadUrl}
                    target="_blank"
                    rel="noreferrer"
                    className="flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-white dark:bg-slate-800 border border-[var(--md-sys-color-outline-variant,#CBD5E1)] hover:border-sky-400 hover:text-sky-600 dark:hover:text-sky-400 text-xs text-[var(--studio-text-secondary,#334155)] font-medium transition-colors cursor-pointer"
                  >
                    <Download size={12} />
                    <span>下载</span>
                  </a>
                </div>
              </div>
            );
          })}
        </div>
      </div>
    </StudioDialogScaffold>
  );
};
