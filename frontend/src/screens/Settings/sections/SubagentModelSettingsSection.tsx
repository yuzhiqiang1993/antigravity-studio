import type { SubagentModelCandidate } from '../subagentModelUtils';
import React, { useEffect, useMemo, useState } from 'react';
import { Bot, ChevronDown, Info, RefreshCw, SlidersHorizontal, TriangleAlert } from 'lucide-react';
import type { AppConfig } from '../../../types/ipc';
import { useModelStore } from '../../../stores/useModelStore';
import { useTranslation } from '../../../i18n';
import { SettingsCard, SettingsDivider, SettingRow } from '../../../components/SettingRow';
import { StudioPillGroup } from '../components/StudioPillGroup';
import {
  StudioDropdownMenu,
  StudioDropdownMenuItem,
  StudioMenuDivider,
  StudioMenuSectionLabel,
} from '../../../components/StudioMenu';
import { toFrontendOfficialModel } from '../../../domain/model/catalogModelMapper';
import type { OfficialCatalogModel } from '../../../domain/model/types';
import {
  resolveHostVisibleSubagentCandidates,
  type SubagentModelMode,
} from '../subagentModelUtils';

export interface SubagentModelSettingsSectionProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
}

/** 子代理模型策略设置节。 */
export const SubagentModelSettingsSection: React.FC<SubagentModelSettingsSectionProps> = ({
  config,
  onUpdateConfig,
}) => {
  const { s } = useTranslation();
  const [modelMenuOpen, setModelMenuOpen] = useState(false);
  const rawOfficialModels = useModelStore((state) => state.officialCatalog?.models);
  const catalogRefreshing = useModelStore((state) => state.catalogRefreshing);
  const [isEnsuringCatalog, setIsEnsuringCatalog] = useState(false);
  const officialModels = useMemo<OfficialCatalogModel[]>(
    () => (rawOfficialModels ? (rawOfficialModels as any[]).map(toFrontendOfficialModel) : []),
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

  const policy = config?.subagent_model_policy;
  const selectedMode: SubagentModelMode = policy?.mode === 'custom' ? 'custom' : 'inherit';
  const selectedModelId = policy?.model_id ?? null;
  const candidates = useMemo(
    () => (config ? resolveHostVisibleSubagentCandidates(config, officialModels, s) : []),
    [config, officialModels, s],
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
              { value: 'inherit', label: s.settingsSubagentModeInherit },
              { value: 'custom', label: s.settingsSubagentModeCustom },
            ]}
          />
        </SettingRow>
      </div>

      <PolicyModeBanner
        mode={selectedMode}
        isModelAvailable={isCurrentModelAvailable || ((isEnsuringCatalog || catalogRefreshing) && officialModels.length === 0)}
      />

      {selectedMode === 'custom' && (
        <>
          <SettingsDivider />
          <SubagentModelPicker
            setModelMenuOpen={setModelMenuOpen}
            modelMenuOpen={modelMenuOpen}
            activeCandidate={activeCandidate}
            selectedModelId={selectedModelId}
            candidates={candidates}
            groupedCandidates={groupedCandidates}
            updatePolicy={updatePolicy}
          />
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
      : {
          icon: <RefreshCw size={18} />,
          title: s.settingsSubagentModeInherit,
          desc: s.settingsSubagentModeInheritDesc,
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
        <div className="text-xs font-semibold" style={{ color: meta.fg }}>{meta.title}</div>
        <div className="mt-0.5 text-[11px] leading-snug text-[var(--studio-text-secondary)]">
          {meta.desc}
        </div>
      </div>
    </div>
  );
};

interface SubagentModelPickerProps {
  setModelMenuOpen: React.Dispatch<React.SetStateAction<boolean>>;
  modelMenuOpen: boolean;
  activeCandidate: SubagentModelCandidate | undefined;
  selectedModelId: string | null;
  candidates: SubagentModelCandidate[];
  groupedCandidates: [string, SubagentModelCandidate[]][];
  updatePolicy: (mode: SubagentModelMode, modelId: string | null) => void;
}

function SubagentModelPicker({
  setModelMenuOpen,
  modelMenuOpen,
  activeCandidate,
  selectedModelId,
  candidates,
  groupedCandidates,
  updatePolicy,
}: SubagentModelPickerProps) {
  const { s } = useTranslation();

  return (
    <div className="py-1">
      <SettingRow
        icon={<Bot size={18} />}
        title={s.settingsSubagentTargetModel}
        description={s.settingsSubagentTargetModelDesc}
      >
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

          <StudioDropdownMenu
            open={modelMenuOpen}
            onClose={() => setModelMenuOpen(false)}
            align="right"
            minWidth={280}
            maxHeight={300}
          >
            {candidates.length === 0 ? (
              <div className="px-3 py-2 text-xs text-[var(--md-sys-color-on-surface-variant)]">
                {s.settingsSubagentCandidateEmpty}
              </div>
            ) : (
              groupedCandidates.map(([sourceName, items], groupIndex) => (
                <div key={sourceName}>
                  {groupIndex > 0 && <StudioMenuDivider />}
                  <StudioMenuSectionLabel text={sourceName} />
                  {items.map((candidate) => (
                    <StudioDropdownMenuItem
                      key={candidate.id}
                      text={candidate.displayName}
                      isSelected={candidate.id === selectedModelId}
                      showCheckSlot
                      onClick={() => {
                        updatePolicy('custom', candidate.id);
                        setModelMenuOpen(false);
                      }}
                    />
                  ))}
                </div>
              ))
            )}
          </StudioDropdownMenu>
        </div>
      </SettingRow>
    </div>
  );
}
