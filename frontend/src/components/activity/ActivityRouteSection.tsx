import React from 'react';
import type { ActivityLog } from '../../types';
import { formatDateTime } from '../../utils/format';
import { accountPoolStrategyLabel } from '../../domain/quota/accountPoolStrategy';
import { displayActivityEmail } from '../../domain/activity/displayPrivacy';
import { ResolvedAccountTierBadge } from '../shared/ResolvedAccountTierBadge';
import { SectionCard, DetailRow } from './ActivityDetailPrimitives';
import { type resolveActivityPurposeMeta, type resolveActivityRouteMeta } from '../../domain/activity/activityDetailHelpers';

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

/** 3. 路由与调用信息板块 */
export const ActivityRouteSection: React.FC<{
  log: ActivityLog;
  purposeMeta: ReturnType<typeof resolveActivityPurposeMeta>;
  routeMeta: ReturnType<typeof resolveActivityRouteMeta>;
  isPrivacyMode: boolean;
  en: boolean;
  label: (key: string, fallback: string) => string;
}> = ({ log, purposeMeta, routeMeta, isPrivacyMode, en, label }) => {
  const { purpose, sessionTitle, compressionText, toolName, actionText } = purposeMeta;
  const {
    targetModel,
    requestedModel,
    responseModel,
    strategy,
    isDifferentAccount,
    routeStatusKey,
    showRouteStatus,
    accountEmail,
    decisionReasonText,
  } = routeMeta;

  const displayEmail = (email?: string | null) =>
    displayActivityEmail(email, isPrivacyMode, label('activityDetailOfficialAccount', '官方直连'));

  return (
    <SectionCard title={label('activityDetailRouteSection', '路由与调用信息')}>
      <DetailRow name={label('activityDetailMethod', '请求方法')} value={(log.method || '').toUpperCase()} mono />
      <DetailRow name={label('activityDetailPath', '完整请求路径')} value={log.path} mono />
      <DetailRow name={label('activityDetailTimestamp', '请求发起时间')} value={formatDateTime(log.timestamp)} />
      <DetailRow name={label('activityDetailContextStateLabel', '上下文状态')} value={compressionText} />
      {toolName && <DetailRow name={label('activityDetailToolCall', '智能体操作')} value={actionText} />}
      {log.retry_count > 0 && (
        <DetailRow
          name={label('activityRetryCount', '重试次数')}
          value={label('activityRetryBadge', '重试 $count 次').replace('$count', String(log.retry_count))}
        />
      )}
      <DetailRow
        name={label('activityDetailClientSource', '请求客户端')}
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
          name={label('activityDetailHostAccount', '客户端当前账号')}
          value={renderAccountValue(
            displayEmail(log.host_account_email),
            Boolean(log.is_official_passthrough),
            log.host_account_email,
          )}
        />
      )}
      {(accountEmail || log.is_official_passthrough) && (
        <DetailRow
          name={label('activityDetailRoutedAccount', '出口账号')}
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
            ? label('activityDetailPassthroughMode', '官方直连透传')
            : label('activityDetailForwardMode', '三方服务商转发 (BYOK)')
        }
      />
      {targetModel && <DetailRow name={label('activityDetailTargetModel', '目标匹配模型')} value={targetModel} mono />}
      {requestedModel && requestedModel !== targetModel && (
        <DetailRow name={label('activityDetailRequestedModel', '原始请求模型')} value={requestedModel} mono />
      )}
      {responseModel && (
        <DetailRow name={label('activityDetailResponseModel', '上游响应模型')} value={responseModel} mono />
      )}
      {!log.is_official_passthrough && log.provider_name && (
        <DetailRow name={label('activityDetailProvider', '接入服务商')} value={log.provider_name} />
      )}
    </SectionCard>
  );
};
