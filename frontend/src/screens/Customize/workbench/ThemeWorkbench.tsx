import React, { useEffect } from 'react';
import { Code2, FileJson, Image as ImageIcon, Palette } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import { useThemeWorkbenchStore, type WorkbenchInspectorTab } from '../../../stores/useThemeWorkbenchStore';
import type { ThemeWorkbenchController } from './hooks/useThemeWorkbench';
import { WorkbenchTopBar } from './components/WorkbenchTopBar';
import { WorkbenchStage } from './components/WorkbenchStage';
import { InspectorColorsTab } from './components/InspectorColorsTab';
import { InspectorWallpaperTab } from './components/InspectorWallpaperTab';
import { InspectorSyntaxTab } from './components/InspectorSyntaxTab';
import { InspectorSourceTab } from './components/InspectorSourceTab';

/**
 * 1:1 Antigravity App 宿主主题预览与调校工坊（左 App 真实渲染画布 / 右 368px 官方 Schema 检视器）。
 */
export const ThemeWorkbench: React.FC<{ controller: ThemeWorkbenchController }> = ({ controller }) => {
  const { s } = useTranslation();
  const draft = useThemeWorkbenchStore((st) => st.draft);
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

  if (!draft) return null;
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
    <div className="@container flex h-full flex-col overflow-hidden bg-transparent text-[var(--md-sys-color-on-background)] select-none">
      <WorkbenchTopBar
        controller={controller}
        onExportSavedArchive={() => void controller.exportPackArchive(savedPackStub)}
      />

      <div inert={controller.saving} className="flex min-h-0 flex-1 flex-col overflow-y-auto @4xl:flex-row @4xl:overflow-hidden">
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
