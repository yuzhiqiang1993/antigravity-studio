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
import { SettingsCard } from '../../../components/ui/SettingRow';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { fillTemplate } from '../../../i18n/interpolate';
import {
  type HostExperimentGroup,
  type HostExperimentIconId,
  type HostExperimentItem,
} from '../lib/hostExperimentCatalog';

function renderExperimentIcon(icon: HostExperimentIconId, size = 17): React.ReactNode {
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
        'group flex items-start justify-between gap-3 rounded-xl px-3 py-2.5 transition-colors duration-150',
        saving ? 'cursor-not-allowed opacity-70' : 'cursor-pointer',
        enabled
          ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary)_6%,transparent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_9%,transparent)]'
          : 'hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_4%,transparent)]',
      )}
    >
      <div className="flex min-w-0 flex-1 items-start gap-3">
        <StudioTooltip text={flagHint} position="above" delay={240}>
          <span
            className="mt-0.5 shrink-0 transition-colors duration-150"
            style={{
              color: enabled
                ? 'var(--md-sys-color-primary)'
                : 'var(--md-sys-color-on-surface-variant)',
            }}
          >
            {renderExperimentIcon(item.icon)}
          </span>
        </StudioTooltip>
        <div className="min-w-0 flex-1">
          <div className="text-[13px] font-semibold leading-snug text-[var(--md-sys-color-on-surface)]">
            {title}
          </div>
          <p className="mt-0.5 text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
            {description}
          </p>
        </div>
      </div>

      <div
        className="shrink-0 pt-0.5"
        onClick={(e) => e.stopPropagation()}
      >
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
    <SettingsCard
      title={groupTitle}
      icon={renderExperimentIcon(group.icon, 18)}
      trailing={
        <div className="flex items-center gap-2.5">
          <span
            className="text-xs font-medium tabular-nums"
            style={{
              color: groupEnabledCount > 0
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
      }
    >
      <div className="grid grid-cols-1 gap-x-4 gap-y-1.5 py-1 md:grid-cols-2">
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
    </SettingsCard>
  );
}
