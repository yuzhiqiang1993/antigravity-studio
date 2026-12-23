import { fillTemplate } from '../../i18n/interpolate.ts';
import type { I18nDictionary } from '../../i18n/types.ts';

// 请求头可以指定任意 ID。只把 Studio 生成的格式放入命令，无法确认时不改查其他记录。
const RECORD_ID = /^(req_(\d{13}_[a-f0-9]{16}|\d{19}_\d{1,20})|(opt|title)_[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12})$/;

export function failurePrompt(id: string, s: I18nDictionary): string | null {
  return RECORD_ID.test(id) ? fillTemplate(s.activityFailurePrompt, { id }) : null;
}

/** 与控制面的 explainFailure 使用相同的状态码和错误来源。诊断无需联网或读取报文。 */
export function explainFailure(code: number, source: string | null | undefined, s: I18nDictionary): string {
  if (source === 'REQUEST_CANCELLED' || code === 499) return s.activityFailureCancelled;
  if (source === 'ACCOUNT_POOL_PREFLIGHT') return s.activityFailurePool;
  if (code === 429) return s.activityFailureLimited;
  if (source === 'UPSTREAM_AUTH' || code === 401 || code === 403) return s.activityFailureAuth;
  if (source === 'UPSTREAM_TIMEOUT' || source === 'TIMEOUT' || code === 408 || code === 504) return s.activityFailureTimeout;
  if (source === 'UPSTREAM_TRANSPORT' || source === 'TRANSPORT') return s.activityFailureNetwork;
  if (source === 'DOWNSTREAM_TRANSPORT') return s.activityFailureClient;
  if (source === 'UPSTREAM_PROTOCOL' || source === 'PROTOCOL' || source === 'STUDIO_ADAPTER') return s.activityFailureProtocol;
  if (source === 'STUDIO_PROXY') return s.activityFailureGateway;
  if (code >= 500) return s.activityFailureService;
  if (code >= 400) return s.activityFailureRejected;
  return s.activityFailureInterrupted;
}
