import React, { useEffect, useState, useRef } from 'react';
import { createPortal } from 'react-dom';
import { useModalPresenceStore } from '../stores/useModalPresenceStore';

export interface StudioModalBackdropProps {
  /** 弹窗是否可见（由外部控制受控状态，默认为 true） */
  open?: boolean;
  /** 关闭回调 */
  onDismiss?: () => void;
  /** 是否禁止点击遮罩空白处关闭 */
  disableBackdropClose?: boolean;
  /** 是否禁止 Esc 键关闭 */
  disableEscapeKey?: boolean;
  /** 自定义遮罩容器类名 */
  className?: string;
  /** 自定义遮罩层级，默认 9990 */
  zIndex?: number;
  /** 自定义内联样式 */
  style?: React.CSSProperties;
  children: React.ReactNode;
}

/**
 * Antigravity Studio 全局基础毛玻璃遮罩基类 (StudioModalBackdrop)
 *
 * 核心契约与视觉保障：
 * 1. 绝对全屏视口：通过专属 #studio-dialog-root 挂载脱离任何页面包含块，100% 覆盖包括侧边栏在内的桌面窗口；
 * 2. 硬件加速毛玻璃：补齐 WebKit 双前缀 `-webkit-backdrop-filter: blur(16px) saturate(180%)`，彻底解决 macOS WKWebView 滤镜失效；
 * 3. 动态暗角流光：自适应深色/浅色模式，叠加柔和径向环境光；
 * 4. 健壮交互：Esc 键平滑退出，点击遮罩防误触（严格校验 e.target === e.currentTarget）；
 * 5. 统一动效：180ms 物理淡入淡出过渡。
 */
export const StudioModalBackdrop: React.FC<StudioModalBackdropProps> = ({
  open = true,
  onDismiss,
  disableBackdropClose = false,
  disableEscapeKey = false,
  className = '',
  zIndex = 9990,
  style,
  children,
}) => {
  const [visible, setVisible] = useState(false);
  const containerRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!open) {
      setVisible(false);
      return;
    }
    const presence = useModalPresenceStore.getState();
    presence.enter();
    const timer = requestAnimationFrame(() => setVisible(true));
    return () => {
      cancelAnimationFrame(timer);
      useModalPresenceStore.getState().leave();
    };
  }, [open]);

  useEffect(() => {
    if (!open || disableEscapeKey || !onDismiss) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        onDismiss();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [open, disableEscapeKey, onDismiss]);

  if (!open) return null;

  // 优先挂载至专属顶层 #studio-dialog-root，兜底至 document.body
  const mountTarget =
    (typeof document !== 'undefined' &&
      (document.getElementById('studio-dialog-root') || document.body)) ||
    null;

  if (!mountTarget) return null;

  return createPortal(
    <div
      ref={containerRef}
      className={`fixed inset-0 flex items-center justify-center p-4 select-none ${className}`}
      style={{
        zIndex,
        width: '100vw',
        height: '100vh',
        backgroundColor: visible ? 'var(--studio-modal-scrim)' : 'rgba(0, 0, 0, 0)',
        backgroundImage: visible ? 'var(--studio-modal-scrim-glow)' : 'none',
        WebkitBackdropFilter: visible ? 'blur(16px) saturate(180%)' : 'none',
        backdropFilter: visible ? 'blur(16px) saturate(180%)' : 'none',
        opacity: visible ? 1 : 0,
        transition:
          'opacity 180ms cubic-bezier(0.2, 0, 0, 1), background-color 180ms cubic-bezier(0.2, 0, 0, 1), -webkit-backdrop-filter 180ms cubic-bezier(0.2, 0, 0, 1), backdrop-filter 180ms cubic-bezier(0.2, 0, 0, 1)',
        ...style,
      }}
      onMouseDown={(e) => {
        if (!disableBackdropClose && onDismiss && e.target === e.currentTarget) {
          onDismiss();
        }
      }}
    >
      {children}
    </div>,
    mountTarget
  );
};
