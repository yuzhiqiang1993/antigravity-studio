import { useEffect, useLayoutEffect, useRef } from 'react';
import { useIsDarkTheme } from '../hooks/useIsDarkTheme';
import { useThemeStore } from '../stores/useThemeStore';
import { applyTheme } from '../theme/applyTheme';
import { enforceTransparentViewport } from './transparentViewport';

export function isTrayDocumentHidden(): boolean {
  return typeof document !== 'undefined' && document.visibilityState === 'hidden';
}

function snapshotAndEnforceTransparentViewport(): () => void {
  const html = document.documentElement;
  const body = document.body;
  const saved = {
    htmlBg: [html.style.getPropertyValue('background'), html.style.getPropertyPriority('background')] as const,
    htmlBgColor: [html.style.getPropertyValue('background-color'), html.style.getPropertyPriority('background-color')] as const,
    bodyBg: [body.style.getPropertyValue('background'), body.style.getPropertyPriority('background')] as const,
    bodyBgColor: [body.style.getPropertyValue('background-color'), body.style.getPropertyPriority('background-color')] as const,
    overflow: body.style.overflow,
  };
  enforceTransparentViewport();
  const restoreProp = (el: HTMLElement, prop: string, [val, prio]: readonly [string, string]) => {
    if (val) el.style.setProperty(prop, val, prio);
    else el.style.removeProperty(prop);
  };
  return () => {
    restoreProp(html, 'background', saved.htmlBg);
    restoreProp(html, 'background-color', saved.htmlBgColor);
    restoreProp(body, 'background', saved.bodyBg);
    restoreProp(body, 'background-color', saved.bodyBgColor);
    body.style.overflow = saved.overflow;
  };
}

interface TrayWindowLifecycleOptions {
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
  const activeExternalTheme = useThemeStore((s) => s.activeExternalTheme);
  const language = useThemeStore((s) => s.language);

  const isDark = useIsDarkTheme();

  const mountedRef = useRef<boolean>(false);
  const lastVisibilitySyncAtRef = useRef<number>(0);
  const onSyncRef = useRef(onSync);
  onSyncRef.current = onSync;

  // 强制根视口透明并保留卸载时原样式还原
  useLayoutEffect(() => {
    mountedRef.current = true;
    const restoreStyles = snapshotAndEnforceTransparentViewport();
    return () => {
      mountedRef.current = false;
      restoreStyles();
    };
  }, []);

  // 系统配色由窗口统一监听，托盘额外维持透明根视口。
  useEffect(() => {
    applyTheme(themeMode, palette, activeExternalTheme);
  }, [themeMode, palette, activeExternalTheme]);

  useEffect(enforceTransparentViewport, [themeMode, palette, activeExternalTheme, isDark]);

  // 可见性与焦点同步（按节流窗口合并唤醒/聚焦脉冲）
  useEffect(() => {
    const triggerSync = () => {
      if (isTrayDocumentHidden()) {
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

  // 阻止托盘浮窗内 Ctrl/Meta + 滚轮误缩放 WebView
  useEffect(() => {
    if (typeof window === 'undefined') return;
    const onWheel = (e: WheelEvent) => {
      if (e.ctrlKey || e.metaKey) {
        e.preventDefault();
      }
    };
    window.addEventListener('wheel', onWheel, { passive: false });
    return () => {
      window.removeEventListener('wheel', onWheel);
    };
  }, []);

  return {
    language,
    isDark,
    mountedRef,
  };
}
