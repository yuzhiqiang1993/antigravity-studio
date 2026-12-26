import type { TranslationParams } from './types.ts';

// 同时兼容 {{name}}、${name}、{name} 和 $name。单次替换，参数内容不再参与插值。
export const PLACEHOLDER = /\{\{(\w+)\}\}|\$?\{(\w+)\}|\$([A-Za-z_]\w*)/g;

export function fillTemplate(template: string, params?: TranslationParams): string {
  if (!template || !params) return template || '';
  return template.replace(PLACEHOLDER, (match, doubleBraces, braces, plain) => {
    const key = doubleBraces ?? braces ?? plain;
    return Object.prototype.hasOwnProperty.call(params, key) ? String(params[key]) : match;
  });
}
