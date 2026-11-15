import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { useThemeStore } from '../stores/useThemeStore';
import { applyTheme } from '../theme/applyTheme';

export function enforceTransparentViewport(): void {
  if (typeof document === 'undefined') return;
  document.documentElement.style.setProperty('background', 'transparent', 'important');
  document.documentElement.style.setProperty('background-color', 'transparent', 'important');
  document.body.style.setProperty('background', 'transparent', 'important');
  document.body.style.setProperty('background-color', 'transparent', 'important');
  document.body.style.overflow = 'hidden';
}

export function applyDocumentTheme(
  themeMode: 'system' | 'light' | 'dark',
  palette: string,
): void {
  applyTheme(themeMode, palette);
  enforceTransparentViewport();
}

export interface TrayWindowLifecycleOptions {
  onSync: () => void;
  throttleMs: number;
}

/**
 * 托盘弹出窗口公共生命周期：透明根视口维持、系统深色跟随主题应用，以及聚焦/可见性节能同步。
 */
export function useTrayWindowLifecycle({
  onSync,
  throttleMs,
}: TrayWindowLifecycleOptions) {
  const themeMode = useThemeStore((s) => s.themeMode);
  const palette = useThemeStore((s) => s.palette);
  const language = useThemeStore((s) => s.language);

  const [systemPrefersDark, setSystemPrefersDark] = useState<boolean>(() => {
    if (typeof window === 'undefined' || !window.matchMedia) return false;
    return window.matchMedia('(prefers-color-scheme: dark)').matches;
  });

  const isDark =
    themeMode === 'dark' || (themeMode === 'system' && systemPrefersDark);

  const mountedRef = useRef<boolean>(false);
  const lastVisibilitySyncAtRef = useRef<number>(0);
  const onSyncRef = useRef(onSync);
  onSyncRef.current = onSync;

  // 1. 强制根视口透明并保留卸载时原样式还原
  useLayoutEffect(() => {
    mountedRef.current = true;
    const html = document.documentElement;
    const body = document.body;
    const prevHtmlBg = html.style.getPropertyValue('background');
    const prevHtmlBgPriority = html.style.getPropertyPriority('background');
    const prevHtmlBgColor = html.style.getPropertyValue('background-color');
    const prevHtmlBgColorPriority = html.style.getPropertyPriority('background-color');
    const prevBodyBg = body.style.getPropertyValue('background');
    const prevBodyBgPriority = body.style.getPropertyPriority('background');
    const prevBodyBgColor = body.style.getPropertyValue('background-color');
    const prevBodyBgColorPriority = body.style.getPropertyPriority('background-color');
    const prevOverflow = body.style.overflow;

    enforceTransparentViewport();

    return () => {
      mountedRef.current = false;
      if (prevHtmlBg) html.style.setProperty('background', prevHtmlBg, prevHtmlBgPriority);
      else html.style.removeProperty('background');
      if (prevHtmlBgColor) {
        html.style.setProperty('background-color', prevHtmlBgColor, prevHtmlBgColorPriority);
      } else {
        html.style.removeProperty('background-color');
      }
      if (prevBodyBg) body.style.setProperty('background', prevBodyBg, prevBodyBgPriority);
      else body.style.removeProperty('background');
      if (prevBodyBgColor) {
        body.style.setProperty('background-color', prevBodyBgColor, prevBodyBgColorPriority);
      } else {
        body.style.removeProperty('background-color');
      }
      body.style.overflow = prevOverflow;
    };
  }, []);

  // 2. 应用本地/跟随系统主题并保持透明背景
  useEffect(() => {
    applyDocumentTheme(themeMode, palette);
  }, [themeMode, palette, systemPrefersDark]);

  useEffect(() => {
    if (typeof window === 'undefined' || !window.matchMedia) return;
    const mql = window.matchMedia('(prefers-color-scheme: dark)');
    const onChange = (e: MediaQueryListEvent) => {
      setSystemPrefersDark(e.matches);
      const st = useThemeStore.getState();
      applyDocumentTheme(st.themeMode, st.palette);
    };
    mql.addEventListener('change', onChange);
    return () => mql.removeEventListener('change', onChange);
  }, []);

  // 3. 可见性与焦点同步（按节流窗口合并唤醒/聚焦脉冲）
  useEffect(() => {
    const triggerSync = () => {
      if (typeof document !== 'undefined' && document.visibilityState === 'hidden') {
        return;
      }
      const now = Date.now();
      if (now - lastVisibilitySyncAtRef.current < throttleMs) {
        return;
      }
      lastVisibilitySyncAtRef.current = now;
      onSyncRef.current();
    };

    const onVisibilityChange = () => {
      if (document.visibilityState === 'visible') {
        triggerSync();
      } else {
        lastVisibilitySyncAtRef.current = 0;
      }
    };

    const onBlur = () => {
      lastVisibilitySyncAtRef.current = 0;
    };

    document.addEventListener('visibilitychange', onVisibilityChange);
    window.addEventListener('focus', triggerSync);
    window.addEventListener('blur', onBlur);
    return () => {
      document.removeEventListener('visibilitychange', onVisibilityChange);
      window.removeEventListener('focus', triggerSync);
      window.removeEventListener('blur', onBlur);
      lastVisibilitySyncAtRef.current = 0;
    };
  }, [throttleMs]);

  return {
    themeMode,
    palette,
    language,
    isDark,
    mountedRef,
  };
}
