import { EN_ENTRY } from './entry.ts';
import { EN_COMMON } from './common.ts';
import { EN_OVERVIEW } from './overview.ts';
import { EN_ACCOUNTS } from './accounts.ts';
import { EN_ACCOUNT_DIAGNOSTICS } from './accountDiagnostics.ts';
import { EN_MODELS } from './models.ts';
import { EN_SESSIONS } from './sessions.ts';
import { EN_ACTIVITY } from './activity.ts';
import { EN_USAGE } from './usage.ts';
import { EN_SETTINGS } from './settings.ts';
import { EN_BACKUP } from './backup.ts';
import { EN_GLOBAL } from './global.ts';
import { EN_TRAY } from './tray.ts';
import { EN_BROWSER } from './browser.ts';

export const enUS = {
  ...EN_ENTRY,
  ...EN_COMMON,
  ...EN_OVERVIEW,
  ...EN_ACCOUNTS,
  ...EN_ACCOUNT_DIAGNOSTICS,
  ...EN_MODELS,
  ...EN_SESSIONS,
  ...EN_ACTIVITY,
  ...EN_USAGE,
  ...EN_SETTINGS,
  ...EN_BACKUP,
  ...EN_GLOBAL,
  ...EN_TRAY,
  ...EN_BROWSER,
} as const;
