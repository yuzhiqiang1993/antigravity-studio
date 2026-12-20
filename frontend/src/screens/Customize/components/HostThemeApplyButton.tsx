import React, { useState } from 'react';
import { Check, ChevronDown, Moon, Sun, Zap } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { StudioButton } from '../../../components/ui/StudioButton';
import {
  StudioDropdownMenu,
  StudioDropdownMenuItem,
  StudioMenuSectionLabel,
} from '../../../components/ui/StudioMenu';

export type HostThemeApplyMode = '' | 'light' | 'dark';

interface HostThemeApplyButtonProps {
  hasLight: boolean;
  hasDark: boolean;
  activeInHost: boolean;
  activeHostMode?: string;
  loading: boolean;
  disabled: boolean;
  onApply: (mode: HostThemeApplyMode) => void;
}

/**
 * 宿主主题应用按钮：单模式主题点击直接生效；日夜双模式主题弹出浅色/暗色选择菜单，已激活时也支持一键切到另一模式。
 */
export const HostThemeApplyButton: React.FC<HostThemeApplyButtonProps> = ({
  hasLight,
  hasDark,
  activeInHost,
  activeHostMode,
  loading,
  disabled,
  onApply,
}) => {
  const { s } = useTranslation();
  const [open, setOpen] = useState(false);
  const isDual = hasLight && hasDark;

  const activeLabel =
    isDual && activeInHost
      ? activeHostMode === 'light'
        ? s.hostThemeActiveLightBadge
        : activeHostMode === 'dark'
          ? s.hostThemeActiveDarkBadge
          : s.hostThemeActiveBadge
      : activeInHost
        ? s.hostThemeActiveBadge
        : s.hostThemeApplyBtn;

  if (!isDual) {
    return (
      <StudioButton
        size="xs"
        variant={activeInHost ? 'tonal' : 'primary'}
        loading={loading}
        disabled={disabled}
        icon={activeInHost ? <Check size={12} /> : <Zap size={12} />}
        onClick={() => onApply('')}
      >
        {activeLabel}
      </StudioButton>
    );
  }

  const pickMode = (mode: 'light' | 'dark') => {
    setOpen(false);
    onApply(mode);
  };

  return (
    <div className="relative inline-flex">
      <StudioButton
        size="xs"
        variant={activeInHost ? 'tonal' : 'primary'}
        loading={loading}
        disabled={disabled}
        aria-haspopup="menu"
        aria-expanded={open}
        icon={activeInHost ? <Check size={12} /> : <Zap size={12} />}
        onClick={() => setOpen((prev) => !prev)}
      >
        <span>{activeLabel}</span>
        <ChevronDown
          size={11}
          className={`-mr-0.5 opacity-80 transition-transform duration-150 ${open ? 'rotate-180' : ''}`}
        />
      </StudioButton>

      <StudioDropdownMenu open={open} onClose={() => setOpen(false)} align="right" minWidth={168}>
        <StudioMenuSectionLabel text={s.hostThemeApplyPickModeTitle} />
        <StudioDropdownMenuItem
          text={s.hostThemeApplyLightOption}
          leadingIcon={<Sun size={13} />}
          showCheckSlot
          isSelected={activeInHost && (activeHostMode === 'light' || activeHostMode === 'both')}
          onClick={() => pickMode('light')}
        />
        <StudioDropdownMenuItem
          text={s.hostThemeApplyDarkOption}
          leadingIcon={<Moon size={13} />}
          showCheckSlot
          isSelected={activeInHost && (activeHostMode === 'dark' || activeHostMode === 'both')}
          onClick={() => pickMode('dark')}
        />
      </StudioDropdownMenu>
    </div>
  );
};
