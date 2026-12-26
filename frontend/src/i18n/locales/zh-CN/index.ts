import { ZH_ENTRY } from './entry.ts';
import { ZH_COMMON } from './common.ts';
import { ZH_OVERVIEW } from './overview.ts';
import { ZH_ACCOUNTS } from './accounts.ts';
import { ZH_ACCOUNT_DIAGNOSTICS } from './accountDiagnostics.ts';
import { ZH_MODELS } from './models.ts';
import { ZH_SESSIONS } from './sessions.ts';
import { ZH_ACTIVITY } from './activity.ts';
import { ZH_USAGE } from './usage.ts';
import { ZH_SETTINGS } from './settings.ts';
import { ZH_BACKUP } from './backup.ts';
import { ZH_GLOBAL } from './global.ts';
import { ZH_TRAY } from './tray.ts';
import { ZH_BROWSER } from './browser.ts';

export const zhCN = {
  ...ZH_ENTRY,
  ...ZH_COMMON,
  ...ZH_OVERVIEW,
  ...ZH_ACCOUNTS,
  ...ZH_ACCOUNT_DIAGNOSTICS,
  ...ZH_MODELS,
  ...ZH_SESSIONS,
  ...ZH_ACTIVITY,
  ...ZH_USAGE,
  ...ZH_SETTINGS,
  ...ZH_BACKUP,
  ...ZH_GLOBAL,
  ...ZH_TRAY,
  ...ZH_BROWSER,
} as const;
