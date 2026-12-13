import type { I18nDictionary } from '../../i18n/types';
import { DEFAULT_GATEWAY_PORT, formatGatewayOrigin } from '../../utils/gatewayPort';
import { CLI_LAUNCH_COMMAND, HOST_DISPLAY_NAME, HOST_DOWNLOAD_URL, HOST_OFFICIAL_URL, type HostKey } from './types';

export function getCliInstallCommand(platform?: string): string | null {
  return platform === 'darwin' || platform === 'linux'
    ? 'curl -fsSL https://antigravity.google/install.sh | bash'
    : null;
}

export const CLI_UPGRADE_COMMANDS = {
  mac: 'curl -fsSL https://antigravity.google/cli/install.sh | bash',
  windowsPowerShell: 'irm https://antigravity.google/cli/install.ps1 | iex',
  windowsCmd: 'curl -fsSL https://antigravity.google/cli/install.cmd -o install.cmd && install.cmd && del install.cmd',
} as const;

export interface CliUpgradeCommandOption {
  id: 'bash' | 'powershell' | 'cmd';
  labelKey: 'hostCliUpgradeCopyCommand' | 'hostCliUpgradeCopyPowerShell' | 'hostCliUpgradeCopyCmd';
  badge: string;
  command: string;
}

export function isWindowsPlatform(platform?: string): boolean {
  const normalized = (platform ?? '').trim().toLowerCase();
  if (normalized) {
    return normalized.startsWith('win');
  }
  if (typeof navigator === 'undefined') {
    return false;
  }
  const hint = `${navigator.platform ?? ''} ${navigator.userAgent ?? ''}`;
  return /\bwin(?:dows|32|64)?\b/i.test(hint);
}

export function getCliUpgradeCommands(platform?: string): CliUpgradeCommandOption[] {
  if (isWindowsPlatform(platform)) {
    return [
      {
        id: 'powershell',
        labelKey: 'hostCliUpgradeCopyPowerShell',
        badge: 'PowerShell',
        command: CLI_UPGRADE_COMMANDS.windowsPowerShell,
      },
      {
        id: 'cmd',
        labelKey: 'hostCliUpgradeCopyCmd',
        badge: 'CMD',
        command: CLI_UPGRADE_COMMANDS.windowsCmd,
      },
    ];
  }
  return [
    {
      id: 'bash',
      labelKey: 'hostCliUpgradeCopyCommand',
      badge: 'bash',
      command: CLI_UPGRADE_COMMANDS.mac,
    },
  ];
}

export function getCliLaunchCommand(actualPort: number): string {
  return actualPort > 0 && actualPort !== DEFAULT_GATEWAY_PORT
    ? `CLOUD_CODE_URL=${formatGatewayOrigin(actualPort)} agy-studio --dangerously-skip-permissions`
    : CLI_LAUNCH_COMMAND;
}

export function getHostMeta(hostKey: HostKey, s: I18nDictionary) {
  const common = { title: HOST_DISPLAY_NAME[hostKey], downloadUrl: HOST_DOWNLOAD_URL[hostKey], officialUrl: HOST_OFFICIAL_URL[hostKey] };
  switch (hostKey) {
    case 'app': return { ...common, desc: s.hostAppSubtitle, onboardingDesc: s.hostAppOnboardingShort };
    case 'extension': return { ...common, desc: s.hostExtensionSubtitle, onboardingDesc: s.hostExtensionOnboardingShort };
    case 'cli': return { ...common, desc: s.hostCliSubtitle, onboardingDesc: s.hostCliOnboardingShort };
    case 'ide': return { ...common, desc: s.hostIdeSubtitle, onboardingDesc: s.hostIdeOnboardingShort };
  }
}
