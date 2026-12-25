import React from 'react';
import { clsx } from 'clsx';
import { ArrowLeft, Download, Moon, Plus, Save, Sun, Undo2, Zap } from 'lucide-react';
import { useTranslation } from '../../../../i18n';
import { dragRegionStyle, noDragStyle, titleBarRightSafePadding } from '../../../../utils/windowControls';
import { StudioButton } from '../../../../components/ui/StudioButton';
import { StudioIconButton } from '../../../../components/ui/StudioIconButton';
import { useThemeWorkbenchStore } from '../../../../stores/useThemeWorkbenchStore';
import type { ThemeWorkbenchController } from '../hooks/useThemeWorkbench';
import { workbenchSaveAction } from '../lib/draftUtils';

function VariantModePills({
  variants,
  activeIndex,
  onSelect,
  onAddPaired,
}: {
  variants: { id: string; mode: string }[];
  activeIndex: number;
  onSelect: (index: number) => void;
  onAddPaired: () => void;
}) {
  const { s } = useTranslation();
  const hasDark = variants.some((v) => v.mode === 'dark');
  const hasLight = variants.some((v) => v.mode === 'light');

  return (
    <div className="ml-1 flex items-center gap-1 rounded-xl border border-[var(--md-sys-color-outline-variant)]/70 bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_35%,transparent)] p-0.5">
      {variants.map((v, idx) => {
        const active = idx === activeIndex;
        const isLight = v.mode === 'light';
        return (
          <button
            key={`${v.id}-${idx}`}
            type="button"
            onClick={() => onSelect(idx)}
            className={clsx(
              'inline-flex h-6 cursor-pointer items-center gap-1 rounded-lg px-2 text-[11px] font-semibold transition-colors',
              active
                ? 'bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)] shadow-2xs'
                : 'text-[var(--studio-text-muted)] hover:text-[var(--studio-text-primary)]',
            )}
          >
            {isLight ? <Sun size={11} /> : <Moon size={11} />}
            <span>{isLight ? s.hostThemeModeLight : s.hostThemeModeDark}</span>
          </button>
        );
      })}
      {!(hasDark && hasLight) && (
        <button
          type="button"
          onClick={onAddPaired}
          title={s.themeWorkbenchAddPairedHint}
          className="inline-flex h-6 cursor-pointer items-center gap-1 rounded-lg px-2 text-[11px] font-medium text-[var(--studio-text-accent)] transition-opacity hover:opacity-80"
        >
          <Plus size={11} />
          <span>{hasDark ? s.themeWorkbenchGenerateLight : s.themeWorkbenchGenerateDark}</span>
        </button>
      )}
    </div>
  );
}

function WorkbenchSaveButtons({ controller }: { controller: ThemeWorkbenchController }) {
  const { s, t } = useTranslation();
  const draft = useThemeWorkbenchStore((st) => st.draft);
  const dirty = useThemeWorkbenchStore((st) => st.dirty);
  const community = useThemeWorkbenchStore((st) => st.communityCatalog?.themes);
  const packs = useThemeWorkbenchStore((st) => st.catalog?.packs);
  if (!draft) return null;
  const action = workbenchSaveAction(draft, dirty, community, packs);
  const primary = {
    apply: s.hostThemeApplyBtn,
    save: s.themeWorkbenchSaveAndApply,
    install: s.themeWorkbenchInstallAndApply,
    update: s.themeWorkbenchUpdateAndApply,
  }[action];
  const secondary = {
    apply: '',
    save: s.themeWorkbenchSaveOnly,
    install: s.themeWorkbenchInstallOriginal,
    update: t('hostThemeUpdateBtn', { version: draft.manifest.version || 'new' }),
  }[action];
  const disabled = Boolean(controller.busyKey) || !draft.packId.trim() || !draft.manifest.display_name.trim();
  return (
    <>
      {secondary && (
        <StudioButton size="sm" variant="outlined" disabled={disabled} loading={controller.busyKey === 'save-host'}
          icon={<Save size={14} />} onClick={() => void controller.saveToHostPlugins(false)}>
          {secondary}
        </StudioButton>
      )}
      <StudioButton size="sm" variant="primary" disabled={disabled} loading={controller.busyKey === 'save-apply'}
        icon={<Zap size={14} />} onClick={() => void controller.saveToHostPlugins(true)}>
        {primary}
      </StudioButton>
    </>
  );
}

export const WorkbenchTopBar: React.FC<{
  controller: ThemeWorkbenchController;
  onExportSavedArchive?: () => void;
}> = ({ controller, onExportSavedArchive }) => {
  const { s } = useTranslation();
  const draft = useThemeWorkbenchStore((st) => st.draft);
  const dirty = useThemeWorkbenchStore((st) => st.dirty);
  const undoCount = useThemeWorkbenchStore((st) => st.undoStack.length);
  const activeVariantIndex = useThemeWorkbenchStore((st) => st.activeVariantIndex);
  const setActiveVariantIndex = useThemeWorkbenchStore((st) => st.setActiveVariantIndex);
  const updateDraft = useThemeWorkbenchStore((st) => st.updateDraft);
  const undo = useThemeWorkbenchStore((st) => st.undo);

  if (!draft) return null;
  const canExport = !dirty && draft.sourceType === 'antigravity_plugin' && Boolean(draft.sourcePackId);
  const busy = Boolean(controller.busyKey);

  return (
    <header
      className="flex min-h-[58px] shrink-0 flex-wrap items-center justify-between gap-x-3 gap-y-2 border-b px-4 py-2 sm:px-5 app-region-drag"
      data-app-region="drag"
      style={{
        ...dragRegionStyle,
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
      }}
    >
      <div className="flex min-w-0 flex-wrap items-center gap-2" data-app-region="no-drag" style={noDragStyle} inert={controller.saving}>
        <button
          type="button"
          onClick={controller.closeWorkbench}
          className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-lg border border-[var(--md-sys-color-outline-variant)]/80 px-2.5 text-[12px] font-medium text-[var(--studio-text-secondary)] transition-colors hover:border-[var(--md-sys-color-outline)] hover:text-[var(--studio-text-primary)]"
        >
          <ArrowLeft size={14} />
          <span>{s.themeWorkbenchBack}</span>
        </button>

        <input
          type="text"
          value={draft.manifest.display_name}
          onChange={(e) => {
            const val = e.target.value;
            const trimmed = val.trim();
            updateDraft(
              (prev) => ({
                ...prev,
                manifest: { ...prev.manifest, display_name: val, i18n: undefined },
                variants: trimmed ? prev.variants.map((v) => ({ ...v, label: trimmed })) : prev.variants,
              }),
              false,
            );
          }}
          aria-label={s.themeWorkbenchDisplayName}
          className="w-[180px] min-w-[110px] truncate rounded-lg border border-transparent bg-transparent px-2 py-1 text-[15px] font-semibold text-[var(--studio-text-primary)] outline-none transition-colors hover:border-[var(--md-sys-color-outline-variant)] focus:border-[var(--md-sys-color-primary)] focus:bg-[var(--md-sys-color-surface)]"
        />

        {dirty && (
          <span title={s.themeWorkbenchUnsaved} className="h-2 w-2 shrink-0 rounded-full bg-amber-500" />
        )}

        <VariantModePills
          variants={draft.variants}
          activeIndex={activeVariantIndex}
          onSelect={setActiveVariantIndex}
          onAddPaired={controller.addPairedVariant}
        />
      </div>

      <div
        className="flex flex-wrap items-center gap-2"
        data-app-region="no-drag"
        style={{ ...noDragStyle, marginRight: titleBarRightSafePadding() }}
      >
        {draft.readOnly && (
          <span className="text-[11.5px] text-[var(--studio-text-muted)]">{s.themeWorkbenchSaveRemix}</span>
        )}
        {undoCount > 0 && (
          <StudioIconButton size="sm" icon={<Undo2 size={14} />} tooltip={s.themeWorkbenchUndo} disabled={busy} onClick={undo} />
        )}

        {canExport && onExportSavedArchive && (
          <StudioButton size="sm" variant="outlined" disabled={busy} icon={<Download size={14} />} onClick={onExportSavedArchive}>
            {s.hostThemeExportArchive}
          </StudioButton>
        )}

        <WorkbenchSaveButtons controller={controller} />
      </div>
    </header>
  );
};
