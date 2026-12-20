import React from 'react';
import { Image as ImageIcon } from 'lucide-react';
import type { ThemePreviewPalette } from '../../../types/ipc';

interface ThemePreviewThumbnailProps {
  primary: ThemePreviewPalette;
  secondary?: ThemePreviewPalette;
  hasWallpaper?: boolean;
  className?: string;
}

function MiniWindowSkeleton({ preview }: { preview: ThemePreviewPalette }) {
  return (
    <div
      className="flex h-full w-full overflow-hidden"
      style={{ backgroundColor: preview.background, color: preview.foreground }}
    >
      {/* 迷你侧边栏 */}
      <div
        className="flex w-[26%] shrink-0 flex-col justify-between border-r p-1.5"
        style={{
          backgroundColor: preview.sidebar,
          borderColor: `color-mix(in srgb, ${preview.foreground} 14%, transparent)`,
        }}
      >
        <div className="space-y-1">
          <div className="h-1.5 w-5 rounded-full" style={{ backgroundColor: preview.primary }} />
          <div
            className="h-1.5 w-full rounded-sm"
            style={{ backgroundColor: `color-mix(in srgb, ${preview.primary} 28%, transparent)` }}
          />
          <div
            className="h-1 w-4/5 rounded-sm"
            style={{ backgroundColor: `color-mix(in srgb, ${preview.foreground} 20%, transparent)` }}
          />
          <div
            className="h-1 w-3/5 rounded-sm"
            style={{ backgroundColor: `color-mix(in srgb, ${preview.foreground} 16%, transparent)` }}
          />
        </div>
        <div
          className="h-1 w-3/4 rounded-full"
          style={{ backgroundColor: `color-mix(in srgb, ${preview.foreground} 18%, transparent)` }}
        />
      </div>

      {/* 迷你主工作区 */}
      <div className="flex flex-1 flex-col gap-1.5 p-2">
        <div className="flex items-center justify-between">
          <div
            className="h-1.5 w-10 rounded-full"
            style={{ backgroundColor: `color-mix(in srgb, ${preview.foreground} 65%, transparent)` }}
          />
          <div className="h-2.5 w-7 rounded-full" style={{ backgroundColor: preview.primary }} />
        </div>
        <div className="grid flex-1 grid-cols-2 gap-1.5">
          {[0, 1].map((idx) => (
            <div
              key={idx}
              className="flex flex-col justify-between rounded-md border p-1.5"
              style={{
                backgroundColor: preview.surface,
                borderColor: `color-mix(in srgb, ${preview.foreground} 14%, transparent)`,
              }}
            >
              <div
                className="h-1 w-2/3 rounded-full"
                style={{ backgroundColor: `color-mix(in srgb, ${preview.foreground} 35%, transparent)` }}
              />
              <div
                className="h-1.5 w-1/2 rounded-full"
                style={{
                  backgroundColor:
                    idx === 0
                      ? preview.primary
                      : `color-mix(in srgb, ${preview.foreground} 55%, transparent)`,
                }}
              />
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

/**
 * 零图片实时迷你窗口骨架预览：支持单模式与深浅双模式对角预览。
 */
export const ThemePreviewThumbnail: React.FC<ThemePreviewThumbnailProps> = ({
  primary,
  secondary,
  hasWallpaper = false,
  className = '',
}) => (
  <div
    className={`relative h-[76px] w-full overflow-hidden rounded-xl border border-[var(--md-sys-color-outline-variant)]/70 ${className}`}
  >
    <MiniWindowSkeleton preview={primary} />
    {secondary && (
      <div
        className="pointer-events-none absolute inset-0"
        style={{ clipPath: 'polygon(64% 0, 100% 0, 100% 100%, 42% 100%)' }}
      >
        <MiniWindowSkeleton preview={secondary} />
      </div>
    )}
    {hasWallpaper && (
      <span
        aria-hidden="true"
        className="pointer-events-none absolute right-1.5 bottom-1.5 inline-flex h-5 w-5 items-center justify-center rounded-md border border-white/25 bg-black/45 text-white backdrop-blur-xs"
      >
        <ImageIcon size={11} />
      </span>
    )}
  </div>
);
