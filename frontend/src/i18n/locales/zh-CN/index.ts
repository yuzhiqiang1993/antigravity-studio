import { ZH_COMMON } from './common.ts';
import { ZH_OVERVIEW } from './overview.ts';
import { ZH_ACCOUNTS } from './accounts.ts';
import { ZH_MODELS } from './models.ts';

export const zhCN = {
  ...ZH_COMMON,
  ...ZH_OVERVIEW,
  ...ZH_ACCOUNTS,
  ...ZH_MODELS,
} as const;
