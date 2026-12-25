import React, { useState } from 'react';
import {
  Check,
  EllipsisVertical,
  Eraser,
  ExternalLink,
  FolderPlus,
  Pencil,
  Power,
  Star,
  Trash2,
} from 'lucide-react';
import type {
  AccountInfo,
  BrowserLaunchTarget,
  ManagedBrowserProfileView,
} from '../../types/ipc';
import { useTranslation } from '../../i18n';
import { StudioButton } from '../ui/StudioButton';
import { StudioDropdownMenu, StudioDropdownMenuItem, StudioMenuDivider } from '../ui/StudioMenu';
import { StudioTooltip } from '../ui/StudioTooltip';
import { formatProfileBytes, sameBrowserTarget } from '../../domain/browser/targetDisplay';
import { BrowserBrandIcon } from './BrowserBrandIcon';

interface BrowserManagedTabProps {
  profiles: ManagedBrowserProfileView[];
  defaultTarget: BrowserLaunchTarget;
  accountsById: Map<string, AccountInfo>;
  hasQuery: boolean;
  busyId: string | null;
  onCreateNew: () => void;
  onOpen: (profile: ManagedBrowserProfileView) => void;
  onCloseInstance: (profile: ManagedBrowserProfileView) => void;
  onEdit: (profile: ManagedBrowserProfileView) => void;
  onSetDefault: (profile: ManagedBrowserProfileView) => void;
  onClearCache: (profile: ManagedBrowserProfileView) => void;
  onDelete: (profile: ManagedBrowserProfileView) => void;
}

function ManagedEmptyState({ hasQuery, onCreateNew }: { hasQuery: boolean; onCreateNew: () => void }) {
  const { s } = useTranslation();
  return (
    <div
      className="flex flex-col items-center justify-center gap-3 rounded-2xl px-6 py-10 text-center"
      style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 34%, transparent)' }}
    >
      <span
        className="flex h-10 w-10 items-center justify-center rounded-xl"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 12%, transparent)',
          color: 'var(--md-sys-color-primary)',
        }}
      >
        <FolderPlus size={18} />
      </span>
      <div className="space-y-1">
        <div className="text-[13px] font-semibold text-[var(--studio-text-primary)]">
          {hasQuery ? s.browserEmptySearch : s.browserEmptyManagedTitle}
        </div>
        {!hasQuery && (
          <p className="mx-auto max-w-[420px] text-[12px] leading-relaxed text-[var(--studio-text-secondary)]">
            {s.browserEmptyManagedDesc}
          </p>
        )}
      </div>
      {!hasQuery && (
        <StudioButton type="button" size="sm" icon={<FolderPlus size={13} />} onClick={onCreateNew}>
          {s.browserCreateManagedBtn}
        </StudioButton>
      )}
    </div>
  );
}

function DeleteConfirmBanner({
  profile,
  isBusy,
  onCancel,
  onCloseInstance,
  onConfirmDelete,
}: {
  profile: ManagedBrowserProfileView;
  isBusy: boolean;
  onCancel: () => void;
  onCloseInstance: () => void;
  onConfirmDelete: () => void;
}) {
  const { s, t } = useTranslation();
  return (
    <div
      className="flex flex-wrap items-center justify-between gap-2 rounded-lg border px-3 py-2 text-[11.5px]"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--studio-status-error-container) 36%, transparent)',
        borderColor: 'color-mix(in srgb, var(--studio-status-error) 35%, transparent)',
      }}
    >
      <div className="min-w-0 flex-1">
        <div className="font-semibold text-[var(--studio-status-error)]">
          {t('browserConfirmDeleteTitle', { name: profile.name })}
        </div>
        <div className="text-[11px] text-[var(--studio-text-secondary)]">
          {profile.is_running
            ? s.browserConfirmDeleteRunning
            : t('browserConfirmDeleteDesc', { size: formatProfileBytes(profile.disk_bytes) })}
        </div>
      </div>
      <div className="flex shrink-0 items-center gap-1.5">
        <StudioButton type="button" size="xs" variant="outlined" onClick={onCancel}>
          {s.commonCancel}
        </StudioButton>
        {profile.is_running ? (
          <StudioButton type="button" size="xs" variant="neutral" loading={isBusy} onClick={onCloseInstance}>
            {s.browserActionCloseInstance}
          </StudioButton>
        ) : (
          <StudioButton type="button" size="xs" variant="destructive" loading={isBusy} onClick={onConfirmDelete}>
            {s.browserActionDelete}
          </StudioButton>
        )}
      </div>
    </div>
  );
}

function ManagedProfileRowActions({
  profile,
  isDefault,
  isBusy,
  menuOpen,
  onToggleMenu,
  onCloseMenu,
  onOpen,
  onCloseInstance,
  onEdit,
  onSetDefault,
  onClearCache,
  onRequestDelete,
}: {
  profile: ManagedBrowserProfileView;
  isDefault: boolean;
  isBusy: boolean;
  menuOpen: boolean;
  onToggleMenu: () => void;
  onCloseMenu: () => void;
  onOpen: () => void;
  onCloseInstance: () => void;
  onEdit: () => void;
  onSetDefault: () => void;
  onClearCache: () => void;
  onRequestDelete: () => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="flex shrink-0 items-center gap-1.5">
      <StudioButton
        type="button"
        size="xs"
        variant="tonal"
        disabled={isBusy || !profile.browser_available}
        icon={<ExternalLink size={12} />}
        onClick={onOpen}
      >
        {s.browserActionOpen}
      </StudioButton>
      {profile.is_running && (
        <StudioTooltip text={s.browserActionCloseInstance}>
          <button
            type="button"
            disabled={isBusy}
            onClick={onCloseInstance}
            className="flex h-[26px] w-[26px] cursor-pointer items-center justify-center rounded-lg border text-[var(--studio-status-warning)] transition-colors hover:bg-black/5 disabled:opacity-40 dark:hover:bg-white/10"
            style={{ borderColor: 'color-mix(in srgb, var(--studio-status-warning) 35%, transparent)' }}
            aria-label={s.browserActionCloseInstance}
          >
            <Power size={12} />
          </button>
        </StudioTooltip>
      )}
      <div className="relative">
        <button
          type="button"
          disabled={isBusy}
          onClick={onToggleMenu}
          className="flex h-[26px] w-[26px] cursor-pointer items-center justify-center rounded-lg text-[var(--studio-text-muted)] transition-colors hover:bg-black/5 hover:text-[var(--studio-text-primary)] dark:hover:bg-white/10"
          aria-label={s.browserActionEdit}
        >
          <EllipsisVertical size={14} />
        </button>
        <StudioDropdownMenu open={menuOpen} onClose={onCloseMenu} align="right" minWidth={176}>
          <StudioDropdownMenuItem text={s.browserActionEdit} leadingIcon={<Pencil size={13} />} onClick={() => { onCloseMenu(); onEdit(); }} />
          <StudioDropdownMenuItem text={s.browserActionSetDefault} leadingIcon={<Star size={13} />} disabled={isDefault} onClick={() => { onCloseMenu(); onSetDefault(); }} />
          <StudioDropdownMenuItem text={s.browserActionClearCache} leadingIcon={<Eraser size={13} />} disabled={profile.is_running} onClick={() => { onCloseMenu(); onClearCache(); }} />
          <StudioMenuDivider />
          <StudioDropdownMenuItem text={s.browserActionDelete} leadingIcon={<Trash2 size={13} />} isDestructive onClick={() => { onCloseMenu(); onRequestDelete(); }} />
        </StudioDropdownMenu>
      </div>
    </div>
  );
}

function ManagedProfileRowSummary({
  profile,
  isDefault,
  accountsById,
}: {
  profile: ManagedBrowserProfileView;
  isDefault: boolean;
  accountsById: Map<string, AccountInfo>;
}) {
  const { s, t } = useTranslation();
  const boundEmails = (profile.bound_account_ids ?? []).map((id) => accountsById.get(id)?.profile?.email || id);
  const boundLabel =
    boundEmails.length === 0
      ? s.browserUnboundLabel
      : boundEmails.length === 1
        ? boundEmails[0]
        : t('browserBoundCount', { count: boundEmails.length });
  const proxyLabel =
    profile.proxy_mode === 'account'
      ? s.browserProxyModeAccount
      : profile.proxy_mode === 'global'
        ? s.browserProxyModeGlobal
        : s.browserProxyModeSystem;

  return (
    <div className="flex min-w-0 flex-1 items-center gap-3">
      <BrowserBrandIcon browserId={profile.browser_id} engine={profile.browser_engine} size={15} withBadge />
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-1.5">
          {profile.is_running && (
            <StudioTooltip text={s.browserRunningBadge}>
              <span className="h-2 w-2 shrink-0 rounded-full" style={{ backgroundColor: 'var(--studio-status-success)' }} />
            </StudioTooltip>
          )}
          <span className="truncate text-[13px] font-semibold text-[var(--studio-text-primary)]">{profile.name}</span>
          <span className="text-[11px] text-[var(--studio-text-muted)]">· {profile.browser_name}</span>
          {isDefault && (
            <span
              className="inline-flex items-center gap-0.5 rounded px-1.5 py-0.5 text-[10px] font-semibold leading-none"
              style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 13%, transparent)', color: 'var(--studio-text-accent)' }}
            >
              <Check size={10} />
              {s.browserActionIsDefault}
            </span>
          )}
          {!profile.browser_available && (
            <span
              className="rounded px-1.5 py-0.5 text-[10px] font-semibold leading-none"
              style={{ backgroundColor: 'color-mix(in srgb, var(--studio-status-warning) 16%, transparent)', color: 'var(--studio-status-warning)' }}
            >
              {s.browserUnavailableBadge}
            </span>
          )}
        </div>
        <div className="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11px] text-[var(--studio-text-secondary)]">
          <span className="truncate font-mono text-[10.5px]">{boundLabel}</span>
          <span className="text-[var(--studio-text-muted)]">·</span>
          <span>{proxyLabel}</span>
          <span className="text-[var(--studio-text-muted)]">·</span>
          <span className="font-mono tabular-nums text-[var(--studio-text-muted)]">{formatProfileBytes(profile.disk_bytes)}</span>
          {profile.note && (
            <>
              <span className="text-[var(--studio-text-muted)]">·</span>
              <span className="truncate text-[var(--studio-text-muted)]">{profile.note}</span>
            </>
          )}
        </div>
      </div>
    </div>
  );
}

interface ManagedProfileRowProps {
  profile: ManagedBrowserProfileView;
  defaultTarget: BrowserLaunchTarget;
  accountsById: Map<string, AccountInfo>;
  isBusy: boolean;
  menuOpen: boolean;
  confirmingDelete: boolean;
  onToggleMenu: () => void;
  onCloseMenu: () => void;
  onOpen: () => void;
  onCloseInstance: () => void;
  onEdit: () => void;
  onSetDefault: () => void;
  onClearCache: () => void;
  onRequestDelete: () => void;
  onCancelDelete: () => void;
  onDelete: () => void;
}

function ManagedProfileRow(p: ManagedProfileRowProps) {
  const isDefault = sameBrowserTarget(p.defaultTarget, { mode: 'managed_profile', profile_id: p.profile.id });
  return (
    <div
      className="flex flex-col gap-2 rounded-xl px-3.5 py-2.5 transition-colors"
      style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 40%, var(--md-sys-color-surface))' }}
    >
      <div className="flex items-center justify-between gap-3">
        <ManagedProfileRowSummary profile={p.profile} isDefault={isDefault} accountsById={p.accountsById} />
        <ManagedProfileRowActions
          profile={p.profile}
          isDefault={isDefault}
          isBusy={p.isBusy}
          menuOpen={p.menuOpen}
          onToggleMenu={p.onToggleMenu}
          onCloseMenu={p.onCloseMenu}
          onOpen={p.onOpen}
          onCloseInstance={p.onCloseInstance}
          onEdit={p.onEdit}
          onSetDefault={p.onSetDefault}
          onClearCache={p.onClearCache}
          onRequestDelete={p.onRequestDelete}
        />
      </div>
      {p.confirmingDelete && (
        <DeleteConfirmBanner
          profile={p.profile}
          isBusy={p.isBusy}
          onCancel={p.onCancelDelete}
          onCloseInstance={p.onCloseInstance}
          onConfirmDelete={p.onDelete}
        />
      )}
    </div>
  );
}

export const BrowserManagedTab: React.FC<BrowserManagedTabProps> = ({
  profiles,
  defaultTarget,
  accountsById,
  hasQuery,
  busyId,
  onCreateNew,
  onOpen,
  onCloseInstance,
  onEdit,
  onSetDefault,
  onClearCache,
  onDelete,
}) => {
  const [menuOpenId, setMenuOpenId] = useState<string | null>(null);
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);

  if (profiles.length === 0) {
    return <ManagedEmptyState hasQuery={hasQuery} onCreateNew={onCreateNew} />;
  }

  return (
    <div className="flex flex-col gap-2">
      {profiles.map((profile) => (
        <ManagedProfileRow
          key={profile.id}
          profile={profile}
          defaultTarget={defaultTarget}
          accountsById={accountsById}
          isBusy={busyId === profile.id}
          menuOpen={menuOpenId === profile.id}
          confirmingDelete={confirmDeleteId === profile.id}
          onToggleMenu={() => setMenuOpenId(menuOpenId === profile.id ? null : profile.id)}
          onCloseMenu={() => setMenuOpenId(null)}
          onOpen={() => onOpen(profile)}
          onCloseInstance={() => onCloseInstance(profile)}
          onEdit={() => onEdit(profile)}
          onSetDefault={() => onSetDefault(profile)}
          onClearCache={() => onClearCache(profile)}
          onRequestDelete={() => setConfirmDeleteId(profile.id)}
          onCancelDelete={() => setConfirmDeleteId(null)}
          onDelete={() => {
            setConfirmDeleteId(null);
            onDelete(profile);
          }}
        />
      ))}
    </div>
  );
};
