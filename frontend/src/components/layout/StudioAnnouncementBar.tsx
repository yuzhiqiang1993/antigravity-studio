import React, { useEffect, useState } from 'react';
import { clsx } from 'clsx';
import { AlertTriangle, ExternalLink, Info, Megaphone, X } from 'lucide-react';
import { isMyGo } from 'mygo-runtime';
import type { StudioAnnouncement } from '../../types/ipc';
import { useTranslation } from '../../i18n';
import { StudioApi } from '../../ipc/bindings';
import { titleBarRightSafePadding } from '../../utils/windowControls';

const DISMISSED_STORAGE_KEY = 'studio:dismissed_announcements:v1';

function readDismissedKeys(): Set<string> {
  try {
    const raw = window.localStorage.getItem(DISMISSED_STORAGE_KEY);
    if (!raw) return new Set();
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? new Set(parsed.filter((x): x is string => typeof x === 'string')) : new Set();
  } catch {
    return new Set();
  }
}

function saveDismissedKey(token: string) {
  try {
    const next = readDismissedKeys();
    next.add(token);
    const trimmed = Array.from(next).slice(-40);
    window.localStorage.setItem(DISMISSED_STORAGE_KEY, JSON.stringify(trimmed));
  } catch {
    // 忽略受限环境下的本地存储失败
  }
}

function dismissToken(item: StudioAnnouncement): string {
  return `${item.id}:${item.updated_at}`;
}

/**
 * 全局轻量系统公告横幅：仅在后端存在面向当前版本/系统的生效公告时渲染，无公告时零占位。
 */
export const StudioAnnouncementBar: React.FC = () => {
  const { s, language } = useTranslation();
  const [items, setItems] = useState<StudioAnnouncement[]>([]);
  const [dismissed, setDismissed] = useState<Set<string>>(() => readDismissedKeys());

  useEffect(() => {
    if (!isMyGo()) return;
    let active = true;
    const timer = window.setTimeout(() => {
      void StudioApi.getStudioAnnouncements().then((rows) => {
        if (active && Array.isArray(rows)) setItems(rows);
      });
    }, 1200);
    return () => {
      active = false;
      window.clearTimeout(timer);
    };
  }, [language]);

  const current = items.find((item) => !item.dismissible || !dismissed.has(dismissToken(item)));
  if (!current) return null;

  const toneClass =
    current.level === 'important'
      ? 'border-rose-500/30 bg-rose-500/10 text-rose-700 dark:text-rose-200'
      : current.level === 'warning'
        ? 'border-amber-500/35 bg-amber-500/10 text-amber-800 dark:text-amber-200'
        : 'border-[var(--md-sys-color-primary)]/25 bg-[var(--md-sys-color-primary-container)]/45 text-[var(--studio-text-primary)]';

  const Icon = current.level === 'important' ? Megaphone : current.level === 'warning' ? AlertTriangle : Info;

  const handleDismiss = () => {
    const tok = dismissToken(current);
    saveDismissedKey(tok);
    setDismissed((prev) => new Set(prev).add(tok));
  };

  return (
    <div
      role="status"
      className={clsx(
        'mx-5 mt-2.5 flex shrink-0 items-center justify-between gap-3 rounded-xl border px-3.5 py-2 text-[12px] shadow-2xs',
        toneClass,
      )}
      style={{ marginRight: titleBarRightSafePadding('1.25rem') }}
    >
      <div className="flex min-w-0 flex-1 items-center gap-2">
        <Icon size={14} className="shrink-0 opacity-90" />
        <div className="min-w-0 truncate">
          <span className="font-semibold">{current.title}</span>
          {current.body && <span className="ml-2 opacity-85">{current.body}</span>}
        </div>
      </div>

      <div className="flex shrink-0 items-center gap-2">
        {current.action_url && (
          <button
            type="button"
            onClick={() => void StudioApi.openExternalURL(current.action_url!)}
            className="inline-flex cursor-pointer items-center gap-1 rounded-lg border border-current/25 px-2 py-0.5 text-[11px] font-medium transition-opacity hover:opacity-80"
          >
            <span>{current.action_label || current.title}</span>
            <ExternalLink size={11} />
          </button>
        )}
        {current.dismissible && (
          <button
            type="button"
            onClick={handleDismiss}
            aria-label={s.commonClose}
            className="inline-flex h-5 w-5 cursor-pointer items-center justify-center rounded-md opacity-70 transition-opacity hover:opacity-100"
          >
            <X size={13} />
          </button>
        )}
      </div>
    </div>
  );
};
