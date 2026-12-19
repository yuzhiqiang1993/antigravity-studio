import { Code2, Laptop, Monitor, Terminal } from 'lucide-react';
import type { I18nDictionary } from '../../../i18n';

// 来源客户端选项（不含 'all'，全部态由 UsageMultiFilterMenu 头部统一承载）
export const USAGE_SOURCES = [
  { key: 'standalone', icon: Monitor, labelKey: 'usageSourceApp' },
  { key: 'ide', icon: Laptop, labelKey: 'usageSourceIde' },
  { key: 'cli', icon: Terminal, labelKey: 'usageSourceCli' },
  { key: 'vscode', icon: Code2, labelKey: 'usageSourceVsCode' },
] as const;

export function usageSourceLabel(source: string, s: I18nDictionary) {
  const option = USAGE_SOURCES.find((item) => item.key === source);
  return option ? s[option.labelKey] : source;
}

export function UsageSourceIcon({ source, size }: { source: string; size: number }) {
  const Icon = USAGE_SOURCES.find((item) => item.key === source)?.icon ?? Monitor;
  return <Icon size={size} strokeWidth={1.9} />;
}
