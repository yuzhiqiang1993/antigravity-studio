import { ID_ENTRY } from './entry.ts';
import { ID_COMMON } from './common.ts';
import { ID_OVERVIEW } from './overview.ts';
import { ID_ACCOUNTS } from './accounts.ts';
import { ID_ACCOUNT_DIAGNOSTICS } from './accountDiagnostics.ts';
import { ID_MODELS } from './models.ts';
import { ID_SESSIONS } from './sessions.ts';
import { ID_ACTIVITY } from './activity.ts';
import { ID_USAGE } from './usage.ts';
import { ID_SETTINGS } from './settings.ts';
import { ID_BACKUP } from './backup.ts';
import { ID_GLOBAL } from './global.ts';
import { ID_TRAY } from './tray.ts';
import { ID_BROWSER } from './browser.ts';

export const id = {
  ...ID_ENTRY,
  ...ID_COMMON,
  ...ID_OVERVIEW,
  ...ID_ACCOUNTS,
  ...ID_ACCOUNT_DIAGNOSTICS,
  ...ID_MODELS,
  ...ID_SESSIONS,
  ...ID_ACTIVITY,
  ...ID_USAGE,
  ...ID_SETTINGS,
  ...ID_BACKUP,
  ...ID_GLOBAL,
  ...ID_TRAY,
  ...ID_BROWSER,
} as const;
