import {
  ShieldCheck,
  Minimize2,
  Wand2,
  MessageSquarePlus,
  Bookmark,
  Braces,
  Globe,
  Image as ImageIcon,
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
import type { ActivityEndpointVisualCategory } from '../../domain/activity/endpointClassifier';

/** 端点视觉样式（对齐统一语义徽标与主题协调令牌，保持图标差异化与高对比度）。 */
const ENDPOINT_VISUAL_STYLES: Record<
  ActivityEndpointVisualCategory,
  { icon: LucideIcon; className: string; bold?: boolean }
> = {
  agent_monitoring: {
    icon: ShieldCheck,
    className: 'studio-badge-success',
    bold: true,
  },
  compression_task: {
    icon: Minimize2,
    className: 'studio-badge-info',
    bold: true,
  },
  prompt_optimize: {
    icon: Wand2,
    className: 'studio-badge-info',
    bold: true,
  },
  prompt_prediction: {
    icon: MessageSquarePlus,
    className: 'studio-badge-info',
    bold: true,
  },
  title_generation: {
    icon: Wand2,
    className: 'studio-badge-neutral',
    bold: true,
  },
  chapter_title: {
    icon: Bookmark,
    className: 'studio-badge-neutral',
    bold: true,
  },
  terminal_classifier: {
    icon: Braces,
    className: 'studio-badge-neutral',
    bold: true,
  },
  web_search: {
    icon: Globe,
    className: 'studio-badge-info',
    bold: true,
  },
  image_generation: {
    icon: ImageIcon,
    className: 'studio-badge-info',
    bold: true,
  },
  command_exec: {
    icon: Terminal,
    className: 'studio-badge-neutral',
    bold: true,
  },
  code_edit: {
    icon: Pencil,
    className: 'studio-badge-neutral',
  },
  code_search: {
    icon: Search,
    className: 'studio-badge-neutral',
  },
  file_read: {
    icon: FileText,
    className: 'studio-badge-neutral',
  },
  subagent: {
    icon: Bot,
    className: 'studio-badge-info',
    bold: true,
  },
  custom_tool: {
    icon: Puzzle,
    className: 'studio-badge-neutral',
  },
  ai_chat: {
    icon: MessageSquare,
    className: 'studio-badge-active',
    bold: true,
  },
  default: {
    icon: Globe,
    className: 'studio-badge-neutral',
  },
};

export function EndpointBadge({
  label,
  category,
  target,
  retryLabel,
}: {
  label: string;
  category: ActivityEndpointVisualCategory;
  target?: string | null;
  retryLabel?: string;
}) {
  const style = ENDPOINT_VISUAL_STYLES[category] || ENDPOINT_VISUAL_STYLES.default;
  const Icon = style.icon;
  const badgeTitle = target ? `${label}: ${target}` : label;
  return (
    <div className="flex items-center gap-1 shrink min-w-0 max-w-full">
      <span
        title={badgeTitle}
        className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-md border text-xs ${style.bold ? 'font-semibold' : 'font-medium'} ${style.className} min-w-0 max-w-full`}
      >
        <Icon size={12} className="shrink-0" />
        <span className="truncate">{label}</span>
      </span>
      {retryLabel && (
        <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded border text-[11px] font-bold studio-badge-warning shrink-0">
          <RefreshCw size={11} className="shrink-0" />
          <span>{retryLabel}</span>
        </span>
      )}
    </div>
  );
}
