import { formatMessage } from '../../i18n/lookup.ts';
import React from 'react';
import { interpolateMessage, type I18nDictionary } from '../../i18n';
import type { ActivityLog } from '../../types';
import { readableModelName } from '../../domain/model/modelDisplayName';
import { formatDateTime } from '../../utils/format';
import { accountPoolStrategyLabel } from '../../domain/quota/accountPoolStrategy';
import { displayActivityEmail } from '../../domain/activity/displayPrivacy';
import { ResolvedAccountTierBadge } from '../shared/ResolvedAccountTierBadge';
import { SectionCard, DetailRow } from './ActivityDetailPrimitives';
import type { resolveByokDiagnostics, resolveActivityPurposeMeta, resolveActivityRouteMeta } from '../../domain/activity/activityDetailHelpers';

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

function ModelRouteRows({ routeMeta, s, isDebugMode }: {
  routeMeta: ReturnType<typeof resolveActivityRouteMeta>;
  s: I18nDictionary;
  isDebugMode: boolean;
}) {
  const { modelRoute, requestedModel, responseModel } = routeMeta;
  const sentModel = readableModelName('', modelRoute.upstream, null);
  const reportedModel = readableModelName('', modelRoute.response, null);
  return (
    <>
      {(modelRoute.requested || modelRoute.upstream || modelRoute.response) && (
        <>
          <DetailRow name={s.modelsRouteRequested} value={modelRoute.requested || s.modelsRouteNotRecorded} mono />
          {sentModel && <DetailRow name={s.modelsRouteSent} value={sentModel} mono />}
          <DetailRow name={s.modelsRouteResponse} value={reportedModel || s.modelsRouteNotRecorded} mono />
        </>
      )}
      {isDebugMode && requestedModel && requestedModel !== modelRoute.requested && (
        <DetailRow name={s.activityRequestModelId} value={requestedModel} mono />
      )}
      {isDebugMode && responseModel && responseModel !== reportedModel && (
        <DetailRow name={s.activityResponseModelId} value={responseModel} mono />
      )}
    </>
  );
}

function ServiceTierRows({ routeMeta, s }: {
  routeMeta: ReturnType<typeof resolveActivityRouteMeta>;
  s: I18nDictionary;
}) {
  if (!routeMeta.requestedFast && !routeMeta.reportedTier) return null;
  const tier = routeMeta.reportedTier;
  const tierLabel = tier === 'priority' || tier === 'fast' ? s.activityFastTier
    : tier === 'default' ? s.activityStandardTier
    : tier === 'mixed' ? s.activityMixedTiers
    : s.activityUnconfirmedTier;
  return (
    <>
      {routeMeta.requestedFast && <DetailRow name={s.activityRequestedTier} value={s.activityFastTier} />}
      <DetailRow name={s.activityReportedTier} value={tierLabel} />
    </>
  );
}

interface ActivityRouteProps {
  log: ActivityLog;
  purposeMeta: ReturnType<typeof resolveActivityPurposeMeta>;
  byok: ReturnType<typeof resolveByokDiagnostics>;
  routeMeta: ReturnType<typeof resolveActivityRouteMeta>;
  isPrivacyMode: boolean;
  isDebugMode: boolean;
  language: string;
  s: I18nDictionary;
}

function AccountRouteRows({ log, routeMeta, s, language, isPrivacyMode }: Pick<ActivityRouteProps,
  'log' | 'routeMeta' | 's' | 'language' | 'isPrivacyMode'
>) {
  const {
    strategy,
    isDifferentAccount,
    routeStatusKey,
    showRouteStatus,
    accountEmail,
    decisionReasonText,
  } = routeMeta;
  const displayEmail = (email?: string | null) =>
    displayActivityEmail(email, isPrivacyMode, s.activityDetailOfficialAccount);

  return (
    <>
      {strategy && (
        <DetailRow
          name={s.activityDetailStrategy}
          value={accountPoolStrategyLabel(strategy, undefined, language)}
        />
      )}
      {showRouteStatus && (
        <DetailRow
          name={s.activityDetailRouteStatus}
          value={s[routeStatusKey]}
          tone="var(--studio-text-accent)"
        />
      )}
      {isDifferentAccount && log.host_account_email && (
        <DetailRow
          name={s.activityDetailHostAccount}
          value={renderAccountValue(
            displayEmail(log.host_account_email),
            Boolean(log.is_official_passthrough),
            log.host_account_email,
          )}
        />
      )}
      {(accountEmail || log.is_official_passthrough) && (
        <DetailRow
          name={s.activityDetailRoutedAccount}
          value={
            accountEmail
              ? renderAccountValue(
                  displayEmail(accountEmail),
                  Boolean(log.is_official_passthrough),
                  accountEmail,
                  log.routed_account_id,
                )
              : s.activityDetailOfficialAccount
          }
        />
      )}
      {log.routed_account_id && (
        <DetailRow name={s.activityDetailRoutedAccountId} value={log.routed_account_id} mono />
      )}
      {decisionReasonText && (
        <DetailRow name={s.activityDetailDecisionReason} value={decisionReasonText} />
      )}
    </>
  );
}

/** 3. 路由与调用信息板块 */
export const ActivityRouteSection: React.FC<ActivityRouteProps> = ({ log, purposeMeta, routeMeta, byok, isPrivacyMode, isDebugMode, language, s }) => {
  const { purpose, sessionTitle, compressionText, toolName, actionText } = purposeMeta;
  const displayPath = isDebugMode ? log.path : log.path?.replace(/(\/models\/)[^/:?#]+/i, '$1{model}');
  return (
    <SectionCard title={s.activityDetailRouteSection}>
      <DetailRow name={s.activityDetailMethod} value={(log.method || '').toUpperCase()} mono />
      <DetailRow name={s.activityDetailPath} value={displayPath} mono />
      <DetailRow name={s.activityDetailTimestamp} value={formatDateTime(log.timestamp, language)} />
      <DetailRow name={s.activityDetailContextStateLabel} value={compressionText} />
      {toolName && <DetailRow name={s.activityDetailToolCall} value={actionText} />}
      {byok && <DetailRow name={s.activityByokCalls} value={byok.attempts} />}
      {byok && byok.prefix && (
        <DetailRow name={s.activityByokPrefix} value={byok.prefix} />
      )}
      {log.retry_count > 0 && (
        <DetailRow
          name={s.activityRetryCount}
          value={formatMessage(s, 'activityRetryBadge', { count: log.retry_count })}
        />
      )}
      {byok && byok.reasons && (
        <DetailRow name={s.activityRetryReasons} value={byok.reasons} />
      )}
      <DetailRow
        name={s.activityDetailClientSource}
        value={log.client_source || s.activityDetailUnknownHost}
      />
      {sessionTitle && (
        <DetailRow
          name={s.activityDetailSessionTitle}
          value={sessionTitle}
        />
      )}
      {log.session_id && (
        <DetailRow
          name={s.activityDetailStickySession}
          value={<span title={log.session_id}>{log.session_id}</span>}
          mono
        />
      )}
      {purpose?.stepNumber != null && (
        <DetailRow
          name={s.activityDetailSessionStep}
          value={interpolateMessage(s.activityDetailStepNumber, { step: purpose.stepNumber })}
        />
      )}
      <AccountRouteRows log={log} routeMeta={routeMeta} s={s} language={language} isPrivacyMode={isPrivacyMode} />
      <DetailRow
        name={s.activityDetailRouteMode}
        value={
          log.is_official_passthrough
            ? s.activityDetailPassthroughMode
            : s.activityDetailForwardMode
        }
      />
      <ModelRouteRows routeMeta={routeMeta} s={s} isDebugMode={isDebugMode} />
      {!log.is_official_passthrough && <ServiceTierRows routeMeta={routeMeta} s={s} />}
      {!log.is_official_passthrough && log.provider_name && (
        <DetailRow name={s.activityDetailProvider} value={log.provider_name} />
      )}
    </SectionCard>
  );
};
