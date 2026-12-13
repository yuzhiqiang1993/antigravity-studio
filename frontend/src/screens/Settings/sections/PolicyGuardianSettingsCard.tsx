import React from 'react';
import { Info, RefreshCw, ShieldCheck, SlidersHorizontal, Sparkles, TriangleAlert } from 'lucide-react';
import type { AppConfig, PolicyGuardianModelPolicy } from '../../../types/ipc';
import { useTranslation } from '../../../i18n';
import { SettingsCard, SettingsDivider, SettingRow } from '../../../components/ui/SettingRow';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import {
  normalizeSubagentMode,
  type SubagentModelCandidate,
  type SubagentModelMode,
} from '../lib/subagentModelUtils';
import { SubagentModelDropdown } from './SubagentModelDropdown';

export interface PolicyGuardianSettingsCardProps {
  policy: PolicyGuardianModelPolicy | undefined;
  candidates: SubagentModelCandidate[];
  groupedCandidates: [string, SubagentModelCandidate[]][];
  isCatalogLoading: boolean;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
}

/** 工具调用安全审查（PolicyGuardian）独立模型路由设置卡片。 */
export const PolicyGuardianSettingsCard: React.FC<PolicyGuardianSettingsCardProps> = ({
  policy,
  candidates,
  groupedCandidates,
  isCatalogLoading,
  onUpdateConfig,
}) => {
  const { s } = useTranslation();
  const selectedMode: SubagentModelMode = normalizeSubagentMode(policy?.mode);
  const selectedModelId = policy?.model_id ?? null;
  const isCurrentModelAvailable =
    selectedMode !== 'custom' ||
    !selectedModelId?.trim() ||
    candidates.some((candidate) => candidate.id === selectedModelId);

  const updatePolicy = (mode: SubagentModelMode, modelId: string | null) => {
    onUpdateConfig({
      policy_guardian_model_policy: { mode, model_id: modelId },
    });
  };

  return (
    <SettingsCard title={s.settingsPolicyGuardianCardTitle} icon={<ShieldCheck size={18} />}>
      <div className="py-1">
        <SettingRow
          icon={<SlidersHorizontal size={18} />}
          title={s.settingsPolicyGuardianModeTitle}
          description={s.settingsPolicyGuardianModeDesc}
        >
          <StudioSegmented<SubagentModelMode>
            size="xs"
            value={selectedMode}
            onChange={(mode) =>
              updatePolicy(
                mode,
                mode === 'custom' ? selectedModelId || candidates[0]?.id || null : selectedModelId,
              )
            }
            options={[
              { value: 'official_default', label: s.settingsSubagentModeOfficialDefault },
              { value: 'inherit', label: s.settingsSubagentModeInherit },
              { value: 'custom', label: s.settingsPolicyGuardianModeCustom },
            ]}
          />
        </SettingRow>
      </div>

      <GuardianModeBanner
        mode={selectedMode}
        isModelAvailable={isCurrentModelAvailable || isCatalogLoading}
      />

      {selectedMode === 'custom' && (
        <>
          <SettingsDivider />
          <div className="py-1">
            <SettingRow
              icon={<ShieldCheck size={18} />}
              title={s.settingsPolicyGuardianTargetModel}
              description={s.settingsPolicyGuardianTargetModelDesc}
            >
              <SubagentModelDropdown
                selectedModelId={selectedModelId}
                candidates={candidates}
                groupedCandidates={groupedCandidates}
                isInvalid={!isCurrentModelAvailable && !isCatalogLoading}
                onSelect={(modelId) => updatePolicy('custom', modelId)}
              />
            </SettingRow>
          </div>
        </>
      )}
    </SettingsCard>
  );
};

const GuardianModeBanner: React.FC<{ mode: SubagentModelMode; isModelAvailable: boolean }> = ({
  mode,
  isModelAvailable,
}) => {
  const { s } = useTranslation();
  const isError = mode === 'custom' && !isModelAvailable;
  const meta = isError
    ? {
        icon: <TriangleAlert size={18} />,
        title: s.commonError,
        desc: s.settingsPolicyGuardianModelNotFound,
        bg: 'var(--studio-badge-error-bg)',
        border: 'var(--studio-badge-error-border)',
        fg: 'var(--studio-badge-error-fg)',
      }
    : mode === 'custom'
      ? {
          icon: <Info size={18} />,
          title: s.settingsPolicyGuardianModeCustom,
          desc: s.settingsPolicyGuardianModeCustomDesc,
          bg: 'var(--studio-badge-info-bg)',
          border: 'var(--studio-badge-info-border)',
          fg: 'var(--studio-badge-info-fg)',
        }
      : mode === 'inherit'
        ? {
            icon: <RefreshCw size={18} />,
            title: s.settingsSubagentModeInherit,
            desc: s.settingsPolicyGuardianModeInheritDesc,
            bg: 'var(--studio-badge-active-bg)',
            border: 'var(--studio-badge-active-border)',
            fg: 'var(--studio-badge-active-fg)',
          }
        : {
            icon: <Sparkles size={18} />,
            title: s.settingsSubagentModeOfficialDefault,
            desc: s.settingsPolicyGuardianModeOfficialDefaultDesc,
            bg: 'var(--studio-badge-active-bg)',
            border: 'var(--studio-badge-active-border)',
            fg: 'var(--studio-badge-active-fg)',
          };

  return (
    <div
      className="mt-3 flex items-center gap-2.5 rounded-lg border px-3 py-2"
      style={{
        backgroundColor: meta.bg,
        borderColor: meta.border,
      }}
    >
      <span className="shrink-0" style={{ color: meta.fg }}>
        {meta.icon}
      </span>
      <div className="min-w-0">
        <div className="text-xs font-semibold" style={{ color: meta.fg }}>
          {meta.title}
        </div>
        <div className="mt-0.5 text-[11px] leading-snug text-[var(--studio-text-secondary)]">
          {meta.desc}
        </div>
      </div>
    </div>
  );
};
