import React, { useCallback, useState } from 'react';
import { isMyGo } from 'mygo-runtime';
import { useConfigStore } from '../../stores/useConfigStore';
import type { GuideDestination } from './useWelcomeGuide';
import { WelcomeGuideDialog } from './WelcomeGuideDialog';

interface WelcomeGuideHostProps {
  onNavigate: (tab: GuideDestination) => void;
  manualOpen: boolean;
  onCloseManual: () => void;
}

/**
 * 首次安装欢迎引导弹窗与手动「AI 助手与指南」弹窗统一宿主。
 *
 * - 全新安装时 `config.has_completed_onboarding === false` 自动弹出；
 * - 关闭后静默将 `has_completed_onboarding` 持久化为 `true`，不再重复打扰；
 * - 任意时刻点击侧边栏「AI 助手与指南」均可手动重新打开并管理本地 AI 控制。
 */
export const WelcomeGuideHost: React.FC<WelcomeGuideHostProps> = ({
  manualOpen,
  onNavigate,
  onCloseManual,
}) => {
  const config = useConfigStore((st) => st.config);
  const [dismissedFirstRun, setDismissedFirstRun] = useState(false);

  const autoOpen = Boolean(
    isMyGo() &&
      config &&
      config.has_completed_onboarding === false &&
      !dismissedFirstRun,
  );
  const visible = manualOpen || autoOpen;

  const handleDismiss = useCallback(() => {
    if (manualOpen) {
      onCloseManual();
    }
    if (autoOpen) {
      setDismissedFirstRun(true);
      void useConfigStore
        .getState()
        .patchAndSave({ has_completed_onboarding: true })
        .catch((err) => {
          console.warn('[WelcomeGuide] persist onboarding completion failed:', err);
        });
    }
  }, [autoOpen, manualOpen, onCloseManual]);

  if (!visible) return null;

  return <WelcomeGuideDialog onDismiss={handleDismiss} onNavigate={(tab) => { handleDismiss(); onNavigate(tab); }} />;
};
