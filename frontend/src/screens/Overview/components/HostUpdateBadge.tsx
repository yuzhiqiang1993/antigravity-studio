import React, { useEffect, useState } from 'react';
import { ChevronDown, Copy, ExternalLink, Terminal } from 'lucide-react';
import { isMyGo } from 'mygo-runtime';
import { useTranslation } from '../../../i18n';
import { StudioApi } from '../../../ipc/bindings';
import { copyTextToClipboard } from '../../../utils/clipboard';
import { getCliUpgradeCommands } from '../../../domain/topology/hostMeta';
import type { HostKey } from '../../../domain/topology/types';
import {
  StudioDropdownMenu,
  StudioDropdownMenuItem,
  StudioMenuDivider,
  StudioMenuSectionLabel,
} from '../../../components/ui/StudioMenu';

export interface HostUpdateBadgeProps {
  hostKey: HostKey;
  latestVersion: string;
  updateUrl: string;
}

const BADGE_CLASS =
  'inline-flex items-center gap-0.5 px-1.5 py-px rounded text-[8.5px] font-mono font-bold studio-badge-warning border hover:bg-[var(--studio-badge-warning-hover-bg)] transition-colors shrink-0 whitespace-nowrap cursor-pointer shadow-2xs';

let cachedRuntimePlatform: string | undefined;
let platformRequest: Promise<string | undefined> | null = null;

function resolveRuntimePlatform(): Promise<string | undefined> {
  if (cachedRuntimePlatform !== undefined) {
    return Promise.resolve(cachedRuntimePlatform);
  }
  if (!isMyGo()) {
    return Promise.resolve(undefined);
  }
  if (!platformRequest) {
    platformRequest = StudioApi.getAppInfo()
      .then((info) => {
        cachedRuntimePlatform = info?.platform?.trim() || undefined;
        return cachedRuntimePlatform;
      })
      .catch(() => undefined)
      .finally(() => {
        platformRequest = null;
      });
  }
  return platformRequest;
}

function openDownloadPage(url: string) {
  if (isMyGo()) {
    void StudioApi.openExternalURL(url).catch(() => {
      window.open(url, '_blank', 'noopener,noreferrer');
    });
    return;
  }
  window.open(url, '_blank', 'noopener,noreferrer');
}

export const HostUpdateBadge: React.FC<HostUpdateBadgeProps> = ({
  hostKey,
  latestVersion,
  updateUrl,
}) => {
  const { s, t } = useTranslation();
  const [menuOpen, setMenuOpen] = useState(false);
  const [runtimePlatform, setRuntimePlatform] = useState<string | undefined>(cachedRuntimePlatform);
  const cleanVersion = latestVersion.replace(/^v/, '');

  useEffect(() => {
    if (hostKey !== 'cli' || runtimePlatform !== undefined) return;
    let active = true;
    void resolveRuntimePlatform().then((platform) => {
      if (active && platform) {
        setRuntimePlatform(platform);
      }
    });
    return () => {
      active = false;
    };
  }, [hostKey, runtimePlatform]);

  if (hostKey !== 'cli') {
    return (
      <a
        href={updateUrl}
        target="_blank"
        rel="noreferrer"
        onClick={(e) => e.stopPropagation()}
        className={BADGE_CLASS}
        title={t('hostNewVersionAvailableTitle', { version: cleanVersion })}
      >
        <span>↑ v{cleanVersion}</span>
      </a>
    );
  }

  const upgradeCommands = getCliUpgradeCommands(runtimePlatform);

  return (
    <div
      className="relative inline-flex shrink-0"
      onClick={(e) => e.stopPropagation()}
    >
      <button
        type="button"
        aria-haspopup="menu"
        aria-expanded={menuOpen}
        onClick={() => setMenuOpen((prev) => !prev)}
        className={BADGE_CLASS}
        title={t('hostCliUpgradeTitle', { version: cleanVersion })}
      >
        <span>↑ v{cleanVersion}</span>
        <ChevronDown
          size={9}
          className={`transition-transform duration-150 ${menuOpen ? 'rotate-180' : ''}`}
        />
      </button>

      <StudioDropdownMenu
        open={menuOpen}
        onClose={() => setMenuOpen(false)}
        align="right"
        minWidth={240}
      >
        <StudioMenuSectionLabel
          text={t('hostCliUpgradeMenuTitle', { version: cleanVersion })}
        />
        {upgradeCommands.map((option) => (
          <StudioDropdownMenuItem
            key={option.id}
            leadingIcon={option.id === 'bash' ? <Copy size={13} /> : <Terminal size={13} />}
            text={
              <span className="block truncate" title={option.command}>
                {s[option.labelKey]}
              </span>
            }
            trailingText={option.badge}
            onClick={() => {
              setMenuOpen(false);
              void copyTextToClipboard(option.command, s.hostCliUpgradeCommandCopied);
            }}
          />
        ))}
        <StudioMenuDivider />
        <StudioDropdownMenuItem
          leadingIcon={<ExternalLink size={13} />}
          text={s.hostCliUpgradeOpenPage}
          onClick={() => {
            setMenuOpen(false);
            openDownloadPage(updateUrl);
          }}
        />
      </StudioDropdownMenu>
    </div>
  );
};
