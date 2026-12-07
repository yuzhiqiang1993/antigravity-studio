import type { ModelRouteDetails } from '../model/modelRouteDetails';
import type { ContextBreakdown } from '../../types/ipc';
import { resolveModelContextProfile } from '../model/contextWindow';
import { type ActivityEndpointVisualCategory } from './endpointClassifier';

export interface ActivityStreamLabels {
  statusFailed?: string;
  pending?: string;
  cancelled?: string;
  relay?: string;
  sticky?: string;
  roundRobin?: string;
  resetFirst?: string;
  thirdPartyService?: string;
  subagent?: string;
  subagentTitle?: string;
  officialAccount?: string;
  colTime?: string;
  colAction?: string;
  colSession?: string;
  colModel?: string;
  colAccount?: string;
  colProvider?: string;
  colRouteTarget?: string;
  colTtft?: string;
  colDuration?: string;
  colRate?: string;
  colCache?: string;
  colContext?: string;
}

export interface ActivityStreamRowItem {
  id: string;
  statusCode: number;
  statusTone: 'pending' | 'success' | 'warning' | 'error' | 'cancelled' | 'neutral';
  statusText: string;
  mainTime: string;
  millisPart?: string;
  dateTimeTitle?: string;

  phaseLabel: string;
  visualCategory: ActivityEndpointVisualCategory;
  actionTarget?: string | null;
  retryCount: number;
  sessionStep?: number | null;
  checkpointIndex?: number | null;
  isCompressionTask?: boolean;
  isSubagent?: boolean;
  parentSessionId?: string;
  subagentTask?: string;
  subagentTypeName?: string;
  subagentRole?: string;
  subagentRoleBucket?: string;
  subagentPolicyMatch?: string;

  sessionId?: string;
  sessionTitle?: string;
  workspaceName?: string;
  workspacePath?: string;
  isPrivacyMode?: boolean;

  displayModel: string;
  modelRoute?: ModelRouteDetails;
  upstreamModel?: string;

  clientKind: string;
  clientLabel: string;
  isOfficial: boolean;
  routingStrategy?: string | null;
  strategyLabel?: string | null;
  isRelayed?: boolean;
  hostAccount?: string | null;
  routedAccount?: string | null;
  /** 仅用于跨模块精准查找本地账号订阅等级（绝不直接渲染到界面文本） */
  routedAccountId?: string | null;
  routedAccountRaw?: string | null;
  providerName?: string | null;
  accountTooltip?: string;
  routingReason?: string | null;
  routingReasonTitle?: string;

  durationMs: number;
  firstTokenMs?: number | null;

  inputTokens?: number | null;
  outputTokens?: number | null;
  cacheReadTokens?: number | null;
  totalTokens?: number | null;
  cacheHitPct?: number | null;
  compressionSummary?: string | null;
  compressionTooltip?: string | null;
  tokenTooltip?: string;

  contextTokens?: number | null;
  contextLimitProfile?: ReturnType<typeof resolveModelContextProfile>;
  contextBreakdown?: ContextBreakdown | null;

  tokensPerSecond?: number | null;
  isSpeedEstimated?: boolean;
  speedUnmeasurableReason?: string | null;
  generationDurationMs?: number | null;
  firstChunkTokens?: number | null;
  endToEndTps?: number | null;
  costLabel?: string | null;
  costTooltip?: string;

  errorMessage?: string | null;
}
