import React, { useEffect, useMemo, useState } from 'react';
import { clsx } from 'clsx';
import {
  CheckCircle2,
  Columns2,
  Contrast,
  Image as ImageIcon,
  ImageOff,
  Maximize2,
  MessageSquare,
  Minimize2,
  PanelLeft,
  Sparkles,
} from 'lucide-react';
import type { EditableThemeVariant } from '../../../../types/ipc';
import { useTranslation } from '../../../../i18n';
import { StudioSegmented } from '../../../../components/ui/StudioSegmented';
import { StudioInlineAlert } from '../../../../components/ui/StudioInlineAlert';
import { useThemeWorkbenchStore, type WorkbenchSceneId } from '../../../../stores/useThemeWorkbenchStore';
import {
  appTokensToStyle,
  evaluateOfficialContrast,
  resolveAppPreviewTokens,
  resolveSlotWallpaper,
  type OfficialContrastItem,
} from '../lib/draftUtils';
import { AppChatMockView, AppHomeMockView } from './StageMockViews';

function ScopedAppCanvas({
  variant,
  wallpaperUrls,
  scene,
  showWallpaper,
  strongContrast,
  showSidebar,
  onToggleSidebar,
  compact = false,
  badge,
}: {
  variant: EditableThemeVariant;
  wallpaperUrls: Record<string, string>;
  scene: Exclude<WorkbenchSceneId, 'compare'>;
  showWallpaper: boolean;
  strongContrast: boolean;
  showSidebar: boolean;
  onToggleSidebar?: () => void;
  compact?: boolean;
  badge?: string;
}) {
  const tokens = useMemo(() => resolveAppPreviewTokens(variant, strongContrast), [strongContrast, variant]);
  const scopedStyle = useMemo(() => appTokensToStyle(tokens), [tokens]);
  const homeWP = showWallpaper ? resolveSlotWallpaper(variant, wallpaperUrls, 'home') : null;
  const chatWP = showWallpaper ? resolveSlotWallpaper(variant, wallpaperUrls, 'chat') : null;
  const colWP = showWallpaper ? resolveSlotWallpaper(variant, wallpaperUrls, 'chatColumn') : null;

  return (
    <div
      style={scopedStyle}
      className="relative h-full w-full overflow-hidden rounded-2xl border border-[var(--md-sys-color-outline-variant)] shadow-sm"
    >
      {scene === 'app_home' ? (
        <AppHomeMockView
          homeWallpaper={homeWP}
          compact={compact}
          showSidebar={showSidebar}
          onToggleSidebar={onToggleSidebar}
        />
      ) : (
        <AppChatMockView
          chatWallpaper={chatWP}
          chatColumnWallpaper={colWP}
          strongContrast={strongContrast}
          showSidebar={showSidebar}
          onToggleSidebar={onToggleSidebar}
        />
      )}
      {badge && (
        <span className="pointer-events-none absolute right-2.5 bottom-2.5 z-20 rounded-md bg-black/55 px-2 py-0.5 text-[10px] font-semibold text-white backdrop-blur-xs">
          {badge}
        </span>
      )}
    </div>
  );
}

function OfficialContrastBar({ checks }: { checks: OfficialContrastItem[] }) {
  const { s } = useTranslation();
  const labelMap: Record<OfficialContrastItem['id'], string> = {
    body: s.themeWorkbenchContrastBody,
    button: s.themeWorkbenchContrastButton,
    code: s.themeWorkbenchContrastCode,
    comment: s.themeWorkbenchContrastComment,
  };
  const allPass = checks.every((c) => c.pass);

  return (
    <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--md-sys-color-outline-variant)]/70 bg-[var(--md-sys-color-surface)] px-3.5 py-2">
      <div className="flex flex-wrap items-center gap-3">
        {checks.map((item) => (
          <div key={item.id} className="flex items-center gap-1.5 text-[11px]">
            <span
              className="h-3 w-3 rounded-full border border-[var(--md-sys-color-outline-variant)]"
              style={{ background: `linear-gradient(135deg, ${item.fgHex} 50%, ${item.bgHex} 50%)` }}
            />
            <span className="text-[var(--studio-text-muted)]">{labelMap[item.id]}</span>
            <span className="font-mono font-semibold tabular-nums text-[var(--studio-text-primary)]">
              {item.ratio.toFixed(1)}:1
            </span>
            <span
              className={clsx(
                'rounded px-1 text-[10px] font-bold',
                item.pass
                  ? 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400'
                  : 'bg-amber-500/15 text-amber-600 dark:text-amber-400',
              )}
            >
              {item.pass ? item.grade : `<${item.threshold}`}
            </span>
          </div>
        ))}
      </div>

      <div className="flex items-center gap-1.5 text-[11px]">
        <CheckCircle2 size={12} className={allPass ? 'text-emerald-500' : 'text-amber-500'} />
        <span className="text-[var(--studio-text-muted)]">
          {allPass ? s.themeWorkbenchContrastAllPass : s.themeWorkbenchContrastWarn}
        </span>
      </div>
    </div>
  );
}

function StageToolbar({
  effectiveScene,
  canCompare,
  strongContrast,
  stageShowWallpaper,
  showSidebar,
  fullscreen,
  onSceneChange,
  onToggleStrong,
  onToggleWallpaper,
  onToggleSidebar,
  onToggleFullscreen,
}: {
  effectiveScene: WorkbenchSceneId;
  canCompare: boolean;
  strongContrast: boolean;
  stageShowWallpaper: boolean;
  showSidebar: boolean;
  fullscreen: boolean;
  onSceneChange: (scene: WorkbenchSceneId) => void;
  onToggleStrong: () => void;
  onToggleWallpaper: () => void;
  onToggleSidebar: () => void;
  onToggleFullscreen: () => void;
}) {
  const { s } = useTranslation();
  const sceneOptions: { value: WorkbenchSceneId; label: string; icon: React.ReactNode }[] = [
    { value: 'app_home', label: s.themeWorkbenchSceneHome, icon: <Sparkles size={13} /> },
    { value: 'app_chat', label: s.themeWorkbenchSceneChat, icon: <MessageSquare size={13} /> },
    ...(canCompare ? [{ value: 'compare' as const, label: s.themeWorkbenchSceneCompare, icon: <Columns2 size={13} /> }] : []),
  ];
  const toggleBtnCls = (active: boolean) =>
    clsx(
      'inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-lg border px-2.5 text-[12px] font-medium transition-colors',
      active
        ? 'border-[var(--md-sys-color-primary)] bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)]'
        : 'border-[var(--md-sys-color-outline-variant)] text-[var(--studio-text-secondary)] hover:border-[var(--md-sys-color-outline)] hover:text-[var(--studio-text-primary)]',
    );

  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <StudioSegmented<WorkbenchSceneId> size="sm" value={effectiveScene} onChange={onSceneChange} options={sceneOptions} />
      <div className="flex items-center gap-1.5">
        {effectiveScene !== 'compare' && (
          <button type="button" onClick={onToggleSidebar} className={toggleBtnCls(showSidebar)} title={s.themeWorkbenchToggleSidebar}>
            <PanelLeft size={13} />
          </button>
        )}
        <button type="button" onClick={onToggleStrong} className={toggleBtnCls(strongContrast)}>
          <Contrast size={13} />
          <span>{s.themeWorkbenchStrongContrast}</span>
        </button>
        <button type="button" onClick={onToggleWallpaper} className={toggleBtnCls(false)}>
          {stageShowWallpaper ? <ImageIcon size={13} /> : <ImageOff size={13} />}
          <span>{stageShowWallpaper ? s.themeWorkbenchWallpaperShown : s.themeWorkbenchWallpaperHidden}</span>
        </button>
        <button type="button" onClick={onToggleFullscreen} className={toggleBtnCls(fullscreen)} title={fullscreen ? s.themeWorkbenchExitFullscreen : s.themeWorkbenchFullscreen}>
          {fullscreen ? <Minimize2 size={13} /> : <Maximize2 size={13} />}
        </button>
      </div>
    </div>
  );
}

function useEscapeExitFullscreen(active: boolean, onExit: () => void) {
  useEffect(() => {
    if (!active) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onExit();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [active, onExit]);
}

/**
 * 1:1 Antigravity App 宿主主题预览大舞台：Home 屏 / Chat & 代码屏 / 日夜对比 + 侧栏折叠 + 沉浸全屏。
 */
export const WorkbenchStage: React.FC = () => {
  const { s } = useTranslation();
  const draft = useThemeWorkbenchStore((st) => st.draft);
  const activeVariantIndex = useThemeWorkbenchStore((st) => st.activeVariantIndex);
  const scene = useThemeWorkbenchStore((st) => st.scene);
  const strongContrast = useThemeWorkbenchStore((st) => st.strongContrast);
  const stageShowWallpaper = useThemeWorkbenchStore((st) => st.stageShowWallpaper);
  const fullscreenPreview = useThemeWorkbenchStore((st) => st.fullscreenPreview);
  const watchErrors = useThemeWorkbenchStore((st) => st.watchErrors);
  const setScene = useThemeWorkbenchStore((st) => st.setScene);
  const setStrongContrast = useThemeWorkbenchStore((st) => st.setStrongContrast);
  const setStageShowWallpaper = useThemeWorkbenchStore((st) => st.setStageShowWallpaper);
  const setFullscreenPreview = useThemeWorkbenchStore((st) => st.setFullscreenPreview);
  const [showSidebar, setShowSidebar] = useState(true);

  useEscapeExitFullscreen(fullscreenPreview, () => setFullscreenPreview(false));

  const variant = draft ? (draft.variants[activeVariantIndex] ?? draft.variants[0]) : null;
  const checks = useMemo(
    () => (variant ? evaluateOfficialContrast(variant, strongContrast) : []),
    [strongContrast, variant],
  );

  if (!draft || !variant) return null;

  const darkVariant = draft.variants.find((v) => v.mode === 'dark');
  const lightVariant = draft.variants.find((v) => v.mode === 'light');
  const canCompare = Boolean(darkVariant && lightVariant);
  const effectiveScene: WorkbenchSceneId = scene === 'compare' && !canCompare ? 'app_home' : scene;

  const canvasNode =
    effectiveScene === 'compare' && darkVariant && lightVariant ? (
      <div className="grid h-full grid-cols-1 gap-3 xl:grid-cols-2">
        <ScopedAppCanvas variant={lightVariant} wallpaperUrls={draft.wallpaperUrls} scene="app_home" showWallpaper={stageShowWallpaper} strongContrast={strongContrast} showSidebar={false} compact badge={s.hostThemeModeLight} />
        <ScopedAppCanvas variant={darkVariant} wallpaperUrls={draft.wallpaperUrls} scene="app_home" showWallpaper={stageShowWallpaper} strongContrast={strongContrast} showSidebar={false} compact badge={s.hostThemeModeDark} />
      </div>
    ) : (
      <ScopedAppCanvas
        variant={variant}
        wallpaperUrls={draft.wallpaperUrls}
        scene={effectiveScene === 'compare' ? 'app_home' : effectiveScene}
        showWallpaper={stageShowWallpaper}
        strongContrast={strongContrast}
        showSidebar={showSidebar}
        onToggleSidebar={() => setShowSidebar((v) => !v)}
      />
    );

  const stageBody = (
    <section
      className={
        fullscreenPreview
          ? 'fixed inset-3 z-50 flex flex-col gap-3 rounded-2xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] p-4 shadow-2xl'
          : 'flex min-h-[460px] shrink-0 min-w-0 flex-col gap-3 p-4 @4xl:min-h-0 @4xl:shrink @4xl:flex-1 @4xl:p-5'
      }
    >
      <StageToolbar
        effectiveScene={effectiveScene}
        canCompare={canCompare}
        strongContrast={strongContrast}
        stageShowWallpaper={stageShowWallpaper}
        showSidebar={showSidebar}
        fullscreen={fullscreenPreview}
        onSceneChange={setScene}
        onToggleStrong={() => setStrongContrast(!strongContrast)}
        onToggleWallpaper={() => setStageShowWallpaper(!stageShowWallpaper)}
        onToggleSidebar={() => setShowSidebar((v) => !v)}
        onToggleFullscreen={() => setFullscreenPreview(!fullscreenPreview)}
      />

      {watchErrors.length > 0 && (
        <StudioInlineAlert variant="error" title={s.themeWorkbenchWatchErrorTitle}>
          <ul className="list-disc space-y-0.5 pl-4 text-[12px]">
            {watchErrors.slice(0, 4).map((err, i) => (
              <li key={i}>{err}</li>
            ))}
          </ul>
        </StudioInlineAlert>
      )}

      <div className="min-h-[360px] flex-1 @4xl:min-h-0">{canvasNode}</div>
      <OfficialContrastBar checks={checks} />
    </section>
  );

  return fullscreenPreview ? (
    <>
      <div className="fixed inset-0 z-40 bg-black/45 backdrop-blur-xs" onClick={() => setFullscreenPreview(false)} />
      {stageBody}
    </>
  ) : (
    stageBody
  );
};
