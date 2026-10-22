import React, { useSyncExternalStore } from 'react';
import UseAnimations, { type Animation, type EventProps, type Interaction } from 'react-useanimations';
import { useThemeStore } from '../stores/useThemeStore';

const motionQuery = '(prefers-reduced-motion: reduce)';
const systemReducedMotion = () =>
  typeof window !== 'undefined' && window.matchMedia(motionQuery).matches;
const subscribeMotion = (onChange: () => void) => {
  const media = window.matchMedia(motionQuery);
  media.addEventListener('change', onChange);
  return () => media.removeEventListener('change', onChange);
};

interface StudioAnimatedIconProps {
  animation: Animation;
  fallback: React.ReactNode;
  size?: number;
  disabled?: boolean;
  /** Only real in-progress work should keep an icon playing. */
  playing?: boolean;
  /** Defaults to hover replay; stateful icons should switch to click-toggle. */
  interaction?: Interaction;
  /** For click-toggle icons: true shows the end state. */
  active?: boolean;
  /**
   * Runs after the player's own click handler, so click-driven animations are
   * not swallowed by the caller's onClick.
   */
  onActivate?: (event: React.MouseEvent<HTMLElement>) => void;
  render: (events: Partial<EventProps>, icon: React.ReactNode) => React.ReactElement;
}

/** Bind the supplied events to the existing button, not just its icon. */
export const StudioAnimatedIcon: React.FC<StudioAnimatedIconProps> = ({
  animation,
  fallback,
  size = 22,
  disabled = false,
  playing = false,
  interaction = 'hover-replay',
  active,
  onActivate,
  render,
}) => {
  const appReducedMotion = useThemeStore((state) => state.reduceMotion);
  const prefersReducedMotion = useSyncExternalStore(subscribeMotion, systemReducedMotion, () => false);

  const staticIcon = appReducedMotion || prefersReducedMotion || (disabled && !playing);

  // Keep the button's React tree stable so copying or toggling reduced motion preserves focus.
  // Scale the padded 32px artboards optically, without changing the button's icon slot.
  return (
    <UseAnimations
      animation={animation}
      size={size}
      style={{ transform: 'scale(1.25)' }}
      interaction={interaction}
      active={active}
      autoplay={playing && !staticIcon}
      loop={playing && !staticIcon}
      render={(events, iconProps) => render(
        staticIcon
          ? {}
          : onActivate
            ? {
                ...events,
                onClick: (event: React.MouseEvent<HTMLElement>) => {
                  events.onClick?.(event);
                  onActivate(event);
                },
              }
            : events,
        staticIcon ? (
          <span aria-hidden="true" className="inline-flex shrink-0 items-center justify-center" style={{ width: size, height: size }}>
            {fallback}
          </span>
        ) : <span {...iconProps} />,
      )}
    />
  );
};
