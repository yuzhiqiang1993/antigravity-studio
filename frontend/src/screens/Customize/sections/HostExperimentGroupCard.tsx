import React from 'react';
import { clsx } from 'clsx';
import {
  Activity,
  Blocks,
  Brain,
  Cast,
  Cookie,
  ExternalLink,
  EyeOff,
  FileCode2,
  FileText,
  FlaskConical,
  FolderInput,
  FolderTree,
  Image,
  Import,
  Inbox,
  Languages,
  ListOrdered,
  MessageSquareText,
  Mic,
  MonitorSmartphone,
  MoveHorizontal,
  PackagePlus,
  Save,
  ScrollText,
  Search,
  ShieldCheck,
  Sparkles,
  TerminalSquare,
} from 'lucide-react';
import type { I18nDictionary } from '../../../i18n';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import {
  type HostExperimentGroup,
  type HostExperimentIconId,
  type HostExperimentItem,
} from '../lib/hostExperimentCatalog';

const ROW_HAIRLINE = 'color-mix(in srgb, var(--md-sys-color-outline-variant) 44%, transparent)';
const FEATURED_SURFACE =
  'color-mix(in srgb, var(--md-sys-color-primary-container) 24%, var(--md-sys-color-surface-container))';
const FEATURED_RING =
  'inset 0 0 0 1px color-mix(in srgb, var(--md-sys-color-primary) 18%, var(--md-sys-color-outline-variant))';

function renderExperimentIcon(icon: HostExperimentIconId, size = 16): React.ReactNode {
  switch (icon) {
    case 'flask': return <FlaskConical size={size} />;
    case 'languages': return <Languages size={size} />;
    case 'brain': return <Brain size={size} />;
    case 'cua': return <MonitorSmartphone size={size} />;
    case 'cookie': return <Cookie size={size} />;
    case 'terminal': return <TerminalSquare size={size} />;
    case 'folderTree': return <FolderTree size={size} />;
    case 'activity': return <Activity size={size} />;
    case 'folderInput': return <FolderInput size={size} />;
    case 'inbox': return <Inbox size={size} />;
    case 'search': return <Search size={size} />;
    case 'externalLink': return <ExternalLink size={size} />;
    case 'shieldCheck': return <ShieldCheck size={size} />;
    case 'packagePlus': return <PackagePlus size={size} />;
    case 'messageSquareText': return <MessageSquareText size={size} />;
    case 'listOrdered': return <ListOrdered size={size} />;
    case 'mic': return <Mic size={size} />;
    case 'save': return <Save size={size} />;
    case 'fileCode': return <FileCode2 size={size} />;
    case 'sparkles': return <Sparkles size={size} />;
    case 'moveHorizontal': return <MoveHorizontal size={size} />;
    case 'scrollText': return <ScrollText size={size} />;
    case 'image': return <Image size={size} />;
    case 'eyeOff': return <EyeOff size={size} />;
    case 'blocks': return <Blocks size={size} />;
    case 'fileText': return <FileText size={size} />;
    case 'cast': return <Cast size={size} />;
    case 'import': return <Import size={size} />;
  }
}

interface ExperimentRowProps {
  item: HostExperimentItem;
  index: number;
  totalVisible: number;
  featured: boolean;
  useTwoCols: boolean;
  enabled: boolean;
  saving: boolean;
  s: I18nDictionary;
  onToggle: (item: HostExperimentItem, next: boolean) => void;
}

function ExperimentRow({
  item,
  index,
  totalVisible,
  featured,
  useTwoCols,
  enabled,
  saving,
  s,
  onToggle,
}: ExperimentRowProps) {
  const title = s[item.titleKey];
  const description = s[item.descKey];
  const flagHint = `${s.settingsHostFlagsFlagTooltipPrefix}${item.flags.join(', ')}`;

  const handleRowClick = () => {
    if (saving) return;
    if (typeof window !== 'undefined' && window.getSelection()?.toString()) return;
    onToggle(item, !enabled);
  };

  const featuredDividerClass = clsx(
    index === 1 && (useTwoCols ? 'border-t @3xl:border-t-0' : 'border-t'),
    index >= 2 && 'border-t',
    useTwoCols && index % 2 === 0 && '@3xl:border-r',
  );
  const regularDividerClass = clsx(
    index < totalVisible - 1 && 'border-b',
    useTwoCols && index >= totalVisible - 2 && '@3xl:border-b-0',
  );

  return (
    <div
      style={{ borderColor: ROW_HAIRLINE }}
      className={clsx(featured ? featuredDividerClass : regularDividerClass)}
    >
      <div
        role="group"
        aria-label={title}
        onClick={handleRowClick}
        className={clsx(
          'group flex items-center justify-between gap-4 transition-colors duration-150',
          featured ? 'px-4 py-3.5' : '-mx-2 rounded-xl px-2 py-3.5',
          saving
            ? 'cursor-not-allowed opacity-65'
            : 'cursor-pointer hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_3.5%,transparent)]',
        )}
      >
        <div className="flex min-w-0 flex-1 items-start gap-3">
          <StudioTooltip text={flagHint} position="above" delay={360}>
            <span
              className={clsx(
                'mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center transition-colors duration-150',
                enabled
                  ? 'text-[var(--studio-text-accent)]'
                  : 'text-[var(--studio-icon-muted)] group-hover:text-[var(--studio-icon-base)]',
              )}
            >
              {renderExperimentIcon(item.icon, 16)}
            </span>
          </StudioTooltip>

          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-1.5">
              <span
                className={clsx(
                  'text-[13.5px] font-medium leading-snug transition-colors duration-150',
                  enabled
                    ? 'text-[var(--studio-text-primary)]'
                    : 'text-[var(--studio-text-secondary)]',
                )}
              >
                {title}
              </span>
              {item.requiresRestart && (
                <span className="inline-flex items-center rounded-md bg-[var(--studio-badge-warning-bg)] px-1.5 py-0.5 text-[11px] font-medium leading-none text-[var(--studio-badge-warning-fg)]">
                  {s.settingsHostFlagRestartBadge}
                </span>
              )}
            </div>
            <p className="mt-0.5 text-[12px] leading-[1.5] text-[var(--studio-text-muted)]">
              {description}
            </p>
          </div>
        </div>

        <div className="shrink-0" onClick={(e) => e.stopPropagation()}>
          <StudioSwitch
            size="sm"
            checked={enabled}
            disabled={saving}
            ariaLabel={title}
            onCheckedChange={(checked) => onToggle(item, checked)}
          />
        </div>
      </div>
    </div>
  );
}

interface ExperimentGroupHeaderProps {
  title: string;
  enabledCount: number;
  totalCount: number;
  isFeatured: boolean;
  saving: boolean;
  s: I18nDictionary;
  onEnableAll: () => void;
  onDisableAll: () => void;
}

function ExperimentGroupHeader({
  title,
  enabledCount,
  totalCount,
  isFeatured,
  saving,
  s,
  onEnableAll,
  onDisableAll,
}: ExperimentGroupHeaderProps) {
  const showDisable = enabledCount > 0;
  const showEnable = enabledCount < totalCount;
  const actionClass =
    'shrink-0 cursor-pointer rounded-md px-2 py-0.5 text-[12px] font-medium text-[var(--studio-text-muted)] transition-colors duration-150 hover:bg-[var(--md-sys-color-surface-variant)]/70 hover:text-[var(--studio-text-primary)] disabled:pointer-events-none disabled:opacity-45';

  return (
    <div
      className={clsx(
        'flex items-center justify-between gap-3',
        !isFeatured && 'border-b pb-2.5',
      )}
      style={isFeatured ? undefined : { borderColor: ROW_HAIRLINE }}
    >
      <div className="flex min-w-0 items-baseline gap-2">
        <h2 className="text-[14px] font-semibold tracking-tight text-[var(--studio-text-primary)]">
          {title}
        </h2>
        <span className="text-[12px] font-medium tabular-nums text-[var(--studio-text-muted)]">
          {enabledCount}/{totalCount}
        </span>
      </div>

      <div className="-mr-2 flex shrink-0 items-center gap-0.5">
        {showDisable && (
          <button type="button" disabled={saving} onClick={onDisableAll} className={actionClass}>
            {s.settingsHostFlagsDisableAll}
          </button>
        )}
        {showDisable && showEnable && (
          <span aria-hidden="true" className="text-[11px] text-[var(--md-sys-color-outline)]/60">
            ·
          </span>
        )}
        {showEnable && (
          <button
            type="button"
            disabled={saving}
            onClick={onEnableAll}
            className={clsx(actionClass, 'hover:text-[var(--studio-text-accent)]')}
          >
            {s.settingsHostFlagsEnableAll}
          </button>
        )}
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

/** 分组开关区：仅「常用推荐」采用轻聚焦面块，其余常规分组落于通透画布，共享 0px 左右基线。 */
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
  const isFeatured = group.id === 'featured';
  const useTwoCols = visibleItems.length > 1;
  const needsFeaturedFiller = isFeatured && useTwoCols && visibleItems.length % 2 === 1;

  return (
    <section className={isFeatured ? 'space-y-2.5' : 'space-y-0'}>
      <ExperimentGroupHeader
        title={groupTitle}
        enabledCount={groupEnabledCount}
        totalCount={group.items.length}
        isFeatured={isFeatured}
        saving={saving}
        s={s}
        onEnableAll={() => onToggleGroup(group, true)}
        onDisableAll={() => onToggleGroup(group, false)}
      />

      {isFeatured ? (
        <div
          className="overflow-hidden rounded-2xl"
          style={{ backgroundColor: FEATURED_SURFACE, boxShadow: FEATURED_RING }}
        >
          <div className={clsx('grid', useTwoCols ? 'grid-cols-1 @3xl:grid-cols-2' : 'grid-cols-1')}>
            {visibleItems.map((item, idx) => (
              <ExperimentRow
                key={item.id}
                item={item}
                index={idx}
                totalVisible={visibleItems.length}
                featured
                useTwoCols={useTwoCols}
                enabled={enabledItems.has(item)}
                saving={saving}
                s={s}
                onToggle={onToggleItem}
              />
            ))}
            {needsFeaturedFiller && (
              <div
                aria-hidden="true"
                className="hidden border-t @3xl:block"
                style={{ borderColor: ROW_HAIRLINE }}
              />
            )}
          </div>
        </div>
      ) : (
        <div
          className={clsx(
            'grid',
            useTwoCols ? 'grid-cols-1 @3xl:grid-cols-2 @3xl:gap-x-10' : 'grid-cols-1',
          )}
        >
          {visibleItems.map((item, idx) => (
            <ExperimentRow
              key={item.id}
              item={item}
              index={idx}
              totalVisible={visibleItems.length}
              featured={false}
              useTwoCols={useTwoCols}
              enabled={enabledItems.has(item)}
              saving={saving}
              s={s}
              onToggle={onToggleItem}
            />
          ))}
        </div>
      )}
    </section>
  );
}
