import { useState } from 'react';
import { RotateCcw } from 'lucide-react';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import {
  StudioDropdownMenu,
  StudioDropdownMenuItem,
  StudioMenuDivider,
  StudioMenuSectionLabel,
} from '../../../components/ui/StudioMenu';
import { fillTemplate } from '../../../i18n/interpolate';
import type { I18nDictionary } from '../../../i18n';
import type { UltraTier, UltraTierPreference } from '../../../domain/quota/types';
import { StudioTierBadge } from '../../../components/ui/StudioTierBadge';
import type { AccountTierBadgeMeta } from '../../../domain/quota/tierBadgeStyle';

function UltraTierSwatch({ accentVar }: { accentVar: string }) {
  return (
    <span
      aria-hidden="true"
      className="h-2.5 w-2.5 shrink-0 rounded-full border border-black/15 dark:border-white/20"
      style={{ backgroundColor: accentVar }}
    />
  );
}

export function AccountTierBadge({
  badge,
  s,
  compact = false,
  inferredUltraTier,
  onSelectUltraTier,
}: {
  badge: AccountTierBadgeMeta;
  s: I18nDictionary;
  compact?: boolean;
  inferredUltraTier?: UltraTier | null;
  onSelectUltraTier?: ((ultraTier: UltraTierPreference) => void) | null;
}) {
  const [menuOpen, setMenuOpen] = useState(false);
  const canSwitchUltra = badge.tier === 'ULTRA' && Boolean(onSelectUltraTier);
  const baseTooltip = badge.tooltipKey ? s[badge.tooltipKey] : undefined;
  const tooltip = canSwitchUltra
    ? [baseTooltip, s.accountsTierUltraClickToSwitchHint].filter(Boolean).join('\n')
    : baseTooltip;

  const badgeView = (
    <StudioTierBadge
      tier={badge.tier}
      label={s[badge.labelKey]}
      style={badge.style}
      size={compact ? 'sm' : 'md'}
      title={!canSwitchUltra && compact ? tooltip : undefined}
      className={canSwitchUltra ? 'transition-transform hover:brightness-110 active:scale-[0.97]' : ''}
    />
  );

  if (!canSwitchUltra) {
    return tooltip ? <StudioTooltip text={tooltip} position="below">{badgeView}</StudioTooltip> : badgeView;
  }

  const autoLabel = (inferredUltraTier ?? '5x') === '20x' ? '20×' : '5×';
  const selectTier = (tier: UltraTierPreference) => {
    setMenuOpen(false);
    onSelectUltraTier?.(tier);
  };

  return (
    <div className="relative inline-flex shrink-0">
      <StudioTooltip text={tooltip ?? ''} position="below" enabled={!menuOpen && Boolean(tooltip)}>
        <button
          type="button"
          aria-haspopup="menu"
          aria-expanded={menuOpen}
          onClick={(e) => {
            e.stopPropagation();
            setMenuOpen((prev) => !prev);
          }}
          className="inline-flex shrink-0 cursor-pointer items-center rounded-[5.5px] p-0 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[var(--md-sys-color-primary)]"
        >
          {badgeView}
        </button>
      </StudioTooltip>
      <StudioDropdownMenu open={menuOpen} onClose={() => setMenuOpen(false)} align="right" minWidth={224}>
        <StudioMenuSectionLabel text={s.accountsUltraTierMenuTitle} />
        <StudioDropdownMenuItem
          text={s.accountsUltraTier5xOption}
          trailingText={s.accountsUltraTier5xSpec}
          leadingIcon={<UltraTierSwatch accentVar="var(--studio-tier-ultra-accent)" />}
          isSelected={badge.ultraTier === '5x'}
          showCheckSlot
          onClick={() => selectTier('5x')}
        />
        <StudioDropdownMenuItem
          text={s.accountsUltraTier20xOption}
          trailingText={s.accountsUltraTier20xSpec}
          leadingIcon={<UltraTierSwatch accentVar="var(--studio-tier-ultra-20x-accent)" />}
          isSelected={badge.ultraTier === '20x'}
          showCheckSlot
          onClick={() => selectTier('20x')}
        />
        {badge.ultraTierSource === 'manual' && (
          <>
            <StudioMenuDivider />
            <StudioDropdownMenuItem
              text={s.accountsUltraTierAutoOption}
              trailingText={fillTemplate(s.accountsUltraTierAutoSpec, { tier: autoLabel })}
              leadingIcon={<RotateCcw size={13} />}
              showCheckSlot
              onClick={() => selectTier('')}
            />
          </>
        )}
      </StudioDropdownMenu>
    </div>
  );
}
