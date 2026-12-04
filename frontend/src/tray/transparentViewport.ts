export function enforceTransparentViewport(): void {
  if (typeof document === 'undefined') return;
  document.documentElement.style.setProperty('background', 'transparent', 'important');
  document.documentElement.style.setProperty('background-color', 'transparent', 'important');
  document.body.style.setProperty('background', 'transparent', 'important');
  document.body.style.setProperty('background-color', 'transparent', 'important');
  document.body.style.overflow = 'hidden';
}
