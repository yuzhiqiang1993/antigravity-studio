/** 对齐 CMP OverviewScreen 宿主网格：1360dp 三列、640dp 两列、否则单列。 */
export function resolveHostGridColumns(contentWidth: number): 1 | 2 | 3 {
  if (contentWidth >= 1360) return 3;
  if (contentWidth >= 640) return 2;
  return 1;
}
