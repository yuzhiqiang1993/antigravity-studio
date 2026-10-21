import { notify } from '../stores/useNotificationStore';

/**
 * 稳如磐石的剪贴板复制工具函数：
 * 1. 优先调用浏览器 navigator.clipboard.writeText（在现代 WKWebView / WebView2 下 100% 硬件级生效）；
 * 2. 回退到经典 document.execCommand('copy')。
 */
export async function copyTextToClipboard(text: string, successNotice?: string): Promise<boolean> {
  if (!text) {
    notify.warning('内容为空，无法复制');
    return false;
  }

  let success = false;

  // 1. 现代 Web 剪贴板
  if (typeof navigator !== 'undefined' && navigator.clipboard && typeof navigator.clipboard.writeText === 'function') {
    try {
      await navigator.clipboard.writeText(text);
      success = true;
    } catch (err) {
      console.warn('[Clipboard] navigator.clipboard.writeText failed, trying execCommand fallback:', err);
    }
  }

  // 2. 经典 input/textarea execCommand 兜底
  if (!success && typeof document !== 'undefined') {
    try {
      const textarea = document.createElement('textarea');
      textarea.value = text;
      textarea.style.position = 'fixed';
      textarea.style.left = '-9999px';
      textarea.style.top = '-9999px';
      textarea.setAttribute('readonly', '');
      document.body.appendChild(textarea);
      textarea.select();
      textarea.setSelectionRange(0, 99999);
      success = document.execCommand('copy');
      document.body.removeChild(textarea);
    } catch (err) {
      console.error('[Clipboard] execCommand fallback failed:', err);
    }
  }

  if (success) {
    if (successNotice) {
      notify.success(successNotice);
    }
  } else {
    notify.error('复制失败，请检查系统剪贴板权限');
  }

  return success;
}
