/**
 * 拓扑锚点几何计算
 */

/**
 * 均分锚点偏移：把 total 条线在卡片高度内按 i/(n+1) 等距排布。
 *
 * 相比二分槽位（1/2、1/4、3/4、1/8…），并发数变化时不会出现
 * 「两条线挤在边缘」或「贴到顶部/底部」；顺序仍按稳定 slot 排序，
 * 因此同一会话在并发数不变时位置固定。
 */
export function calculateEvenAnchorOffset(
  position: number,
  total: number,
  length: number,
  inset: number
): number {
  const count = Math.max(1, total);
  const index = Math.min(Math.max(0, Math.floor(position)), count - 1);
  const usable = Math.max(1, length - 2 * inset);
  return ((index + 1) / (count + 1) - 0.5) * usable;
}

/**
 * 稳定槽位保持器：为每个会话 key 分配唯一固定 slot，生命周期内绝对静止。
 *
 * 对齐 CMP `sessionHostSlotMap` / `sessionTargetSlotMap`：
 * 1. `retainAll(currentKeys)` 清理已完全退场 key；
 * 2. 同组内找最小可用 slot（`generateSequence(0){it+1}.first{it !in usedSlots}` 的等价实现）；
 * 3. 已有 key 的 slot 永不重排。
 */
export class TopologySlotAllocator {
  private readonly slotByKey = new Map<string, number>();

  /**
   * 依据当前存活会话集合与分组维度分配槽位，返回 key -> slot 的只读快照。
   */
  allocate<K extends string>(items: Array<{ slotKey: string; groupKey: K }>): Map<string, number> {
    const currentKeys = new Set(items.map((item) => item.slotKey));
    // 1. 清理已完全退场消失的槽位
    for (const key of Array.from(this.slotByKey.keys())) {
      if (!currentKeys.has(key)) this.slotByKey.delete(key);
    }

    // 2. 按分组补齐新会话的最小可用槽位
    const byGroup = new Map<K, Array<{ slotKey: string }>>();
    for (const item of items) {
      const bucket = byGroup.get(item.groupKey);
      if (bucket) bucket.push(item);
      else byGroup.set(item.groupKey, [item]);
    }

    byGroup.forEach((groupItems) => {
      const usedSlots = new Set<number>();
      for (const item of groupItems) {
        const existing = this.slotByKey.get(item.slotKey);
        if (existing !== undefined) usedSlots.add(existing);
      }
      for (const item of groupItems) {
        if (this.slotByKey.has(item.slotKey)) continue;
        let nextSlot = 0;
        while (usedSlots.has(nextSlot)) nextSlot += 1;
        this.slotByKey.set(item.slotKey, nextSlot);
        usedSlots.add(nextSlot);
      }
    });

    return new Map(this.slotByKey);
  }

  get(slotKey: string): number {
    return this.slotByKey.get(slotKey) ?? 0;
  }

  clear(): void {
    this.slotByKey.clear();
  }
}

/**
 * 稳定卡片位置保持器（1:1 移植 CMP `stableCardKeys` 逻辑）。
 *
 * - 初次加载：按宿主在左侧的垂直顺序（从上到下）初始定序，彻底避免连线交叉；
 * - 增量插入：根据新卡片关联宿主在左侧的高度，将其平稳插入到对应合理区间；
 * - 已有卡片绝不随意互换乱跳。
 */
export class StableCardOrder {
  private keys: string[] = [];

  resolve(
    cards: Array<{ key: string; sourceHost: string | null }>,
    hostIndex: Map<string, number>
  ): string[] {
    if (cards.length === 0) {
      this.keys = [];
      return [];
    }

    const currentKeys = new Set(cards.map((card) => card.key));
    this.keys = this.keys.filter((key) => currentKeys.has(key));

    const cardLookup = new Map(cards.map((card) => [card.key, card]));
    const newCards = cards.filter((card) => !this.keys.includes(card.key));

    const hostIndexOf = (card: { sourceHost: string | null }): number => {
      if (!card.sourceHost) return 999;
      const index = hostIndex.get(card.sourceHost);
      return index === undefined ? 999 : index;
    };

    if (newCards.length > 0) {
      if (this.keys.length === 0) {
        const sorted = [...newCards].sort((a, b) => {
          const diff = hostIndexOf(a) - hostIndexOf(b);
          if (diff !== 0) return diff;
          return a.key < b.key ? -1 : a.key > b.key ? 1 : 0;
        });
        this.keys = sorted.map((card) => card.key);
      } else {
        for (const newCard of newCards) {
          const newHostIdx = hostIndexOf(newCard);
          let insertPos = this.keys.length;
          for (let i = 0; i < this.keys.length; i += 1) {
            const existing = cardLookup.get(this.keys[i]);
            const existingHostIdx = existing ? hostIndexOf(existing) : 999;
            if (newHostIdx < existingHostIdx) {
              insertPos = i;
              break;
            }
          }
          this.keys.splice(insertPos, 0, newCard.key);
        }
      }
    }

    return [...this.keys];
  }

  clear(): void {
    this.keys = [];
  }
}
