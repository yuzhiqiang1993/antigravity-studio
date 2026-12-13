import { Component, type ErrorInfo, type ReactNode } from 'react';
import { AlertTriangle, RefreshCw } from 'lucide-react';
import type { I18nDictionary } from '../../i18n/types';

interface ErrorBoundaryProps {
  children: ReactNode;
  fallbackTitle?: string;
  // 入口模块也使用此边界，未加载业务词典时仍能独立显示错误和重试。
  labels?: Pick<I18nDictionary, 'renderErrorDetail' | 'retryLoading'>;
  onReset?: () => void;
}

interface ErrorBoundaryState {
  hasError: boolean;
  error: Error | null;
}

/**
 * 全局 / 局部 React 错误边界 (ErrorBoundary)
 * 捕获子组件渲染异常，杜绝整屏白屏（White Screen of Death），并提供即时错误诊断与重试恢复能力。
 */
export class ErrorBoundary extends Component<ErrorBoundaryProps, ErrorBoundaryState> {
  constructor(props: ErrorBoundaryProps) {
    super(props);
    this.state = {
      hasError: false,
      error: null,
    };
  }

  static getDerivedStateFromError(error: Error): Partial<ErrorBoundaryState> {
    return { hasError: true, error };
  }

  componentDidCatch(error: Error, errorInfo: ErrorInfo) {
    console.error('[ErrorBoundary] Caught render exception:', error, errorInfo);
  }

  handleReset = () => {
    this.setState({ hasError: false, error: null });
    this.props.onReset?.();
  };

  render() {
    if (this.state.hasError) {
      const isEn = typeof navigator !== 'undefined' && !navigator.language.toLowerCase().startsWith('zh');
      const title = this.props.fallbackTitle || (isEn ? 'Render Error' : '界面渲染异常');
      return (
        <div className="flex flex-col items-center justify-center p-8 m-4 rounded-2xl border border-[var(--studio-badge-error-border)] bg-[var(--studio-badge-error-bg)] text-[var(--studio-text-primary)] select-none shadow-sm">
          <div className="flex items-center gap-2.5 text-[var(--studio-text-error)] font-bold text-base mb-2">
            <AlertTriangle size={20} />
            <span>{title}</span>
          </div>

          <p className="text-xs text-[var(--studio-text-secondary)] mb-4 text-center max-w-md">
            {this.state.error?.message || this.props.labels?.renderErrorDetail || (isEn ? 'An uncaught error occurred while rendering this view.' : '组件渲染过程中发生未捕获的错误。')}
          </p>

          {this.state.error?.stack && (
            <pre className="w-full max-w-xl p-3 mb-4 rounded-lg bg-black/5 dark:bg-black/40 text-[10px] font-mono text-[var(--studio-text-secondary)] overflow-x-auto max-h-36 border border-[var(--md-sys-color-outline-variant)]/60">
              {this.state.error.stack}
            </pre>
          )}

          <button
            type="button"
            onClick={this.handleReset}
            className="inline-flex items-center gap-1.5 px-4 py-1.5 rounded-lg bg-[var(--md-sys-color-primary)] hover:brightness-95 text-[var(--md-sys-color-on-primary)] text-xs font-bold transition-all shadow-xs cursor-pointer active:scale-95"
          >
            <RefreshCw size={13} />
            <span>{this.props.labels?.retryLoading || (isEn ? 'Retry' : '重试加载')}</span>
          </button>
        </div>
      );
    }

    return this.props.children;
  }
}
