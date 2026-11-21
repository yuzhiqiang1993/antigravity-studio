import React from 'react';
import { Search, X } from 'lucide-react';
import { clsx } from 'clsx';
import type { ActivityFilterFacet, AppConfig, SessionItem } from '../../types/ipc';
import { StudioCheckbox } from '../../components/StudioCheckbox';

export const STATUS_CONFIG: Record<string, { label: string; desc: string; dotClass: string }> = {
  success: { label: '成功', desc: '正常完成', dotClass: 'bg-[var(--studio-badge-success-dot)]' },
  failed: { label: '失败', desc: '报错或中断', dotClass: 'bg-[var(--studio-badge-error-dot)]' },
  pending: { label: '请求中', desc: '正在处理中', dotClass: 'bg-[var(--studio-badge-active-dot)] studio-dot-gentle' },
  retried: { label: '有重试', desc: '触发过换号重试', dotClass: 'bg-[var(--studio-badge-warning-dot)]' },
};

export const SOURCE_LABELS: Record<string, { label: string; desc: string }> = {
  vscode: { label: 'VS Code', desc: '插件扩展' },
  app: { label: 'Antigravity App', desc: '独立桌面端' },
  ide: { label: 'Antigravity IDE', desc: '集成开发环境' },
  cli: { label: 'Antigravity CLI', desc: '终端命令行' },
  cursor: { label: 'Cursor', desc: '编辑器接入' },
  windsurf: { label: 'Windsurf', desc: '编辑器接入' },
};

export function getModelFamily(modelId: string): { name: string; badgeClass: string } {
  const lower = modelId.toLowerCase();
  if (lower.includes('gemini') || lower.includes('argon')) {
    return { name: 'Gemini', badgeClass: 'studio-badge-info' };
  }
  if (lower.includes('claude')) {
    return { name: 'Claude', badgeClass: 'studio-badge-warning' };
  }
  if (lower.includes('gpt') || lower.includes('o1') || lower.includes('o3') || lower.includes('o4') || lower.includes('openai')) {
    return { name: 'OpenAI', badgeClass: 'studio-badge-success' };
  }
  if (lower.includes('deepseek')) {
    return { name: 'DeepSeek', badgeClass: 'studio-badge-active' };
  }
  if (lower.includes('glm')) {
    return { name: 'GLM', badgeClass: 'studio-badge-info' };
  }
  if (lower.includes('qwen')) {
    return { name: 'Qwen', badgeClass: 'studio-badge-neutral' };
  }
  return { name: 'Model', badgeClass: 'studio-badge-neutral' };
}

/** 深度美化并解析模型选项，彻底消除内部 raw id（如 byok-gemini-4-argon-85033c7b-high）。 */
export function resolveModelPresentation(
  rawModelId: string,
  config: AppConfig | null,
  en = false
): { displayName: string; family: { name: string; badgeClass: string }; sourceDesc: string } {
  const raw = rawModelId.trim();
  let displayName = '';
  let providerName = '';

  // 1. 优先从配置的反向路由变体反查
  const variant = config?.model_route_variants?.find(
    (v) => v.catalog_model_id === raw || v.variant_id === raw || v.runtime_model_id === raw
  );
  if (variant) {
    displayName = variant.display_name?.trim() || '';
    if (variant.binding_id) {
      const b = config?.provider_model_bindings?.find((item) => item.binding_id === variant.binding_id);
      if (b?.provider_config_id) {
        providerName = config?.providers?.find((p) => p.id === b.provider_config_id)?.name || '';
      }
    }
  }

  // 2. 尝试从服务商绑定中反查
  if (!displayName) {
    const binding = config?.provider_model_bindings?.find(
      (b) => b.binding_id === raw || b.provider_model_id === raw
    );
    if (binding) {
      displayName = binding.display_name?.trim() || '';
      if (binding.provider_config_id) {
        providerName = config?.providers?.find((p) => p.id === binding.provider_config_id)?.name || '';
      }
    }
  }

  // 3. 语法清洗与友好格式化
  if (!displayName) {
    let cleaned = raw;
    // 剥离 byok- 与哈希后缀
    cleaned = cleaned.replace(/^byok-auto-/i, '').replace(/^byok-/i, '');
    cleaned = cleaned.replace(/-[0-9a-fA-F]{8}(-[a-z0-9]+)?$/i, (_match, suffix) => suffix || '');

    let tierNote = '';
    if (cleaned.endsWith('-tiered')) {
      cleaned = cleaned.replace(/-tiered$/, '');
      tierNote = en ? ' (Tiered)' : ' (分档)';
    }

    cleaned = cleaned
      .replace(/-high$/i, ' (High)')
      .replace(/-max$/i, ' (Max)')
      .replace(/-medium$/i, ' (Medium)')
      .replace(/-low$/i, ' (Low)');

    // 格式化已知厂商
    cleaned = cleaned
      .replace(/\bgemini\b/gi, 'Gemini')
      .replace(/\bclaude\b/gi, 'Claude')
      .replace(/\bgpt\b/gi, 'GPT')
      .replace(/\bdeepseek\b/gi, 'DeepSeek')
      .replace(/\bglm\b/gi, 'GLM')
      .replace(/\bqwen\b/gi, 'Qwen')
      .replace(/-/g, ' ');

    displayName = cleaned + tierNote;
  }

  const isByok = raw.startsWith('byok-') || Boolean(providerName);
  const sourceDesc = isByok
    ? providerName
      ? `${providerName} · BYOK`
      : 'BYOK 自定义'
    : (en ? 'Official' : '官方通道');

  return {
    displayName,
    family: getModelFamily(raw),
    sourceDesc,
  };
}

/** 深度美化并解析会话选项，优先使用后端或本地真实标题并折叠子代理。 */
export function resolveSessionPresentation(
  item: ActivityFilterFacet,
  sessions: SessionItem[],
  en = false
): { title: string; subtitle: string; hasTitle: boolean } {
  const found = sessions.find((s) => s.id === item.key);
  const title = item.label?.trim() || found?.title?.trim() || '';
  const workspace = found?.workspace_name;

  if (title) {
    return {
      title,
      subtitle: workspace
        ? `${workspace} · ${item.key.slice(0, 8)}...`
        : `${en ? 'Session' : '会话'} · ${item.key.slice(0, 12)}...`,
      hasTitle: true,
    };
  }

  const shortId = item.key.slice(0, 8);
  return {
    title: workspace
      ? `${workspace} · ${en ? 'Session' : '会话'} (${shortId})`
      : `${en ? 'Session' : '未命名会话'} (${shortId})`,
    subtitle: `ID: ${item.key.slice(0, 18)}...`,
    hasTitle: false,
  };
}

export interface SidebarTabItemProps {
  active: boolean;
  onClick: () => void;
  icon: React.ReactNode;
  label: string;
  count: number;
}

export const SidebarTabItem: React.FC<SidebarTabItemProps> = ({ active, onClick, icon, label, count }) => (
  <button
    type="button"
    onClick={onClick}
    className={clsx(
      'w-full flex items-center justify-between p-2.5 rounded-lg text-xs font-medium transition-all cursor-pointer text-left',
      active
        ? 'bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)] font-semibold shadow-2xs'
        : 'text-[var(--studio-text-secondary)] hover:bg-black/5 dark:hover:bg-white/5 hover:text-[var(--studio-text-primary)]'
    )}
  >
    <div className="flex items-center gap-2 min-w-0">
      <span className={clsx(active ? 'text-[var(--md-sys-color-on-primary-container)]' : 'text-[var(--studio-text-muted)]')}>
        {icon}
      </span>
      <span className="truncate">{label}</span>
    </div>
    {count > 0 && (
      <span
        className={clsx(
          'size-4.5 rounded-full text-[10px] font-bold flex items-center justify-center shrink-0 tabular-nums',
          active
            ? 'bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)]'
            : 'bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)]'
        )}
      >
        {count}
      </span>
    )}
  </button>
);

export interface CategoryHeaderProps {
  title: string;
  subtitle: string;
  search: string;
  onSearchChange: (val: string) => void;
  searchPlaceholder: string;
  selectedCount: number;
  totalCount: number;
  onSelectAll: () => void;
  onClear: () => void;
}

export const CategoryHeader: React.FC<CategoryHeaderProps> = ({
  title,
  subtitle,
  search,
  onSearchChange,
  searchPlaceholder,
  selectedCount,
  totalCount,
  onSelectAll,
  onClear,
}) => (
  <div className="space-y-2 pb-2.5 border-b border-[var(--md-sys-color-outline-variant)]/30 mb-2">
    <div className="flex items-center justify-between">
      <div>
        <h4 className="text-xs font-bold text-[var(--studio-text-primary)] leading-tight">{title}</h4>
        <p className="text-[11px] text-[var(--studio-text-muted)] mt-0.5">{subtitle}</p>
      </div>
      <div className="flex items-center gap-2">
        {totalCount > 0 && (
          <button
            type="button"
            onClick={onSelectAll}
            className="text-[11px] text-[var(--studio-text-accent)] hover:underline cursor-pointer font-medium"
          >
            全选
          </button>
        )}
        {selectedCount > 0 && (
          <button
            type="button"
            onClick={onClear}
            className="text-[11px] text-[var(--studio-status-destructive,#B91C1C)] hover:underline cursor-pointer font-medium"
          >
            清空本类 ({selectedCount})
          </button>
        )}
      </div>
    </div>

    <div className="relative flex items-center">
      <Search size={13} className="absolute left-2.5 text-[var(--studio-text-muted)] pointer-events-none" />
      <input
        type="text"
        value={search}
        onChange={(e) => onSearchChange(e.target.value)}
        placeholder={searchPlaceholder}
        className="h-7 w-full rounded-lg border border-[var(--md-sys-color-outline-variant)]/50 bg-[var(--md-sys-color-surface-container-highest)]/30 pl-8 pr-7 text-xs text-[var(--studio-text-primary)] placeholder-[var(--studio-text-muted)] focus:border-[var(--md-sys-color-primary)] focus:bg-[var(--md-sys-color-surface)] focus:outline-none transition-colors"
      />
      {search.trim().length > 0 && (
        <button
          type="button"
          onClick={() => onSearchChange('')}
          className="absolute right-2 text-[var(--studio-text-muted)] hover:text-[var(--studio-text-primary)] cursor-pointer"
        >
          <X size={12} />
        </button>
      )}
    </div>
  </div>
);

export interface FacetItemRowProps {
  checked: boolean;
  onToggle: () => void;
  icon?: React.ReactNode;
  title: string;
  subtitle?: string;
  count: number;
}

export const FacetItemRow: React.FC<FacetItemRowProps> = ({ checked, onToggle, icon, title, subtitle, count }) => (
  <div
    onClick={onToggle}
    className={clsx(
      'group flex items-center justify-between p-2 rounded-lg cursor-pointer select-none transition-all border',
      checked
        ? 'bg-[var(--md-sys-color-primary-container)]/30 border-[var(--md-sys-color-primary)]/40 text-[var(--studio-text-primary)] shadow-2xs'
        : 'bg-[var(--md-sys-color-surface-container-lowest)]/40 hover:bg-black/5 dark:hover:bg-white/5 border-transparent text-[var(--studio-text-secondary)]'
    )}
  >
    <div className="flex items-center gap-2.5 min-w-0 flex-1 pr-2">
      <StudioCheckbox checked={checked} onChange={onToggle} size={15} />
      {icon && <div className="shrink-0 flex items-center">{icon}</div>}
      <div className="flex flex-col min-w-0">
        <span
          className={clsx(
            'text-xs truncate font-medium',
            checked ? 'text-[var(--studio-text-primary)] font-semibold' : 'group-hover:text-[var(--studio-text-primary)]'
          )}
          title={title}
        >
          {title}
        </span>
        {subtitle && (
          <span className="text-[10.5px] text-[var(--studio-text-muted)] truncate font-mono">
            {subtitle}
          </span>
        )}
      </div>
    </div>

    <span
      className={clsx(
        'shrink-0 rounded px-1.5 py-0.5 font-mono text-[10px] tabular-nums transition-colors',
        checked
          ? 'bg-[var(--md-sys-color-primary)] text-white font-bold'
          : 'bg-[var(--md-sys-color-surface-container-highest)]/60 text-[var(--studio-text-muted)] group-hover:text-[var(--studio-text-primary)]'
      )}
    >
      {count.toLocaleString()}
    </span>
  </div>
);

export const EmptyFacetHint: React.FC<{ message?: string }> = ({ message = '暂无匹配项' }) => (
  <div className="py-8 flex flex-col items-center justify-center text-xs text-[var(--studio-text-muted)] gap-1">
    <span>{message}</span>
  </div>
);
