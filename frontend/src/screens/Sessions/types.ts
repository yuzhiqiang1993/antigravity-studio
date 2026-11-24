/**
 * Sessions 模块类型定义。
 */

import type { ContextBreakdown } from '../../types/ipc';

/** 会话来源类型。 */
export type SessionSourceType =
  | 'IDE'
  | 'STANDALONE_APP'
  | 'CLI'
  | 'VSCODE'
  | 'INTELLIJ_IDEA'
  | 'ANDROID_STUDIO'
  | 'XCODE'
  | 'JETBRAINS'
  | 'ZED';

/** 会话排序方式。 */
export type SessionSortOrder = 'RECENT' | 'INTERACTIONS' | 'CONTEXT' | 'SIZE' | 'TITLE';

/** 会话摘要条目。 */
export interface SessionSummary {
  id: string;
  title: string;
  preview: string;
  stepCount: number;
  /** 模型交互调用次数（物理会话库 gen_metadata 与主会话成功请求去重融合） */
  modelCallCount?: number;
  /** 会话累计 Token 消耗 */
  totalTokens?: number;
  /** 会话当前上下文大小（最新一轮主对话 Input + CacheRead + CacheWrite + Output Tokens） */
  contextTokens?: number;
  /** 会话最新上下文分类拆解 */
  contextBreakdown?: ContextBreakdown | null;
  /** 会话最近使用的主模型 ID */
  lastModelId?: string;
  /** 会话总大小（字节） */
  sizeBytes: number;
  /** 最后修改时间（epoch 毫秒） */
  updatedAtEpochMillis: number;
  /** 主工作区路径 */
  workspacePath: string;
  /** 全部关联工作区路径 */
  workspacePaths: string[];
  /** 工作区展示名 */
  workspaceName: string;
  sourceType: SessionSourceType | null;
  sourceHosts?: SessionSourceType[];
  sourceInferredHosts?: SessionSourceType[];
  sourceInferred?: boolean;
  sourceDetectionIncomplete?: boolean;
  sourceUnknown?: boolean;
  /** 宿主细节名（如 Cursor、VS Code Insiders），优先于来源类型品牌名展示 */
  hostDetail?: string;
  /** 是否为子代理会话（子代理会话不进主列表） */
  isSubagent: boolean;
  /** 关联子代理总数（磁盘与活动日志融合去重后，不含孙代或含全部后代按后端谱系统计） */
  subagentCount?: number;
  /** 当前正在执行的活跃子代理数量 */
  activeSubagentCount?: number;
  /** 是否异常会话 */
  isAbnormal: boolean;
  /** 是否空壳会话（无任何对话内容，仅有会话库） */
  isEmpty?: boolean;
  /** 是否置顶 */
  isPinned: boolean;
  /** 物理会话目录绝对路径 */
  directoryPath?: string;
}

/** 会话清理规则条件组合模式。 */
export type SessionCleanupMatchMode = 'any' | 'all';

/**
 * 会话清理规则。
 *
 * 默认采用 **或** 关系（`matchMode: 'any'`），可切换为 **且** 关系（`matchMode: 'all'`）；
 * 默认排除已置顶与运行中子代理的受保护会话。
 */
export interface SessionCleanupRule {
  /** 是否启用非默认规则 */
  isCustomActive: boolean;
  /** 条件组合模式：'any' = 满足任一条件，'all' = 同时满足已启用的条件（缺省为 'any'） */
  matchMode?: SessionCleanupMatchMode;
  /** 长期未活动：天数阈值 */
  inactiveDaysEnabled: boolean;
  inactiveDays: number;
  /** 浅交互测试会话：按模型调用次数阈值判定（含子代理/Token/体积防误杀豁免） */
  lowInteractionEnabled: boolean;
  /** 最大模型调用次数阈值 */
  maxInteractions: number;
  /** 异常会话 */
  abnormalEnabled: boolean;
  /** 空壳会话（无对话内容，仅建了会话库从未发消息） */
  emptySessionsEnabled: boolean;
  /** 是否自动跳过已置顶与运行中的会话（缺省为 true） */
  excludeProtected?: boolean;
}

/** 会话过滤条件。 */
export interface SessionFilter {
  query: string;
  selectedWorkspace: string | null;
  sortOrder: SessionSortOrder;
  cleanupRule: SessionCleanupRule;
  groupByPath: boolean;
}

/** 会话工作区分组。 */
export interface SessionGroup {
  groupKey: string;
  label: string;
  fullPath: string;
  items: SessionSummary[];
  totalSizeBytes: number;
  isExpanded: boolean;
}

/** 各来源会话计数。 */
export interface SourceCounts {
  ideCount: number;
  appCount: number;
  cliCount: number;
  vscodeCount: number;
  intellijCount: number;
  androidStudioCount: number;
  xcodeCount: number;
  jetbrainsCount: number;
  zedCount: number;
}

/** 会话管理界面完整状态。 */
export interface SessionUiState {
  sessions: SessionSummary[];
  filteredSessions: SessionSummary[];
  groups: SessionGroup[];
  activeSourceTab: SessionSourceType | null;
  currentFilter: SessionFilter;
  selectedSessionIds: Set<string>;
  collapsedGroupKeys: Set<string>;
  expandedGroupKeys: Set<string>;
  ideCount: number;
  appCount: number;
  cliCount: number;
  vscodeCount: number;
  intellijCount: number;
  androidStudioCount: number;
  xcodeCount: number;
  jetbrainsCount: number;
  zedCount: number;
  /** 正在生成 AI 标题的会话 ID 集合 */
  generatingTitleSessionIds: Set<string>;
  /** AI 标题建议缓存：会话 ID → 建议标题列表 */
  suggestedTitles: Record<string, string[]>;
  /** AI 标题生成错误：会话 ID → 错误信息 */
  titleSuggestionErrors: Record<string, string>;
  /** 全部可用工作区路径 */
  availableWorkspaces: string[];
  /** 批量管理模式是否激活（激活时卡片展开复选框并展示浮动操作栏） */
  isSelectionMode: boolean;
  /** 自动刷新周期（秒，0 表示关闭，默认 60） */
  autoRefreshIntervalSeconds: number;
}

/** 未归类工作区的标准化 key。 */
export { UNCATEGORIZED_WORKSPACE_KEY } from '../../utils/path';

/** 默认清理规则。 */
export const DEFAULT_CLEANUP_RULE: SessionCleanupRule = {
  isCustomActive: false,
  matchMode: 'any',
  inactiveDaysEnabled: false,
  inactiveDays: 30,
  lowInteractionEnabled: false,
  maxInteractions: 3,
  abnormalEnabled: false,
  emptySessionsEnabled: false,
  excludeProtected: true,
};

/** 默认过滤条件。 */
export const DEFAULT_SESSION_FILTER: SessionFilter = {
  query: '',
  selectedWorkspace: null,
  sortOrder: 'RECENT',
  cleanupRule: DEFAULT_CLEANUP_RULE,
  groupByPath: false,
};

/** 会话来源统一宿主品牌展示名。 */
export function getSourceDisplayName(sourceType: SessionSourceType | null): string {
  switch (sourceType) {
    case null:
      return '全部';
    case 'STANDALONE_APP':
      return 'Antigravity App';
    case 'IDE':
      return 'Antigravity IDE';
    case 'CLI':
      return 'Antigravity CLI';
    case 'VSCODE':
      return 'VS Code';
    case 'INTELLIJ_IDEA':
      return 'IntelliJ IDEA';
    case 'ANDROID_STUDIO':
      return 'Android Studio';
    case 'XCODE':
      return 'Xcode';
    case 'ZED':
      return 'Zed';
    case 'JETBRAINS':
      return 'JetBrains';
    default:
      return sourceType ?? '';
  }
}

/**
 * 归一化宿主声明的比较键（小写 + 空白/中划线归并为下划线）。
 */
function sourceKey(raw: string): string {
  return raw.trim().toLowerCase().replace(/[\s-]+/g, '_');
}

/** 可视为“来源类型别名”而非具体宿主品牌的取值。 */
const GENERIC_SOURCE_KEYS = new Set([
  'standalone_app',
  'standalone',
  'app',
  'antigravity_app',
  'antigravity',
  'antigravity_2_0',
  'antigravity_2',
  'agyhub',
  'cli',
  'antigravity_cli',
  'agy',
  'terminal',
  'cortex_trajectory_source_cli',
  'ide',
  'antigravity_ide',
  'cockpit',
  'cortex_trajectory_source_ide',
  'vscode',
  'vs_code',
  'extension',
  'vscode_extension',
  'intellij',
  'idea',
  'intellij_idea',
  'intellijidea',
  'android_studio',
  'androidstudio',
  'xcode',
  'xcode_app',
  'jetbrains',
  'jet_brains',
  'zed',
  'zed_editor',
]);

/**
 * 后端 `source_type` 归一化（Go 端为 snake_case 小写）。
 *
 * 后端一旦换成小写枚举，前端所有按 `'IDE' | 'VSCODE'` 比较的计数与徽章都会落空，
 * 因此入口处统一归一，容忍大小写、连字符与历史别名。
 */
export function normalizeSessionSource(raw?: string | null): SessionSourceType | null {
  const key = sourceKey(raw ?? '');
  return Object.prototype.hasOwnProperty.call(SOURCE_KEY_TO_TYPE, key) ? SOURCE_KEY_TO_TYPE[key] : null;
}

/** 后端 source_type 别名 → 前端 SessionSourceType 枚举。 */
const SOURCE_KEY_TO_TYPE: Record<string, SessionSourceType> = {
  standalone_app: 'STANDALONE_APP',
  standalone: 'STANDALONE_APP',
  app: 'STANDALONE_APP',
  antigravity_app: 'STANDALONE_APP',
  antigravity: 'STANDALONE_APP',
  antigravity_2_0: 'STANDALONE_APP',
  antigravity_2: 'STANDALONE_APP',
  agyhub: 'STANDALONE_APP',
  hub: 'STANDALONE_APP',

  cli: 'CLI',
  antigravity_cli: 'CLI',
  agy: 'CLI',
  terminal: 'CLI',
  cortex_trajectory_source_cli: 'CLI',

  vscode: 'VSCODE',
  vs_code: 'VSCODE',
  visual_studio_code: 'VSCODE',
  extension: 'VSCODE',
  vscode_extension: 'VSCODE',
  cursor: 'VSCODE',
  windsurf: 'VSCODE',
  vscodium: 'VSCODE',
  code: 'VSCODE',

  intellij: 'INTELLIJ_IDEA',
  idea: 'INTELLIJ_IDEA',
  intellij_idea: 'INTELLIJ_IDEA',

  android_studio: 'ANDROID_STUDIO',
  androidstudio: 'ANDROID_STUDIO',

  xcode: 'XCODE',
  xcode_app: 'XCODE',

  zed: 'ZED',
  zed_editor: 'ZED',

  jetbrains: 'JETBRAINS',
  jet_brains: 'JETBRAINS',
  webstorm: 'JETBRAINS',
  pycharm: 'JETBRAINS',
  clion: 'JETBRAINS',
  goland: 'JETBRAINS',
  rider: 'JETBRAINS',
  rubymine: 'JETBRAINS',
  phpstorm: 'JETBRAINS',
  datagrip: 'JETBRAINS',
  aqua: 'JETBRAINS',
  fleet: 'JETBRAINS',

  ide: 'IDE',
  antigravity_ide: 'IDE',
  cockpit: 'IDE',
  cortex_trajectory_source_ide: 'IDE',
};

/** 新载荷只接受约定的四种宿主；旧载荷保留原有别名及展示细节。 */
export function getSessionSources(session: SessionSummary): SessionSourceType[] {
  return session.sourceHosts ?? (session.sourceType ? [session.sourceType] : []);
}

export function isSessionSourceInferred(session: SessionSummary, source: SessionSourceType): boolean {
  return session.sourceInferredHosts?.includes(source) ?? Boolean(session.sourceInferred);
}

/**
 * 解析来源徽章展示名：
 * 具体宿主品牌（Cursor / VS Code Insiders）优先，类型别名则回退到统一品牌名。
 */
export function resolveSourceDisplayName(
  sourceType: SessionSourceType | null,
  hostDetail?: string | null
): string {
  const detail = (hostDetail ?? '').trim();
  if (detail && !GENERIC_SOURCE_KEYS.has(sourceKey(detail))) {
    return detail;
  }
  return getSourceDisplayName(sourceType);
}
