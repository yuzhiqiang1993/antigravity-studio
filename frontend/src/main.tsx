import React from 'react'
import ReactDOM from 'react-dom/client'
import { isMyGo, runtime } from 'mygo-runtime'
import { WindowTheme } from './hooks/useIsDarkTheme'
import { ErrorBoundary } from './components/layout/ErrorBoundary'
import { enforceTransparentViewport } from './tray/transparentViewport'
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

const isEnFallback =
  typeof navigator !== 'undefined' && !navigator.language.toLowerCase().startsWith('zh');

function renderEntryLoadFallback(title: string, error: unknown) {
  const detail = error instanceof Error && error.message
    ? error.message
    : isEnFallback
      ? 'Failed to load frontend module. Click below to reload.'
      : '前端模块加载失败，请点击下方按钮重新加载。';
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
          {isEnFallback ? 'Reload' : '重新加载'}
        </button>
      </div>
    </div>,
  );
}

function mountEntry(
  loadComponent: () => Promise<React.ComponentType>,
  fallbackTitle: string,
) {
  void loadComponent()
    .then((EntryComponent) => {
      root.render(
        <React.StrictMode>
          <ErrorBoundary fallbackTitle={fallbackTitle} onReset={reloadCurrentView}>
            <WindowTheme>
              <EntryComponent />
            </WindowTheme>
          </ErrorBoundary>
        </React.StrictMode>,
      );
    })
    .catch((error) => {
      renderEntryLoadFallback(fallbackTitle, error);
    });
}

if (isTrayPopover) {
  mountEntry(
    () => import('./tray/TrayPopoverApp').then(({ TrayPopoverApp }) => TrayPopoverApp),
    isEnFallback ? 'Tray panel failed to render' : '托盘面板渲染异常',
  );
} else if (isTrayContextMenu) {
  mountEntry(
    () => import('./tray/TrayContextMenuApp').then(({ TrayContextMenuApp }) => TrayContextMenuApp),
    isEnFallback ? 'Tray menu failed to render' : '托盘菜单渲染异常',
  );
} else {
  mountEntry(
    () => import('./App').then(({ default: App }) => App),
    isEnFallback ? 'Application failed to render' : '应用渲染异常',
  );
}
