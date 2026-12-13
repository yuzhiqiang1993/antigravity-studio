import React, { useEffect, useMemo, useState } from 'react';
import { Bot, Info, RefreshCw, SlidersHorizontal, Sparkles, TriangleAlert } from 'lucide-react';
import type { AppConfig, SubagentRoleRule, TitleModelOption } from '../../../types/ipc';
import { StudioApi } from '../../../ipc/bindings';
import { AuxiliaryModelSelector } from '../../../components/shared/AuxiliaryModelSelector';
import { useModelStore } from '../../../stores/useModelStore';
import { useTranslation } from '../../../i18n';
import { SettingsCard, SettingsDivider, SettingRow } from '../../../components/ui/SettingRow';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import { toFrontendOfficialModel } from '../../../domain/model/catalogModelMapper';
import type { OfficialCatalogModel } from '../../../domain/model/types';
import {
  normalizeSubagentMode,
  resolveHostVisibleSubagentCandidates,
  type SubagentModelMode,
} from '../lib/subagentModelUtils';
import { SubagentModelDropdown } from './SubagentModelDropdown';
import { SubagentRoleRulesSection } from './SubagentRoleRulesSection';
import { PolicyGuardianSettingsCard } from './PolicyGuardianSettingsCard';

export interface SubagentModelSettingsSectionProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
}

function useSubagentCatalogCandidates(config: AppConfig | null) {
  const { s } = useTranslation();
  const rawOfficialModels = useModelStore((state) => state.officialCatalog?.models);
  const catalogRefreshing = useModelStore((state) => state.catalogRefreshing);
  const [isEnsuringCatalog, setIsEnsuringCatalog] = useState(false);

  const officialModels = useMemo<OfficialCatalogModel[]>(
    () => (rawOfficialModels ? rawOfficialModels.map(toFrontendOfficialModel) : []),
    [rawOfficialModels],
  );

  useEffect(() => {
    if (rawOfficialModels && rawOfficialModels.length > 0) return;
    let cancelled = false;
    setIsEnsuringCatalog(true);
    void useModelStore.getState().ensureAvailableOfficialCatalog().finally(() => {
      if (!cancelled) setIsEnsuringCatalog(false);
    });
    return () => {
      cancelled = true;
    };
  }, []);

  const candidates = useMemo(
    () => (config ? resolveHostVisibleSubagentCandidates(config, officialModels, s) : []),
    [config, officialModels, s],
  );

  const groupedCandidates = useMemo(() => {
    const groups = new Map<string, typeof candidates>();
    candidates.forEach((candidate) => {
      const bucket = groups.get(candidate.sourceName);
      if (bucket) bucket.push(candidate);
      else groups.set(candidate.sourceName, [candidate]);
    });
    return Array.from(groups.entries());
  }, [candidates]);

  const isCatalogLoading = (isEnsuringCatalog || catalogRefreshing) && officialModels.length === 0;
  return { candidates, groupedCandidates, isCatalogLoading };
}

/** 子代理模型策略设置节（全局兜底策略 + 分角色/精确类型覆盖规则）。 */
export const SubagentModelSettingsSection: React.FC<SubagentModelSettingsSectionProps> = ({
  config,
  onUpdateConfig,
}) => {
  const { s } = useTranslation();
  const { candidates, groupedCandidates, isCatalogLoading } = useSubagentCatalogCandidates(config);
  const policy = config?.subagent_model_policy;
  const selectedMode: SubagentModelMode = normalizeSubagentMode(policy?.mode);
  const selectedModelId = policy?.model_id ?? null;
  const roleRules = policy?.role_rules ?? [];
  const isCurrentModelAvailable =
    selectedMode !== 'custom' ||
    !selectedModelId?.trim() ||
    candidates.some((candidate) => candidate.id === selectedModelId);

  const updatePolicy = (
    mode: SubagentModelMode,
    modelId: string | null,
    nextRoleRules: SubagentRoleRule[] = roleRules,
  ) => {
    onUpdateConfig({
      subagent_model_policy: { mode, model_id: modelId, role_rules: nextRoleRules },
    });
  };

  const currentTitleModel = ((config?.ai_title_model as string) || '').trim();

  return (
    <div className="flex w-full flex-col gap-4">
      <SettingsCard title={s.settingsSubagentModel} icon={<Bot size={18} />}>
        <div className="py-1">
          <SettingRow
            icon={<SlidersHorizontal size={18} />}
            title={s.settingsSubagentModeTitle}
            description={s.settingsSubagentModeDesc}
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
                { value: 'custom', label: s.settingsSubagentModeCustom },
              ]}
            />
          </SettingRow>
        </div>

        <PolicyModeBanner
          mode={selectedMode}
          isModelAvailable={isCurrentModelAvailable || isCatalogLoading}
        />

        {selectedMode === 'custom' && (
          <>
            <SettingsDivider />
            <div className="py-1">
              <SettingRow
                icon={<Bot size={18} />}
                title={s.settingsSubagentTargetModel}
                description={s.settingsSubagentTargetModelDesc}
              >
                <SubagentModelDropdown
                  selectedModelId={selectedModelId}
                  candidates={candidates}
                  groupedCandidates={groupedCandidates}
                  onSelect={(modelId) => updatePolicy('custom', modelId)}
                />
              </SettingRow>
            </div>
          </>
        )}

        <SettingsDivider />
        <SubagentRoleRulesSection
          rules={roleRules}
          candidates={candidates}
          groupedCandidates={groupedCandidates}
          onChangeRules={(nextRules) => updatePolicy(selectedMode, selectedModelId, nextRules)}
        />
      </SettingsCard>

      <PolicyGuardianSettingsCard
        policy={config?.policy_guardian_model_policy}
        candidates={candidates}
        groupedCandidates={groupedCandidates}
        isCatalogLoading={isCatalogLoading}
        onUpdateConfig={onUpdateConfig}
      />

      <AuxiliaryModelCard
        currentModel={currentTitleModel}
        onUpdateConfig={onUpdateConfig}
      />
    </div>
  );
};

interface AuxiliaryModelCardProps {
  currentModel: string;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
}

/** 辅助模型设置卡片：统一管理会话标题生成等辅助推理任务所使用的模型。 */
function AuxiliaryModelCard({ currentModel, onUpdateConfig }: AuxiliaryModelCardProps) {
  const { s } = useTranslation();
  const [titleModelOptions, setTitleModelOptions] = useState<TitleModelOption[] | null>([]);

  useEffect(() => {
    let active = true;
    StudioApi.getAiTitleModelOptions()
      .then((options) => {
        if (active) setTitleModelOptions(Array.isArray(options) ? options : null);
      })
      .catch(() => {
        if (active) setTitleModelOptions(null);
      });
    return () => {
      active = false;
    };
  }, []);

  return (
    <SettingsCard title={s.settingsAuxiliaryModelCardTitle} icon={<Sparkles size={18} />}>
      <div className="py-1">
        <SettingRow
          icon={<Sparkles size={18} />}
          title={s.settingsAiTitleModel}
          description={s.settingsAiTitleModelDescription}
        >
          <AuxiliaryModelSelector
            activeModel={currentModel}
            options={titleModelOptions}
            widthClassName="w-[248px]"
            menuMinWidth={248}
            menuAlign="right"
            icon={<Sparkles size={12} className="shrink-0 text-[var(--md-sys-color-primary)]" />}
            ariaLabelPrefix={s.settingsAiTitleModel}
            onSelectModel={(modelId) => onUpdateConfig({ ai_title_model: modelId })}
          />
        </SettingRow>
      </div>
    </SettingsCard>
  );
}

/** 模式说明与自定义模型失效提示。 */
const PolicyModeBanner: React.FC<{ mode: SubagentModelMode; isModelAvailable: boolean }> = ({
  mode,
  isModelAvailable,
}) => {
  const { s } = useTranslation();
  const isError = mode === 'custom' && !isModelAvailable;
  const meta = isError
    ? {
        icon: <TriangleAlert size={18} />,
        title: s.commonError,
        desc: s.settingsSubagentModelNotFound,
        bg: 'var(--studio-badge-error-bg)',
        border: 'var(--studio-badge-error-border)',
        fg: 'var(--studio-badge-error-fg)',
      }
    : mode === 'custom'
      ? {
          icon: <Info size={18} />,
          title: s.settingsSubagentModeCustom,
          desc: s.settingsSubagentModeCustomDesc,
          bg: 'var(--studio-badge-info-bg)',
          border: 'var(--studio-badge-info-border)',
          fg: 'var(--studio-badge-info-fg)',
        }
      : mode === 'inherit'
        ? {
            icon: <RefreshCw size={18} />,
            title: s.settingsSubagentModeInherit,
            desc: s.settingsSubagentModeInheritDesc,
            bg: 'var(--studio-badge-active-bg)',
            border: 'var(--studio-badge-active-border)',
            fg: 'var(--studio-badge-active-fg)',
          }
        : {
            icon: <Sparkles size={18} />,
            title: s.settingsSubagentModeOfficialDefault,
            desc: s.settingsSubagentModeOfficialDefaultDesc,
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
