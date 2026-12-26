import defaults from '../../studioDefaults.json' with { type: 'json' };
import type { I18nDictionary } from '../../i18n/types';

// 与后端新配置的默认值保持一致。已有配置是否回退由各自的读取规则决定。
export const DEFAULT_ACTIVE_INTERVAL_SECONDS = defaults.QuotaActiveSeconds;
export const DEFAULT_BACKGROUND_INTERVAL_SECONDS = defaults.QuotaBackgroundSeconds;

export function formatQuotaInterval(seconds: number, s: I18nDictionary): string {
  if (seconds >= 3600 && seconds % 3600 === 0) return `${seconds / 3600} ${s.quotaRefreshUnitHour}`;
  if (seconds >= 60 && seconds % 60 === 0) return `${seconds / 60} ${s.quotaRefreshUnitMinute}`;
  return `${seconds} ${s.quotaRefreshUnitSecond}`;
}
