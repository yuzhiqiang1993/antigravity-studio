import { EN_COMMON } from './locales/en-US/common.ts';
import { EN_OVERVIEW } from './locales/en-US/overview.ts';
import { EN_ACCOUNTS } from './locales/en-US/accounts.ts';
import { EN_MODELS } from './locales/en-US/models.ts';

export const enUS = {
  ...EN_COMMON,
  ...EN_OVERVIEW,
  ...EN_ACCOUNTS,
  ...EN_MODELS,
} as const;
