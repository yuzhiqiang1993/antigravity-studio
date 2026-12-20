import React, { useState } from 'react';
import { ChevronDown, ChevronRight } from 'lucide-react';
import type { EditableThemeVariant, ThemeSyntax } from '../../../../types/ipc';
import { useTranslation } from '../../../../i18n';
import { ColorSeedInput } from './ColorSeedInput';

interface SyntaxFieldDef {
  key: keyof ThemeSyntax;
  label: string;
  hint: string;
  darkFallback: string;
  lightFallback: string;
}

const PRIMARY_SYNTAX: SyntaxFieldDef[] = [
  { key: 'comment', label: 'Comment', hint: '代码注释', darkFallback: '#6b7a96', lightFallback: '#64748b' },
  { key: 'keyword', label: 'Keyword', hint: '关键字 export / const', darkFallback: '#c084fc', lightFallback: '#7c3aed' },
  { key: 'string', label: 'String', hint: '字符串字面量', darkFallback: '#6ee7b7', lightFallback: '#15803d' },
  { key: 'function', label: 'Function', hint: '函数与方法名', darkFallback: '#38bdf8', lightFallback: '#0284c7' },
  { key: 'number', label: 'Number', hint: '数字字面量', darkFallback: '#fbbf24', lightFallback: '#b45309' },
  { key: 'className', label: 'Class / Type', hint: '类名与类型名', darkFallback: '#f472b6', lightFallback: '#db2777' },
  { key: 'variable', label: 'Variable', hint: '变量与参数', darkFallback: '#ebf0f8', lightFallback: '#142033' },
  { key: 'operator', label: 'Operator', hint: '运算符', darkFallback: '#94a3b8', lightFallback: '#475569' },
];

const EXTRA_SYNTAX: SyntaxFieldDef[] = [
  { key: 'inserted', label: 'Diff Inserted', hint: 'Git 新增行', darkFallback: '#4ade80', lightFallback: '#15803d' },
  { key: 'deleted', label: 'Diff Deleted', hint: 'Git 删除行', darkFallback: '#fb7185', lightFallback: '#dc2626' },
  { key: 'punctuation', label: 'Punctuation', hint: '括号与标点', darkFallback: '#94a3b8', lightFallback: '#64748b' },
  { key: 'property', label: 'Property', hint: '对象属性键', darkFallback: '#7dd3fc', lightFallback: '#0369a1' },
  { key: 'constant', label: 'Constant', hint: '常量标识', darkFallback: '#fcd34d', lightFallback: '#b45309' },
  { key: 'builtin', label: 'Builtin', hint: '内置类型/API', darkFallback: '#67e8f9', lightFallback: '#0e7490' },
  { key: 'tag', label: 'Tag', hint: 'HTML/JSX 标签', darkFallback: '#fb7185', lightFallback: '#be123c' },
  { key: 'attrName', label: 'Attr Name', hint: '标签属性名', darkFallback: '#fbbf24', lightFallback: '#b45309' },
  { key: 'attrValue', label: 'Attr Value', hint: '标签属性值', darkFallback: '#6ee7b7', lightFallback: '#15803d' },
  { key: 'regex', label: 'Regex', hint: '正则表达式', darkFallback: '#f472b6', lightFallback: '#db2777' },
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
            label={field.label}
            hint={field.hint}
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
              label={field.label}
              hint={field.hint}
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
