import React from 'react';
import { RefreshCw } from 'lucide-react';
import type { QuotaTierValueEstimate } from '../../../types/ipc';
import { StudioGlassSurface } from '../../../components/ui/StudioGlassSurface';
import { StudioIconButton } from '../../../components/ui/StudioIconButton';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import { useTranslation } from '../../../i18n';
import { noDragStyle } from '../../../utils/windowControls';
import {
  tierKeyToBadgeMeta,
  type QuotaValueFamilyKey,
  type QuotaValueTierKey,
} from '../../../domain/usage/quotaValueLogic';

interface QuotaValueToolbarProps {
  family: QuotaValueFamilyKey;
  onFamilyChange: (family: QuotaValueFamilyKey) => void;
  ownedTiers: readonly QuotaTierValueEstimate[];
  selectedTierKey: QuotaValueTierKey;
  onSelectTier: (tier: QuotaValueTierKey) => void;
  isDark: boolean;
  isLoading: boolean;
  onRefresh: () => void;
}

function FamilyDot({ color }: { color: string }) {
  return (
    <span
      aria-hidden="true"
      className="h-1.5 w-1.5 rounded-full shrink-0"
      style={{ backgroundColor: color }}
    />
  );
}

function ownedTierAccentVar(tierKey: string): string {
  switch (tierKey) {
    case 'ULTRA_20X':
      return 'var(--studio-tier-ultra-20x-accent)';
    case 'ULTRA_5X':
      return 'var(--studio-tier-ultra-accent)';
    case 'PRO':
      return 'var(--studio-tier-pro-accent)';
    default:
      return 'var(--md-sys-color-primary)';
  }
}

function OwnedTierQuickTabs({
  ownedTiers,
  selectedTierKey,
  onSelectTier,
  isDark,
}: {
  ownedTiers: readonly QuotaTierValueEstimate[];
  selectedTierKey: QuotaValueTierKey;
  onSelectTier: (tier: QuotaValueTierKey) => void;
  isDark: boolean;
}) {
  const { s, t } = useTranslation();
  if (ownedTiers.length === 0) return null;

  return (
    <>
      <span
        aria-hidden="true"
        className="h-4 w-px shrink-0"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)',
        }}
      />
      <StudioSegmented<QuotaValueTierKey>
        size="sm"
        variant="ghost"
        aria-label={s.quotaValueOwnedTiersAriaLabel}
        value={selectedTierKey}
        onChange={onSelectTier}
        options={ownedTiers.map((tier) => {
          const tierKey = tier.tier_key as QuotaValueTierKey;
          const badge = tierKeyToBadgeMeta(tier.tier_key, isDark);
          const tierLabel = s[badge.labelKey];
          return {
            value: tierKey,
            label: tierKey === selectedTierKey ? t('quotaValueOwnedTierActive', { tier: tierLabel }) : tierLabel,
            activeColor: ownedTierAccentVar(tier.tier_key),
          };
        })}
      />
    </>
  );
}

export const QuotaValueToolbar: React.FC<QuotaValueToolbarProps> = ({
  family,
  onFamilyChange,
  ownedTiers,
  selectedTierKey,
  onSelectTier,
  isDark,
  isLoading,
  onRefresh,
}) => {
  const { s } = useTranslation();

  return (
    <StudioGlassSurface
      className="flex flex-wrap items-center justify-between gap-2 p-1.5 transition-colors"
      style={noDragStyle}
    >
      <div className="flex flex-wrap items-center gap-2.5">
        <StudioSegmented<QuotaValueFamilyKey>
          size="md"
          aria-label={s.quotaValuePoolAriaLabel}
          value={family}
          onChange={onFamilyChange}
          options={[
            {
              value: 'gemini',
              label: 'Gemini',
              activeColor: 'var(--studio-text-primary)',
              icon: (
                <FamilyDot
                  color={isDark ? 'var(--studio-tier-pro-accent)' : 'var(--studio-brand-gemini)'}
                />
              ),
            },
            {
              value: 'claude',
              label: 'Claude',
              activeColor: 'var(--studio-text-primary)',
              icon: (
                <FamilyDot
                  color={isDark ? '#FB923C' : 'var(--studio-brand-claude)'}
                />
              ),
            },
          ]}
        />

        <OwnedTierQuickTabs
          ownedTiers={ownedTiers}
          selectedTierKey={selectedTierKey}
          onSelectTier={onSelectTier}
          isDark={isDark}
        />
      </div>

      <div className="flex items-center gap-2">
        <StudioIconButton
          variant="outlined"
          size={32}
          disabled={isLoading}
          tooltip={s.quotaValueRefreshTooltip}
          onClick={() => {
            if (!isLoading) onRefresh();
          }}
          icon={
            <RefreshCw
              size={14}
              className={`shrink-0 ${isLoading ? 'animate-spin text-[var(--md-sys-color-primary)]' : ''}`}
            />
          }
          className="rounded-lg transition-[border-color,color,background-color] duration-150 hover:border-[var(--md-sys-color-primary)] hover:text-[var(--md-sys-color-primary)]"
          style={{
            height: 32,
            width: 32,
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-container) 80%, transparent)',
            borderColor: isLoading
              ? 'var(--md-sys-color-primary)'
              : 'var(--md-sys-color-outline-variant)',
          }}
        />
      </div>
    </StudioGlassSurface>
  );
};
