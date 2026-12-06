import { useState, useEffect } from 'react';
import { useThemeStore } from '../stores/useThemeStore';
import { applyTheme } from '../theme/applyTheme';

function readSystemDark(): boolean {
  if (typeof window === 'undefined' || !window.matchMedia) return false;
  return window.matchMedia('(prefers-color-scheme: dark)').matches;
}

/**
 * 响应式深色外观推导 hook：
 * 显式 'dark'/'light' 模式立即生效；'system' 模式下实时监听系统 `prefers-color-scheme` 切换并重刷 CSS 变量。
 */
export function useIsDarkTheme(): boolean {
  const themeMode = useThemeStore((s) => s.themeMode);
  const [systemDark, setSystemDark] = useState(readSystemDark);

  useEffect(() => {
    if (typeof window === 'undefined' || !window.matchMedia) return undefined;
    const mql = window.matchMedia('(prefers-color-scheme: dark)');
    setSystemDark(mql.matches);
    const onChange = (e: MediaQueryListEvent) => {
      setSystemDark(e.matches);
      if (useThemeStore.getState().themeMode === 'system') {
        applyTheme('system', useThemeStore.getState().palette);
      }
    };
    mql.addEventListener?.('change', onChange);
    return () => mql.removeEventListener?.('change', onChange);
  }, []);

  useEffect(() => {
    if (themeMode === 'system') {
      setSystemDark(readSystemDark());
    }
  }, [themeMode]);

  return themeMode === 'dark' || (themeMode === 'system' && systemDark);
}
