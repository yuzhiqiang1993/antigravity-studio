import React, { useEffect, useMemo, useState } from 'react';
import { Trash2, DollarSign, Pencil, Tag } from 'lucide-react';
import type { AppConfig, ModelPricingOverride } from '../../../types';
import { useTranslation } from '../../../i18n';
import { readErrorMessage } from '../../../utils/errorMessage';
import { SettingRow } from '../../../components/ui/SettingRow';
import { StudioApi } from '../../../ipc/bindings';
import { notify } from '../../../stores/useNotificationStore';
import { useConfigStore } from '../../../stores/useConfigStore';
import {
  stripProviderScopePrefix,
  summarizePricingOverride,
  type ModelPricingTarget,
} from '../../../domain/usage/pricingOverrideUtils';

interface PricingFileSettingProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
}

export function PricingFileSetting({ config, onUpdateConfig }: PricingFileSettingProps) {
  const { s } = useTranslation();
  const customPricingPath = ((config as Record<string, unknown> | null)?.custom_pricing_path as string | null) || '';

  const [pricingDraft, setPricingDraft] = useState(customPricingPath);

  useEffect(() => {
    setPricingDraft(customPricingPath);
  }, [customPricingPath]);

  const handleSavePricing = () => {
    onUpdateConfig({ custom_pricing_path: pricingDraft.trim() || null });
  };

  const handleClearPricing = () => {
    setPricingDraft('');
    onUpdateConfig({ custom_pricing_path: null });
  };

  return (
    <SettingRow
      icon={<DollarSign size={16} />}
      title={s.settingsDataPricingTitle}
      description={s.settingsDataPricingDesc}
    >
      <div className="flex max-w-full flex-wrap items-center justify-end gap-2">
        <input
          type="text"
          value={pricingDraft}
          placeholder={s.settingsDataPricingSelected.replace('$file', '')}
          onChange={(e) => setPricingDraft(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && pricingDraft.trim() !== customPricingPath) handleSavePricing();
          }}
          className="h-8 w-[280px] max-w-full rounded-lg border px-3 font-mono text-[12px] outline-none transition-[border-color] duration-150 focus:border-[var(--md-sys-color-primary)]"
          style={{
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)',
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 50%, transparent)',
            color: 'var(--md-sys-color-on-surface)',
          }}
        />
        <button
          type="button"
          onClick={handleSavePricing}
          disabled={pricingDraft.trim() === customPricingPath}
          className="h-8 rounded-lg px-3.5 text-[12px] font-semibold cursor-pointer transition-[opacity] duration-150 disabled:cursor-not-allowed disabled:opacity-40"
          style={{
            backgroundColor: 'var(--md-sys-color-primary)',
            color: 'var(--md-sys-color-on-primary)',
          }}
        >
          {s.commonSave}
        </button>
        {customPricingPath && (
          <button
            type="button"
            onClick={handleClearPricing}
            className="h-8 rounded-lg border px-3 text-[12px] font-semibold cursor-pointer"
            style={{
              borderColor: 'var(--md-sys-color-outline-variant)',
              color: 'var(--md-sys-color-on-surface-variant)',
            }}
          >
            {s.commonReset}
          </button>
        )}
      </div>
    </SettingRow>
  );
}

interface PricingOverrideSettingsProps {
  pricingOverrides: Record<string, ModelPricingOverride>;
  setEditingPricingTarget: React.Dispatch<React.SetStateAction<ModelPricingTarget | null>>;
}

export function PricingOverrideSettings({
  pricingOverrides,
  setEditingPricingTarget,
}: PricingOverrideSettingsProps) {
  const { t, s } = useTranslation();
  const overrideEntries = useMemo(
    () => Object.entries(pricingOverrides).sort(([a], [b]) => a.localeCompare(b)),
    [pricingOverrides],
  );

  return (
    <div className="py-1 space-y-2.5">
      <SettingRow
        icon={<Tag size={18} />}
        title={s.usagePricingOverridesTitle}
        description={s.usagePricingOverridesDesc}
      >
        <span
          className="px-2.5 py-1 rounded-full text-xs font-semibold"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 70%, transparent)',
            color: 'var(--md-sys-color-on-surface-variant)',
          }}
        >
          {overrideEntries.length > 0
            ? t('usagePricingOverridesCount', { count: overrideEntries.length })
            : s.usagePricingOverridesEmpty}
        </span>
      </SettingRow>

      {overrideEntries.length > 0 && (
        <div
          className="rounded-xl border divide-y overflow-hidden"
          style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}
        >
          {overrideEntries.map(([ruleKey, ov]) => {
            const displayModel = stripProviderScopePrefix(ruleKey);
            const summary = summarizePricingOverride(ov, {
              aliasSummary: s.usagePricingRuleAliasSummary,
              freeSummary: s.usagePricingRuleFreeSummary,
              customSummary: s.usagePricingBadgeCustom,
            });
            return (
              <div
                key={ruleKey}
                className="flex items-center justify-between gap-3 px-3.5 py-2 text-xs"
              >
                <div className="min-w-0">
                  <div className="font-mono font-semibold text-[var(--md-sys-color-on-surface)] truncate" title={ruleKey}>
                    {displayModel}
                  </div>
                  <div className="font-mono text-[11px] text-[var(--md-sys-color-on-surface-variant)] truncate">
                    {summary}
                  </div>
                </div>
                <div className="flex items-center gap-1 shrink-0">
                  <button
                    type="button"
                    onClick={() =>
                      setEditingPricingTarget({
                        title: displayModel,
                        modelId: displayModel,
                        targetKey: ruleKey,
                        overrideKey: ruleKey,
                      })
                    }
                    className="p-1.5 rounded-lg text-[var(--md-sys-color-on-surface-variant)] hover:text-[var(--md-sys-color-primary)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] transition-colors cursor-pointer"
                    title={s.usagePricingEditTooltip}
                  >
                    <Pencil size={13} />
                  </button>
                  <button
                    type="button"
                    onClick={async () => {
                      try {
                        await StudioApi.setModelPricingOverride(ruleKey, null);
                        await useConfigStore.getState().fetchConfig();
                        notify.success(s.usagePricingResetSuccess);
                      } catch (err: unknown) {
                        notify.error(t('usagePricingSaveFailed', { error: readErrorMessage(err) || s.commonUnknownError }));
                      }
                    }}
                    className="p-1.5 rounded-lg text-[var(--md-sys-color-on-surface-variant)] hover:text-[var(--md-sys-color-error)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-error)_10%,transparent)] transition-colors cursor-pointer"
                    title={s.usagePricingResetDefault}
                  >
                    <Trash2 size={13} />
                  </button>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
