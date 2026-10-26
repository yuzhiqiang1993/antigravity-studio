import { useSyncExternalStore } from 'react';
import { useThemeStore } from '../stores/useThemeStore';

const motionQuery = '(prefers-reduced-motion: reduce)';

/** 应用或系统任一要求减少动态时，统一使用静态状态。 */
export function prefersReducedMotion(): boolean {
  return useThemeStore.getState().reduceMotion ||
    (typeof window !== 'undefined' && window.matchMedia?.(motionQuery).matches === true);
}

export function subscribeReducedMotion(listener: () => void): () => void {
  const unsubscribe = useThemeStore.subscribe((state, previous) => {
    if (state.reduceMotion !== previous.reduceMotion) listener();
  });
  const media = typeof window !== 'undefined' ? window.matchMedia?.(motionQuery) : undefined;
  media?.addEventListener('change', listener);
  return () => {
    unsubscribe();
    media?.removeEventListener('change', listener);
  };
}

export function useReducedMotion(): boolean {
  return useSyncExternalStore(subscribeReducedMotion, prefersReducedMotion, () => false);
}
