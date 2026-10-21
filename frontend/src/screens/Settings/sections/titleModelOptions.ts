/** 官方会话标题提炼模型（1:1 对齐 CMP `AppConfig.OFFICIAL_GEMINI_TITLE_MODELS`）。 */
export const OFFICIAL_TITLE_MODELS: string[] = [
  'gemini-3.8-flash-high',
  'gemini-3.8-flash-medium',
  'gemini-3.8-flash-low',
  'gemini-3.7-flash-high',
  'gemini-3.7-flash-medium',
  'gemini-3.7-flash-low',
  'gemini-3.6-flash-high',
  'gemini-3.6-flash-medium',
  'gemini-3.6-flash-low',
  'gemini-3.1-pro-high',
  'gemini-3.1-pro-low',
];

/** 兜底选项：catalog 尚未就绪时使用，展示口径与会话弹窗一致。 */
export interface TitleModelOptionFallback {
  id: string;
  displayName: string;
  groupName: string;
}

export const FALLBACK_TITLE_MODEL_OPTIONS: TitleModelOptionFallback[] = OFFICIAL_TITLE_MODELS.map((id) => {
  const groupName = id.startsWith('gemini-3.8')
    ? 'Gemini 3.8 Flash'
    : id.startsWith('gemini-3.7')
      ? 'Gemini 3.7 Flash'
      : id.startsWith('gemini-3.6')
        ? 'Gemini 3.6 Flash'
        : id.startsWith('gemini-3.1')
          ? 'Gemini 3.1 Pro'
          : 'Gemini';
  const variant = id.endsWith('-high') ? 'High' : id.endsWith('-medium') ? 'Medium' : id.endsWith('-low') ? 'Low' : '';
  return {
    id,
    displayName: variant ? `${groupName} (${variant})` : groupName,
    groupName,
  };
});
