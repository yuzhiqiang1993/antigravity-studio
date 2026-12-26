import { JA_ENTRY } from './entry.ts';
import { JA_COMMON } from './common.ts';
import { JA_OVERVIEW } from './overview.ts';
import { JA_ACCOUNTS } from './accounts.ts';
import { JA_ACCOUNT_DIAGNOSTICS } from './accountDiagnostics.ts';
import { JA_MODELS } from './models.ts';
import { JA_SESSIONS } from './sessions.ts';
import { JA_ACTIVITY } from './activity.ts';
import { JA_USAGE } from './usage.ts';
import { JA_SETTINGS } from './settings.ts';
import { JA_BACKUP } from './backup.ts';
import { JA_GLOBAL } from './global.ts';
import { JA_TRAY } from './tray.ts';
import { JA_BROWSER } from './browser.ts';

export const ja = {
  ...JA_ENTRY,
  ...JA_COMMON,
  ...JA_OVERVIEW,
  ...JA_ACCOUNTS,
  ...JA_ACCOUNT_DIAGNOSTICS,
  ...JA_MODELS,
  ...JA_SESSIONS,
  ...JA_ACTIVITY,
  ...JA_USAGE,
  ...JA_SETTINGS,
  ...JA_BACKUP,
  ...JA_GLOBAL,
  ...JA_TRAY,
  ...JA_BROWSER,
} as const;
