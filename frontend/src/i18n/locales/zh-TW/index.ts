import { TW_ENTRY } from './entry.ts';
import { TW_COMMON } from './common.ts';
import { TW_OVERVIEW } from './overview.ts';
import { TW_ACCOUNTS } from './accounts.ts';
import { TW_ACCOUNT_DIAGNOSTICS } from './accountDiagnostics.ts';
import { TW_MODELS } from './models.ts';
import { TW_SESSIONS } from './sessions.ts';
import { TW_ACTIVITY } from './activity.ts';
import { TW_USAGE } from './usage.ts';
import { TW_SETTINGS } from './settings.ts';
import { TW_BACKUP } from './backup.ts';
import { TW_GLOBAL } from './global.ts';
import { TW_TRAY } from './tray.ts';
import { TW_BROWSER } from './browser.ts';

export const zhTW = {
  ...TW_ENTRY,
  ...TW_COMMON,
  ...TW_OVERVIEW,
  ...TW_ACCOUNTS,
  ...TW_ACCOUNT_DIAGNOSTICS,
  ...TW_MODELS,
  ...TW_SESSIONS,
  ...TW_ACTIVITY,
  ...TW_USAGE,
  ...TW_SETTINGS,
  ...TW_BACKUP,
  ...TW_GLOBAL,
  ...TW_TRAY,
  ...TW_BROWSER,
} as const;
