import React, { useEffect } from 'react';
import { ArrowLeft, Code2, FileJson, Image as ImageIcon, Loader2, Palette } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { dragRegionStyle, noDragStyle, titleBarRightSafePadding } from '../../../utils/windowControls';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import {
  useThemeWorkbenchStore,
  type WorkbenchInspectorTab,
  type WorkbenchOpeningPreview,
} from '../../../stores/useThemeWorkbenchStore';
import type { ThemeWorkbenchController } from './hooks/useThemeWorkbench';
import { WorkbenchTopBar } from './components/WorkbenchTopBar';
import { WorkbenchStage } from './components/WorkbenchStage';
import { InspectorColorsTab } from './components/InspectorColorsTab';
import { InspectorWallpaperTab } from './components/InspectorWallpaperTab';
import { InspectorSyntaxTab } from './components/InspectorSyntaxTab';
import { InspectorSourceTab } from './components/InspectorSourceTab';

function WorkbenchOpeningHeader({
  preview,
  onBack,
}: {
  preview: WorkbenchOpeningPreview;
  onBack: () => void;
}) {
  const { s } = useTranslation();
  return (
    <header
      className="relative flex min-h-[58px] shrink-0 items-center justify-between gap-3 border-b px-4 py-2 sm:px-5 app-region-drag"
      data-app-region="drag"
      style={{
        ...dragRegionStyle,
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
      }}
    >
      <div className="flex min-w-0 items-center gap-2.5" data-app-region="no-drag" style={noDragStyle}>
        <button
          type="button"
          onClick={onBack}
          className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-lg border border-[var(--md-sys-color-outline-variant)]/80 px-2.5 text-[12px] font-medium text-[var(--studio-text-secondary)] transition-colors hover:border-[var(--md-sys-color-outline)] hover:text-[var(--studio-text-primary)]"
        >
          <ArrowLeft size={14} />
          <span>{s.themeWorkbenchBack}</span>
        </button>
        <span className="truncate text-[15px] font-semibold text-[var(--studio-text-primary)]">{preview.title}</span>
        {preview.subtitle && (
          <span className="hidden truncate font-mono text-[11px] text-[var(--studio-text-muted)] sm:inline">
            {preview.subtitle}
          </span>
        )}
      </div>
      <div
        className="flex shrink-0 items-center gap-2"
        style={{ marginRight: titleBarRightSafePadding() }}
      >
        <div className="studio-skeleton-shimmer h-8 w-20 rounded-lg" />
        <div className="studio-skeleton-shimmer h-8 w-24 rounded-lg" />
      </div>
      <div
        aria-hidden="true"
        className="pointer-events-none absolute right-0 bottom-0 left-0 h-[2px] overflow-hidden"
        style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 14%, transparent)' }}
      >
        <div
          className="studio-progress-indeterminate h-full w-1/3 rounded-full"
          style={{ background: 'linear-gradient(90deg, transparent, var(--md-sys-color-primary), transparent)' }}
        />
      </div>
    </header>
  );
}

function WorkbenchOpeningCanvas({ preview }: { preview: WorkbenchOpeningPreview }) {
  const { s } = useTranslation();
  return (
    <section className="flex min-h-[460px] min-w-0 shrink-0 flex-col gap-3 p-4 @4xl:min-h-0 @4xl:shrink @4xl:flex-1 @4xl:p-5">
      <div className="flex items-center justify-between gap-2">
        <div className="studio-skeleton-shimmer h-8 w-52 rounded-xl" />
        <div className="flex items-center gap-1.5">
          <div className="studio-skeleton-shimmer h-8 w-8 rounded-lg" />
          <div className="studio-skeleton-shimmer h-8 w-20 rounded-lg" />
          <div className="studio-skeleton-shimmer h-8 w-20 rounded-lg" />
        </div>
      </div>

      <div
        className="relative flex min-h-[360px] flex-1 items-center justify-center overflow-hidden rounded-2xl border border-[var(--md-sys-color-outline-variant)] shadow-sm @4xl:min-h-0"
        style={{ backgroundColor: preview.background }}
      >
        {preview.coverUrl ? (
          <img
            src={preview.coverUrl}
            alt=""
            draggable={false}
            className="pointer-events-none absolute inset-0 h-full w-full scale-105 object-cover object-top opacity-45 blur-md"
            style={{ imageRendering: preview.coverRendering === 'pixelated' ? 'pixelated' : 'auto' }}
          />
        ) : (
          <div
            aria-hidden="true"
            className="pointer-events-none absolute inset-0"
            style={{
              backgroundImage: `radial-gradient(circle at 75% 22%, color-mix(in srgb, ${preview.primary} 34%, transparent) 0%, transparent 56%), radial-gradient(circle at 22% 84%, color-mix(in srgb, ${preview.surface} 70%, transparent) 0%, transparent 64%)`,
            }}
          />
        )}
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-0"
          style={{
            background: `radial-gradient(circle at center, color-mix(in srgb, ${preview.background} 35%, transparent) 0%, color-mix(in srgb, ${preview.background} 78%, transparent) 100%)`,
          }}
        />
        <div
          role="status"
          aria-live="polite"
          className="relative z-10 flex max-w-[320px] flex-col items-center gap-2.5 rounded-2xl border border-[var(--md-sys-color-outline-variant)]/75 bg-[var(--md-sys-color-surface)]/90 px-6 py-5 text-center shadow-lg backdrop-blur-md"
        >
          <div className="inline-flex h-10 w-10 items-center justify-center rounded-xl bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)]">
            <Loader2 size={20} className="animate-spin" />
          </div>
          <div className="space-y-1">
            <p className="text-[13.5px] font-semibold text-[var(--studio-text-primary)]">{s.themeWorkbenchLoadingPreview}</p>
            <p className="text-[11.5px] leading-relaxed text-[var(--studio-text-muted)]">{s.themeWorkbenchLoadingDesc}</p>
          </div>
        </div>
      </div>

      <div className="flex items-center justify-between gap-2 rounded-xl border border-[var(--md-sys-color-outline-variant)]/70 bg-[var(--md-sys-color-surface)] px-3.5 py-2">
        <div className="flex items-center gap-3">
          <div className="studio-skeleton-shimmer h-3.5 w-20 rounded-md" />
          <div className="studio-skeleton-shimmer h-3.5 w-20 rounded-md" />
          <div className="studio-skeleton-shimmer h-3.5 w-20 rounded-md" />
        </div>
        <div className="studio-skeleton-shimmer h-3.5 w-24 rounded-md" />
      </div>
    </section>
  );
}

function WorkbenchOpeningStage({
  preview,
  onBack,
}: {
  preview: WorkbenchOpeningPreview;
  onBack: () => void;
}) {
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onBack();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [onBack]);

  return (
    <div className="studio-navigation-enter @container flex h-full flex-col overflow-hidden bg-transparent text-[var(--md-sys-color-on-background)] select-none">
      <WorkbenchOpeningHeader preview={preview} onBack={onBack} />
      <div className="flex min-h-0 flex-1 flex-col overflow-y-auto @4xl:flex-row @4xl:overflow-hidden">
        <WorkbenchOpeningCanvas preview={preview} />
        <aside
          aria-hidden="true"
          className="flex w-full shrink-0 flex-col border-t bg-[var(--md-sys-color-surface)] @4xl:h-full @4xl:min-h-0 @4xl:w-[356px] @4xl:border-t-0 @4xl:border-l @6xl:w-[392px]"
          style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)' }}
        >
          <div className="shrink-0 border-b border-[var(--md-sys-color-outline-variant)]/55 px-3.5 py-2.5">
            <div className="studio-skeleton-shimmer h-8 w-full rounded-xl" />
          </div>
          <div className="space-y-3 px-3.5 py-3.5">
            {Array.from({ length: 5 }).map((_, i) => (
              <div key={i} className="studio-skeleton-shimmer h-14 w-full rounded-xl" />
            ))}
          </div>
        </aside>
      </div>
    </div>
  );
}

/**
 * 1:1 Antigravity App 宿主主题预览与调校工坊（左 App 真实渲染画布 / 右 368px 官方 Schema 检视器）。
 */
export const ThemeWorkbench: React.FC<{ controller: ThemeWorkbenchController }> = ({ controller }) => {
  const { s } = useTranslation();
  const draft = useThemeWorkbenchStore((st) => st.draft);
  const openingPreview = useThemeWorkbenchStore((st) => st.openingPreview);
  const activeVariantIndex = useThemeWorkbenchStore((st) => st.activeVariantIndex);
  const inspectorTab = useThemeWorkbenchStore((st) => st.inspectorTab);
  const setInspectorTab = useThemeWorkbenchStore((st) => st.setInspectorTab);
  const undo = useThemeWorkbenchStore((st) => st.undo);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (controller.saving) return;
      const target = e.target as HTMLElement | null;
      if (target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA')) return;
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'z' && !e.shiftKey) {
        e.preventDefault();
        undo();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [controller.saving, undo]);

  if (!draft) {
    return openingPreview ? <WorkbenchOpeningStage preview={openingPreview} onBack={controller.closeWorkbench} /> : null;
  }
  const variant = draft.variants[activeVariantIndex] ?? draft.variants[0];
  if (!variant) return null;

  const savedPackStub = {
    source: draft.sourceType || 'antigravity_plugin',
    pack_id: draft.packId,
    name: draft.packId,
    display_name: draft.manifest.display_name || draft.packId,
    directory: '',
    has_dark: draft.variants.some((v) => v.mode === 'dark'),
    has_light: draft.variants.some((v) => v.mode === 'light'),
    has_wallpaper: Object.keys(draft.wallpaperUrls).length > 0,
    installed_in_app: true,
    can_uninstall: true,
    themes: [],
  };

  return (
    <div className="studio-navigation-enter @container flex h-full flex-col overflow-hidden bg-transparent text-[var(--md-sys-color-on-background)] select-none">
      <WorkbenchTopBar
        controller={controller}
        onExportSavedArchive={() => void controller.exportPackArchive(savedPackStub)}
      />

      <div inert={controller.saving} className="studio-card-content-fade flex min-h-0 flex-1 flex-col overflow-y-auto @4xl:flex-row @4xl:overflow-hidden">
        <WorkbenchStage />

        <aside
          className="flex w-full shrink-0 flex-col border-t bg-[var(--md-sys-color-surface)] @4xl:h-full @4xl:min-h-0 @4xl:w-[356px] @4xl:border-t-0 @4xl:border-l @6xl:w-[392px]"
          style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)' }}
        >
          <div className="shrink-0 border-b border-[var(--md-sys-color-outline-variant)]/55 px-3.5 py-2.5">
            <StudioSegmented<WorkbenchInspectorTab>
              size="sm"
              equalWidth
              className="w-full"
              value={inspectorTab}
              onChange={setInspectorTab}
              options={[
                { value: 'colors', label: s.themeWorkbenchTabColors, icon: <Palette size={12} /> },
                { value: 'wallpaper', label: s.themeWorkbenchTabWallpaper, icon: <ImageIcon size={12} /> },
                { value: 'syntax', label: s.themeWorkbenchTabSyntax, icon: <Code2 size={12} /> },
                { value: 'source', label: s.themeWorkbenchTabSource, icon: <FileJson size={12} /> },
              ]}
            />
          </div>

          <div className="px-3.5 py-3.5 select-text @4xl:min-h-0 @4xl:flex-1 @4xl:overflow-y-auto">
            {inspectorTab === 'colors' && (
              <InspectorColorsTab variant={variant} onChangeVariant={controller.updateActiveVariant} />
            )}
            {inspectorTab === 'wallpaper' && (
              <InspectorWallpaperTab
                variant={variant}
                wallpaperUrls={draft.wallpaperUrls}
                controller={controller}
              />
            )}
            {inspectorTab === 'syntax' && (
              <InspectorSyntaxTab variant={variant} onChangeVariant={controller.updateActiveVariant} />
            )}
            {inspectorTab === 'source' && (
              <InspectorSourceTab variant={variant} onChangeVariant={controller.updateActiveVariant} />
            )}
          </div>
        </aside>
      </div>
    </div>
  );
};
