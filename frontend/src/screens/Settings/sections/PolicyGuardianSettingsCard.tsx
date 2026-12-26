import React from 'react';
import { ShieldCheck, SlidersHorizontal } from 'lucide-react';
import { ModelModeBanner } from './ModelModeBanner';
import type { AppConfig, PolicyGuardianModelPolicy } from '../../../types/ipc';
import { useTranslation } from '../../../i18n';
import { SettingsDivider, SettingsPanel, SettingRow } from '../../../components/ui/SettingRow';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import {
  resolveSubagentModelSelection,
  type SubagentModelCandidate,
  type SubagentModelMode,
} from '../lib/subagentModelUtils';
import { SubagentModelDropdown } from './SubagentModelDropdown';

interface PolicyGuardianSettingsCardProps {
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
  const { selectedMode, selectedModelId, isCurrentModelAvailable, modelForMode } =
    resolveSubagentModelSelection(policy, candidates);

  const updatePolicy = (mode: SubagentModelMode, modelId: string | null) => {
    onUpdateConfig({
      policy_guardian_model_policy: { mode, model_id: modelId },
    });
  };

  return (
    <SettingsPanel
      title={s.settingsPolicyGuardianCardTitle}
      icon={<ShieldCheck size={15} />}
      bodyClassName="gap-4"
    >
      <SettingRow
        icon={<SlidersHorizontal size={16} />}
        title={s.settingsPolicyGuardianModeTitle}
        description={s.settingsPolicyGuardianModeDesc}
      >
        <StudioSegmented<SubagentModelMode>
          size="sm"
          value={selectedMode}
          onChange={(mode) => updatePolicy(mode, modelForMode(mode))}
          options={[
            { value: 'official_default', label: s.settingsSubagentModeOfficialDefault },
            { value: 'inherit', label: s.settingsSubagentModeInherit },
            { value: 'custom', label: s.settingsPolicyGuardianModeCustom },
          ]}
        />
      </SettingRow>

      <ModelModeBanner guardian
        mode={selectedMode}
        isModelAvailable={isCurrentModelAvailable || isCatalogLoading}
      />

      {selectedMode === 'custom' && (
        <>
          <SettingsDivider />
          <SettingRow
            icon={<ShieldCheck size={16} />}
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
        </>
      )}
    </SettingsPanel>
  );
};
