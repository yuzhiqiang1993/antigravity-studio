import React, { useEffect, useMemo, useState } from 'react';
import { Check, Copy } from 'lucide-react';
import type { EditableThemeVariant } from '../../../../types/ipc';
import { useTranslation } from '../../../../i18n';
import { notify } from '../../../../stores/useNotificationStore';
import { useThemeWorkbenchStore } from '../../../../stores/useThemeWorkbenchStore';
import { parseEditedVariantJSON, serializeVariantJSON } from '../lib/draftUtils';

function PackMetaEditor() {
  const { s } = useTranslation();
  const draft = useThemeWorkbenchStore((st) => st.draft);
  const updateDraft = useThemeWorkbenchStore((st) => st.updateDraft);
  if (!draft) return null;

  return (
    <div className="space-y-2.5 rounded-xl border border-[var(--md-sys-color-outline-variant)]/70 p-3">
      <div className="text-[11px] font-semibold tracking-wide text-[var(--studio-text-muted)] uppercase">
        {s.themeWorkbenchMetaTitle}
      </div>
      <label className="block space-y-1">
        <span className="text-[11px] text-[var(--studio-text-muted)]">{s.themeWorkbenchPackId}</span>
        <input
          type="text"
          value={draft.packId}
          onChange={(e) => {
            const val = e.target.value.toLowerCase().replace(/[^a-z0-9._-]+/g, '-');
            updateDraft(
              (prev) => ({
                ...prev,
                packId: val,
                manifest: {
                  ...prev.manifest,
                  name: val,
                  slug: val,
                  uid: prev.manifest.uid?.startsWith('local/') || !prev.manifest.uid ? (val ? `local/${val}` : '') : prev.manifest.uid,
                },
              }),
              false,
            );
          }}
          spellCheck={false}
          className="w-full rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] px-2.5 py-1.5 font-mono text-[12px] text-[var(--studio-text-primary)] outline-none focus:border-[var(--md-sys-color-primary)]"
        />
      </label>
      <div className="grid grid-cols-2 gap-2">
        <label className="block space-y-1">
          <span className="text-[11px] text-[var(--studio-text-muted)]">{s.themeWorkbenchAuthor}</span>
          <input
            type="text"
            value={draft.manifest.author_name ?? ''}
            onChange={(e) => {
              const val = e.target.value;
              updateDraft((prev) => ({ ...prev, manifest: { ...prev.manifest, author_name: val } }), false);
            }}
            className="w-full rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] px-2.5 py-1.5 text-[12px] text-[var(--studio-text-primary)] outline-none focus:border-[var(--md-sys-color-primary)]"
          />
        </label>
        <label className="block space-y-1">
          <span className="text-[11px] text-[var(--studio-text-muted)]">{s.themeWorkbenchVersion}</span>
          <input
            type="text"
            value={draft.manifest.version ?? '1.0.0'}
            onChange={(e) => {
              const val = e.target.value;
              updateDraft((prev) => ({ ...prev, manifest: { ...prev.manifest, version: val } }), false);
            }}
            placeholder="1.0.0"
            className="w-full rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] px-2.5 py-1.5 font-mono text-[12px] text-[var(--studio-text-primary)] outline-none focus:border-[var(--md-sys-color-primary)]"
          />
        </label>
      </div>
      <label className="block space-y-1">
        <span className="text-[11px] text-[var(--studio-text-muted)]">{s.themeWorkbenchAuthorUrl}</span>
        <input
          type="url"
          value={draft.manifest.author_url ?? ''}
          onChange={(e) => {
            const val = e.target.value;
            updateDraft((prev) => ({ ...prev, manifest: { ...prev.manifest, author_url: val } }), false);
          }}
          placeholder="https://github.com/your-handle"
          spellCheck={false}
          className="w-full rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] px-2.5 py-1.5 font-mono text-[12px] text-[var(--studio-text-primary)] outline-none focus:border-[var(--md-sys-color-primary)]"
        />
      </label>
      <label className="block space-y-1">
        <span className="text-[11px] text-[var(--studio-text-muted)]">{s.themeWorkbenchDesc}</span>
        <textarea
          rows={2}
          value={draft.manifest.description ?? ''}
          onChange={(e) => {
            const val = e.target.value;
            updateDraft(
              (prev) => ({ ...prev, manifest: { ...prev.manifest, description: val, i18n: undefined } }),
              false,
            );
          }}
          className="w-full resize-none rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] px-2.5 py-1.5 text-[12px] text-[var(--studio-text-primary)] outline-none focus:border-[var(--md-sys-color-primary)]"
        />
      </label>
    </div>
  );
}

export const InspectorSourceTab: React.FC<{
  variant: EditableThemeVariant;
  onChangeVariant: (mutator: (v: EditableThemeVariant) => EditableThemeVariant) => void;
}> = ({ variant, onChangeVariant }) => {
  const { s, language } = useTranslation();
  const draft = useThemeWorkbenchStore((st) => st.draft);

  const canonicalJson = useMemo(() => serializeVariantJSON(variant), [variant]);
  const [jsonText, setJsonText] = useState(canonicalJson);
  const [jsonError, setJsonError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    setJsonText(canonicalJson);
    setJsonError(null);
  }, [canonicalJson]);

  if (!draft) return null;

  const handleJsonChange = (raw: string) => {
    setJsonText(raw);
    const parsed = parseEditedVariantJSON(raw, variant, language);
    if (parsed.error || !parsed.variant) {
      setJsonError(parsed.error ?? s.themeWorkbenchInvalidJson);
      return;
    }
    setJsonError(null);
    const nextVariant = parsed.variant;
    onChangeVariant(() => nextVariant);
  };

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(jsonText);
      setCopied(true);
      notify.success(s.themeWorkbenchJsonCopied);
      setTimeout(() => setCopied(false), 1600);
    } catch {
      notify.error(s.commonCopyFailed);
    }
  };

  return (
    <div className="space-y-4">
      <PackMetaEditor />

      <div className="space-y-1.5">
        <div className="flex items-center justify-between">
          <span className="text-[11px] font-semibold tracking-wide text-[var(--studio-text-muted)] uppercase">
            {s.themeWorkbenchJsonTitle} ({variant.file_name})
          </span>
          <button
            type="button"
            onClick={() => void handleCopy()}
            className="inline-flex cursor-pointer items-center gap-1 text-[11px] font-medium text-[var(--studio-text-accent)] hover:opacity-80"
          >
            {copied ? <Check size={12} /> : <Copy size={12} />}
            <span>{s.themeWorkbenchCopyJson}</span>
          </button>
        </div>

        <textarea
          value={jsonText}
          onChange={(e) => handleJsonChange(e.target.value)}
          spellCheck={false}
          rows={16}
          className="w-full rounded-xl border border-[var(--md-sys-color-outline-variant)] bg-[color-mix(in_srgb,var(--md-sys-color-background)_70%,var(--md-sys-color-surface))] p-3 font-mono text-[11px] leading-relaxed text-[var(--studio-text-primary)] outline-none focus:border-[var(--md-sys-color-primary)]"
        />
        {jsonError && <div className="text-[11px] text-[var(--md-sys-color-error)]">{jsonError}</div>}
      </div>
    </div>
  );
};
