export function bindElementResizeReport(
  element: HTMLElement | null,
  report: (element: HTMLElement) => void,
): (() => void) | undefined {
  if (!element) return undefined;
  const notify = () => report(element);
  notify();
  const observer = new ResizeObserver(notify);
  observer.observe(element);
  window.addEventListener('resize', notify);
  return () => {
    observer.disconnect();
    window.removeEventListener('resize', notify);
  };
}
