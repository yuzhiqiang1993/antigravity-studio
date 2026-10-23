import type { ModelQuotaInfo } from '../../types';

/** 只使用当前账号返回的模型 ID，不从套餐、状态或全局模型目录推断版本。 */
export function claudeModelVersions(models?: Pick<ModelQuotaInfo, 'id'>[] | null): string[] {
  const versions = new Set<string>();
  for (const model of models ?? []) {
    const match = /^claude-(?:opus|sonnet|haiku)-(\d+)[.-](\d+)(?:[-.]|$)/i.exec(model.id);
    if (match) versions.add(`${Number(match[1])}.${Number(match[2])}`);
  }
  return [...versions].sort((a, b) => {
    const [aMajor, aMinor] = a.split('.').map(Number);
    const [bMajor, bMinor] = b.split('.').map(Number);
    return bMajor - aMajor || bMinor - aMinor;
  });
}
