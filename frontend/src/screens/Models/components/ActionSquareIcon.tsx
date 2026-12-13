import React from 'react';
import { StudioIconButton } from '../../../components/ui/StudioIconButton';

interface ActionSquareIconProps {
  icon: React.ReactNode;
  contentDescription: string;
  onClick: () => void;
  tint: string;
  containerColor?: string;
  borderColor?: string;
}

export const ActionSquareIcon: React.FC<ActionSquareIconProps> = ({
  icon,
  contentDescription,
  onClick,
  tint,
  containerColor = 'color-mix(in srgb, var(--md-sys-color-primary) 8%, transparent)',
  borderColor = 'color-mix(in srgb, var(--md-sys-color-primary) 22%, transparent)',
}) => (
  <StudioIconButton
    icon={
      <span className="flex items-center justify-center transition-opacity duration-150">
        {icon}
      </span>
    }
    size={28}
    contentDescription={contentDescription}
    tooltipPosition="above"
    onClick={onClick}
    className="border"
    style={{ backgroundColor: containerColor, borderColor, color: tint, opacity: 1 }}
  />
);
