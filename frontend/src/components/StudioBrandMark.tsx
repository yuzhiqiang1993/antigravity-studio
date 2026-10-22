import React, { useSyncExternalStore } from 'react';
import { useThemeStore } from '../stores/useThemeStore';

const motionQuery = '(prefers-reduced-motion: reduce)';
const systemReducedMotion = () =>
  typeof window !== 'undefined' && window.matchMedia(motionQuery).matches;
const subscribeMotion = (onChange: () => void) => {
  const media = window.matchMedia(motionQuery);
  media.addEventListener('change', onChange);
  return () => media.removeEventListener('change', onChange);
};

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
  const appReducedMotion = useThemeStore((state) => state.reduceMotion);
  const prefersReducedMotion = useSyncExternalStore(subscribeMotion, systemReducedMotion, () => false);
  const motionEnabled = animate && !appReducedMotion && !prefersReducedMotion;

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
