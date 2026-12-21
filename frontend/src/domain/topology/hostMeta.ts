import type { I18nDictionary } from '../../i18n/types';
import { DEFAULT_GATEWAY_PORT, formatGatewayOrigin } from '../../utils/gatewayPort';
import { CLI_LAUNCH_COMMAND, HOST_DISPLAY_NAME, HOST_DOWNLOAD_URL, HOST_OFFICIAL_URL, type HostKey } from './types';

const CLI_UPGRADE_COMMANDS = {
  unix: 'rm -f "$HOME/.local/bin/agy" && curl -fsSL https://antigravity.google/cli/install.sh | bash',
  windowsPowerShell: 'Remove-Item "$env:LOCALAPPDATA\\agy\\bin\\agy.exe" -Force -ErrorAction SilentlyContinue; irm https://antigravity.google/cli/install.ps1 | iex',
  windowsCmd: '(if exist "%LOCALAPPDATA%\\agy\\bin\\agy.exe" del /f /q "%LOCALAPPDATA%\\agy\\bin\\agy.exe") && curl -fsSL https://antigravity.google/cli/install.cmd -o install.cmd && install.cmd && del install.cmd',
} as const;

interface CliUpgradeCommandOption {
  id: 'bash' | 'powershell' | 'cmd';
  labelKey: 'hostCliUpgradeCopyCommand' | 'hostCliUpgradeCopyPowerShell' | 'hostCliUpgradeCopyCmd';
  badge: string;
  command: string;
}

function isWindowsPlatform(platform?: string): boolean {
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
      command: CLI_UPGRADE_COMMANDS.unix,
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
