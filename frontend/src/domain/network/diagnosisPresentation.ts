import type { NetworkCheck, NetworkDiagnosis } from '../../types/ipc';
import type { I18nDictionary, I18nKey } from '../../i18n';

export type DiagnosisTone = 'success' | 'warning' | 'error';

/** 各分层探测环节的本地化标题，与后端探测 ID 一一对应。 */
export const DIAGNOSIS_CHECK_LABEL_KEY: Partial<Record<string, I18nKey>> = {
  system_dns: 'settingsNetworkDiagCheckSystemDNS',
  direct_dns: 'settingsNetworkDiagCheckDirectDNS',
  direct_tls: 'settingsNetworkDiagCheckDirectTLS',
  proxy_outbound: 'settingsNetworkDiagCheckProxyOutbound',
  gateway: 'settingsNetworkDiagCheckGateway',
};

interface IssueCopyKeys {
  title: I18nKey;
  evidence: I18nKey;
  advice: I18nKey;
}

/** 显式静态键映射，避免模板字符串拼接导致类型校验失效或词条被误清。 */
const DIAGNOSIS_ISSUE_COPY: Record<string, IssueCopyKeys> = {
  system_dns_intercepted: {
    title: 'settingsNetworkDiagIssueSystemDNSInterceptedTitle',
    evidence: 'settingsNetworkDiagIssueSystemDNSInterceptedEvidence',
    advice: 'settingsNetworkDiagIssueSystemDNSInterceptedAdvice',
  },
  dns_misconfigured: {
    title: 'settingsNetworkDiagIssueDNSMisconfiguredTitle',
    evidence: 'settingsNetworkDiagIssueDNSMisconfiguredEvidence',
    advice: 'settingsNetworkDiagIssueDNSMisconfiguredAdvice',
  },
  proxy_ready: {
    title: 'settingsNetworkDiagIssueProxyReadyTitle',
    evidence: 'settingsNetworkDiagIssueProxyReadyEvidence',
    advice: 'settingsNetworkDiagIssueProxyReadyAdvice',
  },
  proxy_rate_limited: {
    title: 'settingsNetworkDiagIssueProxyRateLimitedTitle',
    evidence: 'settingsNetworkDiagIssueProxyRateLimitedEvidence',
    advice: 'settingsNetworkDiagIssueProxyRateLimitedAdvice',
  },
  proxy_unreachable: {
    title: 'settingsNetworkDiagIssueProxyUnreachableTitle',
    evidence: 'settingsNetworkDiagIssueProxyUnreachableEvidence',
    advice: 'settingsNetworkDiagIssueProxyUnreachableAdvice',
  },
  needs_proxy: {
    title: 'settingsNetworkDiagIssueNeedsProxyTitle',
    evidence: 'settingsNetworkDiagIssueNeedsProxyEvidence',
    advice: 'settingsNetworkDiagIssueNeedsProxyAdvice',
  },
  no_outbound: {
    title: 'settingsNetworkDiagIssueNoOutboundTitle',
    evidence: 'settingsNetworkDiagIssueNoOutboundEvidence',
    advice: 'settingsNetworkDiagIssueNoOutboundAdvice',
  },
  gateway_down: {
    title: 'settingsNetworkDiagIssueGatewayDownTitle',
    evidence: 'settingsNetworkDiagIssueGatewayDownEvidence',
    advice: 'settingsNetworkDiagIssueGatewayDownAdvice',
  },
};

/** 只有确定能改善当前故障的命令才给出来；不自动执行。 */
const DIAGNOSIS_ISSUE_COMMAND: Record<string, string> = {
  system_dns_intercepted: 'sudo killall -HUP mDNSResponder',
};

/** 适合一键引导用户打开「本机线路体检」筛节点的故障类型。 */
const NODE_CHECK_SUGGESTED_ISSUES = new Set([
  'proxy_unreachable',
  'proxy_rate_limited',
  'needs_proxy',
  'no_outbound',
]);

const TONE_BY_STATUS: Record<string, DiagnosisTone> = {
  ok: 'success',
  warn: 'warning',
  fail: 'error',
};

export function diagnosisToneOf(status: string): DiagnosisTone {
  return TONE_BY_STATUS[status] || 'success';
}

/** 把毫秒压成便于扫读的形态：超过 1 秒改用秒。 */
export function formatNetworkLatency(ms: number): string {
  if (ms <= 0) return '—';
  return ms >= 1000 ? `${(ms / 1000).toFixed(2)}s` : `${ms}ms`;
}

export interface DiagnosisConclusionPresentation {
  tone: DiagnosisTone;
  statusLabel: string;
  title: string;
  evidence: string;
  advice: string;
  command: string;
  suggestNodeCheck: boolean;
}

export function resolveDiagnosisConclusion(
  result: NetworkDiagnosis,
  dict: I18nDictionary,
): DiagnosisConclusionPresentation {
  const issue = result.issue || '';
  const tone = diagnosisToneOf(result.status || 'ok');
  const keys = DIAGNOSIS_ISSUE_COPY[issue];
  const statusLabel =
    tone === 'error'
      ? dict.settingsNetworkDiagStatusFail
      : tone === 'warning'
        ? dict.settingsNetworkDiagStatusWarn
        : dict.settingsNetworkDiagStatusOK;

  if (keys) {
    return {
      tone,
      statusLabel,
      title: dict[keys.title],
      evidence: dict[keys.evidence],
      advice: dict[keys.advice],
      command: DIAGNOSIS_ISSUE_COMMAND[issue] ?? '',
      suggestNodeCheck: NODE_CHECK_SUGGESTED_ISSUES.has(issue),
    };
  }

  return {
    tone,
    statusLabel,
    title: tone === 'success' ? dict.settingsNetworkDiagOkTitle : dict.settingsNetworkDiagFailed,
    evidence: '',
    advice: tone === 'success' ? dict.settingsNetworkDiagOkAdvice : '',
    command: '',
    suggestNodeCheck: tone !== 'success',
  };
}

/** 判断某条检测项是否在代理已通的情况下属于“预期直连受限，已由代理接管”。 */
export function isDirectBypassedByProxy(result: NetworkDiagnosis, check: NetworkCheck): boolean {
  return (
    check.id === 'direct_tls' &&
    check.status === 'fail' &&
    result.checks.some((item) => item.id === 'proxy_outbound' && item.status === 'ok')
  );
}
