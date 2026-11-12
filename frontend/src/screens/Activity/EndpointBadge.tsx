import {
  ShieldCheck,
  Minimize2,
  Wand2,
  Bookmark,
  Braces,
  Globe,
  Terminal,
  Pencil,
  Search,
  FileText,
  Bot,
  Puzzle,
  MessageSquare,
  RefreshCw,
  type LucideIcon,
} from 'lucide-react';
import type { ActivityEndpointVisualCategory } from './endpointClassifier';

/** 端点视觉样式（分类语义轻着色与图标，提升扫视识别度，弱化边框厚度融入整体质感）。 */
export const ENDPOINT_VISUAL_STYLES: Record<
  ActivityEndpointVisualCategory,
  { icon: LucideIcon; className: string; bold?: boolean }
> = {
  agent_monitoring: {
    icon: ShieldCheck,
    className: 'bg-emerald-500/10 text-emerald-800 dark:text-emerald-300 border-emerald-500/20',
    bold: true,
  },
  compression_task: {
    icon: Minimize2,
    className: 'bg-teal-500/10 text-teal-800 dark:text-teal-300 border-teal-500/20',
    bold: true,
  },
  title_generation: {
    icon: Wand2,
    className: 'bg-purple-500/10 text-purple-800 dark:text-purple-300 border-purple-500/20',
    bold: true,
  },
  chapter_title: {
    icon: Bookmark,
    className: 'bg-violet-500/10 text-violet-800 dark:text-violet-300 border-violet-500/20',
    bold: true,
  },
  terminal_classifier: {
    icon: Braces,
    className: 'bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_60%,transparent)] text-[var(--studio-text-secondary)] border-[var(--md-sys-color-outline-variant)]/40',
    bold: true,
  },
  web_search: {
    icon: Globe,
    className: 'bg-indigo-500/10 text-indigo-800 dark:text-indigo-300 border-indigo-500/20',
    bold: true,
  },
  command_exec: {
    icon: Terminal,
    className: 'bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_60%,transparent)] text-[var(--studio-text-primary)] border-[var(--md-sys-color-outline-variant)]/40',
    bold: true,
  },
  code_edit: {
    icon: Pencil,
    className: 'bg-amber-500/10 text-amber-800 dark:text-amber-300 border-amber-500/20',
  },
  code_search: {
    icon: Search,
    className: 'bg-amber-500/10 text-amber-800 dark:text-amber-300 border-amber-500/20',
  },
  file_read: {
    icon: FileText,
    className: 'bg-amber-500/10 text-amber-800 dark:text-amber-300 border-amber-500/20',
  },
  subagent: {
    icon: Bot,
    className: 'bg-fuchsia-500/10 text-fuchsia-800 dark:text-fuchsia-300 border-fuchsia-500/20',
    bold: true,
  },
  custom_tool: {
    icon: Puzzle,
    className: 'bg-amber-500/10 text-amber-800 dark:text-amber-300 border-amber-500/20',
  },
  ai_chat: {
    icon: MessageSquare,
    className: 'bg-[var(--md-sys-color-primary-container)]/50 text-[var(--studio-text-accent)] border-[var(--md-sys-color-primary)]/20',
    bold: true,
  },
  default: {
    icon: Globe,
    className: 'bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_60%,transparent)] text-[var(--studio-text-secondary)] border-[var(--md-sys-color-outline-variant)]/40',
  },
};

export function EndpointBadge({
  label,
  category,
  target,
  retryCount,
  retryLabel,
}: {
  label: string;
  category: ActivityEndpointVisualCategory;
  target?: string | null;
  retryCount?: number;
  retryLabel?: string;
}) {
  const style = ENDPOINT_VISUAL_STYLES[category] || ENDPOINT_VISUAL_STYLES.default;
  const Icon = style.icon;
  return (
    <div className="flex items-center gap-1.5 shrink-0 min-w-0 max-w-full">
      <span
        className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-md border text-xs ${style.bold ? 'font-semibold' : 'font-medium'} ${style.className} shrink-0`}
      >
        <Icon size={12} className="shrink-0" />
        <span>{label}</span>
      </span>
      {target && (
        <span
          className="font-mono text-xs text-[var(--studio-text-secondary)] font-medium truncate max-w-[200px] @[900px]:max-w-[340px] @[1180px]:max-w-[500px] @[1360px]:max-w-[720px] @[1540px]:max-w-none select-text"
          title={target}
        >
          {target}
        </span>
      )}
      {(retryCount ?? 0) > 0 && (
        <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-[11px] font-bold bg-teal-50 text-teal-800 border border-teal-300/60 dark:bg-teal-950/50 dark:text-teal-300 dark:border-teal-700/60 shrink-0">
          <RefreshCw size={11} className="shrink-0" />
          <span>{retryLabel ?? `重试 ${retryCount}`}</span>
        </span>
      )}
    </div>
  );
}
