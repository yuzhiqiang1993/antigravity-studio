import { Info, RefreshCw, Sparkles, TriangleAlert } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import type { SubagentModelMode } from '../lib/subagentModelUtils';

interface Props {
  mode: SubagentModelMode;
  isModelAvailable: boolean;
  guardian?: boolean;
}

export function ModelModeBanner({ mode, isModelAvailable, guardian }: Props) {
  const { s } = useTranslation();
  const error = mode === 'custom' && !isModelAvailable;
  const tone = error ? 'error' : mode === 'custom' ? 'info' : 'active';
  const Icon = error ? TriangleAlert : mode === 'custom' ? Info : mode === 'inherit' ? RefreshCw : Sparkles;
  const title = error ? s.commonError : mode === 'custom'
    ? (guardian ? s.settingsPolicyGuardianModeCustom : s.settingsSubagentModeCustom)
    : mode === 'inherit' ? s.settingsSubagentModeInherit : s.settingsSubagentModeOfficialDefault;
  const desc = error
    ? (guardian ? s.settingsPolicyGuardianModelNotFound : s.settingsSubagentModelNotFound)
    : mode === 'custom'
      ? (guardian ? s.settingsPolicyGuardianModeCustomDesc : s.settingsSubagentModeCustomDesc)
      : mode === 'inherit'
        ? (guardian ? s.settingsPolicyGuardianModeInheritDesc : s.settingsSubagentModeInheritDesc)
        : (guardian ? s.settingsPolicyGuardianModeOfficialDefaultDesc : s.settingsSubagentModeOfficialDefaultDesc);
  const color = `var(--studio-badge-${tone}-fg)`;
  return (
    <div
      className="flex items-center gap-2.5 rounded-xl border px-3.5 py-2.5"
      style={{ backgroundColor: `var(--studio-badge-${tone}-bg)`, borderColor: `var(--studio-badge-${tone}-border)` }}
    >
      <span className="shrink-0" style={{ color }}><Icon size={18} /></span>
      <div className="min-w-0">
        <div className="text-[12px] font-semibold" style={{ color }}>{title}</div>
        <div className="mt-0.5 text-[12px] leading-snug text-[var(--studio-text-secondary)]">{desc}</div>
      </div>
    </div>
  );
}
