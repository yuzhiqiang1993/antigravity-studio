import React, { useMemo, useState } from 'react';
import {
  Code2,
  GitBranch,
  Globe,
  Image as ImageIcon,
  Layers,
  Plus,
  Search,
  ShieldCheck,
  Tag,
  Trash2,
} from 'lucide-react';
import type { SubagentRoleRule } from '../../../types/ipc';
import { useTranslation } from '../../../i18n';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import { SubagentModelDropdown } from './SubagentModelDropdown';
import {
  SUBAGENT_ROLE_BUCKETS,
  normalizeSubagentMode,
  normalizeSubagentRuleMatch,
  patchSubagentRoleRule,
  removeSubagentRoleRule,
  type SubagentModelCandidate,
  type SubagentModelMode,
  type SubagentRoleBucket,
} from '../lib/subagentModelUtils';

const QUICK_TYPE_EXAMPLES = [
  'DeepCoderWorkerL0',
  'teamwork_preview_explorer',
  'module-auditor',
  'backend-updater',
] as const;

interface SubagentRoleRulesSectionProps {
  rules: SubagentRoleRule[];
  candidates: SubagentModelCandidate[];
  groupedCandidates: [string, SubagentModelCandidate[]][];
  onChangeRules: (nextRules: SubagentRoleRule[]) => void;
}

/** 分角色分类桶与精确 typeName 覆盖规则编辑器。 */
export const SubagentRoleRulesSection: React.FC<SubagentRoleRulesSectionProps> = ({
  rules,
  candidates,
  groupedCandidates,
  onChangeRules,
}) => {
  const { s } = useTranslation();
  const { rulesByMatch, customTypeRules } = useMemo(() => {
    const rulesByMatch = new Map<string, SubagentRoleRule>();
    const customTypeRules: SubagentRoleRule[] = [];
    for (const rule of rules) {
      const key = normalizeSubagentRuleMatch(rule.match).toLowerCase();
      rulesByMatch.set(key, rule);
      if (key.startsWith('type:')) customTypeRules.push(rule);
    }
    return { rulesByMatch, customTypeRules };
  }, [rules]);

  const defaultCandidateId = candidates[0]?.id;

  const updateRule = (match: string, patch: Partial<SubagentRoleRule>) =>
    onChangeRules(patchSubagentRoleRule(rules, match, patch, defaultCandidateId));

  return (
    <div className="mt-4 flex flex-col gap-3">
      <div className="flex items-start gap-2.5">
        <Layers size={16} className="mt-0.5 shrink-0 text-[var(--md-sys-color-primary)]" />
        <div className="min-w-0">
          <div className="text-[13px] font-semibold text-[var(--md-sys-color-on-surface)]">
            {s.settingsSubagentRoleRulesTitle}
          </div>
          <p className="mt-0.5 text-[11px] leading-snug text-[var(--md-sys-color-on-surface-variant)]">
            {s.settingsSubagentRoleRulesDesc}
          </p>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-2.5 @[1160px]:grid-cols-2">
        {SUBAGENT_ROLE_BUCKETS.map((bucket) => {
          const meta = getBucketDisplayMeta(bucket, s);
          const matchKey = `role:${bucket}`;
          return (
            <div
              key={matchKey}
              className="rounded-xl border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_50%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_34%,var(--md-sys-color-surface))]"
            >
              <SubagentRuleRow
                icon={meta.icon}
                title={meta.title}
                subtitle={meta.desc}
                rule={rulesByMatch.get(matchKey)}
                candidates={candidates}
                groupedCandidates={groupedCandidates}
                onToggle={(checked) => updateRule(matchKey, { enabled: checked })}
                onSelectMode={(mode) =>
                  updateRule(matchKey, {
                    mode,
                    enabled: true,
                    model_id: mode === 'custom' ? rulesByMatch.get(matchKey)?.model_id ?? defaultCandidateId : undefined,
                  })
                }
                onSelectModel={(modelId) => updateRule(matchKey, { mode: 'custom', model_id: modelId, enabled: true })}
              />
            </div>
          );
        })}
      </div>

      <CustomTypeRulesBlock
        rules={customTypeRules}
        candidates={candidates}
        groupedCandidates={groupedCandidates}
        rulesByMatch={rulesByMatch}
        updateRule={updateRule}
        onToggle={(rule, checked) => updateRule(rule.match, { enabled: checked })}
        onSelectMode={(rule, mode) =>
          updateRule(rule.match, {
            mode,
            enabled: true,
            model_id: mode === 'custom' ? rule.model_id ?? defaultCandidateId : undefined,
          })
        }
        onSelectModel={(rule, modelId) =>
          updateRule(rule.match, { mode: 'custom', model_id: modelId, enabled: true })
        }
        onRemove={(match) => onChangeRules(removeSubagentRoleRule(rules, match))}
      />
    </div>
  );
};

interface SubagentRuleRowProps {
  icon: React.ReactNode;
  title: React.ReactNode;
  subtitle?: string;
  rule: SubagentRoleRule | undefined;
  candidates: SubagentModelCandidate[];
  groupedCandidates: [string, SubagentModelCandidate[]][];
  onToggle: (checked: boolean) => void;
  onSelectMode: (mode: SubagentModelMode) => void;
  onSelectModel: (modelId: string) => void;
  onRemove?: () => void;
}

const SubagentRuleRow: React.FC<SubagentRuleRowProps> = ({
  icon,
  title,
  subtitle,
  rule,
  candidates,
  groupedCandidates,
  onToggle,
  onSelectMode,
  onSelectModel,
  onRemove,
}) => {
  const { s } = useTranslation();
  const enabled = Boolean(rule?.enabled);
  const mode = normalizeSubagentMode(rule?.mode ?? 'custom');
  const modelId = rule?.model_id ?? '';
  const isModelInvalid =
    enabled &&
    mode === 'custom' &&
    modelId.trim() !== '' &&
    candidates.length > 0 &&
    !candidates.some((c) => c.id === modelId);

  return (
    <div className="flex flex-wrap items-center justify-between gap-2.5 px-3 py-2.5">
      <div className="flex min-w-[180px] flex-1 items-center gap-2.5">
        <StudioSwitch size="sm" checked={enabled} onChange={onToggle} />
        <span className="shrink-0 text-[var(--md-sys-color-primary)]">{icon}</span>
        <div className="min-w-0">
          <div className={`text-xs font-semibold ${enabled ? 'text-[var(--md-sys-color-on-surface)]' : 'text-[var(--md-sys-color-on-surface-variant)]'}`}>
            {title}
          </div>
          {subtitle && (
            <div className="truncate text-[10.5px] text-[var(--md-sys-color-on-surface-variant)]">
              {isModelInvalid ? s.settingsSubagentRuleModelUnavailable : subtitle}
            </div>
          )}
        </div>
      </div>

      <div className="flex flex-wrap items-center justify-end gap-2">
        {enabled ? (
          <>
            <StudioSegmented<SubagentModelMode>
              size="xs"
              value={mode}
              onChange={onSelectMode}
              options={[
                { value: 'official_default', label: s.settingsSubagentRuleStrategyOfficial },
                { value: 'inherit', label: s.settingsSubagentRuleStrategyInherit },
                { value: 'custom', label: s.settingsSubagentRuleStrategyCustom },
              ]}
            />
            {mode === 'custom' && (
              <SubagentModelDropdown
                compact
                selectedModelId={modelId || candidates[0]?.id || null}
                candidates={candidates}
                groupedCandidates={groupedCandidates}
                placeholder={s.settingsSubagentRuleSelectModel}
                isInvalid={isModelInvalid}
                onSelect={onSelectModel}
              />
            )}
          </>
        ) : (
          <span className="rounded-md bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_55%,transparent)] px-2 py-0.5 text-[11px] text-[var(--md-sys-color-on-surface-variant)]">
            {s.settingsSubagentRuleStrategyFallback}
          </span>
        )}

        {onRemove && (
          <button
            type="button"
            onClick={onRemove}
            title={s.commonDelete}
            className="flex h-7 w-7 cursor-pointer items-center justify-center rounded-md text-[var(--md-sys-color-on-surface-variant)] transition-colors hover:bg-[var(--studio-badge-error-bg)] hover:text-[var(--studio-badge-error-fg)]"
          >
            <Trash2 size={13} />
          </button>
        )}
      </div>
    </div>
  );
};

interface CustomTypeRulesBlockProps {
  rules: SubagentRoleRule[];
  rulesByMatch: ReadonlyMap<string, SubagentRoleRule>;
  updateRule: (match: string, patch: Partial<SubagentRoleRule>) => void;
  candidates: SubagentModelCandidate[];
  groupedCandidates: [string, SubagentModelCandidate[]][];
  onToggle: (rule: SubagentRoleRule, checked: boolean) => void;
  onSelectMode: (rule: SubagentRoleRule, mode: SubagentModelMode) => void;
  onSelectModel: (rule: SubagentRoleRule, modelId: string) => void;
  onRemove: (match: string) => void;
}

const CustomTypeRulesBlock: React.FC<CustomTypeRulesBlockProps> = ({
  rules,
  rulesByMatch,
  updateRule,
  candidates,
  groupedCandidates,
  onToggle,
  onSelectMode,
  onSelectModel,
  onRemove,
}) => {
  const { s } = useTranslation();

  return (
    <div className="flex flex-col gap-2 rounded-xl border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_55%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-container)_40%,transparent)] p-3">
      <div className="text-xs font-semibold text-[var(--md-sys-color-on-surface)]">
        {s.settingsSubagentCustomTypeTitle}
      </div>

      {rules.length > 0 && (
        <div className="flex flex-col divide-y divide-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_40%,transparent)] rounded-lg border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_45%,transparent)] bg-[var(--md-sys-color-surface)]">
          {rules.map((rule) => {
            const typeName = normalizeSubagentRuleMatch(rule.match).replace(/^type:/i, '');
            return (
              <SubagentRuleRow
                key={rule.match}
                icon={<Tag size={14} />}
                title={<span className="font-mono text-xs">{typeName}</span>}
                subtitle={`type:${typeName}`}
                rule={rule}
                candidates={candidates}
                groupedCandidates={groupedCandidates}
                onToggle={(checked) => onToggle(rule, checked)}
                onSelectMode={(mode) => onSelectMode(rule, mode)}
                onSelectModel={(modelId) => onSelectModel(rule, modelId)}
                onRemove={() => onRemove(rule.match)}
              />
            );
          })}
        </div>
      )}

      <AddTypeRule rulesByMatch={rulesByMatch} updateRule={updateRule} defaultCandidateId={candidates[0]?.id} />
    </div>
  );
};

function AddTypeRule({ rulesByMatch, updateRule, defaultCandidateId }:
  Pick<CustomTypeRulesBlockProps, 'rulesByMatch' | 'updateRule'> & { defaultCandidateId?: string }
) {
  const { s } = useTranslation();
  const [typeInput, setTypeInput] = useState('');
  const [duplicateHint, setDuplicateHint] = useState(false);

  const onAdd = (rawName?: string) => {
    const clean = (rawName ?? typeInput).trim().replace(/^type:/i, '').trim();
    if (!clean) return;
    const match = `type:${clean}`;
    if (rulesByMatch.has(match.toLowerCase())) {
      setDuplicateHint(true);
      return;
    }
    setDuplicateHint(false);
    setTypeInput('');
    updateRule(match, {
      match,
      mode: defaultCandidateId ? 'custom' : 'inherit',
      model_id: defaultCandidateId,
      enabled: true,
    });
  };

  const onChangeInput = (value: string) => {
    setTypeInput(value);
    if (duplicateHint) setDuplicateHint(false);
  };

  return (
    <>
      <div className="flex flex-wrap items-center gap-2">
        <input
          type="text"
          value={typeInput}
          onChange={(e) => onChangeInput(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault();
              onAdd();
            }
          }}
          placeholder={s.settingsSubagentCustomTypePlaceholder}
          className="h-8 min-w-[220px] flex-1 rounded-lg border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_65%,transparent)] bg-[var(--md-sys-color-surface)] px-2.5 font-mono text-xs text-[var(--md-sys-color-on-surface)] placeholder:font-sans placeholder:text-[11px] placeholder:text-[var(--md-sys-color-on-surface-variant)] focus:border-[var(--md-sys-color-primary)] focus:outline-none"
        />
        <button
          type="button"
          onClick={() => onAdd()}
          disabled={!typeInput.trim()}
          className="inline-flex h-8 cursor-pointer items-center gap-1 rounded-lg bg-[var(--md-sys-color-primary)] px-3 text-xs font-medium text-[var(--md-sys-color-on-primary)] transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-45"
        >
          <Plus size={13} />
          {s.settingsSubagentCustomTypeAdd}
        </button>
      </div>

      {duplicateHint && (
        <div className="text-[11px] text-[var(--md-sys-color-error)]">
          {s.settingsSubagentCustomTypeExists}
        </div>
      )}

      <div className="flex flex-wrap items-center gap-1.5">
        {QUICK_TYPE_EXAMPLES.map((example) => (
          <button
            key={example}
            type="button"
            onClick={() => onAdd(example)}
            className="cursor-pointer rounded-md border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_50%,transparent)] bg-[var(--md-sys-color-surface)] px-2 py-0.5 font-mono text-[10.5px] text-[var(--md-sys-color-on-surface-variant)] transition-colors hover:border-[var(--md-sys-color-primary)] hover:text-[var(--md-sys-color-primary)]"
          >
            + {example}
          </button>
        ))}
      </div>
    </>
  );
}

function getBucketDisplayMeta(bucket: SubagentRoleBucket, s: ReturnType<typeof useTranslation>['s']) {
  switch (bucket) {
    case 'research':
      return { icon: <Search size={14} />, title: s.settingsSubagentRoleResearch, desc: s.settingsSubagentRoleResearchDesc };
    case 'coder':
      return { icon: <Code2 size={14} />, title: s.settingsSubagentRoleCoder, desc: s.settingsSubagentRoleCoderDesc };
    case 'auditor':
      return { icon: <ShieldCheck size={14} />, title: s.settingsSubagentRoleAuditor, desc: s.settingsSubagentRoleAuditorDesc };
    case 'browser':
      return { icon: <Globe size={14} />, title: s.settingsSubagentRoleBrowser, desc: s.settingsSubagentRoleBrowserDesc };
    case 'image':
      return { icon: <ImageIcon size={14} />, title: s.settingsSubagentRoleImage, desc: s.settingsSubagentRoleImageDesc };
    case 'self':
      return { icon: <GitBranch size={14} />, title: s.settingsSubagentRoleSelf, desc: s.settingsSubagentRoleSelfDesc };
  }
}
