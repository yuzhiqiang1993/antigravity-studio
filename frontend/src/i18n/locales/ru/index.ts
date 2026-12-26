import { RU_ENTRY } from './entry.ts';
import { RU_COMMON } from './common.ts';
import { RU_OVERVIEW } from './overview.ts';
import { RU_ACCOUNTS } from './accounts.ts';
import { RU_ACCOUNT_DIAGNOSTICS } from './accountDiagnostics.ts';
import { RU_MODELS } from './models.ts';
import { RU_SESSIONS } from './sessions.ts';
import { RU_ACTIVITY } from './activity.ts';
import { RU_USAGE } from './usage.ts';
import { RU_SETTINGS } from './settings.ts';
import { RU_BACKUP } from './backup.ts';
import { RU_GLOBAL } from './global.ts';
import { RU_TRAY } from './tray.ts';
import { RU_BROWSER } from './browser.ts';

export const ru = {
  ...RU_ENTRY,
  ...RU_COMMON,
  ...RU_OVERVIEW,
  ...RU_ACCOUNTS,
  ...RU_ACCOUNT_DIAGNOSTICS,
  ...RU_MODELS,
  ...RU_SESSIONS,
  ...RU_ACTIVITY,
  ...RU_USAGE,
  ...RU_SETTINGS,
  ...RU_BACKUP,
  ...RU_GLOBAL,
  ...RU_TRAY,
  ...RU_BROWSER,
} as const;
