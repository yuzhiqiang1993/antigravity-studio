import React from 'react';
import {
  Activity,
  AlertTriangle,
  CheckCircle2,
  Copy,
  Info,
  Loader2,
  MinusCircle,
  ScanLine,
  Sparkles,
  XCircle,
} from 'lucide-react';
import type { NetworkCheck, NetworkDiagnosis } from '../../../types/ipc';
import { useTranslation, type I18nDictionary } from '../../../i18n';
import { copyTextToClipboard } from '../../../utils/clipboard';
import { SettingsCard } from '../../../components/ui/SettingRow';
import { useNetworkStatusStore } from '../../../stores/useNetworkStatusStore';
import { useNodeCheckStore } from '../../../stores/useNodeCheckStore';
import {
  DIAGNOSIS_CHECK_LABEL_KEY,
  diagnosisToneOf,
  formatNetworkLatency,
  isDirectBypassedByProxy,
  resolveDiagnosisConclusion,
  type DiagnosisTone,
} from '../../../domain/network/diagnosisPresentation';

/**
 * 网络一键体检。
 *
 * 与侧栏常驻网络面板共享 useNetworkStatusStore：
 * - 显式静态词条映射，避免结论横幅缺文案；
 * - 代理环境下实测出站代理连通性，直连受限但代理已通时给绿灯并标明「已由代理接管」；
 * - 分层探测明细直接以紧凑网格展示，故障态提供一键打开「本机线路体检」闭环入口。
 */

const TONE_STYLE: Record<DiagnosisTone, { fg: string; bg: string; onBg: string; border: string }> = {
  success: {
    fg: 'var(--studio-status-success)',
    bg: 'var(--studio-status-success-container)',
    onBg: 'var(--studio-status-on-success-container)',
    border: 'color-mix(in srgb, var(--studio-status-success) 26%, transparent)',
  },
  warning: {
    fg: 'var(--studio-status-warning)',
    bg: 'var(--studio-status-warning-container)',
    onBg: 'var(--studio-status-on-warning-container)',
    border: 'color-mix(in srgb, var(--studio-status-warning) 30%, transparent)',
  },
  error: {
    fg: 'var(--studio-status-error)',
    bg: 'var(--studio-status-error-container)',
    onBg: 'var(--studio-status-on-error-container)',
    border: 'color-mix(in srgb, var(--studio-status-error) 28%, transparent)',
  },
};

const TONE_ICON = {
  success: CheckCircle2,
  warning: AlertTriangle,
  error: XCircle,
} as const;

function formatCheckTime(timestampMs: number): string {
  if (!timestampMs) return '';
  return new Date(timestampMs).toLocaleTimeString([], {
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  });
}

export const NetworkDiagnosisCard: React.FC = () => {
  const { s: str } = useTranslation();
  const running = useNetworkStatusStore((st) => st.isDiagnosing);
  const result = useNetworkStatusStore((st) => st.diagnosis);
  const aiAdvice = useNetworkStatusStore((st) => st.diagnosisAiAdvice);
  const error = useNetworkStatusStore((st) => st.diagnosisError);

  const run = () => {
    void useNetworkStatusStore.getState().runDiagnosis({
      errorTitlePrefix: str.settingsNetworkDiagTitle,
    });
  };

  return (
    <SettingsCard
      title={str.settingsNetworkDiagTitle}
      icon={<Activity size={18} />}
      trailing={
        <button
          type="button"
          onClick={run}
          disabled={running}
          className="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold transition-colors cursor-pointer disabled:opacity-60"
          style={{
            backgroundColor: 'var(--md-sys-color-primary)',
            color: 'var(--md-sys-color-on-primary)',
          }}
        >
          {running ? <Loader2 size={12} className="animate-spin" /> : <Activity size={12} />}
          <span>
            {running
              ? str.settingsNetworkDiagRunning
              : result
                ? str.settingsNetworkDiagRerun
                : str.settingsNetworkDiagRun}
          </span>
        </button>
      }
    >
      <p className="text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
        {str.settingsNetworkDiagSubtitle}
      </p>

      {running && (
        <div className="mt-3 flex items-center gap-2 rounded-xl bg-[var(--md-sys-color-surface-container)] px-3.5 py-2.5 text-xs text-[var(--studio-text-secondary)]">
          <Loader2 size={14} className="shrink-0 animate-spin text-[var(--studio-text-accent)]" />
          <span>{str.sidebarNetworkDiagRunning}</span>
        </div>
      )}

      {error && (
        <p className="mt-2.5 text-xs text-[var(--md-sys-color-error)] break-words">
          {str.settingsNetworkDiagFailed}：{error}
        </p>
      )}

      {result && (
        <div className={`mt-3 flex flex-col gap-3 transition-opacity ${running ? 'opacity-60' : ''}`}>
          <DiagnosisConclusion str={str} result={result} aiAdvice={aiAdvice} />
          <DiagnosisChecksGrid result={result} str={str} />
        </div>
      )}
    </SettingsCard>
  );
};

function DiagnosisCommand({ command, str, color }: {
  command: string;
  str: I18nDictionary;
  color: string;
}) {
  return (
    <div className="mt-2.5 flex items-center gap-2">
      <code
        className="min-w-0 flex-1 truncate rounded-lg px-2.5 py-1.5 font-mono text-[11px]"
        style={{ backgroundColor: 'color-mix(in srgb, currentColor 9%, transparent)' }}
      >
        {command}
      </code>
      <button
        type="button"
        onClick={() => void copyTextToClipboard(command, str.settingsNetworkDiagCopied)}
        title={str.settingsNetworkDiagCopyCommand}
        className="inline-flex shrink-0 items-center gap-1 rounded-lg px-2 py-1.5 text-[11px] font-semibold cursor-pointer transition-opacity hover:opacity-75"
        style={{ backgroundColor: 'color-mix(in srgb, currentColor 9%, transparent)', color }}
      >
        <Copy size={11} />
        {str.settingsNetworkDiagCopyCommand}
      </button>
    </div>
  );
}

function DiagnosisConclusion({
  str,
  result,
  aiAdvice,
}: {
  str: I18nDictionary;
  result: NetworkDiagnosis;
  aiAdvice: string;
}) {
  const conclusion = resolveDiagnosisConclusion(result, str);
  const style = TONE_STYLE[conclusion.tone];
  const StatusIcon = TONE_ICON[conclusion.tone];
  const checkedAt = formatCheckTime(result.checked_at);

  return (
    <div
      className="rounded-xl border px-3.5 py-3"
      style={{ backgroundColor: style.bg, color: style.onBg, borderColor: style.border }}
    >
      <div className="flex items-start gap-2.5">
        <span
          className="mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-lg"
          style={{ backgroundColor: 'color-mix(in srgb, currentColor 10%, transparent)', color: style.fg }}
        >
          <StatusIcon size={14} />
        </span>

        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <p className="text-[13px] font-semibold leading-snug">{conclusion.title}</p>
            <div className="flex shrink-0 items-center gap-2">
              <span
                className="rounded-full px-2 py-0.5 text-[10.5px] font-semibold leading-none"
                style={{ backgroundColor: 'color-mix(in srgb, currentColor 10%, transparent)', color: style.fg }}
              >
                {conclusion.statusLabel}
              </span>
              {checkedAt && (
                <span className="font-mono text-[10.5px] tabular-nums opacity-65">{checkedAt}</span>
              )}
            </div>
          </div>

          {conclusion.evidence && (
            <p className="mt-1.5 text-[11.5px] leading-relaxed opacity-85">{conclusion.evidence}</p>
          )}
          {conclusion.advice && (
            <p className="mt-1 text-[11.5px] leading-relaxed font-medium">{conclusion.advice}</p>
          )}

          {aiAdvice && (
            <p
              className="mt-2 flex items-start gap-1.5 border-t pt-2 text-[11.5px] leading-relaxed opacity-90"
              style={{ borderColor: 'color-mix(in srgb, currentColor 14%, transparent)' }}
            >
              <Sparkles size={12} className="mt-0.5 shrink-0" />
              <span>{aiAdvice}</span>
            </p>
          )}

          {conclusion.command && (
            <DiagnosisCommand command={conclusion.command} str={str} color={style.fg} />
          )}

          {conclusion.suggestNodeCheck && (
            <div className="mt-2.5 flex items-center">
              <button
                type="button"
                onClick={() => useNodeCheckStore.getState().openDialog()}
                className="inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1 text-[11.5px] font-semibold cursor-pointer transition-opacity hover:opacity-80"
                style={{
                  borderColor: style.border,
                  backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface) 82%, transparent)',
                  color: style.fg,
                }}
              >
                <ScanLine size={12} />
                <span>{str.settingsNetworkDiagOpenNodeCheck}</span>
              </button>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

function DiagnosisChecksGrid({ result, str }: { result: NetworkDiagnosis; str: I18nDictionary }) {
  const checks = result.checks ?? [];
  if (checks.length === 0) return null;

  return (
    <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
      {checks.map((check) => (
        <DiagnosisCheckTile key={check.id} result={result} check={check} str={str} />
      ))}
    </div>
  );
}

function DiagnosisCheckTile({
  result,
  check,
  str,
}: {
  result: NetworkDiagnosis;
  check: NetworkCheck;
  str: I18nDictionary;
}) {
  const labelKey = DIAGNOSIS_CHECK_LABEL_KEY[check.id];
  const label = (labelKey && str[labelKey]) || check.id;
  const bypassed = isDirectBypassedByProxy(result, check);
  const skipped = check.status === 'skip';
  const tone = diagnosisToneOf(check.status);
  const toneStyle = TONE_STYLE[tone];

  const icon = bypassed ? (
    <Info size={13} className="shrink-0 text-[var(--studio-text-secondary)]" />
  ) : skipped ? (
    <MinusCircle size={13} className="shrink-0 text-[var(--md-sys-color-outline)]" />
  ) : check.status === 'ok' ? (
    <CheckCircle2 size={13} className="shrink-0" style={{ color: toneStyle.fg }} />
  ) : check.status === 'warn' ? (
    <AlertTriangle size={13} className="shrink-0" style={{ color: toneStyle.fg }} />
  ) : (
    <XCircle size={13} className="shrink-0" style={{ color: toneStyle.fg }} />
  );

  const rightText = bypassed
    ? str.settingsNetworkDiagStatusBypassedByProxy
    : skipped
      ? str.settingsNetworkDiagStatusSkip
      : check.latency_ms > 0
        ? formatNetworkLatency(check.latency_ms)
        : check.status === 'ok'
          ? str.settingsNetworkDiagStatusOK
          : str.settingsNetworkDiagStatusFail;

  const showDetail = !bypassed && check.status !== 'ok' && Boolean(check.detail);

  return (
    <div
      title={check.detail || undefined}
      className="flex flex-col gap-1 rounded-xl border px-3 py-2"
      style={{
        backgroundColor: 'var(--md-sys-color-surface-container-low)',
        borderColor:
          !bypassed && !skipped && check.status !== 'ok'
            ? toneStyle.border
            : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
      }}
    >
      <div className="flex items-center justify-between gap-2">
        <span className="flex min-w-0 items-center gap-1.5 text-[11.5px] font-medium text-[var(--studio-text-primary)]">
          {icon}
          <span className="truncate">{label}</span>
        </span>
        <span
          className="shrink-0 font-mono text-[11px] tabular-nums"
          style={{
            color:
              bypassed || skipped || check.status === 'ok'
                ? 'var(--studio-text-secondary)'
                : toneStyle.fg,
          }}
        >
          {rightText}
        </span>
      </div>
      {showDetail && (
        <p className="truncate pl-5 text-[10.5px] text-[var(--studio-text-muted)]">
          {check.detail}
        </p>
      )}
    </div>
  );
}
