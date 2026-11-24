import type { I18nDictionary } from '../../i18n/types';
import { DEFAULT_GATEWAY_PORT } from '../../utils/gatewayPort';
import { CLI_LAUNCH_COMMAND, HOST_DISPLAY_NAME, HOST_DOWNLOAD_URL, HOST_OFFICIAL_URL, type HostKey } from '../topology/types';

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
    return normalized === 'windows' || normalized.startsWith('win');
  }
  if (typeof navigator === 'undefined') {
    return false;
  }
  const hint = `${navigator.platform ?? ''} ${navigator.userAgent ?? ''}`.toLowerCase();
  return hint.includes('win');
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
    ? `CLOUD_CODE_URL=http://127.0.0.1:${actualPort} agy-studio --dangerously-skip-permissions`
    : CLI_LAUNCH_COMMAND;
}

export function getHostMeta(hostKey: HostKey, s: I18nDictionary) {
  const common = { title: HOST_DISPLAY_NAME[hostKey], downloadUrl: HOST_DOWNLOAD_URL[hostKey], officialUrl: HOST_OFFICIAL_URL[hostKey] };
  switch (hostKey) {
    case 'app': return { ...common, desc: s.hostAppSubtitle || '官方桌面客户端 · 原生运行', onboardingDesc: s.hostAppOnboardingShort || '支持官方客户端直接接入' };
    case 'extension': return { ...common, desc: s.hostExtensionSubtitle || 'VS Code 插件 · 实时拦截', onboardingDesc: s.hostExtensionOnboardingShort || '支持官方插件直接转发' };
    case 'cli': return { ...common, desc: s.hostCliSubtitle || '命令行终端工具 · 守护进程', onboardingDesc: s.hostCliOnboardingShort || '终端里直接用的命令行版本' };
    case 'ide': return { ...common, desc: s.hostIdeSubtitle || '官方定制 IDE · 深度集成', onboardingDesc: s.hostIdeOnboardingShort || '官方独立 IDE 版本' };
  }
}
