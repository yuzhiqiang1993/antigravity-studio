import type { ComponentProps } from 'react';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { useTranslation } from '../../../i18n';
import { isChineseLanguage } from '../../../i18n/language.ts';

// 按右侧操作区的可用宽度展开文字，先显示添加账号和刷新额度。
const labelVisibility = {
  compact: { main: '@[416px]:inline', timer: '@[468px]:inline', extra: '@[560px]:inline' },
  wide: { main: '@[504px]:inline', timer: '@[588px]:inline', extra: '@[732px]:inline' },
};

type Props = ComponentProps<typeof StudioButton> & {
  label: string;
  tooltip: string;
  priority: 'main' | 'timer' | 'extra';
};

export function AccountToolbarButton({ label, tooltip, priority, ...props }: Props) {
  const { language } = useTranslation();
  const visibility = isChineseLanguage(language) ? labelVisibility.compact : labelVisibility.wide;
  return (
    <StudioTooltip text={tooltip}>
      <StudioButton
        type="button"
        variant="text"
        size="sm"
        aria-label={label}
        aria-description={tooltip === label ? undefined : tooltip}
        className="min-w-8 gap-1 whitespace-nowrap px-1.5 font-medium text-[var(--studio-icon-base)] hover:text-[var(--studio-text-accent)]"
        {...props}
      >
        <span className={`hidden ${visibility[priority]}`}>{label}</span>
      </StudioButton>
    </StudioTooltip>
  );
}
