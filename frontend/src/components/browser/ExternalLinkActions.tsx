import type { ReactNode } from 'react';
import { Check, Copy } from 'lucide-react';
import { isMyGo } from 'mygo-runtime';
import { useTranslation } from '../../i18n';
import { useCopyFeedback } from '../../hooks/useCopyFeedback';
import { useBrowserProfileStore } from '../../stores/useBrowserProfileStore';

export function openDefaultLink(url: string) {
  if (isMyGo()) {
    void useBrowserProfileStore.getState().openExternalUrl(url, { silentSuccess: true });
  } else if (/^https?:\/\//i.test(url)) {
    window.open(url, '_blank', 'noopener,noreferrer');
  }
}

/** 打开和复制各自响应点击，复制不会触发浏览器或验证轮询。 */
export function ExternalLinkActions({
  url, label, children, className, title, onOpen = openDefaultLink,
}: {
  url: string;
  label: string;
  children: ReactNode;
  className: string;
  title?: string;
  onOpen?: (url: string) => void;
}) {
  return (
    <span className="inline-flex shrink-0 items-center gap-0.5" onClick={(event) => event.stopPropagation()}>
      {onOpen === openDefaultLink && !isMyGo() && /^https?:\/\//i.test(url) ? (
        <a href={url} target="_blank" rel="noopener noreferrer" title={title} className={className}>
          {children}
        </a>
      ) : (
        <button type="button" title={title} onClick={() => onOpen(url)} className={className}>
          {children}
        </button>
      )}
      <CopyLinkButton url={url} label={label} />
    </span>
  );
}

export function CopyLinkButton({ url, label }: { url: string; label: string }) {
  const { t } = useTranslation();
  const { copiedKey, triggerCopy } = useCopyFeedback();
  const copyLabel = copiedKey === url ? t('commonCopied') : t('browserCopyNamedLink', { label });
  return (
    <button
      type="button"
      aria-label={copyLabel}
      title={copyLabel}
      onClick={(event) => {
        event.stopPropagation();
        void triggerCopy(url, url, t('commonCopied'));
      }}
      className="inline-flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-md text-[var(--studio-text-secondary)] hover:bg-[var(--md-sys-color-surface-container-high)]"
    >
      {copiedKey === url ? <Check size={12} /> : <Copy size={12} />}
    </button>
  );
}
