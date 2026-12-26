import { PT_BR_ENTRY } from './entry.ts';
import { PT_BR_COMMON } from './common.ts';
import { PT_BR_OVERVIEW } from './overview.ts';
import { PT_BR_ACCOUNTS } from './accounts.ts';
import { PT_BR_ACCOUNT_DIAGNOSTICS } from './accountDiagnostics.ts';
import { PT_BR_MODELS } from './models.ts';
import { PT_BR_SESSIONS } from './sessions.ts';
import { PT_BR_ACTIVITY } from './activity.ts';
import { PT_BR_USAGE } from './usage.ts';
import { PT_BR_SETTINGS } from './settings.ts';
import { PT_BR_BACKUP } from './backup.ts';
import { PT_BR_GLOBAL } from './global.ts';
import { PT_BR_TRAY } from './tray.ts';
import { PT_BR_BROWSER } from './browser.ts';

export const ptBR = {
  ...PT_BR_ENTRY,
  ...PT_BR_COMMON,
  ...PT_BR_OVERVIEW,
  ...PT_BR_ACCOUNTS,
  ...PT_BR_ACCOUNT_DIAGNOSTICS,
  ...PT_BR_MODELS,
  ...PT_BR_SESSIONS,
  ...PT_BR_ACTIVITY,
  ...PT_BR_USAGE,
  ...PT_BR_SETTINGS,
  ...PT_BR_BACKUP,
  ...PT_BR_GLOBAL,
  ...PT_BR_TRAY,
  ...PT_BR_BROWSER,
} as const;
