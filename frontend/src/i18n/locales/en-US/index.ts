import { EN_COMMON } from './common.ts';
import { EN_OVERVIEW } from './overview.ts';
import { EN_ACCOUNTS } from './accounts.ts';
import { EN_MODELS } from './models.ts';

export const enUS = {
  ...EN_COMMON,
  ...EN_OVERVIEW,
  ...EN_ACCOUNTS,
  ...EN_MODELS,
} as const;
