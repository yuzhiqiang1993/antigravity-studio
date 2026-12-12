import { dictionaryFor } from '../i18n/lookup';
import { notify } from '../stores/useNotificationStore';
import { useThemeStore } from '../stores/useThemeStore';

async function writeClipboard(text: string): Promise<boolean> {
  try {
    if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // 部分 WebView 拒绝异步剪贴板权限，继续尝试选区复制。
  }

  if (typeof document === 'undefined') return false;
  const textarea = document.createElement('textarea');
  try {
    textarea.value = text;
    textarea.style.position = 'fixed';
    textarea.style.left = '-9999px';
    textarea.setAttribute('readonly', '');
    document.body.appendChild(textarea);
    textarea.select();
    textarea.setSelectionRange(0, textarea.value.length);
    return document.execCommand('copy');
  } catch {
    return false;
  } finally {
    textarea.remove();
  }
}

export async function copyTextToClipboard(
  text: string,
  successNotice?: string,
  isCurrent?: () => boolean,
): Promise<boolean> {
  const copied = Boolean(text) && await writeClipboard(text);
  if (isCurrent && !isCurrent()) return false;
  if (!copied) {
    const s = dictionaryFor(useThemeStore.getState().language);
    if (text) notify.error(s.commonCopyFailed);
    else notify.warning(s.commonCopyEmpty);
  } else if (successNotice) {
    notify.success(successNotice);
  }
  return copied;
}
