/** 在弹窗内使用同一层容器，避免浮层被父级的 overflow 或 transform 裁切。 */
export function dialogRoot() {
  if (typeof document === 'undefined') return null;
  return document.getElementById('studio-dialog-root') ?? document.body;
}
