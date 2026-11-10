import React from 'react'
import ReactDOM from 'react-dom/client'
import { ErrorBoundary } from './components/ErrorBoundary'
import './index.css'

const trayMode =
  typeof window !== 'undefined'
    ? new URLSearchParams(window.location.search).get('tray')
    : null;
const isTrayPopover = trayMode === '1';
const isTrayContextMenu = trayMode === 'menu';

if ((isTrayPopover || isTrayContextMenu) && typeof document !== 'undefined') {
  document.documentElement.style.setProperty('background', 'transparent', 'important');
  document.documentElement.style.setProperty('background-color', 'transparent', 'important');
  document.body.style.setProperty('background', 'transparent', 'important');
  document.body.style.setProperty('background-color', 'transparent', 'important');
  document.body.style.overflow = 'hidden';
}

const root = ReactDOM.createRoot(document.getElementById('root') as HTMLElement);

if (isTrayPopover) {
  void import('./tray/TrayPopoverApp').then(({ TrayPopoverApp }) => {
    root.render(
      <React.StrictMode>
        <ErrorBoundary fallbackTitle="托盘面板渲染异常">
          <TrayPopoverApp />
        </ErrorBoundary>
      </React.StrictMode>,
    );
  });
} else if (isTrayContextMenu) {
  void import('./tray/TrayContextMenuApp').then(({ TrayContextMenuApp }) => {
    root.render(
      <React.StrictMode>
        <ErrorBoundary fallbackTitle="托盘菜单渲染异常">
          <TrayContextMenuApp />
        </ErrorBoundary>
      </React.StrictMode>,
    );
  });
} else {
  void import('./App').then(({ default: App }) => {
    root.render(
      <React.StrictMode>
        <ErrorBoundary fallbackTitle="应用渲染异常">
          <App />
        </ErrorBoundary>
      </React.StrictMode>,
    )
  })
}
