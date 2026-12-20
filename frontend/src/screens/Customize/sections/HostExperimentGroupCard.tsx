import React from 'react';
import { clsx } from 'clsx';
import {
  Activity,
  Blocks,
  Cast,
  Cookie,
  ExternalLink,
  EyeOff,
  FileCode2,
  FileText,
  FlaskConical,
  FolderInput,
  FolderTree,
  Import,
  Inbox,
  Keyboard,
  Languages,
  MonitorSmartphone,
  ScrollText,
  Sparkles,
  Split,
  TerminalSquare,
} from 'lucide-react';
import type { I18nDictionary } from '../../../i18n';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { fillTemplate } from '../../../i18n/interpolate';
import {
  type HostExperimentGroup,
  type HostExperimentIconId,
  type HostExperimentItem,
} from '../lib/hostExperimentCatalog';

function renderExperimentIcon(icon: HostExperimentIconId, size = 16): React.ReactNode {
  switch (icon) {
    case 'flask': return <FlaskConical size={size} />;
    case 'languages': return <Languages size={size} />;
    case 'cua': return <MonitorSmartphone size={size} />;
    case 'cookie': return <Cookie size={size} />;
    case 'terminal': return <TerminalSquare size={size} />;
    case 'folderTree': return <FolderTree size={size} />;
    case 'activity': return <Activity size={size} />;
    case 'folderInput': return <FolderInput size={size} />;
    case 'split': return <Split size={size} />;
    case 'inbox': return <Inbox size={size} />;
    case 'externalLink': return <ExternalLink size={size} />;
    case 'keyboard': return <Keyboard size={size} />;
    case 'fileCode': return <FileCode2 size={size} />;
    case 'sparkles': return <Sparkles size={size} />;
    case 'scrollText': return <ScrollText size={size} />;
    case 'eyeOff': return <EyeOff size={size} />;
    case 'blocks': return <Blocks size={size} />;
    case 'fileText': return <FileText size={size} />;
    case 'cast': return <Cast size={size} />;
    case 'import': return <Import size={size} />;
  }
}

interface ExperimentGridCellProps {
  item: HostExperimentItem;
  enabled: boolean;
  saving: boolean;
  s: I18nDictionary;
  onToggle: (item: HostExperimentItem, next: boolean) => void;
}

function ExperimentGridCell({ item, enabled, saving, s, onToggle }: ExperimentGridCellProps) {
  const title = s[item.titleKey];
  const description = s[item.descKey];
  const flagHint = `${s.settingsHostFlagsFlagTooltipPrefix}${item.flags.join(', ')}`;

  return (
    <div
      role="group"
      aria-label={title}
      onClick={() => {
        if (!saving) onToggle(item, !enabled);
      }}
      className={clsx(
        'group flex items-start justify-between gap-3 rounded-2xl border p-3.5 transition-[border-color,background-color,box-shadow] duration-150',
        saving ? 'cursor-not-allowed opacity-70' : 'cursor-pointer',
        enabled
          ? 'border-[var(--md-sys-color-primary)]/40 bg-[color-mix(in_srgb,var(--md-sys-color-primary)_5%,var(--md-sys-color-surface))] shadow-2xs hover:border-[var(--md-sys-color-primary)]/65'
          : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] shadow-2xs hover:border-[var(--md-sys-color-outline)] hover:shadow-xs',
      )}
    >
      <div className="flex min-w-0 flex-1 items-start gap-3">
        <StudioTooltip text={flagHint} position="above" delay={240}>
          <span
            className={clsx(
              'mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-xl border transition-colors duration-150',
              enabled
                ? 'border-[var(--md-sys-color-primary)]/30 bg-[var(--md-sys-color-primary-container)]/55 text-[var(--md-sys-color-primary)]'
                : 'border-[var(--md-sys-color-outline-variant)]/75 bg-[var(--md-sys-color-surface-container-low)] text-[var(--md-sys-color-on-surface-variant)]',
            )}
          >
            {renderExperimentIcon(item.icon, 15)}
          </span>
        </StudioTooltip>
        <div className="min-w-0 flex-1">
          <div className="text-[13px] font-semibold leading-snug text-[var(--studio-text-primary)]">
            {title}
          </div>
          <p className="mt-1 text-[12px] leading-relaxed text-[var(--studio-text-secondary)]">
            {description}
          </p>
        </div>
      </div>

      <div className="shrink-0 pt-0.5" onClick={(e) => e.stopPropagation()}>
        <StudioSwitch
          checked={enabled}
          disabled={saving}
          onCheckedChange={(checked) => onToggle(item, checked)}
        />
      </div>
    </div>
  );
}

interface ExperimentGroupCardProps {
  group: HostExperimentGroup;
  visibleItems: readonly HostExperimentItem[];
  enabledItems: ReadonlySet<HostExperimentItem>;
  saving: boolean;
  s: I18nDictionary;
  onToggleItem: (item: HostExperimentItem, next: boolean) => void;
  onToggleGroup: (group: HostExperimentGroup, next: boolean) => void;
}

/** 扁平分区式实验开关组（参考宿主主题画廊：无外层大卡套小卡，直接分区标题 + 响应式卡片网格）。 */
export function ExperimentGroupCard({
  group,
  visibleItems,
  enabledItems,
  saving,
  s,
  onToggleItem,
  onToggleGroup,
}: ExperimentGroupCardProps) {
  const groupTitle = s[group.titleKey];
  const groupEnabledCount = group.items.filter((item) => enabledItems.has(item)).length;
  const allGroupEnabled = groupEnabledCount === group.items.length;

  return (
    <section className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="flex items-center gap-2 text-[14px] font-semibold text-[var(--studio-text-primary)]">
          <span className="shrink-0 text-[var(--studio-text-accent)]">
            {renderExperimentIcon(group.icon, 15)}
          </span>
          <span>{groupTitle}</span>
        </h2>

        <div className="flex items-center gap-2.5">
          <span
            className="text-xs font-medium tabular-nums"
            style={{
              color:
                groupEnabledCount > 0
                  ? 'var(--studio-text-accent)'
                  : 'var(--md-sys-color-on-surface-variant)',
            }}
          >
            {groupEnabledCount} / {group.items.length}
          </span>
          <StudioTooltip
            text={fillTemplate(s.settingsHostFlagsGroupToggleTooltip, { group: groupTitle })}
            position="above"
            delay={260}
          >
            <span className="inline-flex">
              <StudioSwitch
                checked={allGroupEnabled}
                disabled={saving}
                onCheckedChange={(checked) => onToggleGroup(group, checked)}
              />
            </span>
          </StudioTooltip>
        </div>
      </div>

      <div className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,292px),1fr))] gap-3">
        {visibleItems.map((item) => (
          <ExperimentGridCell
            key={item.id}
            item={item}
            enabled={enabledItems.has(item)}
            saving={saving}
            s={s}
            onToggle={onToggleItem}
          />
        ))}
      </div>
    </section>
  );
}
