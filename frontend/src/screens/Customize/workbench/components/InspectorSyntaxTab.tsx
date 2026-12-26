import React, { useState } from 'react';
import { ChevronDown, ChevronRight } from 'lucide-react';
import type { EditableThemeVariant, ThemeSyntax } from '../../../../types/ipc';
import { useTranslation, type I18nKey } from '../../../../i18n';
import { ColorSeedInput } from './ColorSeedInput';

interface SyntaxFieldDef {
  key: keyof ThemeSyntax;
  hintKey: I18nKey;
  darkFallback: string;
  lightFallback: string;
}

const PRIMARY_SYNTAX: SyntaxFieldDef[] = [
  { key: 'comment', hintKey: 'themeSyntaxCommentHint', darkFallback: '#6b7a96', lightFallback: '#64748b' },
  { key: 'keyword', hintKey: 'themeSyntaxKeywordHint', darkFallback: '#c084fc', lightFallback: '#7c3aed' },
  { key: 'string', hintKey: 'themeSyntaxStringHint', darkFallback: '#6ee7b7', lightFallback: '#15803d' },
  { key: 'function', hintKey: 'themeSyntaxFunctionHint', darkFallback: '#38bdf8', lightFallback: '#0284c7' },
  { key: 'number', hintKey: 'themeSyntaxNumberHint', darkFallback: '#fbbf24', lightFallback: '#b45309' },
  { key: 'className', hintKey: 'themeSyntaxClassNameHint', darkFallback: '#f472b6', lightFallback: '#db2777' },
  { key: 'variable', hintKey: 'themeSyntaxVariableHint', darkFallback: '#ebf0f8', lightFallback: '#142033' },
  { key: 'operator', hintKey: 'themeSyntaxOperatorHint', darkFallback: '#94a3b8', lightFallback: '#475569' },
];

const EXTRA_SYNTAX: SyntaxFieldDef[] = [
  { key: 'inserted', hintKey: 'themeSyntaxInsertedHint', darkFallback: '#4ade80', lightFallback: '#15803d' },
  { key: 'deleted', hintKey: 'themeSyntaxDeletedHint', darkFallback: '#fb7185', lightFallback: '#dc2626' },
  { key: 'punctuation', hintKey: 'themeSyntaxPunctuationHint', darkFallback: '#94a3b8', lightFallback: '#64748b' },
  { key: 'property', hintKey: 'themeSyntaxPropertyHint', darkFallback: '#7dd3fc', lightFallback: '#0369a1' },
  { key: 'constant', hintKey: 'themeSyntaxConstantHint', darkFallback: '#fcd34d', lightFallback: '#b45309' },
  { key: 'builtin', hintKey: 'themeSyntaxBuiltinHint', darkFallback: '#67e8f9', lightFallback: '#0e7490' },
  { key: 'tag', hintKey: 'themeSyntaxTagHint', darkFallback: '#fb7185', lightFallback: '#be123c' },
  { key: 'attrName', hintKey: 'themeSyntaxAttrNameHint', darkFallback: '#fbbf24', lightFallback: '#b45309' },
  { key: 'attrValue', hintKey: 'themeSyntaxAttrValueHint', darkFallback: '#6ee7b7', lightFallback: '#15803d' },
  { key: 'regex', hintKey: 'themeSyntaxRegexHint', darkFallback: '#f472b6', lightFallback: '#db2777' },
];

export const InspectorSyntaxTab: React.FC<{
  variant: EditableThemeVariant;
  onChangeVariant: (mutator: (v: EditableThemeVariant) => EditableThemeVariant, recordUndo?: boolean) => void;
}> = ({ variant, onChangeVariant }) => {
  const { s } = useTranslation();
  const [showMore, setShowMore] = useState(false);
  const isDark = variant.mode !== 'light';

  const setSyntax = (key: keyof ThemeSyntax, value: string | undefined, recordUndo = true) => {
    onChangeVariant(
      (prev) => ({
        ...prev,
        syntax: { ...prev.syntax, [key]: value },
      }),
      recordUndo,
    );
  };

  return (
    <div className="space-y-3">
      <p className="text-[11.5px] leading-relaxed text-[var(--studio-text-muted)]">
        {s.themeWorkbenchSyntaxHint}
      </p>

      <div className="space-y-1.5">
        {PRIMARY_SYNTAX.map((field) => (
          <ColorSeedInput
            key={field.key}
            label={field.key}
            hint={s[field.hintKey]}
            value={variant.syntax[field.key]}
            fallbackHex={isDark ? field.darkFallback : field.lightFallback}
            onChange={(val, recordUndo) => setSyntax(field.key, val, recordUndo)}
          />
        ))}
      </div>

      <button
        type="button"
        onClick={() => setShowMore(!showMore)}
        className="flex w-full cursor-pointer items-center justify-between rounded-xl border border-[var(--md-sys-color-outline-variant)]/70 px-3 py-2 text-[12px] font-medium text-[var(--studio-text-secondary)] transition-colors hover:border-[var(--md-sys-color-outline)] hover:text-[var(--studio-text-primary)]"
      >
        <span>{s.themeWorkbenchSyntaxMore}</span>
        {showMore ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
      </button>

      {showMore && (
        <div className="space-y-1.5">
          {EXTRA_SYNTAX.map((field) => (
            <ColorSeedInput
              key={field.key}
              label={field.key}
              hint={s[field.hintKey]}
              value={variant.syntax[field.key]}
              fallbackHex={isDark ? field.darkFallback : field.lightFallback}
              onChange={(val, recordUndo) => setSyntax(field.key, val, recordUndo)}
            />
          ))}
        </div>
      )}
    </div>
  );
};
