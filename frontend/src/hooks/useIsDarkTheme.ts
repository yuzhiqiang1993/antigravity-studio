import { createContext, createElement, useContext, useSyncExternalStore, type ReactNode } from 'react';
import { useThemeStore } from '../stores/useThemeStore';
import { applyTheme, isDarkMode, systemThemeMedia } from '../theme/applyTheme';

const DarkTheme = createContext<boolean | null>(null);

function watchSystemTheme(notify: () => void) {
  const media = systemThemeMedia();
  const onChange = () => {
    const { themeMode, palette } = useThemeStore.getState();
    if (themeMode === 'system') applyTheme(themeMode, palette);
    notify();
  };
  media?.addEventListener?.('change', onChange);
  return () => media?.removeEventListener?.('change', onChange);
}

const fixedTheme = () => () => {};

/** 每个 WebView 在入口处统一跟随系统配色，避免每个账号徽章重复监听和写入整套 CSS 变量。 */
export function WindowTheme({ children }: { children: ReactNode }) {
  const mode = useThemeStore((s) => s.themeMode);
  const read = () => isDarkMode(mode);
  const dark = useSyncExternalStore(mode === 'system' ? watchSystemTheme : fixedTheme, read, read);
  return createElement(DarkTheme, { value: dark }, children);
}

export function useIsDarkTheme(): boolean {
  // 独立渲染的组件没有窗口入口，沿用与其他 Zustand selector 一致的初始快照。
  return useContext(DarkTheme) ?? isDarkMode(useThemeStore.getInitialState().themeMode);
}
