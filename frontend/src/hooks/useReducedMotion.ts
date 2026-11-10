import { useSyncExternalStore } from 'react';
import { useThemeStore } from '../stores/useThemeStore';

const motionQuery = '(prefers-reduced-motion: reduce)';
let mediaWindow: Window | undefined;
let motionMedia: MediaQueryList | undefined;

function getMotionMedia(): MediaQueryList | undefined {
  if (typeof window === 'undefined') return undefined;
  if (mediaWindow !== window || !motionMedia) {
    mediaWindow = window;
    motionMedia = window.matchMedia?.(motionQuery);
  }
  return motionMedia;
}

const noop = () => {};
const subscribeInactive = () => noop;
const inactiveSnapshot = () => false;

/** 应用或系统任一要求减少动态时，统一使用静态状态。 */
export function prefersReducedMotion(): boolean {
  return useThemeStore.getState().reduceMotion || getMotionMedia()?.matches === true;
}

export function subscribeReducedMotion(listener: () => void): () => void {
  const unsubscribe = useThemeStore.subscribe((state, previous) => {
    if (state.reduceMotion !== previous.reduceMotion) listener();
  });
  const media = getMotionMedia();
  media?.addEventListener('change', listener);
  return () => {
    unsubscribe();
    media?.removeEventListener('change', listener);
  };
}

export function useReducedMotion(active = true): boolean {
  return useSyncExternalStore(
    active ? subscribeReducedMotion : subscribeInactive,
    active ? prefersReducedMotion : inactiveSnapshot,
    inactiveSnapshot,
  );
}
