import { Lock, RotateCcw, X } from 'lucide-react';
import type { HostLaunchArgItem, HostLaunchEnvItem } from '../../types/ipc';
import { useTranslation } from '../../i18n';

interface InjectionActionControlProps {
  itemId: string;
  removable: boolean;
  excluded?: boolean;
  lockTooltip: string;
  sourceLabel: string;
  disabled: boolean;
  onToggleExclusion: (itemId: string, exclude: boolean) => void;
}

function InjectionActionControl({
  itemId,
  removable,
  excluded,
  lockTooltip,
  sourceLabel,
  disabled,
  onToggleExclusion,
}: InjectionActionControlProps) {
  const { s } = useTranslation();

  if (excluded) {
    return (
      <div className="flex shrink-0 items-center gap-1.5">
        <span
          className="rounded px-1.5 py-0.5 text-[10px] font-medium"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 65%, transparent)',
            color: 'var(--md-sys-color-on-surface-variant)',
          }}
        >
          {s.settingsHostLaunchPreviewRemovedTag}
        </span>
        {removable && (
          <button
            type="button"
            disabled={disabled}
            onClick={() => onToggleExclusion(itemId, false)}
            className="inline-flex cursor-pointer items-center gap-0.5 rounded px-1.5 py-0.5 text-[10px] font-semibold transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] disabled:opacity-50"
            style={{ color: 'var(--studio-text-accent)' }}
          >
            <RotateCcw size={10} />
            <span>{s.settingsHostLaunchPreviewRestoreBtn}</span>
          </button>
        )}
      </div>
    );
  }

  return (
    <div className="flex shrink-0 items-center gap-1.5">
      <span
        className="rounded px-1.5 py-0.5 text-[10px] font-medium"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 65%, transparent)',
          color: 'var(--md-sys-color-on-surface-variant)',
        }}
      >
        {sourceLabel}
      </span>
      {removable ? (
        <button
          type="button"
          disabled={disabled}
          title={s.settingsHostLaunchPreviewRemoveBtn}
          aria-label={s.settingsHostLaunchPreviewRemoveBtn}
          onClick={() => onToggleExclusion(itemId, true)}
          className="inline-flex h-5 w-5 cursor-pointer items-center justify-center rounded text-[var(--md-sys-color-on-surface-variant)] transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-error)_12%,transparent)] hover:text-[var(--md-sys-color-error)] disabled:opacity-50"
        >
          <X size={12} />
        </button>
      ) : (
        <span
          title={lockTooltip}
          className="inline-flex h-5 w-5 items-center justify-center text-[var(--md-sys-color-on-surface-variant)] opacity-55"
        >
          <Lock size={11} />
        </span>
      )}
    </div>
  );
}

interface PreviewEntryListProps {
  autoArgs: HostLaunchArgItem[];
  displayEnv: HostLaunchEnvItem[];
  proxyStatusNote: string | null;
  disabled: boolean;
  onToggleExclusion: (itemId: string, exclude: boolean) => void;
}

export function PreviewEntryList({
  autoArgs,
  displayEnv,
  proxyStatusNote,
  disabled,
  onToggleExclusion,
}: PreviewEntryListProps) {
  const { s } = useTranslation();

  return (
    <div className="space-y-2 text-[11px]">
      {autoArgs.length > 0 && (
        <div className="space-y-1">
          <div className="font-semibold text-[var(--md-sys-color-on-surface-variant)]">
            {s.settingsHostLaunchPreviewArgsLabel}
          </div>
          <div
            className="divide-y rounded-lg border"
            style={{
              backgroundColor: 'var(--md-sys-color-surface)',
              borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
            }}
          >
            {autoArgs.map((item) => (
              <div
                key={item.id || item.arg}
                className="flex items-center justify-between gap-2 px-2.5 py-1.5"
                style={{
                  borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 40%, transparent)',
                }}
              >
                <span
                  className={`min-w-0 flex-1 truncate font-mono text-[11px] select-all ${
                    item.excluded
                      ? 'text-[var(--md-sys-color-on-surface-variant)] line-through opacity-60'
                      : 'text-[var(--md-sys-color-on-surface)]'
                  }`}
                >
                  {item.arg}
                </span>
                <InjectionActionControl
                  itemId={item.id}
                  removable={item.removable}
                  excluded={item.excluded}
                  lockTooltip=""
                  sourceLabel={s.settingsHostLaunchPreviewSourceHud}
                  disabled={disabled}
                  onToggleExclusion={onToggleExclusion}
                />
              </div>
            ))}
          </div>
        </div>
      )}

      <div className="space-y-1">
        <div className="font-semibold text-[var(--md-sys-color-on-surface-variant)]">
          {s.settingsHostLaunchPreviewEnvLabel}
        </div>
        {displayEnv.length > 0 ? (
          <div
            className="divide-y rounded-lg border"
            style={{
              backgroundColor: 'var(--md-sys-color-surface)',
              borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
            }}
          >
            {displayEnv.map((item) => (
              <PreviewEnvRow
                key={item.id || item.key}
                item={item}
                disabled={disabled}
                onToggleExclusion={onToggleExclusion}
              />
            ))}
          </div>
        ) : (
          <p className="text-[11px] text-[var(--md-sys-color-on-surface-variant)]">
            {s.settingsHostLaunchPreviewEmpty}
          </p>
        )}
      </div>

      {proxyStatusNote && (
        <p className="leading-snug text-[var(--md-sys-color-on-surface-variant)]">{proxyStatusNote}</p>
      )}
    </div>
  );
}

function PreviewEnvRow({
  item,
  disabled,
  onToggleExclusion,
}: {
  item: HostLaunchEnvItem;
  disabled: boolean;
  onToggleExclusion: (itemId: string, exclude: boolean) => void;
}) {
  const { s } = useTranslation();
  const isGateway = item.source === 'gateway';
  const lockTooltip = isGateway
    ? s.settingsHostLaunchPreviewLockedGateway
    : s.settingsHostLaunchPreviewLockedNoProxy;

  return (
    <div
      className="flex items-center justify-between gap-2 px-2.5 py-1.5"
      style={{
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 40%, transparent)',
      }}
    >
      <div
        className={`min-w-0 flex-1 truncate font-mono text-[11px] ${
          item.excluded ? 'line-through opacity-55' : ''
        }`}
        title={`${item.key}=${item.value}`}
      >
        <span className="font-semibold text-[var(--studio-text-accent)]">{item.key}</span>
        <span className="text-[var(--md-sys-color-on-surface-variant)]">=</span>
        <span className="select-all text-[var(--md-sys-color-on-surface)]">{item.value}</span>
      </div>
      <InjectionActionControl
        itemId={item.id}
        removable={item.removable}
        excluded={item.excluded}
        lockTooltip={lockTooltip}
        sourceLabel={
          isGateway ? s.settingsHostLaunchPreviewSourceGateway : s.settingsHostLaunchPreviewSourceProxy
        }
        disabled={disabled}
        onToggleExclusion={onToggleExclusion}
      />
    </div>
  );
}
