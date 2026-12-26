import { ES_ENTRY } from './entry.ts';
import { ES_COMMON } from './common.ts';
import { ES_OVERVIEW } from './overview.ts';
import { ES_ACCOUNTS } from './accounts.ts';
import { ES_ACCOUNT_DIAGNOSTICS } from './accountDiagnostics.ts';
import { ES_MODELS } from './models.ts';
import { ES_SESSIONS } from './sessions.ts';
import { ES_ACTIVITY } from './activity.ts';
import { ES_USAGE } from './usage.ts';
import { ES_SETTINGS } from './settings.ts';
import { ES_BACKUP } from './backup.ts';
import { ES_GLOBAL } from './global.ts';
import { ES_TRAY } from './tray.ts';
import { ES_BROWSER } from './browser.ts';

export const es = {
  ...ES_ENTRY,
  ...ES_COMMON,
  ...ES_OVERVIEW,
  ...ES_ACCOUNTS,
  ...ES_ACCOUNT_DIAGNOSTICS,
  ...ES_MODELS,
  ...ES_SESSIONS,
  ...ES_ACTIVITY,
  ...ES_USAGE,
  ...ES_SETTINGS,
  ...ES_BACKUP,
  ...ES_GLOBAL,
  ...ES_TRAY,
  ...ES_BROWSER,
} as const;
