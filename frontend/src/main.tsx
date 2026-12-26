import React from 'react'
import ReactDOM from 'react-dom/client'
import { isMyGo, runtime } from 'mygo-runtime'
import { WindowTheme } from './hooks/useIsDarkTheme'
import { ErrorBoundary } from './components/layout/ErrorBoundary'
import { enforceTransparentViewport } from './tray/transparentViewport'
import { entryCopy } from './i18n/entry'
import { useThemeStore } from './stores/useThemeStore'
import './index.css'

const trayMode =
  typeof window !== 'undefined'
    ? new URLSearchParams(window.location.search).get('tray')
    : null;
const isTrayPopover = trayMode === '1';
const isTrayContextMenu = trayMode === 'menu';

if (isTrayPopover || isTrayContextMenu) {
  enforceTransparentViewport();
}

document.documentElement.lang = useThemeStore.getState().language;
const root = ReactDOM.createRoot(document.getElementById('root') as HTMLElement);
const isTrayWindow = isTrayPopover || isTrayContextMenu;

// Windows 主窗的三个标题栏按钮各占 46 DIP。只在 MyGo 尚未注入宽度时兜底，尊重全屏的 0px。
if (!isTrayWindow && isMyGo() && runtime().platform === 'win32') {
  document.documentElement.style.setProperty('--studio-caption-fallback', '138px');
}

function reloadCurrentView() {
  if (typeof window !== 'undefined') {
    window.location.reload();
  }
}

type EntryTitle = 'entryTrayFailed' | 'entryTrayMenuFailed' | 'entryAppFailed';

function renderEntryLoadFallback(key: EntryTitle, error: unknown) {
  const labels = entryCopy(useThemeStore.getState().language);
  const title = labels[key];
  const detail = error instanceof Error && error.message ? error.message : labels.entryModuleLoadFailed;
  console.error(`[Main] Failed to mount entry (${title}):`, error);
  root.render(
    <div
      className={
        isTrayWindow
          ? 'flex flex-col items-center justify-center p-4 rounded-2xl border border-[var(--studio-badge-error-border)] bg-[var(--md-sys-color-surface-container-high)] text-[var(--studio-text-primary)] select-none shadow-sm'
          : 'flex min-h-screen w-full items-center justify-center p-8 bg-[var(--md-sys-color-background)] text-[var(--studio-text-primary)] select-none'
      }
    >
      <div className="flex flex-col items-center text-center max-w-md gap-3 p-6 rounded-2xl border border-[var(--studio-badge-error-border)] bg-[var(--studio-badge-error-bg)]">
        <div className="text-sm font-bold text-[var(--studio-text-error)]">{title}</div>
        <p className="text-xs text-[var(--studio-text-secondary)] break-words">{detail}</p>
        <button
          type="button"
          onClick={reloadCurrentView}
          className="px-4 py-1.5 rounded-lg bg-[var(--md-sys-color-primary)] hover:brightness-95 text-[var(--md-sys-color-on-primary)] text-xs font-bold transition-all cursor-pointer active:scale-95"
        >
          {labels.entryReload}
        </button>
      </div>
    </div>,
  );
}

function mountEntry(
  loadComponent: () => Promise<React.ComponentType>,
  titleKey: EntryTitle,
) {
  void loadComponent()
    .then((EntryComponent) => {
      function Entry() {
        const language = useThemeStore((state) => state.language);
        const labels = entryCopy(language);
        React.useEffect(() => { document.documentElement.lang = language; }, [language]);
        return (
          <ErrorBoundary fallbackTitle={labels[titleKey]} labels={labels} onReset={reloadCurrentView}>
            <WindowTheme><EntryComponent /></WindowTheme>
          </ErrorBoundary>
        );
      }
      root.render(
        <React.StrictMode>
          <Entry />
        </React.StrictMode>,
      );
    })
    .catch((error) => {
      renderEntryLoadFallback(titleKey, error);
    });
}

if (isTrayPopover) {
  mountEntry(
    () => import('./tray/TrayPopoverApp').then(({ TrayPopoverApp }) => TrayPopoverApp),
    'entryTrayFailed',
  );
} else if (isTrayContextMenu) {
  mountEntry(
    () => import('./tray/TrayContextMenuApp').then(({ TrayContextMenuApp }) => TrayContextMenuApp),
    'entryTrayMenuFailed',
  );
} else {
  mountEntry(
    () => import('./App').then(({ default: App }) => App),
    'entryAppFailed',
  );
}
