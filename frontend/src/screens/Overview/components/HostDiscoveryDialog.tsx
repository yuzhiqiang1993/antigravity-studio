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
    subtitle: 'Antigravity 官方独立桌面端',
    downloadUrl: 'https://antigravity.google/download#antigravity-2',
  },
  {
    key: 'extension',
    title: 'Antigravity for VS Code',
    subtitle: '在 VS Code 中使用 Antigravity 补全与对话',
    downloadUrl: 'https://marketplace.visualstudio.com/items?itemName=Google.antigravity',
  },
  {
    key: 'cli',
    title: 'Antigravity CLI',
    subtitle: '在终端直接使用的命令行工具',
    downloadUrl: 'https://antigravity.google/download#cli',
  },
  {
    key: 'ide',
    title: 'Antigravity IDE',
    subtitle: 'Antigravity 官方定制 IDE',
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
      title={s.hostDiscoveryDialogTitle || '支持的客户端'}
      subtitle={s.hostDiscoveryDialogSubtitle || '查看并接入已安装的 Antigravity 客户端'}
      icon={<Compass size={18} className="text-[var(--studio-text-accent)]" />}
      maxWidth={620}
      onDismiss={onDismiss}
      actions={
        <div className="flex justify-end">
          <button
            type="button"
            onClick={onDismiss}
            className="px-4 py-1.5 rounded-xl border border-[var(--md-sys-color-outline-variant,#CBD5E1)] hover:bg-black/5 dark:hover:bg-white/10 text-xs font-semibold text-[var(--studio-text-secondary,#334155)] cursor-pointer transition-colors"
          >
            {s.commonClose || '关闭'}
          </button>
        </div>
      }
    >
      <div className="space-y-4 pt-1">
        {/* 官方下载指引提示横幅 */}
        <div className="flex items-center justify-between p-3.5 rounded-xl bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_55%,var(--md-sys-color-surface))] border border-[color-mix(in_srgb,var(--md-sys-color-primary)_22%,var(--md-sys-color-outline-variant))] text-xs">
          <span className="text-[var(--studio-text-secondary,#334155)] font-medium">
            已安装的客户端会自动识别，点一下即可开启本地代理。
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
                className="p-4 rounded-xl bg-[var(--md-sys-color-surface-container-low)] border border-[var(--md-sys-color-outline-variant)] flex items-center justify-between gap-3 hover:border-[var(--md-sys-color-outline)] transition-colors"
              >
                <div className="flex items-center gap-3 min-w-0">
                  <div className="w-10 h-10 rounded-xl bg-[var(--md-sys-color-surface-container-lowest)] dark:bg-[var(--md-sys-color-surface-container-high)] border border-[var(--md-sys-color-outline-variant)] flex items-center justify-center shrink-0">
                    <img src={iconSrc} alt={item.title} className="w-5 h-5 object-contain" />
                  </div>
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <h4 className="text-xs font-bold text-[var(--studio-text-primary,#0F172A)] truncate">{item.title}</h4>
                      <span
                        className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[10px] font-semibold border ${
                          installed ? 'studio-badge-success' : 'studio-badge-neutral'
                        }`}
                      >
                        {installed ? <CheckCircle2 size={10} /> : <Circle size={10} />}
                        <span>{installed ? '已安装' : '未检测到'}</span>
                      </span>
                    </div>
                    <p className="text-[11px] text-[var(--studio-text-muted,#4B5B70)] mt-0.5 truncate">{item.subtitle}</p>
                  </div>
                </div>

                <div className="flex items-center gap-2 shrink-0">
                  <button
                    type="button"
                    onClick={() => {
                      onDismiss();
                      onConfigurePath(item.key, item.title);
                    }}
                    className="flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-[var(--md-sys-color-outline-variant,#CBD5E1)] bg-[var(--md-sys-color-surface-container-lowest)] dark:bg-[var(--md-sys-color-surface-container-high)] hover:bg-[var(--md-sys-color-surface-variant)] text-xs text-[var(--studio-text-secondary,#334155)] font-medium transition-colors cursor-pointer"
                  >
                    <Folder size={12} />
                    <span>配置路径</span>
                  </button>

                  <a
                    href={item.downloadUrl}
                    target="_blank"
                    rel="noreferrer"
                    className="flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-[var(--md-sys-color-surface-container-lowest)] dark:bg-[var(--md-sys-color-surface-container-high)] border border-[var(--md-sys-color-outline-variant,#CBD5E1)] hover:border-[var(--md-sys-color-primary)] hover:text-[var(--studio-text-accent)] text-xs text-[var(--studio-text-secondary,#334155)] font-medium transition-colors cursor-pointer"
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
