import { useSyncExternalStore } from 'react';
import { useThemeStore } from '../stores/useThemeStore';

const motionQuery = '(prefers-reduced-motion: reduce)';
// 每个 WebView 都有独立模块环境。MediaQueryList 会在偏好变化时同步更新。
const motionMedia = typeof window === 'undefined' ? undefined : window.matchMedia?.(motionQuery);

const noop = () => {};
const subscribeInactive = () => noop;
const inactiveSnapshot = () => false;

/** 应用或系统任一要求减少动态时，统一使用静态状态。 */
export function prefersReducedMotion(): boolean {
  return useThemeStore.getState().reduceMotion || motionMedia?.matches === true;
}

export function subscribeReducedMotion(listener: () => void): () => void {
  const unsubscribe = useThemeStore.subscribe((state, previous) => {
    if (state.reduceMotion !== previous.reduceMotion) listener();
  });
  motionMedia?.addEventListener('change', listener);
  return () => {
    unsubscribe();
    motionMedia?.removeEventListener('change', listener);
  };
}

export function useReducedMotion(active = true): boolean {
  return useSyncExternalStore(
    active ? subscribeReducedMotion : subscribeInactive,
    active ? prefersReducedMotion : inactiveSnapshot,
    inactiveSnapshot,
  );
}
