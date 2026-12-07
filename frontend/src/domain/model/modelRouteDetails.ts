import { readableModelName } from './modelDisplayName.ts';

export interface ModelRouteDetails {
  requested?: string | null;
  upstream?: string | null;
  response?: string | null;
}

/** 三个字段分别来自调用、转发与回包快照；缺少回包时不能用转发目标代替。 */
export function modelRouteDetails(route: ModelRouteDetails, en: boolean): string {
  const visible = (value?: string | null) => readableModelName('', value || '', null);
  const missing = en ? 'Not recorded' : '未记录';
  const requested = visible(route.requested);
  const upstream = visible(route.upstream);
  const response = visible(route.response);
  return [
    `${en ? 'Requested model: ' : '调用模型：'}${requested || missing}`,
    upstream && `${en ? 'Sent to provider: ' : '发给服务商：'}${upstream}`,
    `${en ? 'Response model: ' : '实际响应模型：'}${response || missing}`,
  ].filter(Boolean).join('\n');
}
