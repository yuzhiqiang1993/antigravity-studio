/**
 * Sessions 模块类型定义。
 *
 * 1:1 对齐 CMP `ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/session/presentation/SessionContract.kt`
 * 与 `core/model/.../session/SessionSummary.kt`。
 */

import type { ContextBreakdown } from '../../mygo';

/** 会话来源类型（1:1 对齐 CMP `SessionSourceType`）。 */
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

/** 会话排序方式（1:1 对齐 CMP `SessionSortOrder`）。 */
export type SessionSortOrder = 'RECENT' | 'INTERACTIONS' | 'TITLE';

/** 会话摘要条目（1:1 对齐 CMP `SessionSummary`）。 */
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
  /** 是否异常会话（1:1 对齐 CMP `isAbnormal`） */
  isAbnormal: boolean;
  /** 是否空壳会话（无任何对话内容，仅有会话库） */
  isEmpty?: boolean;
  /** 是否置顶 */
  isPinned: boolean;
  /** 物理会话目录绝对路径 */
  directoryPath?: string;
}

/**
 * 会话清理规则（1:1 对齐 CMP `SessionCleanupRule`）。
 *
 * 三个条件之间是 **或** 关系（命中任意一条即纳入清理候选）。
 */
export interface SessionCleanupRule {
  /** 是否启用非默认规则 */
  isCustomActive: boolean;
  /** 长期未活动：天数阈值 */
  inactiveDaysEnabled: boolean;
  inactiveDays: number;
  /** 低交互：步数阈值 */
  lowInteractionEnabled: boolean;
  maxInteractions: number;
  /** 异常会话 */
  abnormalEnabled: boolean;
  /** 空壳会话（无对话内容，仅建了会话库从未发消息） */
  emptySessionsEnabled: boolean;
}

/** 会话过滤条件（1:1 对齐 CMP `SessionFilter`）。 */
export interface SessionFilter {
  query: string;
  selectedWorkspace: string | null;
  sortOrder: SessionSortOrder;
  cleanupRule: SessionCleanupRule;
  groupByPath: boolean;
}

/** 会话工作区分组（1:1 对齐 CMP `SessionGroup`）。 */
export interface SessionGroup {
  groupKey: string;
  label: string;
  fullPath: string;
  items: SessionSummary[];
  totalSizeBytes: number;
  isExpanded: boolean;
}

/** 各来源会话计数（1:1 对齐 CMP `SourceCounts`）。 */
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

/** 会话管理界面完整状态（1:1 对齐 CMP `SessionUiState`）。 */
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

/** 未归类工作区的标准化 key（1:1 对齐 CMP `WorkspacePathUtils.UNCATEGORIZED_WORKSPACE_KEY`）。 */
export const UNCATEGORIZED_WORKSPACE_KEY = '__uncategorized__';

/** 默认清理规则（1:1 对齐 CMP 默认值）。 */
export const DEFAULT_CLEANUP_RULE: SessionCleanupRule = {
  isCustomActive: false,
  inactiveDaysEnabled: false,
  inactiveDays: 30,
  lowInteractionEnabled: false,
  maxInteractions: 3,
  abnormalEnabled: false,
  emptySessionsEnabled: false,
};

/** 默认过滤条件。 */
export const DEFAULT_SESSION_FILTER: SessionFilter = {
  query: '',
  selectedWorkspace: null,
  sortOrder: 'RECENT',
  cleanupRule: DEFAULT_CLEANUP_RULE,
  groupByPath: false,
};

/** 会话来源统一宿主品牌展示名（1:1 对齐 CMP `SessionSourceType.displayName` 规范）。 */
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

/** 可视为“来源类型别名”而非具体宿主品牌的取值（对齐 CMP `displayName` 的 isGenericTypeAlias）。 */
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
 * 后端 `source_type` 归一化（Go 端为 snake_case 小写，CMP 为 SCREAMING_SNAKE）。
 *
 * 后端一旦换成小写枚举，前端所有按 `'IDE' | 'VSCODE'` 比较的计数与徽章都会落空，
 * 因此入口处统一归一，容忍大小写、连字符与历史别名。
 */
export function normalizeSessionSource(raw?: string | null): SessionSourceType | null {
  const key = sourceKey(raw ?? '');
  return Object.prototype.hasOwnProperty.call(SOURCE_KEY_TO_TYPE, key) ? SOURCE_KEY_TO_TYPE[key] : null;
}

/** 后端 source_type 别名 → CMP 枚举（对齐 CMP `SessionSourceType.fromStringOrNull`）。 */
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
 * 解析来源徽章展示名（对齐 CMP `displayName(hostDetail)`）：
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
