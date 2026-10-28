import React from 'react';
import UseAnimations, { type Animation, type EventProps, type Interaction } from 'react-useanimations';
import { useReducedMotion } from '../hooks/useReducedMotion';

interface StudioAnimatedIconProps {
  animation: Animation;
  fallback: React.ReactNode;
  size?: number;
  strokeColor?: string;
  fillColor?: string;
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
  onActivate?: (event: React.MouseEvent<any>) => void;
  render: (events: Partial<EventProps>, icon: React.ReactNode) => React.ReactElement;
}

/** Bind the supplied events to the existing button, not just its icon. */
export const StudioAnimatedIcon: React.FC<StudioAnimatedIconProps> = ({
  animation,
  fallback,
  size = 22,
  strokeColor,
  fillColor,
  disabled = false,
  playing = false,
  interaction,
  active,
  onActivate,
  render,
}) => {
  const resolvedInteraction = interaction ?? (animation as any)?.interaction ?? 'hover-replay';
  const reducedMotion = useReducedMotion();
  const staticIcon = reducedMotion || (disabled && !playing);

  // Keep the button's React tree stable so copying or toggling reduced motion preserves focus.
  // Scale the padded 32px artboards optically, without changing the button's icon slot.
  return (
    <UseAnimations
      animation={animation}
      size={size}
      strokeColor={strokeColor}
      fillColor={fillColor}
      style={{ transform: 'scale(1.25)' }}
      interaction={resolvedInteraction}
      active={active}
      autoplay={playing && !staticIcon}
      loop={playing && !staticIcon}
      render={(events, iconProps) => render(
        staticIcon
          ? (disabled ? {} : { onClick: onActivate })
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
          <span aria-hidden="true" className="inline-flex shrink-0 items-center justify-center" style={{ width: size, height: size, color: strokeColor }}>
            {fallback}
          </span>
        ) : <span {...iconProps} style={{ ...iconProps.style, color: strokeColor }} />,
      )}
    />
  );
};
