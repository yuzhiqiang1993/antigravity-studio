import { dictionaryFor } from '../i18n/lookup';
import { notify, useNotificationStore } from '../stores/useNotificationStore';
import { useThemeStore } from '../stores/useThemeStore';

function copySelection(text: string): boolean {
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
  const s = dictionaryFor(useThemeStore.getState().language);
  if (!text) {
    notify.warning(s.commonCopyEmpty);
    return false;
  }
  const latestWrite = useNotificationStore.getState().beginClipboardWrite();
  let copied = false;
  try {
    if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      copied = true;
    }
  } catch {
    // 部分 WebView 拒绝异步剪贴板权限，继续尝试选区复制。
  }
  if (!latestWrite() || (isCurrent && !isCurrent())) return false;
  if (!copied && !copySelection(text)) {
    notify.error(s.commonCopyFailed);
    return false;
  }
  if (successNotice) notify.success(successNotice);
  return true;
}
