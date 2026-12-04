/** 按顺序比较两个字符串列表，供列表刷新时判断能否复用原对象。 */
export function sameStringList(
  a?: readonly string[] | null,
  b?: readonly string[] | null,
): boolean {
  if (a === b) return true;
  if (!a || !b || a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) {
    if (a[i] !== b[i]) return false;
  }
  return true;
}
