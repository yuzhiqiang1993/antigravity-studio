import React from 'react';
import { AlertCircle, Copy, Check, RefreshCw } from 'lucide-react';
import { useCopyFeedback } from '../../../hooks/useCopyFeedback';
import { useTranslation } from '../../../i18n';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { fillTemplate } from '../../../domain/model/providerUtils';
import type { ToolTestMode } from '../../../domain/model/types';
import { formatDuration } from '../../../utils/format';

export interface ModelTestFailureDetailDialogProps {
  modelName: string;
  errorMessage: string;
  statusCode?: number;
  latencyMs?: number;
  toolTestMode?: ToolTestMode;
  onDismiss: () => void;
  onRetryTest?: () => void;
}

export const ModelTestFailureDetailDialog: React.FC<ModelTestFailureDetailDialogProps> = ({
  modelName,
  errorMessage,
  statusCode,
  latencyMs,
  toolTestMode,
  onDismiss,
  onRetryTest,
}) => {
  const { s } = useTranslation();
  const { copiedKey, triggerCopy } = useCopyFeedback<'err'>(2000);
  const copied = copiedKey === 'err';
  const toolFailureTitle = toolTestMode === 'streaming'
    ? s.modelsStreamingToolTestFailureDetails : s.modelsToolTestFailureDetails;

  const handleCopy = () => {
    void triggerCopy('err', errorMessage);
  };

  return (
    <StudioDialogScaffold
      title={toolTestMode ? toolFailureTitle : '模型测试失败详情'}
      subtitle={modelName}
      icon={<AlertCircle size={18} className="text-[var(--studio-badge-error-dot)]" />}
      maxWidth={520}
      onDismiss={onDismiss}
      actions={
        <div className="flex items-center justify-end gap-2.5">
          <button
            type="button"
            onClick={onDismiss}
            className="px-4 py-1.5 rounded-xl border border-[var(--md-sys-color-outline-variant,#CBD5E1)] hover:bg-black/5 dark:hover:bg-white/10 text-xs font-semibold text-[var(--studio-text-secondary,#334155)] cursor-pointer transition-colors"
          >
            {s.commonClose || '关闭'}
          </button>
          {onRetryTest && (
            <button
              type="button"
              onClick={() => {
                onDismiss();
                onRetryTest();
              }}
              className="px-4 py-1.5 rounded-xl bg-[var(--md-sys-color-primary)] hover:brightness-95 text-[var(--md-sys-color-on-primary)] text-xs font-bold flex items-center gap-1.5 cursor-pointer shadow-xs transition-colors"
            >
              <RefreshCw size={12} />
              <span>{s.commonRetry || '重试'}</span>
            </button>
          )}
        </div>
      }
    >
      <div className="space-y-4 pt-1">
        {/* Status Indicators */}
        <div className="flex items-center gap-3 text-xs flex-wrap">
          {statusCode !== undefined && statusCode > 0 && (
            <span className="px-2 py-0.5 rounded-md font-mono font-bold border studio-badge-error">
              HTTP {statusCode}
            </span>
          )}
          {latencyMs !== undefined && latencyMs > 0 && (
            <span className="px-2 py-0.5 rounded-md border studio-badge-neutral font-mono text-[11px]">
              {fillTemplate(s.modelsTestLatencySingleTooltip, { latency: formatDuration(latencyMs) })}
            </span>
          )}
          {!toolTestMode && (
            <span className="text-[11px] text-[var(--studio-text-muted,#4B5B70)]">
              {statusCode === 401
                ? '鉴权失败：请检查 API Key 或服务账号凭据是否有效'
                : statusCode === 403
                  ? '权限不足：当前凭据未获授权访问该模型或项目'
                  : statusCode === 429
                    ? '上游限流：配额已耗尽或请求过于频繁'
                    : statusCode === 404
                      ? '端点未找到：请检查模型名称或 Base URL'
                      : statusCode === 0
                        ? '网络连接失败或请求超时'
                        : '网络通信或服务商内部错误'}
            </span>
          )}
        </div>

        {/* Error Code Box */}
        <div className="relative">
          <pre className="p-3.5 rounded-xl bg-slate-950 border border-slate-800 text-rose-200 font-mono text-xs max-h-56 overflow-y-auto whitespace-pre-wrap break-all select-text">
            {errorMessage || '未知异常或网络超时'}
          </pre>
          <button
            type="button"
            onClick={handleCopy}
            className="absolute top-2 right-2 px-2.5 py-1 rounded-md bg-slate-800 hover:bg-slate-700 text-slate-100 text-[11px] font-medium flex items-center gap-1 cursor-pointer transition-colors"
          >
            {copied ? <Check size={12} className="text-[#A7F3D0]" /> : <Copy size={12} />}
            <span>{copied ? s.commonCopied : s.activityDetailCopyError}</span>
          </button>
        </div>
      </div>
    </StudioDialogScaffold>
  );
};
