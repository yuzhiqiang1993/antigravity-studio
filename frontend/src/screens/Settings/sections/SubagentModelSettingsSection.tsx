import React, { useEffect, useMemo, useState } from 'react';
import { Bot, ChevronDown, Info, RefreshCw, Shield, SlidersHorizontal, TriangleAlert } from 'lucide-react';
import type { AppConfig } from '../../../mygo';
import { StudioApi } from '../../../ipc/bindings';
import { useTranslation } from '../../../i18n';
import { SettingsCard, SettingsDivider, SettingRow } from '../components/SettingRow';
import { StudioPillGroup } from '../components/StudioPillGroup';
import { toFrontendOfficialModel } from '../../Models/catalogModelMapper';
import type { OfficialCatalogModel } from '../../Models/types';
import {
  resolveHostVisibleSubagentCandidates,
  resolveOfficialTierModelNames,
  type SubagentModelMode,
} from '../subagentModelUtils';

export interface SubagentModelSettingsSectionProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
}

/** 子代理模型策略设置节（对齐 CMP 三种执行策略与实时候选模型）。 */
export const SubagentModelSettingsSection: React.FC<SubagentModelSettingsSectionProps> = ({
  config,
  onUpdateConfig,
}) => {
  const { s } = useTranslation();
  const [modelMenuOpen, setModelMenuOpen] = useState(false);
  const [officialModels, setOfficialModels] = useState<OfficialCatalogModel[]>([]);

  useEffect(() => {
    let cancelled = false;
    StudioApi.getOfficialCatalog()
      .then((snapshot) => {
        if (cancelled) return;
        setOfficialModels(((snapshot?.models ?? []) as any[]).map(toFrontendOfficialModel));
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, []);

  const policy = config?.subagent_model_policy;
  const selectedMode = (policy?.mode as SubagentModelMode) || 'official_default';
  const selectedModelId = policy?.model_id ?? null;
  const candidates = useMemo(
    () => (config ? resolveHostVisibleSubagentCandidates(config, officialModels, s) : []),
    [config, officialModels, s],
  );
  const officialTierModelNames = useMemo(
    () => resolveOfficialTierModelNames(officialModels),
    [officialModels],
  );
  const isCurrentModelAvailable =
    selectedMode !== 'custom' ||
    !selectedModelId?.trim() ||
    candidates.some((candidate) => candidate.id === selectedModelId);
  const activeCandidate = candidates.find((candidate) => candidate.id === selectedModelId);
  const groupedCandidates = useMemo(() => {
    const groups = new Map<string, typeof candidates>();
    candidates.forEach((candidate) => {
      const bucket = groups.get(candidate.sourceName);
      if (bucket) bucket.push(candidate);
      else groups.set(candidate.sourceName, [candidate]);
    });
    return Array.from(groups.entries());
  }, [candidates]);

  const updatePolicy = (mode: SubagentModelMode, modelId: string | null) => {
    onUpdateConfig({ subagent_model_policy: { mode, model_id: modelId } });
  };

  return (
    <SettingsCard title={s.settingsSubagentModel} icon={<Bot size={18} />}>
      <div className="py-1">
        <SettingRow
          icon={<SlidersHorizontal size={18} />}
          title={s.settingsSubagentModeTitle}
          description={s.settingsSubagentModeDesc}
        >
          <StudioPillGroup<SubagentModelMode>
            selectedValue={selectedMode}
            onSelect={(mode) =>
              updatePolicy(
                mode,
                mode === 'custom' ? selectedModelId || candidates[0]?.id || null : selectedModelId,
              )
            }
            options={[
              { value: 'official_default', label: s.settingsSubagentModeOfficial },
              { value: 'inherit', label: s.settingsSubagentModeInherit },
              { value: 'custom', label: s.settingsSubagentModeCustom },
            ]}
          />
        </SettingRow>
      </div>

      <PolicyModeBanner mode={selectedMode} isModelAvailable={isCurrentModelAvailable} />

      {selectedMode !== 'inherit' && (
        <>
          <SettingsDivider />
          <div className="py-1">
            <SettingRow
              icon={<Bot size={18} />}
              title={s.settingsSubagentTargetModel}
              description={
                selectedMode === 'official_default' && officialTierModelNames.length > 0
                  ? s.settingsSubagentOfficialTargetDesc
                  : s.settingsSubagentTargetModelDesc
              }
            >
              {selectedMode === 'official_default' ? (
                <div className="flex flex-wrap items-center justify-end gap-1">
                  {officialTierModelNames.length === 0 ? (
                    <span className="text-xs text-[var(--md-sys-color-on-surface-variant)]">
                      {s.commonNotSet}
                    </span>
                  ) : (
                    officialTierModelNames.map((name) => (
                      <span
                        key={name}
                        className="rounded-md border px-2 py-1 text-[11px]"
                        style={{
                          backgroundColor:
                            'color-mix(in srgb, var(--md-sys-color-surface-variant) 70%, transparent)',
                          borderColor:
                            'color-mix(in srgb, var(--md-sys-color-outline-variant) 60%, transparent)',
                          color: 'var(--md-sys-color-on-surface)',
                        }}
                      >
                        {name}
                      </span>
                    ))
                  )}
                </div>
              ) : (
                <div className="relative w-[280px]">
                  <button
                    type="button"
                    onClick={() => setModelMenuOpen((open) => !open)}
                    className="flex h-8 w-full cursor-pointer items-center justify-between gap-2 rounded-lg border px-2.5 transition-colors"
                    style={{
                      borderColor: modelMenuOpen
                        ? 'var(--md-sys-color-primary)'
                        : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)',
                      backgroundColor: modelMenuOpen
                        ? 'var(--md-sys-color-surface-container-high)'
                        : 'color-mix(in srgb, var(--md-sys-color-surface-variant) 55%, transparent)',
                    }}
                  >
                    <span className="flex min-w-0 items-center gap-1.5">
                      <Bot size={12} className="shrink-0 text-[var(--md-sys-color-primary)]" />
                      <span className="truncate font-mono text-xs text-[var(--md-sys-color-on-surface)]">
                        {activeCandidate
                          ? `[${activeCandidate.sourceName}] ${activeCandidate.displayName}`
                          : selectedModelId?.trim()
                            ? selectedModelId
                            : s.commonNotSet}
                      </span>
                    </span>
                    <ChevronDown
                      size={13}
                      className={`shrink-0 text-[var(--md-sys-color-on-surface-variant)] transition-transform ${
                        modelMenuOpen ? 'rotate-180' : ''
                      }`}
                    />
                  </button>

                  {modelMenuOpen && (
                    <>
                      <div className="fixed inset-0 z-40" onClick={() => setModelMenuOpen(false)} />
                      <div
                        className="studio-dialog-enter absolute right-0 top-[34px] z-50 max-h-[300px] w-[280px] overflow-y-auto rounded-xl border py-1 shadow-lg"
                        style={{
                          backgroundColor: 'var(--md-sys-color-surface-container-high)',
                          borderColor: 'var(--md-sys-color-outline-variant)',
                        }}
                      >
                        {candidates.length === 0 ? (
                          <div className="px-3 py-2 text-xs text-[var(--md-sys-color-on-surface-variant)]">
                            {s.settingsSubagentCandidateEmpty}
                          </div>
                        ) : (
                          groupedCandidates.map(([sourceName, items], groupIndex) => (
                            <div key={sourceName}>
                              {groupIndex > 0 && (
                                <div
                                  className="my-1 h-px w-full"
                                  style={{ backgroundColor: 'var(--md-sys-color-outline-variant)' }}
                                />
                              )}
                              <div className="px-3 py-1 text-[10px] font-bold uppercase tracking-wider text-[var(--md-sys-color-on-surface-variant)]">
                                {sourceName}
                              </div>
                              {items.map((candidate) => {
                                const isSelected = candidate.id === selectedModelId;
                                return (
                                  <button
                                    key={candidate.id}
                                    type="button"
                                    onClick={() => {
                                      updatePolicy('custom', candidate.id);
                                      setModelMenuOpen(false);
                                    }}
                                    className="flex w-full cursor-pointer items-center gap-2 px-3 py-1.5 text-left text-xs transition-colors"
                                    style={{
                                      color: isSelected
                                        ? 'var(--md-sys-color-primary)'
                                        : 'var(--md-sys-color-on-surface)',
                                      backgroundColor: isSelected
                                        ? 'color-mix(in srgb, var(--md-sys-color-primary) 12%, transparent)'
                                        : undefined,
                                      fontWeight: isSelected ? 600 : 400,
                                    }}
                                  >
                                    <span className="truncate">{candidate.displayName}</span>
                                  </button>
                                );
                              })}
                            </div>
                          ))
                        )}
                      </div>
                    </>
                  )}
                </div>
              )}
            </SettingRow>
          </div>
        </>
      )}
    </SettingsCard>
  );
};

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
        color: 'var(--md-sys-color-error)',
      }
    : mode === 'official_default'
      ? {
          icon: <Shield size={18} />,
          title: s.settingsSubagentModeOfficial,
          desc: s.settingsSubagentModeOfficialDesc,
          color: 'var(--md-sys-color-primary)',
        }
      : mode === 'inherit'
        ? {
          icon: <RefreshCw size={18} />,
            title: s.settingsSubagentModeInherit,
            desc: s.settingsSubagentModeInheritDesc,
            color: 'var(--md-sys-color-tertiary, #0D9488)',
          }
        : {
            icon: <Info size={18} />,
            title: s.settingsSubagentModeCustom,
            desc: s.settingsSubagentModeCustomDesc,
            color: 'var(--md-sys-color-primary)',
          };

  return (
    <div
      className="mt-3 flex items-center gap-2.5 rounded-lg border px-3 py-2"
      style={{
        backgroundColor: `color-mix(in srgb, ${meta.color} 8%, transparent)`,
        borderColor: `color-mix(in srgb, ${meta.color} 20%, transparent)`,
      }}
    >
      <span className="shrink-0" style={{ color: meta.color }}>
        {meta.icon}
      </span>
      <div className="min-w-0">
        <div className="text-xs font-semibold text-[var(--md-sys-color-on-surface)]">{meta.title}</div>
        <div className="mt-0.5 text-[11px] leading-snug text-[var(--md-sys-color-on-surface-variant)]">
          {meta.desc}
        </div>
      </div>
    </div>
  );
};
