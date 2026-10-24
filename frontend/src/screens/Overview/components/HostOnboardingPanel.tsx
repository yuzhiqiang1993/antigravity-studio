import React, { useState } from 'react';
import { Rocket, Download, Compass, FolderSearch, Copy, Check } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { notify } from '../../../stores/useNotificationStore';
import { StudioButton } from '../../../components/StudioButton';
import { HOST_DOWNLOAD_URL } from '../types';

interface HostOnboardingPanelProps {
  onExploreAll: () => void;
  onConfigurePath: () => void;
  className?: string;
}

/**
 * 宿主接入引导面板 (HostOnboardingPanel):
 * 仅在首次探测结束且确实没有任何宿主安装时出现，提供官方下载与手动接入入口。
 * 配色全部走 MD3 主题令牌，随主题色板与明暗模式自动适配。
 */
export const HostOnboardingPanel: React.FC<HostOnboardingPanelProps> = ({
  onExploreAll,
  onConfigurePath,
  className,
}) => {
  const { s } = useTranslation();
  const [copied, setCopied] = useState(false);
  const [isHovered, setIsHovered] = useState(false);

  const handleCopyCli = () => {
    navigator.clipboard.writeText('agy-studio --dangerously-skip-permissions');
    setCopied(true);
    notify.success(s.hostCliLaunchCommandCopied || '启动命令已复制，在终端运行 agy-studio 即可');
    setTimeout(() => setCopied(false), 2000);
  };

  return (
    <div
      onMouseEnter={() => setIsHovered(true)}
      onMouseLeave={() => setIsHovered(false)}
      className={`relative overflow-hidden rounded-2xl border p-6 shadow-2xs hover:shadow-md ${
        className ?? ''
      }`}
      style={{
        backgroundColor:
          'color-mix(in srgb, var(--md-sys-color-surface-container-high, #FFFFFF) 90%, transparent)',
        borderColor: isHovered
          ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 65%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 75%, transparent)',
        backdropFilter: 'blur(12px)',
        transform: isHovered ? 'translateY(-2px)' : 'translateY(0)',
        transition:
          'transform 150ms cubic-bezier(0.4, 0, 0.2, 1), box-shadow 150ms cubic-bezier(0.4, 0, 0.2, 1), border-color 150ms cubic-bezier(0.4, 0, 0.2, 1)',
      }}
    >
      {/* 主题色柔光晕，避免大面积纯色留白 */}
      <div
        aria-hidden
        className="pointer-events-none absolute inset-0"
        style={{
          background:
            'radial-gradient(120% 140% at 0% 0%, color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 10%, transparent) 0%, transparent 58%)',
        }}
      />

      <div className="relative flex flex-col gap-4 sm:flex-row sm:items-start">
        <div
          className="flex h-14 w-14 shrink-0 items-center justify-center rounded-2xl border"
          style={{
            backgroundColor:
              'color-mix(in srgb, var(--md-sys-color-primary-container, #E0F2FE) 75%, transparent)',
            borderColor:
              'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 28%, transparent)',
            color: 'var(--md-sys-color-primary, #0284C7)',
          }}
        >
          <Rocket size={26} />
        </div>

        <div className="min-w-0 flex-1">
          <h3
            className="text-lg font-bold"
            style={{ color: 'var(--studio-text-primary, #0F172A)' }}
          >
            {s.hostOnboardingTitle || '未检测到任何 Antigravity 宿主客户端'}
          </h3>
          <p
            className="mt-1.5 max-w-[680px] text-sm leading-relaxed"
            style={{ color: 'var(--studio-text-muted, #64748B)' }}
          >
            {s.hostOnboardingDesc ||
              'Antigravity Studio 需配合 Antigravity App 使用。未检测到本地安装，建议前往官网下载：'}
          </p>

          <div className="mt-5 flex flex-wrap items-center gap-2.5">
            <a
              href={HOST_DOWNLOAD_URL.app}
              target="_blank"
              rel="noreferrer"
              className="inline-flex h-8 items-center gap-1.5 rounded-lg px-3 text-xs font-semibold shadow-2xs transition-all duration-150 hover:brightness-105 active:brightness-95"
              style={{
                backgroundColor: 'var(--md-sys-color-primary, #0284C7)',
                color: 'var(--md-sys-color-on-primary, #FFFFFF)',
              }}
            >
              <Download size={14} />
              <span>{s.hostDownloadOfficial || '前往官方下载'}</span>
            </a>

            <StudioButton
              variant="tonal"
              size="sm"
              icon={<Compass size={14} />}
              onClick={onExploreAll}
            >
              {s.hostDiscoverMoreAction || '查看接入生态'}
            </StudioButton>

            <StudioButton
              variant="outlined"
              size="sm"
              icon={<FolderSearch size={14} />}
              onClick={onConfigurePath}
            >
              {s.hostConfigurePath || '配置自定义路径'}
            </StudioButton>

            <StudioButton
              variant="outlined"
              size="sm"
              icon={copied ? <Check size={14} className="text-emerald-500" /> : <Copy size={14} />}
              onClick={handleCopyCli}
            >
              {copied
                ? s.hostCopiedCliCommand || '已复制命令'
                : s.hostCopyCliLaunchCommand || '复制启动命令'}
            </StudioButton>
          </div>
        </div>
      </div>
    </div>
  );
};
