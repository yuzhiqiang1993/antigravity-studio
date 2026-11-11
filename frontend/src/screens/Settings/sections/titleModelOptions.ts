/**
 * 会话标题提炼模型选项契约。
 *
 * 彻底消除前端硬编码模型列表，由后端 RPC / 运行时目录动态提供候选列表。
 * 空字符串表示「自动选择推荐模型」（跟随官方目录动态评估）。
 */

export interface TitleModelOptionFallback {
  id: string;
  displayName: string;
  groupName: string;
  variantLabel?: string;
}

export const DEFAULT_AUTO_TITLE_MODEL_OPTION: TitleModelOptionFallback = {
  id: '',
  displayName: '自动选择推荐模型',
  groupName: '推荐',
};

export const FALLBACK_TITLE_MODEL_OPTIONS: TitleModelOptionFallback[] = [
  DEFAULT_AUTO_TITLE_MODEL_OPTION,
];
