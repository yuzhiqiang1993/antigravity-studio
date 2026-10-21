/**
 * L5 攻坚线 —— Usage（用量统计）页面增量 i18n 词条。
 *
 * 归属：仅 Usage 页面（`screens/Usage/**`）使用。
 * 契约：`L5_USAGE_ZH` 与 `L5_USAGE_EN` 的 **key 集合必须完全一致**，
 *       且不得与 `zh_CN.ts` / `en_US.ts` 中的既有 key 重复（重复即覆盖，属缺陷）。
 *
 * 模板占位符支持三种写法，由 `useTranslation().t(key, params)` 统一替换：
 *   - `$count`            （CMP 原生写法，词边界安全）
 *   - `${seconds}`        （CMP 模板字符串写法）
 *   - `{{param}}`         （既有字典写法）
 */
export const L5_USAGE_ZH = {} as const;

export const L5_USAGE_EN = {} as const;
