import React, { useMemo, useState } from 'react';
import { clsx } from 'clsx';
import { ChevronDown, Zap } from 'lucide-react';
import type { TitleModelOption } from '../../types/ipc';
import { useTranslation } from '../../i18n';
import { StudioDropdownMenu, StudioDropdownMenuItem } from '../ui/StudioMenu';
import { buildOptimizeModelChoices, type OptimizeModelChoice } from '../../domain/host/cdpLogic';

interface AuxiliaryModelSelectorProps {
  activeModel: string;
  options: TitleModelOption[] | null;
  disabled?: boolean;
  fullWidth?: boolean;
  widthClassName?: string;
  menuAlign?: 'left' | 'right';
  menuMinWidth?: number;
  icon?: React.ReactNode;
  ariaLabelPrefix?: string;
  /** 提供后，首项改为跟随指定设置，仍以空串保存。 */
  followLabel?: string;
  showUnavailableNotice?: boolean;
  onSelectModel: (modelId: string) => void;
}

/**
 * 提示词优化、下一句预测与会话标题生成共用的辅助模型选择器。
 * 保持同一份列表排序、轻量默认项（`默认 · <id>`，保存空串）、BYOK 标签与不可用提示。
 */
export const AuxiliaryModelSelector: React.FC<AuxiliaryModelSelectorProps> = ({
  activeModel,
  options,
  disabled = false,
  fullWidth = false,
  widthClassName = 'w-[236px]',
  menuAlign = 'right',
  menuMinWidth = 236,
  icon,
  ariaLabelPrefix,
  followLabel,
  showUnavailableNotice = true,
  onSelectModel,
}) => {
  const { s, t } = useTranslation();
  const [menuOpen, setMenuOpen] = useState(false);

  const normalizedActive = activeModel.trim();
  const choices = useMemo(() => buildOptimizeModelChoices(options ?? [], followLabel), [options, followLabel]);
  const matched = choices.find((choice) => choice.value === normalizedActive);
  const hasOptions = choices.length > 0;
  const emptyListLabel = options === null ? s.composerHudOptimizeModelListUnavailable : s.composerHudOptimizeModelEmpty;
  const modelLabel = (opt: OptimizeModelChoice) => {
    if (opt.value === '') return followLabel || t('composerHudOptimizeModelDefault', { model: opt.id });
    return opt.group_name === 'BYOK' && opt.display_name !== opt.id ? `${opt.display_name} (${opt.id})` : opt.id;
  };
  const chooseLabel = normalizedActive ? s.composerHudOptimizeModelChoose : s.composerHudOptimizeModelNoDefault;
  const currentModelDisplay = matched ? modelLabel(matched) : (hasOptions ? chooseLabel : emptyListLabel);
  const labelPrefix = ariaLabelPrefix || s.composerHudOptimizeModelLabel;

  return (
    <div className={clsx('relative', fullWidth ? 'w-full' : widthClassName)}>
      <button
        type="button"
        disabled={disabled || !hasOptions}
        aria-haspopup="menu"
        aria-expanded={menuOpen && hasOptions}
        aria-label={`${labelPrefix}: ${currentModelDisplay}`}
        title={matched?.value && matched.display_name !== matched.id ? `${matched.id} · ${matched.display_name}` : currentModelDisplay}
        onClick={() => setMenuOpen((open) => !open)}
        className={clsx(
          'flex min-h-8 w-full scroll-mb-4 cursor-pointer items-center justify-between gap-2 rounded-lg border px-2.5 py-1 text-left transition-colors disabled:opacity-60',
          menuOpen
            ? 'border-[var(--md-sys-color-primary)] bg-[var(--md-sys-color-surface-container-high)]'
            : 'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_75%,transparent)] bg-[var(--md-sys-color-surface-container-low)] hover:border-[var(--md-sys-color-outline)] hover:bg-[var(--md-sys-color-surface-container)]',
        )}
      >
        <span className="flex min-w-0 items-center gap-1.5">
          {icon ?? <Zap size={12} className="shrink-0 text-[var(--studio-text-accent)]" />}
          <span className="min-w-0 wrap-anywhere text-xs font-medium text-[var(--md-sys-color-on-surface)]">
            {currentModelDisplay}
          </span>
        </span>
        <ChevronDown
          size={13}
          className={clsx(
            'shrink-0 text-[var(--md-sys-color-on-surface-variant)] transition-transform duration-150',
            menuOpen && 'rotate-180',
          )}
        />
      </button>

      {showUnavailableNotice && options !== null && normalizedActive && !matched && (
        <p className="mt-1 break-all text-xs text-[var(--studio-badge-warning-fg)]" role="status">
          {t('composerHudOptimizeModelUnavailable', { model: normalizedActive })}
        </p>
      )}

      <StudioDropdownMenu
        open={menuOpen && hasOptions}
        onClose={() => setMenuOpen(false)}
        align={menuAlign}
        minWidth={menuMinWidth}
        maxHeight={300}
      >
        {choices.map((option) => (
          <StudioDropdownMenuItem
            key={option.value}
            text={<span className="whitespace-normal wrap-anywhere" title={option.display_name}>{modelLabel(option)}</span>}
            trailingText={option.group_name === 'BYOK' ? 'BYOK' : undefined}
            isSelected={normalizedActive === option.value}
            showCheckSlot
            onClick={() => {
              setMenuOpen(false);
              if (option.value !== normalizedActive && !disabled) onSelectModel(option.value);
            }}
          />
        ))}
      </StudioDropdownMenu>
    </div>
  );
};
