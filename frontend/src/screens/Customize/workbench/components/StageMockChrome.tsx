import {
  ArrowLeft,
  ArrowRight,
  ChevronDown,
  Clock,
  Folder,
  FolderPlus,
  ListFilter,
  Lock,
  Mic,
  MoreVertical,
  PanelLeft,
  PanelRight,
  Plus,
  Search,
  Settings,
  Shield,
  Sliders,
  Sparkles,
} from 'lucide-react';
import { useTranslation } from '../../../../i18n';

export function MacTrafficLights() {
  return (
    <div className="flex items-center gap-[5px]" aria-hidden="true">
      <span className="h-[8px] w-[8px] rounded-full bg-[#ff5f57] ring-[0.5px] ring-black/15" />
      <span className="h-[8px] w-[8px] rounded-full bg-[#febc2e] ring-[0.5px] ring-black/15" />
      <span className="h-[8px] w-[8px] rounded-full bg-[#28c840] ring-[0.5px] ring-black/15" />
    </div>
  );
}

/** 折叠左侧栏时的顶部原生标题栏（1:1 还原 Antigravity App 侧栏收起态）。 */
export function AppCollapsedTopBar({ onToggleSidebar }: { onToggleSidebar?: () => void }) {
  const { s } = useTranslation();
  return (
    <div className="flex h-[32px] shrink-0 items-center justify-between px-3 select-none" style={{ color: 'var(--ag-muted)' }}>
      <div className="flex items-center gap-2.5">
        <MacTrafficLights />
        <button
          type="button"
          onClick={onToggleSidebar}
          className="cursor-pointer rounded p-0.5 hover:bg-black/5 dark:hover:bg-white/10"
          aria-label={s.themeWorkbenchToggleSidebar}
        >
          <PanelLeft size={12} />
        </button>
        <ArrowLeft size={11} className="opacity-65" />
        <ArrowRight size={11} className="opacity-40" />
        <Search size={11} className="opacity-65" />
      </div>
      <div className="flex items-center gap-2">
        <MoreVertical size={11} className="opacity-65" />
        <PanelRight size={12} className="opacity-70" />
      </div>
    </div>
  );
}

const MOCK_CONVERSATIONS = [
  { titleKey: 'themePreviewBackoff', workspace: 'acme-payments', minutes: 5, active: false },
  { titleKey: 'themePreviewLightPresets', workspace: 'antigravity-studio', minutes: 0, active: true },
  { titleKey: 'themePreviewWebhook', workspace: 'acme-payments', minutes: 0, active: false },
] as const;

/** 1:1 复刻 Antigravity App 左侧栏（坐落在整窗 sidebar 底色上，无多余竖分割线）。 */
export function AppNativeSidebar({ onToggleSidebar }: { onToggleSidebar?: () => void }) {
  const { s, t } = useTranslation();
  return (
    <aside className="flex w-[168px] shrink-0 flex-col justify-between px-2.5 pt-2 pb-2.5 text-[10.5px] select-none">
      <div className="space-y-2.5">
        <div className="flex items-center justify-between px-0.5 py-0.5" style={{ color: 'var(--ag-muted)' }}>
          <div className="flex items-center gap-2">
            <MacTrafficLights />
            <button
              type="button"
              onClick={onToggleSidebar}
              className="ml-0.5 cursor-pointer rounded p-0.5 hover:bg-black/5 dark:hover:bg-white/10"
              aria-label={s.sidebarCollapse}
            >
              <PanelLeft size={11} />
            </button>
            <ArrowLeft size={10} className="opacity-65" />
            <ArrowRight size={10} className="opacity-35" />
            <Search size={10} className="opacity-65" />
          </div>
        </div>

        <div
          className="flex items-center gap-1.5 rounded-lg border px-2.5 py-[6px] font-medium shadow-2xs"
          style={{ backgroundColor: 'var(--ag-card)', borderColor: 'var(--ag-card-border)', color: 'var(--ag-fg)' }}
        >
          <Plus size={11} style={{ color: 'var(--ag-muted)' }} />
          <span className="truncate text-[10.5px]">{s.themePreviewNewConversation}</span>
        </div>

        <div className="space-y-0.5 px-1" style={{ color: 'var(--ag-fg)' }}>
          <div className="flex items-center gap-2 rounded-md px-1.5 py-1 opacity-85">
            <Clock size={11} style={{ color: 'var(--ag-muted)' }} />
            <span>{s.themePreviewAutomations}</span>
          </div>
          <div className="flex items-center gap-2 rounded-md px-1.5 py-1 opacity-85">
            <Sliders size={11} style={{ color: 'var(--ag-muted)' }} />
            <span>{s.themePreviewCustomizations}</span>
          </div>
        </div>

        <div className="space-y-1 pt-1">
          <div className="flex items-center justify-between px-2 text-[9.5px] font-medium" style={{ color: 'var(--ag-muted)' }}>
            <span>{s.themePreviewWorkspaces}</span>
            <div className="flex items-center gap-1.5 opacity-80">
              <ListFilter size={10} />
              <FolderPlus size={10} />
            </div>
          </div>
        </div>

        <div className="space-y-1">
          <div className="flex items-center justify-between px-2 text-[9.5px] font-medium" style={{ color: 'var(--ag-muted)' }}>
            <span>{s.themePreviewConversations}</span>
            <Plus size={10} className="opacity-80" />
          </div>
          <div className="space-y-0.5">
            {MOCK_CONVERSATIONS.map((item) => (
              <div
                key={item.titleKey}
                className="rounded-lg px-2 py-1.5"
                style={
                  item.active
                    ? { backgroundColor: 'color-mix(in srgb, var(--ag-primary) 13%, transparent)' }
                    : undefined
                }
              >
                <div className="flex items-center justify-between gap-1.5">
                  <span className="truncate font-medium" style={{ color: 'var(--ag-fg)' }}>{s[item.titleKey]}</span>
                  {item.minutes ? (
                    <span className="shrink-0 text-[9px]" style={{ color: 'var(--ag-muted)' }}>{t('sessionsMinutesAgo', { count: item.minutes })}</span>
                  ) : (
                    <span
                      className="flex h-3 w-3 shrink-0 items-center justify-center rounded-full"
                      style={{ backgroundColor: 'color-mix(in srgb, var(--ag-success) 22%, transparent)' }}
                    >
                      <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: 'var(--ag-success)' }} />
                    </span>
                  )}
                </div>
                <div className="mt-0.5 flex items-center gap-1 text-[9.5px]" style={{ color: 'var(--ag-muted)' }}>
                  <Folder size={9} />
                  <span className="truncate">{item.workspace}</span>
                </div>
              </div>
            ))}
          </div>
        </div>
      </div>

      <div className="flex items-center gap-1.5 px-2 py-1 text-[10.5px]" style={{ color: 'var(--ag-fg)' }}>
        <Settings size={11} style={{ color: 'var(--ag-muted)' }} />
        <span>{s.navSettings}</span>
      </div>
    </aside>
  );
}

/** 1:1 复刻 Antigravity App 无壁纸 Home 屏的品牌渐变 A 水印图标。 */
export function AntigravityBrandWatermark() {
  return (
    <svg width="36" height="36" viewBox="0 0 40 40" fill="none" aria-hidden="true" className="opacity-85">
      <defs>
        <linearGradient id="agBrandMark" x1="8" y1="6" x2="32" y2="34" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="var(--ag-primary)" stopOpacity="0.88" />
          <stop offset="55%" stopColor="var(--ag-link)" stopOpacity="0.65" />
          <stop offset="100%" stopColor="var(--ag-primary)" stopOpacity="0.32" />
        </linearGradient>
      </defs>
      <path
        d="M20 7.5C22.4 7.5 24.3 9.2 26.2 13.6L32.8 29.2C33.8 31.6 31.4 33.7 29.1 32.1C26.2 30.1 23.6 25.4 20 25.4C16.4 25.4 13.8 30.1 10.9 32.1C8.6 33.7 6.2 31.6 7.2 29.2L13.8 13.6C15.7 9.2 17.6 7.5 20 7.5Z"
        fill="url(#agBrandMark)"
      />
    </svg>
  );
}

/** 1:1 复刻 Antigravity App 底部两段式 Composer（顶部工作区条 + 内嵌输入卡片 + 模型/模式/圆形发送钮）。 */
export function AntigravityComposer({
  mode = 'home',
  compact = false,
}: {
  mode?: 'home' | 'chat';
  compact?: boolean;
}) {
  const { s } = useTranslation();
  return (
    <div
      className="w-full rounded-[16px] border p-1 shadow-xs backdrop-blur-xs"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--ag-card) 86%, var(--ag-bg))',
        borderColor: 'var(--ag-card-border)',
      }}
    >
      {mode === 'home' && (
        <div className="flex items-center gap-2 px-2.5 pt-1 pb-1.5 text-[10px]" style={{ color: 'var(--ag-muted)' }}>
          <span className="inline-flex items-center gap-1 font-medium" style={{ color: 'var(--ag-fg)' }}>
            <Sparkles size={10} style={{ color: 'var(--ag-primary)' }} />
            <span>{s.themePreviewNewWorkspace}</span>
            <ChevronDown size={10} style={{ color: 'var(--ag-muted)' }} />
          </span>
          {!compact && (
            <>
              <span className="opacity-45">·</span>
              <span className="inline-flex items-center gap-1">
                <Folder size={9.5} />
                <span>antigravity-studio</span>
                <ChevronDown size={9.5} />
              </span>
            </>
          )}
        </div>
      )}

      <div
        className="rounded-[12px] border px-3 py-2"
        style={{ backgroundColor: 'var(--ag-card)', borderColor: 'var(--ag-border)' }}
      >
        <div className="truncate text-[11px]" style={{ color: 'var(--ag-muted)' }}>
          {mode === 'home' ? s.themePreviewAsk : s.themePreviewReply}
        </div>
        <div className="mt-2.5 flex items-center justify-between gap-2 text-[10px]">
          <div className="flex min-w-0 items-center gap-2" style={{ color: 'var(--ag-fg)' }}>
            <Plus size={12} style={{ color: 'var(--ag-muted)' }} />
            <span className="inline-flex items-center gap-1 truncate font-medium">
              <span className="truncate">Gemini 4 Neon</span>
              <ChevronDown size={10} style={{ color: 'var(--ag-muted)' }} />
            </span>
          </div>
          <div className="flex shrink-0 items-center gap-2" style={{ color: 'var(--ag-muted)' }}>
            {!compact && (
              <span className="inline-flex items-center gap-1">
                {mode === 'home' ? <Lock size={10} /> : <Shield size={10} />}
                <span>{mode === 'home' ? s.policyPresetDefault : s.themePreviewTurbo}</span>
                <ChevronDown size={9.5} />
              </span>
            )}
            {!compact && <Mic size={11} className="opacity-80" />}
            <span
              className="flex h-6 w-6 items-center justify-center rounded-full shadow-2xs"
              style={{ backgroundColor: 'var(--ag-primary)', color: 'var(--ag-primary-fg)' }}
            >
              <ArrowRight size={11} />
            </span>
          </div>
        </div>
      </div>
    </div>
  );
}

/** 官方 4% 微透底色代码块（覆盖关键 Prism 语法 + Git Diff）。 */
export function AppChatCodeSample() {
  const { s } = useTranslation();
  return (
    <div
      className="overflow-hidden rounded-xl border"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--ag-fg) 4%, transparent)',
        borderColor: 'var(--ag-border)',
      }}
    >
      <div
        className="flex items-center justify-between border-b px-3 py-1 font-mono text-[9.5px]"
        style={{ borderColor: 'var(--ag-border)', color: 'var(--ag-muted)' }}
      >
        <span>themeResolver.ts</span>
        <span>TypeScript</span>
      </div>
      <pre className="overflow-hidden p-2.5 font-mono text-[10.5px] leading-[1.55]">
        <div><span style={{ color: 'var(--ag-syn-comment)' }}>{'// '}{s.themePreviewCodeComment}</span></div>
        <div>
          <span style={{ color: 'var(--ag-syn-keyword)' }}>export function</span>{' '}
          <span style={{ color: 'var(--ag-syn-function)' }}>resolveTheme</span>
          <span style={{ color: 'var(--ag-syn-punctuation)' }}>(</span>
          <span style={{ color: 'var(--ag-syn-variable)' }}>mode</span>
          <span style={{ color: 'var(--ag-syn-operator)' }}>:</span>{' '}
          <span style={{ color: 'var(--ag-syn-className)' }}>ThemeMode</span>
          <span style={{ color: 'var(--ag-syn-punctuation)' }}>) {'{'}</span>
        </div>
        <div>
          {'  '}
          <span style={{ color: 'var(--ag-syn-keyword)' }}>const</span>{' '}
          <span style={{ color: 'var(--ag-syn-constant)' }}>minRatio</span>{' '}
          <span style={{ color: 'var(--ag-syn-operator)' }}>=</span>{' '}
          <span style={{ color: 'var(--ag-syn-number)' }}>4.5</span>
          <span style={{ color: 'var(--ag-syn-punctuation)' }}>;</span>{' '}
          <span style={{ color: 'var(--ag-syn-keyword)' }}>return</span>{' '}
          <span style={{ color: 'var(--ag-syn-string)' }}>&quot;sakura-washi&quot;</span>
          <span style={{ color: 'var(--ag-syn-punctuation)' }}>;</span>
        </div>
        <div style={{ color: 'var(--ag-syn-deleted)' }}>- opacity: 0.95, rendering: &quot;auto&quot;</div>
        <div style={{ color: 'var(--ag-syn-inserted)' }}>+ opacity: 0.96, match: /^#[0-9a-f]{'{6}'}$/i</div>
        <div><span style={{ color: 'var(--ag-syn-punctuation)' }}>{'}'}</span></div>
      </pre>
    </div>
  );
}
