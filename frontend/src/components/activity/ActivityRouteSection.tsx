import React from 'react';
import type { ActivityLog } from '../../types';
import { readableModelName } from '../../domain/model/modelDisplayName';
import { formatDateTime } from '../../utils/format';
import { accountPoolStrategyLabel } from '../../domain/quota/accountPoolStrategy';
import { displayActivityEmail } from '../../domain/activity/displayPrivacy';
import { ResolvedAccountTierBadge } from '../shared/ResolvedAccountTierBadge';
import { SectionCard, DetailRow } from './ActivityDetailPrimitives';
import { resolveByokDiagnostics, type resolveActivityPurposeMeta, type resolveActivityRouteMeta } from '../../domain/activity/activityDetailHelpers';

function renderAccountValue(
  displayText: string,
  isOfficial: boolean,
  rawEmail: string,
  accountId?: string | null,
) {
  return (
    <span className="inline-flex max-w-full items-center justify-end gap-1.5">
      <span className="truncate">{displayText}</span>
      {isOfficial && <ResolvedAccountTierBadge accountId={accountId} email={rawEmail} size="xs" />}
    </span>
  );
}

function ModelRouteRows({ routeMeta, en, isDebugMode }: {
  routeMeta: ReturnType<typeof resolveActivityRouteMeta>;
  en: boolean;
  isDebugMode: boolean;
}) {
  const { modelRoute, requestedModel, responseModel } = routeMeta;
  const missingModel = en ? 'Not recorded' : '未记录';
  const sentModel = readableModelName('', modelRoute.upstream, null);
  const reportedModel = readableModelName('', modelRoute.response, null);
  return (
    <>
      {(modelRoute.requested || modelRoute.upstream || modelRoute.response) && (
        <>
          <DetailRow name={en ? 'Requested model' : '调用模型'} value={modelRoute.requested || missingModel} mono />
          {sentModel && <DetailRow name={en ? 'Sent to provider' : '发给服务商'} value={sentModel} mono />}
          <DetailRow name={en ? 'Response model' : '实际响应模型'} value={reportedModel || missingModel} mono />
        </>
      )}
      {isDebugMode && requestedModel && requestedModel !== modelRoute.requested && (
        <DetailRow name={en ? 'Request model ID' : '请求模型 ID'} value={requestedModel} mono />
      )}
      {isDebugMode && responseModel && responseModel !== reportedModel && (
        <DetailRow name={en ? 'Response model ID' : '响应模型 ID'} value={responseModel} mono />
      )}
    </>
  );
}

function ServiceTierRows({ routeMeta, label }: {
  routeMeta: ReturnType<typeof resolveActivityRouteMeta>;
  label: (key: string, fallback: string) => string;
}) {
  if (!routeMeta.requestedFast && !routeMeta.reportedTier) return null;
  const tier = routeMeta.reportedTier;
  const tierLabel = tier === 'priority' || tier === 'fast' ? 'Fast'
    : tier === 'default' ? label('activityStandardTier', '标准档')
    : tier === 'mixed' ? label('activityMixedTiers', '各轮档位不同')
    : label('activityUnconfirmedTier', '未确认');
  return (
    <>
      {routeMeta.requestedFast && <DetailRow name={label('activityRequestedTier', '申请档位')} value="Fast" />}
      <DetailRow name={label('activityReportedTier', '服务商回报档位')} value={tierLabel} />
    </>
  );
}

/** 3. 路由与调用信息板块 */
export const ActivityRouteSection: React.FC<{
  log: ActivityLog;
  purposeMeta: ReturnType<typeof resolveActivityPurposeMeta>;
  routeMeta: ReturnType<typeof resolveActivityRouteMeta>;
  isPrivacyMode: boolean;
  isDebugMode: boolean;
  en: boolean;
  label: (key: string, fallback: string) => string;
}> = ({ log, purposeMeta, routeMeta, isPrivacyMode, isDebugMode, en, label }) => {
  const { purpose, sessionTitle, compressionText, toolName, actionText } = purposeMeta;
  const {
    strategy,
    isDifferentAccount,
    routeStatusKey,
    showRouteStatus,
    accountEmail,
    decisionReasonText,
  } = routeMeta;

  const displayPath = isDebugMode ? log.path : log.path?.replace(/(\/models\/)[^/:?#]+/i, '$1{model}');
  const byok = !log.is_official_passthrough && resolveByokDiagnostics(routeMeta.byokDiagnostics, label);
  const displayEmail = (email?: string | null) =>
    displayActivityEmail(email, isPrivacyMode, label('activityDetailOfficialAccount', '官方直连'));

  return (
    <SectionCard title={label('activityDetailRouteSection', '路由与调用信息')}>
      <DetailRow name={label('activityDetailMethod', '请求方法')} value={(log.method || '').toUpperCase()} mono />
      <DetailRow name={label('activityDetailPath', '请求路径')} value={displayPath} mono />
      <DetailRow name={label('activityDetailTimestamp', '发起时间')} value={formatDateTime(log.timestamp)} />
      <DetailRow name={label('activityDetailContextStateLabel', '上下文状态')} value={compressionText} />
      {toolName && <DetailRow name={label('activityDetailToolCall', '代理操作')} value={actionText} />}
      {byok && <DetailRow name={label('activityByokCalls', '上游调用')} value={byok.attempts} />}
      {byok && byok.prefix && (
        <DetailRow name={label('activityByokPrefix', '本地前缀对比')} value={byok.prefix} />
      )}
      {log.retry_count > 0 && (
        <DetailRow
          name={label('activityRetryCount', '重试次数')}
          value={label('activityRetryBadge', '重试 $count 次').replace('$count', String(log.retry_count))}
        />
      )}
      {byok && byok.reasons && (
        <DetailRow name={label('activityRetryReasons', '重试原因')} value={byok.reasons} />
      )}
      <DetailRow
        name={label('activityDetailClientSource', '来源客户端')}
        value={log.client_source || label('activityDetailUnknownHost', '未知客户端')}
      />
      {sessionTitle && (
        <DetailRow
          name={en ? 'Session Title' : '所属会话'}
          value={sessionTitle}
        />
      )}
      {log.session_id && (
        <DetailRow
          name={label('activityDetailStickySession', '粘性会话')}
          value={<span title={log.session_id}>{log.session_id}</span>}
          mono
        />
      )}
      {purpose?.stepNumber != null && (
        <DetailRow
          name={en ? 'Session Step' : '会话步骤'}
          value={en ? `Step #${purpose.stepNumber}` : `第 ${purpose.stepNumber} 步`}
        />
      )}
      {strategy && (
        <DetailRow
          name={label('activityDetailStrategy', '调度策略')}
          value={accountPoolStrategyLabel(strategy, undefined, en ? 'en-US' : 'zh-CN')}
        />
      )}
      {showRouteStatus && (
        <DetailRow
          name={label('activityDetailRouteStatus', '路由状态')}
          value={label(routeStatusKey, routeStatusKey)}
          tone="var(--studio-text-accent, #075985)"
        />
      )}
      {isDifferentAccount && log.host_account_email && (
        <DetailRow
          name={label('activityDetailHostAccount', '宿主账号')}
          value={renderAccountValue(
            displayEmail(log.host_account_email),
            Boolean(log.is_official_passthrough),
            log.host_account_email,
          )}
        />
      )}
      {(accountEmail || log.is_official_passthrough) && (
        <DetailRow
          name={label('activityDetailRoutedAccount', '实际账号')}
          value={
            accountEmail
              ? renderAccountValue(
                  displayEmail(accountEmail),
                  Boolean(log.is_official_passthrough),
                  accountEmail,
                  log.routed_account_id,
                )
              : label('activityDetailOfficialAccount', '官方直连')
          }
        />
      )}
      {log.routed_account_id && (
        <DetailRow name={label('activityDetailRoutedAccountId', '账号 ID')} value={log.routed_account_id} mono />
      )}
      {decisionReasonText && (
        <DetailRow name={label('activityDetailDecisionReason', '选号决策')} value={decisionReasonText} />
      )}
      <DetailRow
        name={label('activityDetailRouteMode', '路由模式')}
        value={
          log.is_official_passthrough
            ? label('activityDetailPassthroughMode', '官方直连')
            : label('activityDetailForwardMode', '第三方服务商 (BYOK)')
        }
      />
      <ModelRouteRows routeMeta={routeMeta} en={en} isDebugMode={isDebugMode} />
      {!log.is_official_passthrough && <ServiceTierRows routeMeta={routeMeta} label={label} />}
      {!log.is_official_passthrough && log.provider_name && (
        <DetailRow name={label('activityDetailProvider', '服务商')} value={log.provider_name} />
      )}
    </SectionCard>
  );
};
