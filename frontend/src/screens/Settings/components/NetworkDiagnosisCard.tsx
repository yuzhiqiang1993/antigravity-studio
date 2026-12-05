import React, { useRef, useState } from 'react';
import {
  Activity,
  AlertTriangle,
  CheckCircle2,
  ChevronDown,
  Copy,
  Loader2,
  Sparkles,
  XCircle,
} from 'lucide-react';
import { StudioApi } from '../../../ipc/bindings';
import type { NetworkCheck, NetworkDiagnosis } from '../../../types/ipc';
import { useTranslation, type I18nDictionary, type I18nKey } from '../../../i18n';
import { readErrorMessage } from '../../../utils/errorMessage';
import { notify } from '../../../stores/useNotificationStore';
import { SettingsCard } from '../../../components/ui/SettingRow';

/**
 * 网络一键体检。
 *
 * 判定在后端完成，前端只负责按 issue 本地化结论与建议；
 * AI 润色是可选增强，任何失败都回退到规则文案。
 */

/** 各环节的本地化标题，与后端探测 ID 一一对应。 */
const CHECK_LABEL_KEY: Partial<Record<string, I18nKey>> = {
  system_dns: 'settingsNetworkDiagCheckSystemDNS',
  direct_dns: 'settingsNetworkDiagCheckDirectDNS',
  direct_tls: 'settingsNetworkDiagCheckDirectTLS',
  gateway: 'settingsNetworkDiagCheckGateway',
};

/** 命中规则 → 文案键前缀，避免在组件里堆条件分支。 */
const ISSUE_KEY: Partial<Record<string, `settingsNetworkDiagIssue${string}`>> = {
  system_dns_intercepted: 'settingsNetworkDiagIssueSystemDNSIntercepted',
  dns_misconfigured: 'settingsNetworkDiagIssueDNSMisconfigured',
  needs_proxy: 'settingsNetworkDiagIssueNeedsProxy',
  no_outbound: 'settingsNetworkDiagIssueNoOutbound',
  gateway_down: 'settingsNetworkDiagIssueGatewayDown',
};

/** 只有确定能改善当前故障的命令才给出来；不自动执行。 */
const ISSUE_COMMAND: Record<string, string> = {
  system_dns_intercepted: 'sudo killall -HUP mDNSResponder',
};

type Tone = 'success' | 'warning' | 'error';

const TONE_BY_STATUS: Record<string, Tone> = {
  ok: 'success',
  warn: 'warning',
  fail: 'error',
};

const TONE_STYLE: Record<Tone, { fg: string; bg: string; onBg: string }> = {
  success: {
    fg: 'var(--studio-status-success)',
    bg: 'var(--studio-status-success-container)',
    onBg: 'var(--studio-status-on-success-container)',
  },
  warning: {
    fg: 'var(--studio-status-warning)',
    bg: 'var(--studio-status-warning-container)',
    onBg: 'var(--studio-status-on-warning-container)',
  },
  error: {
    fg: 'var(--studio-status-error)',
    bg: 'var(--studio-status-error-container)',
    onBg: 'var(--studio-status-on-error-container)',
  },
};

const TONE_ICON = {
  success: CheckCircle2,
  warning: AlertTriangle,
  error: XCircle,
} as const;

/** 把毫秒压成便于扫读的形态：超过 1 秒改用秒。 */
function formatLatency(ms: number): string {
  if (ms <= 0) return '—';
  return ms >= 1000 ? `${(ms / 1000).toFixed(2)}s` : `${ms}ms`;
}

function toneOf(status: string): Tone {
  return TONE_BY_STATUS[status] || 'success';
}

export const NetworkDiagnosisCard: React.FC = () => {
  const { s: str } = useTranslation();
  const [running, setRunning] = useState(false);
  const [result, setResult] = useState<NetworkDiagnosis | null>(null);
  const [aiAdvice, setAiAdvice] = useState('');
  const [expanded, setExpanded] = useState(false);
  const [error, setError] = useState<string | null>(null);
  // AI 建议可能比下一次体检更晚返回，用它丢弃过期结果。
  const runToken = useRef(0);

  const run = async () => {
    const token = ++runToken.current;
    setRunning(true);
    setError(null);
    setAiAdvice('');
    try {
      const diag = await StudioApi.diagnoseNetwork();
      if (token !== runToken.current) return;
      setResult(diag);
      // 结果先展示，润色异步补上；网络故障时这条多半会失败。
      void StudioApi.explainNetworkDiagnosis(diag).then((text) => {
        if (text && token === runToken.current) setAiAdvice(text);
      });
    } catch (e: unknown) {
      if (token !== runToken.current) return;
      const message = readErrorMessage(e) || String(e);
      setError(message);
      notify.error(`${str.settingsNetworkDiagTitle || '网络体检'}：${message}`);
    } finally {
      if (token === runToken.current) setRunning(false);
    }
  };

  return (
    <SettingsCard
      title={str.settingsNetworkDiagTitle || '网络体检'}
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
              ? str.settingsNetworkDiagRunning || '检测中…'
              : result
                ? str.settingsNetworkDiagRerun || '重新体检'
                : str.settingsNetworkDiagRun || '一键体检'}
          </span>
        </button>
      }
    >
      <p className="text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
        {str.settingsNetworkDiagSubtitle ||
          '分层检查系统解析、直连出网与本地网关，定位问题出在哪个环节。'}
      </p>

      {error && (
        <p className="mt-2 text-xs text-[var(--md-sys-color-error)] break-words">
          {str.settingsNetworkDiagFailed || '体检未能完成'}：{error}
        </p>
      )}

      {result && (
        <div className="mt-3 flex flex-col gap-3">
          {/* 结论横幅：状态色只出现在这一处，避免整页花花绿绿 */}
          <DiagnosisConclusion
            str={str}
            result={result}
            aiAdvice={aiAdvice}
          />

          {/* 检测明细：默认折叠，展开后逐项列出耗时与状态 */}
          <DiagnosisChecks
            result={result}
            str={str}
            setExpanded={setExpanded}
            expanded={expanded}
          />
        </div>
      )}
    </SettingsCard>
  );
};

function lookupIssueText(dict: I18nDictionary, key: string): string | undefined {
  return Object.prototype.hasOwnProperty.call(dict, key) ? dict[key as I18nKey] : undefined;
}

interface DiagnosisConclusionProps {
  str: I18nDictionary;
  result: NetworkDiagnosis | null;
  aiAdvice: string;
}

function DiagnosisConclusion({ str, result, aiAdvice }: DiagnosisConclusionProps) {
  const copyCommand = async (command: string) => {
    try {
      await navigator.clipboard.writeText(command);
      notify.success(str.settingsNetworkDiagCopied || '已复制');
    } catch {
      notify.error(str.settingsNetworkDiagCopyFailed || '复制失败');
    }
  };

  const issue = result?.issue || '';
  const prefix = ISSUE_KEY[issue];
  const tone = toneOf(result?.status || 'ok');
  const style = TONE_STYLE[tone];
  const StatusIcon = TONE_ICON[tone];
  const title = !result ? '' : prefix ? lookupIssueText(str, `${prefix}Title`) : str.settingsNetworkDiagOkTitle;
  const evidence = prefix ? lookupIssueText(str, `${prefix}Evidence`) : '';
  const advice = prefix ? lookupIssueText(str, `${prefix}Advice`) : str.settingsNetworkDiagOkAdvice;
  const command = ISSUE_COMMAND[issue];

  return (
    <div
      className="rounded-xl px-3.5 py-3"
      style={{ backgroundColor: style.bg, color: style.onBg }}
    >
      <div className="flex items-start gap-2">
        <StatusIcon size={15} className="mt-0.5 shrink-0" style={{ color: style.fg }} />
        <div className="min-w-0 flex-1">
          <p className="text-[13px] font-semibold leading-snug">{title}</p>
          {evidence && (
            <p className="mt-1 text-[11.5px] leading-relaxed opacity-80">{evidence}</p>
          )}
          {advice && (
            <p className="mt-1.5 text-[11.5px] leading-relaxed">{advice}</p>
          )}
          {aiAdvice && (
            <p className="mt-2 flex items-start gap-1.5 text-[11.5px] leading-relaxed opacity-90">
              <Sparkles size={12} className="mt-0.5 shrink-0" />
              <span>{aiAdvice}</span>
            </p>
          )}
          {command && (
            <div className="mt-2.5 flex items-center gap-2">
              <code
                className="min-w-0 flex-1 truncate rounded-md px-2 py-1 font-mono text-[11px]"
                style={{ backgroundColor: 'color-mix(in srgb, currentColor 8%, transparent)' }}
              >
                {command}
              </code>
              <button
                type="button"
                onClick={() => copyCommand(command)}
                title={str.settingsNetworkDiagCopyCommand || '复制命令'}
                className="inline-flex shrink-0 items-center gap-1 rounded-md px-1.5 py-1 text-[11px] font-medium cursor-pointer transition-opacity hover:opacity-70"
                style={{ color: style.fg }}
              >
                <Copy size={11} />
                {str.settingsNetworkDiagCopyCommand || '复制命令'}
              </button>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

interface DiagnosisChecksProps {
  result: NetworkDiagnosis | null;
  str: I18nDictionary;
  setExpanded: React.Dispatch<React.SetStateAction<boolean>>;
  expanded: boolean;
}

function DiagnosisChecks({ result, str, setExpanded, expanded }: DiagnosisChecksProps) {
  const checks = result?.checks ?? [];
  const passed = checks.filter((check) => check.status === 'ok').length;
  const allPassed = checks.length > 0 && passed === checks.length;
  const toggleLabel = allPassed
    ? (str.settingsNetworkDiagChecksAll || '全部 $count 项正常').replace('$count', String(checks.length))
    : (str.settingsNetworkDiagChecksDetails || '查看 $count 项检测明细').replace('$count', String(checks.length));

  return (
    <div>
      <button
        type="button"
        onClick={() => setExpanded((v) => !v)}
        className="inline-flex items-center gap-1.5 text-[11.5px] text-[var(--md-sys-color-on-surface-variant)] cursor-pointer transition-opacity hover:opacity-70"
      >
        <ChevronDown
          size={12}
          className="transition-transform"
          style={{ transform: expanded ? 'rotate(180deg)' : 'none' }}
        />
        <span>{toggleLabel}</span>
      </button>

      {expanded && (
        <ul className="mt-2 flex flex-col gap-1">
          {checks.map((check: NetworkCheck) => {
            const labelKey = CHECK_LABEL_KEY[check.id];
            const checkTone = toneOf(check.status);
            const checkStyle = TONE_STYLE[checkTone];
            return (
              <li
                key={check.id}
                title={check.detail}
                className="flex items-center gap-2 rounded-lg px-2 py-1.5 text-[11.5px] odd:bg-[var(--md-sys-color-surface-variant)]/40"
              >
                <span
                  className="h-1.5 w-1.5 shrink-0 rounded-full"
                  style={{
                    backgroundColor:
                      check.status === 'skip'
                        ? 'var(--md-sys-color-outline)'
                        : checkStyle.fg,
                  }}
                />
                <span className="min-w-0 flex-1 truncate text-[var(--md-sys-color-on-surface)]">
                  {(labelKey && str[labelKey]) || check.id}
                </span>
                <span
                  className="shrink-0 font-mono text-[11px] tabular-nums"
                  style={{
                    color:
                      check.status === 'ok'
                        ? 'var(--md-sys-color-on-surface-variant)'
                        : checkStyle.fg,
                  }}
                >
                  {formatLatency(check.latency_ms)}
                </span>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
