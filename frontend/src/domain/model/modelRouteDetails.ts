import { EN_MODELS } from '../../i18n/locales/en-US/models.ts';
import { ZH_MODELS } from '../../i18n/locales/zh-CN/models.ts';
import { readableModelName } from './modelDisplayName.ts';

export interface ModelRouteDetails {
  requested?: string | null;
  upstream?: string | null;
  response?: string | null;
}

/** 三个字段分别来自调用、转发与回包快照；缺少回包时不能用转发目标代替。 */
export function modelRouteDetails(route: ModelRouteDetails, en: boolean): string {
  const visible = (value?: string | null) => readableModelName('', value || '', null);
  const s = en ? EN_MODELS : ZH_MODELS;
  const separator = en ? ': ' : '：';
  const requested = visible(route.requested);
  const upstream = visible(route.upstream);
  const response = visible(route.response);
  return [
    `${s.modelsRouteRequested}${separator}${requested || s.modelsRouteNotRecorded}`,
    upstream && `${s.modelsRouteSent}${separator}${upstream}`,
    `${s.modelsRouteResponse}${separator}${response || s.modelsRouteNotRecorded}`,
  ].filter(Boolean).join('\n');
}
