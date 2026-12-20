import { createContext, createElement, useContext, useSyncExternalStore, type ReactNode } from 'react';
import { useThemeStore } from '../stores/useThemeStore';
import { applyTheme, isDarkMode, systemThemeMedia } from '../theme/applyTheme';

const DarkTheme = createContext<boolean | null>(null);

function watchSystemTheme(notify: () => void) {
  const media = systemThemeMedia();
  const onChange = () => {
    const state = useThemeStore.getState();
    if (state.themeMode === 'system') {
      if (state.themeProfile.source !== 'builtin' && state.themeProfile.pack_id) {
        void state.refreshActiveExternalTheme(media?.matches ? 'dark' : 'light');
      } else {
        applyTheme(state.themeMode, state.palette, null);
      }
    }
    notify();
  };
  media?.addEventListener?.('change', onChange);
  return () => media?.removeEventListener?.('change', onChange);
}

const fixedTheme = () => () => {};

/** 每个 WebView 在入口处统一跟随系统配色与激活外部主题的真实明暗态。 */
export function WindowTheme({ children }: { children: ReactNode }) {
  const mode = useThemeStore((s) => s.themeMode);
  const externalVariantMode = useThemeStore((s) =>
    s.activeExternalTheme?.found ? s.activeExternalTheme.variant.mode : null,
  );
  const read = () => {
    if (externalVariantMode === 'light') return false;
    if (externalVariantMode === 'dark') return true;
    return isDarkMode(mode);
  };
  const dark = useSyncExternalStore(mode === 'system' ? watchSystemTheme : fixedTheme, read, read);
  return createElement(DarkTheme, { value: dark }, children);
}

export function useIsDarkTheme(): boolean {
  const ctx = useContext(DarkTheme);
  if (ctx !== null) return ctx;
  const state = useThemeStore.getInitialState();
  if (state.activeExternalTheme?.found) {
    return state.activeExternalTheme.variant.mode !== 'light';
  }
  return isDarkMode(state.themeMode);
}
