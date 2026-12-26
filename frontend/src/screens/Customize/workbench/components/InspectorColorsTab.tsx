import React, { useState } from 'react';
import { ChevronDown, ChevronRight, Sparkles } from 'lucide-react';
import type { EditableThemeVariant, ThemeSeeds } from '../../../../types/ipc';
import { useTranslation, type I18nKey } from '../../../../i18n';
import { shiftVariantHue } from '../lib/draftUtils';
import { ColorSeedInput } from './ColorSeedInput';

interface SeedFieldDef {
  key: keyof ThemeSeeds;
  hintKey: I18nKey;
  darkFallback: string;
  lightFallback: string;
  allowAlpha?: boolean;
}

/** 官方规范 Core 5 键：仅接受不透明 #rgb / #rrggbb（带 alpha 会被 Antigravity App 丢弃）。 */
const CORE_SEEDS: SeedFieldDef[] = [
  { key: 'background', hintKey: 'themeSeedBackgroundHint', darkFallback: '#0d111a', lightFallback: '#f5f7fb' },
  { key: 'foreground', hintKey: 'themeSeedForegroundHint', darkFallback: '#ebf0f8', lightFallback: '#142033' },
  { key: 'primary', hintKey: 'themeSeedPrimaryHint', darkFallback: '#38bdf8', lightFallback: '#0284c7' },
  { key: 'primaryForeground', hintKey: 'themeSeedPrimaryForegroundHint', darkFallback: '#061522', lightFallback: '#ffffff' },
  { key: 'codeForeground', hintKey: 'themeSeedCodeForegroundHint', darkFallback: '#7dd3fc', lightFallback: '#0369a1' },
];

/** 官方规范 Extra 9 键：支持 #rrggbbaa 透明通道。 */
const EXTRA_SEEDS: SeedFieldDef[] = [
  { key: 'sidebar', hintKey: 'themeSeedSidebarHint', darkFallback: '#0a0e16e0', lightFallback: '#edf2f9e6', allowAlpha: true },
  { key: 'card', hintKey: 'themeSeedCardHint', darkFallback: '#151b29', lightFallback: '#ffffff', allowAlpha: true },
  { key: 'homeGlow', hintKey: 'themeSeedHomeGlowHint', darkFallback: '#38bdf82e', lightFallback: '#38bdf826', allowAlpha: true },
  { key: 'border', hintKey: 'themeSeedBorderHint', darkFallback: '#33415588', lightFallback: '#94a3b880', allowAlpha: true },
  { key: 'cardBorder', hintKey: 'themeSeedCardBorderHint', darkFallback: '#29354899', lightFallback: '#cbd5e199', allowAlpha: true },
  { key: 'link', hintKey: 'themeSeedLinkHint', darkFallback: '#60a5fa', lightFallback: '#2563eb', allowAlpha: true },
  { key: 'success', hintKey: 'themeSeedSuccessHint', darkFallback: '#34d399', lightFallback: '#15803d', allowAlpha: true },
  { key: 'warning', hintKey: 'themeSeedWarningHint', darkFallback: '#fbbf24', lightFallback: '#b45309', allowAlpha: true },
  { key: 'error', hintKey: 'themeSeedErrorHint', darkFallback: '#fb7185', lightFallback: '#dc2626', allowAlpha: true },
];

/** 官方规范高对比度模式（Strong Contrast）专属 4 键。 */
const STRONG_SEEDS: SeedFieldDef[] = [
  { key: 'sidebarStrong', hintKey: 'themeSeedSidebarStrongHint', darkFallback: '#05080f', lightFallback: '#e2e8f0', allowAlpha: true },
  { key: 'cardStrong', hintKey: 'themeSeedCardStrongHint', darkFallback: '#182032', lightFallback: '#ffffff', allowAlpha: true },
  { key: 'borderStrong', hintKey: 'themeSeedBorderStrongHint', darkFallback: '#475569cc', lightFallback: '#64748bcc', allowAlpha: true },
  { key: 'cardBorderStrong', hintKey: 'themeSeedCardBorderStrongHint', darkFallback: '#475569cc', lightFallback: '#64748bcc', allowAlpha: true },
];

function SeedSection({
  title,
  fields,
  isDark,
  seeds,
  onSetSeed,
}: {
  title: string;
  fields: SeedFieldDef[];
  isDark: boolean;
  seeds: ThemeSeeds;
  onSetSeed: (key: keyof ThemeSeeds, value: string | undefined, recordUndo?: boolean) => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="space-y-2">
      <div className="px-0.5 text-[11px] font-semibold tracking-wide text-[var(--studio-text-muted)] uppercase">
        {title}
      </div>
      <div className="space-y-1.5">
        {fields.map((field) => (
          <ColorSeedInput
            key={field.key}
            label={field.key}
            hint={s[field.hintKey]}
            value={seeds[field.key]}
            fallbackHex={isDark ? field.darkFallback : field.lightFallback}
            allowAlpha={field.allowAlpha}
            onChange={(val, recordUndo) => onSetSeed(field.key, val, recordUndo)}
          />
        ))}
      </div>
    </div>
  );
}

export const InspectorColorsTab: React.FC<{
  variant: EditableThemeVariant;
  onChangeVariant: (mutator: (v: EditableThemeVariant) => EditableThemeVariant, recordUndo?: boolean) => void;
}> = ({ variant, onChangeVariant }) => {
  const { s } = useTranslation();
  const [showStrong, setShowStrong] = useState(false);
  const isDark = variant.mode !== 'light';

  const setSeed = (key: keyof ThemeSeeds, value: string | undefined, recordUndo = true) => {
    onChangeVariant((prev) => ({ ...prev, seeds: { ...prev.seeds, [key]: value } }), recordUndo);
  };

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-2 rounded-xl border border-[var(--md-sys-color-outline-variant)]/70 bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_18%,transparent)] px-3 py-2">
        <div className="flex items-center gap-1.5 text-[11.5px] font-medium text-[var(--studio-text-primary)]">
          <Sparkles size={13} className="text-[var(--studio-text-accent)]" />
          <span>{s.themeWorkbenchHueShift}</span>
        </div>
        <div className="flex items-center gap-1">
          {[-24, -12, 12, 24].map((deg) => (
            <button
              key={deg}
              type="button"
              onClick={() => onChangeVariant((prev) => shiftVariantHue(prev, deg))}
              className="cursor-pointer rounded-md border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] px-1.5 py-0.5 font-mono text-[10.5px] font-semibold text-[var(--studio-text-secondary)] transition-colors hover:border-[var(--md-sys-color-primary)] hover:text-[var(--studio-text-primary)]"
            >
              {deg > 0 ? `+${deg}°` : `${deg}°`}
            </button>
          ))}
        </div>
      </div>

      <SeedSection title={s.themeWorkbenchGroupCore} fields={CORE_SEEDS} isDark={isDark} seeds={variant.seeds} onSetSeed={setSeed} />
      <SeedSection title={s.themeWorkbenchGroupExtra} fields={EXTRA_SEEDS} isDark={isDark} seeds={variant.seeds} onSetSeed={setSeed} />

      <button
        type="button"
        onClick={() => setShowStrong(!showStrong)}
        className="flex w-full cursor-pointer items-center justify-between rounded-xl border border-[var(--md-sys-color-outline-variant)]/70 px-3 py-2 text-[12px] font-medium text-[var(--studio-text-secondary)] transition-colors hover:border-[var(--md-sys-color-outline)] hover:text-[var(--studio-text-primary)]"
      >
        <span>{s.themeWorkbenchGroupStrong}</span>
        {showStrong ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
      </button>

      {showStrong && (
        <SeedSection title="*Strong" fields={STRONG_SEEDS} isDark={isDark} seeds={variant.seeds} onSetSeed={setSeed} />
      )}
    </div>
  );
};
