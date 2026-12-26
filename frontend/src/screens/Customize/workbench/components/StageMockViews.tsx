import React from 'react';
import { useTranslation } from '../../../../i18n';
import { CheckCircle2, ChevronRight, Folder, MoreHorizontal } from 'lucide-react';
import type { ThemeWallpaperSpec } from '../../../../types/ipc';
import {
  AntigravityBrandWatermark,
  AntigravityComposer,
  AppChatCodeSample,
  AppCollapsedTopBar,
  AppNativeSidebar,
} from './StageMockChrome';
import { WallpaperSurface } from './WallpaperSurface';

export interface WallpaperLayer {
  spec: ThemeWallpaperSpec;
  dataUrl: string;
}

/**
 * 1:1 像素级还原 Antigravity App Home 屏：
 * - 外窗底色使用 sidebar；右侧主画布为带圆角边框的浮岛容器（background）
 * - 有 home 壁纸时采用官方 5 段垂直渐隐遮罩 + 中上部磨砂欢迎胶囊；无壁纸时居中展示品牌 A 水印与纯净问候
 * - 底部居中固定真实两段式 Composer
 */
export const AppHomeMockView: React.FC<{
  homeWallpaper: WallpaperLayer | null;
  compact?: boolean;
  showSidebar?: boolean;
  onToggleSidebar?: () => void;
}> = ({ homeWallpaper, compact = false, showSidebar = true, onToggleSidebar }) => {
  const { s } = useTranslation();
  const sidebarVisible = !compact && showSidebar;

  return (
    <div
      className="relative flex h-full w-full flex-col overflow-hidden text-[11px]"
      style={{ color: 'var(--ag-fg)', backgroundColor: 'var(--ag-sidebar)' }}
    >
      {!sidebarVisible && <AppCollapsedTopBar onToggleSidebar={compact ? undefined : onToggleSidebar} />}

      <div className="flex min-h-0 flex-1">
        {sidebarVisible && <AppNativeSidebar onToggleSidebar={onToggleSidebar} />}

        <div className={sidebarVisible ? 'flex min-w-0 flex-1 py-2 pr-2' : 'flex min-w-0 flex-1 px-2 pb-2'}>
          <div
            className="relative flex h-full w-full flex-col overflow-hidden rounded-[14px] border"
            style={{ backgroundColor: 'var(--ag-bg)', borderColor: 'var(--ag-border)' }}
          >
            {homeWallpaper && (
              <div className="pointer-events-none absolute inset-x-0 top-0 z-0 h-[62%] overflow-hidden" aria-hidden="true">
                <WallpaperSurface
                  src={homeWallpaper.dataUrl}
                  opacity={homeWallpaper.spec.opacity || 1}
                  rendering={homeWallpaper.spec.rendering === 'pixelated' ? 'pixelated' : 'auto'}
                  objectFit="cover"
                  className="h-full w-full"
                />
                <div
                  className="absolute inset-0"
                  style={{
                    backgroundImage:
                      'linear-gradient(180deg, transparent 0%, transparent 16%, color-mix(in srgb, var(--ag-bg) 35%, transparent) 44%, color-mix(in srgb, var(--ag-bg) 74%, transparent) 68%, color-mix(in srgb, var(--ag-bg) 94%, transparent) 86%, var(--ag-bg) 100%)',
                  }}
                />
              </div>
            )}

            <div
              className="pointer-events-none absolute inset-0 z-0"
              style={{ background: 'radial-gradient(ellipse 68% 44% at 50% 0%, var(--ag-home-glow) 0%, transparent 72%)' }}
            />

            <div className={`relative z-10 flex min-h-0 flex-1 flex-col items-center justify-between ${compact ? 'px-3.5 py-4' : 'px-7 pt-8 pb-5'}`}>
              <div className="flex flex-1 flex-col items-center justify-center gap-2.5 text-center">
                {homeWallpaper ? (
                  <div
                    className="rounded-2xl border px-5 py-2.5 shadow-sm backdrop-blur-md"
                    style={{
                      backgroundColor: 'color-mix(in srgb, var(--ag-bg) 76%, transparent)',
                      borderColor: 'var(--ag-card-border)',
                    }}
                  >
                    <div className={`font-medium tracking-tight ${compact ? 'text-[13px]' : 'text-[16px]'}`}>
                      {s.themePreviewWelcome}
                    </div>
                  </div>
                ) : (
                  <>
                    <AntigravityBrandWatermark />
                    <div className={`font-medium tracking-tight ${compact ? 'text-[13px]' : 'text-[16px]'}`}>
                      {s.themePreviewGreeting}
                    </div>
                  </>
                )}
              </div>

              <div className="w-full max-w-[440px]">
                <AntigravityComposer mode="home" compact={compact} />
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
};

// 保留示例代码和链接的主题样式，语序由词典决定。
function previewLine(template: string, fields: Record<string, React.ReactNode>) {
  return template.split(/(\{\w+\})/).map((part, index) => (
    <React.Fragment key={index}>{fields[part] ?? part}</React.Fragment>
  ));
}

function AppChatConversationBody() {
  const { s, t } = useTranslation();
  const file = 'themes/light.json';
  return (
    <div className="relative z-10 mx-auto flex min-h-0 w-full max-w-[490px] flex-1 flex-col justify-between gap-2.5 px-5 py-3.5">
      <div className="space-y-2.5 overflow-hidden">
        <div
          className="ml-auto max-w-[82%] rounded-xl border px-3 py-2"
          style={{ backgroundColor: 'var(--ag-card)', borderColor: 'var(--ag-card-border)' }}
        >
          {previewLine(s.themePreviewQuestion, {
            '{file}': <code className="font-mono" style={{ color: 'var(--ag-code-fg)' }}>{file}</code>,
          })}
        </div>

        <div className="space-y-2">
          <div className="flex items-center gap-1 text-[10px]" style={{ color: 'var(--ag-muted)' }}>
            <span>{t('themePreviewThought', { seconds: 2 })}</span>
            <ChevronRight size={10} />
          </div>

          <div className="flex flex-wrap items-center gap-2 text-[10.5px]" style={{ color: 'var(--ag-muted)' }}>
            <span className="inline-flex items-center gap-1">
              <CheckCircle2 size={12} style={{ color: 'var(--ag-success)' }} />
              <span>{previewLine(s.themePreviewValidated, {
                '{file}': <span style={{ color: 'var(--ag-link)' }}>{file}</span>,
              })}</span>
            </span>
            <span className="inline-flex items-center gap-1 text-[9.5px]">
              <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: 'var(--ag-warning)' }} />
              <span>{s.themePreviewNoWarnings}</span>
            </span>
            <span className="inline-flex items-center gap-1 text-[9.5px]">
              <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: 'var(--ag-error)' }} />
              <span>{s.themePreviewNoErrors}</span>
            </span>
          </div>

          <p className="leading-relaxed">
            {previewLine(s.themePreviewResponse, {
              '{code}': (
                <code
                  className="rounded px-1 py-0.5 font-mono text-[10.5px]"
                  style={{ color: 'var(--ag-code-fg)', backgroundColor: 'color-mix(in srgb, var(--ag-fg) 6%, transparent)' }}
                >
                  codeForeground
                </code>
              ),
              '{link}': <span style={{ color: 'var(--ag-link)' }}>{s.themePreviewLink}</span>,
            })}
          </p>

          <AppChatCodeSample />
        </div>
      </div>

      <AntigravityComposer mode="chat" />
    </div>
  );
}

/**
 * 1:1 像素级还原 Antigravity App Chat 屏：
 * - 同样嵌套在 sidebar 外窗 + 圆角主画布中
 * - chat 全幅 object-cover + chatColumn 锚定阅读列（SVG object-fill）+ Strong Contrast 55% background 遮罩
 * - 真实呈现用户气泡、Thought 折叠行、工具成功行、无气泡 AI 正文、4% 代码块与底部两段式 Composer
 */
export const AppChatMockView: React.FC<{
  chatWallpaper: WallpaperLayer | null;
  chatColumnWallpaper: WallpaperLayer | null;
  strongContrast: boolean;
  showSidebar?: boolean;
  onToggleSidebar?: () => void;
}> = ({ chatWallpaper, chatColumnWallpaper, strongContrast, showSidebar = true, onToggleSidebar }) => {
  const { s } = useTranslation();
  return <div
    className="relative flex h-full w-full flex-col overflow-hidden text-[11px]"
    style={{ color: 'var(--ag-fg)', backgroundColor: 'var(--ag-sidebar)' }}
  >
    {!showSidebar && <AppCollapsedTopBar onToggleSidebar={onToggleSidebar} />}

    <div className="flex min-h-0 flex-1">
      {showSidebar && <AppNativeSidebar onToggleSidebar={onToggleSidebar} />}

      <div className={showSidebar ? 'flex min-w-0 flex-1 py-2 pr-2' : 'flex min-w-0 flex-1 px-2 pb-2'}>
        <div
          className="relative flex h-full w-full flex-col overflow-hidden rounded-[14px] border"
          style={{ backgroundColor: 'var(--ag-bg)', borderColor: 'var(--ag-border)' }}
        >
          {chatWallpaper && (
            <div className="pointer-events-none absolute inset-0 z-0 overflow-hidden" aria-hidden="true">
              <WallpaperSurface
                src={chatWallpaper.dataUrl}
                opacity={chatWallpaper.spec.opacity || 1}
                rendering={chatWallpaper.spec.rendering === 'pixelated' ? 'pixelated' : 'auto'}
                objectFit="cover"
                className="h-full w-full"
              />
            </div>
          )}

          {chatColumnWallpaper && (
            <div className="pointer-events-none absolute inset-y-0 left-1/2 z-0 w-[min(100%,540px)] -translate-x-1/2 overflow-hidden" aria-hidden="true">
              <WallpaperSurface
                src={chatColumnWallpaper.dataUrl}
                opacity={chatColumnWallpaper.spec.opacity || 1}
                rendering={chatColumnWallpaper.spec.rendering === 'pixelated' ? 'pixelated' : 'auto'}
                objectFit={chatColumnWallpaper.dataUrl.startsWith('data:image/svg+xml') ? 'fill' : 'cover'}
                className="h-full w-full"
              />
            </div>
          )}

          {strongContrast && (chatWallpaper || chatColumnWallpaper) && (
            <div className="pointer-events-none absolute inset-0 z-0" style={{ backgroundColor: 'color-mix(in srgb, var(--ag-bg) 55%, transparent)' }} />
          )}

          <div
            className="relative z-10 flex h-8 shrink-0 items-center justify-between border-b px-3.5 text-[10.5px] backdrop-blur-xs"
            style={{
              borderColor: 'var(--ag-border)',
              backgroundColor: 'color-mix(in srgb, var(--ag-bg) 70%, transparent)',
            }}
          >
            <div className="flex min-w-0 items-center gap-2">
              <span className="truncate font-medium">{s.themePreviewLightPresets}</span>
              <span
                className="inline-flex shrink-0 items-center gap-1 rounded-md border px-1.5 py-0.5 text-[9.5px]"
                style={{ borderColor: 'var(--ag-border)', color: 'var(--ag-muted)' }}
              >
                <Folder size={9} />
                antigravity-studio
              </span>
            </div>
            <MoreHorizontal size={12} style={{ color: 'var(--ag-muted)' }} />
          </div>

          <AppChatConversationBody />
        </div>
      </div>
    </div>
  </div>;
};
