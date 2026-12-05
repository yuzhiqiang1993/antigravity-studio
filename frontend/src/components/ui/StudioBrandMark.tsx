import React from 'react';
import { useReducedMotion } from '../../hooks/useReducedMotion';

interface StudioBrandMarkProps {
  className?: string;
  ariaLabel?: string;
  /** Turn the sheen off for places where the mark is purely decorative. */
  animate?: boolean;
}

/**
 * Brand mark drawn from the existing SVG as a CSS mask, so it keeps following
 * the theme's primary color. The sheen runs inside the mask: a signal pulse
 * across the circuit traces rather than a recolored copy of the logo.
 */
export const StudioBrandMark: React.FC<StudioBrandMarkProps> = ({
  className = '',
  ariaLabel = 'Antigravity Studio',
  animate = true,
}) => {
  const reducedMotion = useReducedMotion();
  const motionEnabled = animate && !reducedMotion;

  return (
    <span
      role="img"
      aria-label={ariaLabel}
      className={`studio-brand-mark ${motionEnabled ? 'studio-brand-mark--motion' : ''} ${className}`}
    >
      <span className="studio-brand-mark__sheen" aria-hidden="true" />
    </span>
  );
};
