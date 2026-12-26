import { dictionaryFor, translateMessage } from '../../i18n/lookup.ts';
import { readableModelName } from './modelDisplayName.ts';

export interface ModelRouteDetails {
  requested?: string | null;
  upstream?: string | null;
  response?: string | null;
}

/** 三个字段分别来自调用、转发与回包快照；缺少回包时不能用转发目标代替。 */
export function modelRouteDetails(route: ModelRouteDetails, language: string | undefined): string {
  const visible = (value?: string | null) => readableModelName('', value || '', null);
  const s = dictionaryFor(language);
  const line = (label: string, value: string) =>
    translateMessage(language, 'modelsLabelValue', { label, value: value || s.modelsRouteNotRecorded });
  const requested = visible(route.requested);
  const upstream = visible(route.upstream);
  const response = visible(route.response);
  return [
    line(s.modelsRouteRequested, requested),
    upstream && line(s.modelsRouteSent, upstream),
    line(s.modelsRouteResponse, response),
  ].filter(Boolean).join('\n');
}
