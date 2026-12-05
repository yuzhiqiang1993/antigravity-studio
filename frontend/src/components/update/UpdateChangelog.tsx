import React, { useEffect, useMemo, useState } from 'react';
import { useTranslation } from '../../i18n';
import { StudioSegmented } from '../ui/StudioSegmented';
import { parseBilingualChangelog, parseInlineMarkdown, parseMarkdownBlocks } from '../../domain/update/updatePresentation';

function renderInlineNodes(text: string): React.ReactNode {
  return parseInlineMarkdown(text).map((seg, idx) => {
    if (seg.type === 'bold') {
      return (
        <strong key={idx} className="font-semibold text-[var(--studio-text-primary)]">
          {seg.text}
        </strong>
      );
    }
    if (seg.type === 'code') {
      return (
        <code
          key={idx}
          className="rounded px-1.5 py-0.5 font-mono text-[11px] text-[var(--studio-text-accent)]"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 12%, transparent)',
          }}
        >
          {seg.text}
        </code>
      );
    }
    return <React.Fragment key={idx}>{seg.text}</React.Fragment>;
  });
}

export function UpdateChangelog({ notes }: { notes: string }) {
  const { s, language } = useTranslation();
  const changelog = useMemo(
    () => parseBilingualChangelog(notes),
    [notes],
  );
  const [lang, setLang] = useState<'zh' | 'en'>(() => {
    if (language === 'en-US') return 'en';
    if (language === 'zh-CN') return 'zh';
    return typeof navigator !== 'undefined' && navigator.language.toLowerCase().startsWith('zh')
      ? 'zh'
      : 'en';
  });
  useEffect(() => {
    if (language === 'en-US') setLang('en');
    else if (language === 'zh-CN') setLang('zh');
  }, [language]);
  const displayChangelog = changelog.hasBilingual
    ? (lang === 'zh' ? changelog.zh : changelog.en) || changelog.raw
    : changelog.raw;
  const changelogBlocks = useMemo(
    () => parseMarkdownBlocks(displayChangelog),
    [displayChangelog],
  );
  return (
    <>
      <div className="mt-4 flex items-center justify-between gap-2">
        <span className="text-sm font-semibold">{s.updateDialogChangelogTitle}</span>
        {changelog.hasBilingual && (
          <StudioSegmented<'zh' | 'en'>
            size="xs"
            value={lang}
            onChange={setLang}
            options={[
              { value: 'zh', label: s.updateDialogTabZh },
              { value: 'en', label: s.updateDialogTabEn },
            ]}
          />
        )}
      </div>

      <div
        className="mt-2 min-h-[120px] max-h-[230px] flex-1 overflow-y-auto rounded-xl border p-3.5 text-[13px] leading-relaxed"
        style={{
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 50%, transparent)',
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 35%, transparent)',
          color: 'var(--studio-text-secondary)',
        }}
      >
        {changelogBlocks.length === 0 ? (
          <p className="text-xs text-[var(--studio-text-muted)]">{s.updateDialogNoChangelog}</p>
        ) : (
          <div className="space-y-2">
            {changelogBlocks.map((block, idx) => {
              if (block.type === 'heading') {
                return (
                  <h4
                    key={idx}
                    className={`font-bold text-[var(--studio-text-primary)] ${
                      idx === 0 ? '' : 'pt-1.5'
                    } ${block.level <= 2 ? 'text-[13px]' : 'text-xs'}`}
                  >
                    {block.text}
                  </h4>
                );
              }
              if (block.type === 'list') {
                return (
                  <ul key={idx} className="list-disc space-y-1 pl-4 text-xs leading-relaxed">
                    {block.items.map((item, itemIdx) => (
                      <li key={itemIdx}>{renderInlineNodes(item)}</li>
                    ))}
                  </ul>
                );
              }
              return (
                <p key={idx} className="text-xs leading-relaxed">
                  {renderInlineNodes(block.text)}
                </p>
              );
            })}
          </div>
        )}
      </div>
    </>
  );
}
