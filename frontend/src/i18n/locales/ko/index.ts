import { KO_ENTRY } from './entry.ts';
import { KO_COMMON } from './common.ts';
import { KO_OVERVIEW } from './overview.ts';
import { KO_ACCOUNTS } from './accounts.ts';
import { KO_ACCOUNT_DIAGNOSTICS } from './accountDiagnostics.ts';
import { KO_MODELS } from './models.ts';
import { KO_SESSIONS } from './sessions.ts';
import { KO_ACTIVITY } from './activity.ts';
import { KO_USAGE } from './usage.ts';
import { KO_SETTINGS } from './settings.ts';
import { KO_BACKUP } from './backup.ts';
import { KO_GLOBAL } from './global.ts';
import { KO_TRAY } from './tray.ts';
import { KO_BROWSER } from './browser.ts';

export const ko = {
  ...KO_ENTRY,
  ...KO_COMMON,
  ...KO_OVERVIEW,
  ...KO_ACCOUNTS,
  ...KO_ACCOUNT_DIAGNOSTICS,
  ...KO_MODELS,
  ...KO_SESSIONS,
  ...KO_ACTIVITY,
  ...KO_USAGE,
  ...KO_SETTINGS,
  ...KO_BACKUP,
  ...KO_GLOBAL,
  ...KO_TRAY,
  ...KO_BROWSER,
} as const;
