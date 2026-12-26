import defaults from '../../studioDefaults.json' with { type: 'json' };
import React, { useEffect, useMemo, useState } from 'react';
import { ArrowUp, Check, ChevronDown, ChevronRight, Globe, Plus, RotateCcw, X } from 'lucide-react';
import { useTranslation } from '../../i18n';
import { useBrowserProfileStore } from '../../stores/useBrowserProfileStore';
import { notify } from '../../stores/useNotificationStore';
import { readErrorMessage } from '../../utils/errorMessage';
import { StudioButton } from '../ui/StudioButton';
import { StudioTextField } from '../ui/StudioTextField';

const DEFAULT_LAUNCH_URL = defaults.BrowserLaunchURL;
const MAX_LAUNCH_URLS = defaults.MaxBrowserLaunchURLs;

interface LaunchUrlPreset {
  url: string;
  labelKey:
    | 'browserLaunchUrlsPresetGoogle'
    | 'browserLaunchUrlsPresetGmail'
    | 'browserLaunchUrlsPresetIPPure'
    | 'browserLaunchUrlsPresetGoogleAccount';
}

const LAUNCH_URL_PRESETS: readonly LaunchUrlPreset[] = [
  { url: DEFAULT_LAUNCH_URL, labelKey: 'browserLaunchUrlsPresetGoogle' },
  { url: 'https://mail.google.com/', labelKey: 'browserLaunchUrlsPresetGmail' },
  { url: 'https://ippure.com/IP-Outbound-Detect', labelKey: 'browserLaunchUrlsPresetIPPure' },
  { url: 'https://myaccount.google.com/', labelKey: 'browserLaunchUrlsPresetGoogleAccount' },
];

function formatShortUrlLabel(raw: string): string {
  try {
    const parsed = new URL(raw);
    const host = parsed.hostname.replace(/^www\./, '');
    const path = parsed.pathname && parsed.pathname !== '/' ? parsed.pathname : '';
    const shortPath = path.length > 18 ? `${path.slice(0, 18)}…` : path;
    return `${host}${shortPath}`;
  } catch {
    return raw;
  }
}

function normalizeUserUrlInput(raw: string): string | null {
  const trimmed = raw.trim();
  if (!trimmed) return null;
  const candidate = /^[a-zA-Z][a-zA-Z0-9+.-]*:\/\//.test(trimmed) ? trimmed : `https://${trimmed}`;
  try {
    const parsed = new URL(candidate);
    if ((parsed.protocol !== 'http:' && parsed.protocol !== 'https:') || !parsed.hostname) return null;
    return candidate;
  } catch {
    return null;
  }
}

function sameUrlList(a: string[], b: string[]): boolean {
  return a.length === b.length && a.every((item, i) => item === b[i]);
}

function LaunchUrlsPresetRow({
  draft,
  onToggle,
}: {
  draft: string[];
  onToggle: (url: string) => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      <span className="mr-0.5 text-[11px] font-medium text-[var(--studio-text-muted)]">
        {s.browserLaunchUrlsPresetsLabel}
      </span>
      {LAUNCH_URL_PRESETS.map((preset) => {
        const active = draft.includes(preset.url);
        return (
          <button
            key={preset.url}
            type="button"
            onClick={() => onToggle(preset.url)}
            className="inline-flex cursor-pointer items-center gap-1 rounded-full border px-2.5 py-0.5 text-[11px] font-medium transition-colors"
            style={
              active
                ? {
                    backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 13%, transparent)',
                    borderColor: 'color-mix(in srgb, var(--md-sys-color-primary) 38%, transparent)',
                    color: 'var(--md-sys-color-primary)',
                  }
                : {
                    backgroundColor: 'var(--studio-bg-card)',
                    borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
                    color: 'var(--studio-text-secondary)',
                  }
            }
          >
            {active ? <Check size={11} /> : <Plus size={11} />}
            <span>{s[preset.labelKey]}</span>
          </button>
        );
      })}
    </div>
  );
}

function LaunchUrlsSelectedList({
  draft,
  onMoveUp,
  onRemove,
}: {
  draft: string[];
  onMoveUp: (index: number) => void;
  onRemove: (url: string) => void;
}) {
  return (
    <div className="flex flex-col gap-1">
      {draft.map((url, idx) => (
        <div
          key={url}
          className="flex items-center justify-between gap-2 rounded-lg border px-2.5 py-1.5 text-[11.5px]"
          style={{
            backgroundColor: 'var(--studio-bg-card)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 48%, transparent)',
          }}
        >
          <div className="flex min-w-0 flex-1 items-center gap-2">
            <span className="w-4 shrink-0 text-center font-mono text-[10.5px] text-[var(--studio-text-muted)]">
              {idx + 1}
            </span>
            <span className="truncate font-mono text-[11.5px] text-[var(--studio-text-primary)]" title={url}>
              {url}
            </span>
          </div>
          <div className="flex shrink-0 items-center gap-0.5">
            {idx > 0 && (
              <button
                type="button"
                onClick={() => onMoveUp(idx)}
                className="flex h-6 w-6 cursor-pointer items-center justify-center rounded-md text-[var(--studio-text-muted)] hover:bg-black/5 hover:text-[var(--studio-text-primary)] dark:hover:bg-white/10"
              >
                <ArrowUp size={12} />
              </button>
            )}
            <button
              type="button"
              disabled={draft.length <= 1}
              onClick={() => onRemove(url)}
              className="flex h-6 w-6 cursor-pointer items-center justify-center rounded-md text-[var(--studio-text-muted)] hover:bg-black/5 hover:text-[var(--studio-danger)] disabled:cursor-not-allowed disabled:opacity-35 dark:hover:bg-white/10"
            >
              <X size={12} />
            </button>
          </div>
        </div>
      ))}
    </div>
  );
}

function LaunchUrlsExpandedBody({
  draft,
  input,
  dirty,
  isDefault,
  saving,
  onChangeInput,
  onTogglePreset,
  onMoveUp,
  onRemove,
  onAddCustom,
  onResetDefault,
  onSave,
}: {
  draft: string[];
  input: string;
  dirty: boolean;
  isDefault: boolean;
  saving: boolean;
  onChangeInput: (v: string) => void;
  onTogglePreset: (url: string) => void;
  onMoveUp: (idx: number) => void;
  onRemove: (url: string) => void;
  onAddCustom: () => void;
  onResetDefault: () => void;
  onSave: () => void;
}) {
  const { s } = useTranslation();
  return (
    <div
      className="mt-2.5 flex flex-col gap-2.5 border-t pt-2.5"
      style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 40%, transparent)' }}
    >
      <p className="text-[11px] text-[var(--studio-text-muted)]">{s.browserLaunchUrlsDesc}</p>
      <LaunchUrlsPresetRow draft={draft} onToggle={onTogglePreset} />
      <LaunchUrlsSelectedList draft={draft} onMoveUp={onMoveUp} onRemove={onRemove} />
      <div className="flex flex-wrap items-center gap-1.5">
        <div className="min-w-[200px] flex-1">
          <StudioTextField
            value={input}
            onValueChange={onChangeInput}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault();
                onAddCustom();
              }
            }}
            placeholder={s.browserLaunchUrlsAddPlaceholder}
            height={32}
            fontSize={11.5}
          />
        </div>
        <StudioButton type="button" size="sm" variant="outlined" icon={<Plus size={12} />} onClick={onAddCustom}>
          {s.browserLaunchUrlsAddBtn}
        </StudioButton>
        {!isDefault && (
          <StudioButton
            type="button"
            size="sm"
            variant="text"
            icon={<RotateCcw size={12} />}
            disabled={saving}
            onClick={onResetDefault}
          >
            {s.browserLaunchUrlsResetDefault}
          </StudioButton>
        )}
        <StudioButton type="button" size="sm" variant="primary" loading={saving} disabled={!dirty} onClick={onSave}>
          {s.commonSave}
        </StudioButton>
      </div>
    </div>
  );
}

function LaunchUrlsSummaryHeader({
  savedUrls,
  expanded,
  onToggle,
}: {
  savedUrls: string[];
  expanded: boolean;
  onToggle: () => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <button
        type="button"
        onClick={onToggle}
        className="flex min-w-0 flex-1 cursor-pointer items-center gap-2 text-left"
      >
        <span className="shrink-0 text-[var(--studio-text-muted)]">
          {expanded ? <ChevronDown size={13} /> : <ChevronRight size={13} />}
        </span>
        <Globe size={13} className="shrink-0 text-[var(--studio-text-accent)]" />
        <span className="shrink-0 text-[12px] font-medium text-[var(--studio-text-primary)]">
          {s.browserLaunchUrlsLabel}
        </span>
        <div className="flex min-w-0 flex-wrap items-center gap-1">
          {savedUrls.map((url) => (
            <span
              key={url}
              className="max-w-[180px] truncate rounded-md bg-black/5 px-1.5 py-0.5 font-mono text-[10.5px] text-[var(--studio-text-secondary)] dark:bg-white/10"
              title={url}
            >
              {formatShortUrlLabel(url)}
            </span>
          ))}
        </div>
      </button>
      <StudioButton type="button" size="xs" variant="text" onClick={onToggle}>
        {expanded ? s.browserLaunchUrlsCollapse : s.browserLaunchUrlsEdit}
      </StudioButton>
    </div>
  );
}

/** 主动拉起浏览器窗口时的默认启动网址配置条（默认 Google 首页，支持预设一键开关与自定义多网址）。 */
export const BrowserLaunchUrlsBar: React.FC<{ compact?: boolean }> = ({ compact = false }) => {
  const { s, t } = useTranslation();
  const snapshot = useBrowserProfileStore((st) => st.snapshot);
  const setLaunchURLs = useBrowserProfileStore((st) => st.setLaunchURLs);
  const savedUrls = useMemo(
    () => (snapshot?.launch_urls?.length ? snapshot.launch_urls : [DEFAULT_LAUNCH_URL]),
    [snapshot?.launch_urls],
  );
  const [expanded, setExpanded] = useState(false);
  const [draft, setDraft] = useState<string[]>(savedUrls);
  const [input, setInput] = useState('');
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    setDraft(savedUrls);
  }, [savedUrls]);

  const togglePreset = (url: string) => {
    setDraft((prev) => {
      if (prev.includes(url)) return prev.length > 1 ? prev.filter((item) => item !== url) : prev;
      if (prev.length >= MAX_LAUNCH_URLS) {
        notify.warning(s.browserLaunchUrlsMaxHint);
        return prev;
      }
      return [...prev, url];
    });
  };

  const handleAddCustom = () => {
    const normalized = normalizeUserUrlInput(input);
    if (!normalized) { notify.warning(s.browserLaunchUrlsInvalidUrl); return; }
    if (draft.includes(normalized)) { setInput(''); return; }
    if (draft.length >= MAX_LAUNCH_URLS) { notify.warning(s.browserLaunchUrlsMaxHint); return; }
    setDraft((prev) => [...prev, normalized]);
    setInput('');
  };

  const handleSave = async (nextUrls: string[]) => {
    setSaving(true);
    try {
      await setLaunchURLs(nextUrls);
      notify.success(s.browserToastLaunchUrlsSaved);
    } catch (err: unknown) {
      notify.error(t('browserToastActionFailed', { error: readErrorMessage(err) || s.commonUnknownError }));
    } finally {
      setSaving(false);
    }
  };

  return (
    <div
      className={`rounded-xl border transition-colors ${compact ? 'px-3 py-2' : 'px-3.5 py-2.5'}`}
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 28%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 48%, transparent)',
      }}
    >
      <LaunchUrlsSummaryHeader savedUrls={savedUrls} expanded={expanded} onToggle={() => setExpanded((v) => !v)} />

      {expanded && (
        <LaunchUrlsExpandedBody
          draft={draft}
          input={input}
          dirty={!sameUrlList(draft, savedUrls)}
          isDefault={draft.length === 1 && draft[0] === DEFAULT_LAUNCH_URL}
          saving={saving}
          onChangeInput={setInput}
          onTogglePreset={togglePreset}
          onMoveUp={(idx) =>
            setDraft((prev) => {
              if (idx <= 0) return prev;
              const next = [...prev];
              [next[idx - 1], next[idx]] = [next[idx], next[idx - 1]];
              return next;
            })
          }
          onRemove={(url) => setDraft((prev) => (prev.length > 1 ? prev.filter((item) => item !== url) : prev))}
          onAddCustom={handleAddCustom}
          onResetDefault={() => void handleSave([DEFAULT_LAUNCH_URL])}
          onSave={() => void handleSave(draft)}
        />
      )}
    </div>
  );
};
