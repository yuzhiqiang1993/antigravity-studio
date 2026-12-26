import { VI_ENTRY } from './entry.ts';
import { VI_COMMON } from './common.ts';
import { VI_OVERVIEW } from './overview.ts';
import { VI_ACCOUNTS } from './accounts.ts';
import { VI_ACCOUNT_DIAGNOSTICS } from './accountDiagnostics.ts';
import { VI_MODELS } from './models.ts';
import { VI_SESSIONS } from './sessions.ts';
import { VI_ACTIVITY } from './activity.ts';
import { VI_USAGE } from './usage.ts';
import { VI_SETTINGS } from './settings.ts';
import { VI_BACKUP } from './backup.ts';
import { VI_GLOBAL } from './global.ts';
import { VI_TRAY } from './tray.ts';
import { VI_BROWSER } from './browser.ts';

export const vi = {
  ...VI_ENTRY,
  ...VI_COMMON,
  ...VI_OVERVIEW,
  ...VI_ACCOUNTS,
  ...VI_ACCOUNT_DIAGNOSTICS,
  ...VI_MODELS,
  ...VI_SESSIONS,
  ...VI_ACTIVITY,
  ...VI_USAGE,
  ...VI_SETTINGS,
  ...VI_BACKUP,
  ...VI_GLOBAL,
  ...VI_TRAY,
  ...VI_BROWSER,
} as const;
