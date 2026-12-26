import { dictionaryFor } from '../i18n/lookup.ts';

/** UI 保存边界：只有成功才发布状态；已处理的失败返回 false，不向事件回调泄漏拒绝。 */
export async function runConfigSave(
  save: () => Promise<void | boolean>,
  onSaved: () => void,
  onError: (error: unknown) => void,
): Promise<boolean> {
  try {
    if (await save() === false) return false;
  } catch (error) {
    onError(error);
    return false;
  }
  onSaved();
  return true;
}

export function configSaveErrorMessage(error: unknown, fallback: string = dictionaryFor().commonUnknownError): string {
  if (typeof error === 'string' && error) return error;
  if (error && typeof error === 'object' && 'message' in error && typeof error.message === 'string' && error.message) {
    return error.message;
  }
  return fallback;
}
