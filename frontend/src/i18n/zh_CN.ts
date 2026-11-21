import { ZH_COMMON } from './locales/zh-CN/common.ts';
import { ZH_OVERVIEW } from './locales/zh-CN/overview.ts';
import { ZH_ACCOUNTS } from './locales/zh-CN/accounts.ts';
import { ZH_MODELS } from './locales/zh-CN/models.ts';

export const zhCN = {
  ...ZH_COMMON,
  ...ZH_OVERVIEW,
  ...ZH_ACCOUNTS,
  ...ZH_MODELS,
} as const;
