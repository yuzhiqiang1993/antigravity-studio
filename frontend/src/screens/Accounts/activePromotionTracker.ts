import { useLayoutEffect, useMemo, useState } from 'react';
import type { AccountModelActivity } from '../../domain/quota/accountActivity';
import type { AccountModelTab } from '../../domain/quota/types';

/**
 * 请求释放后卡片留在首屏的热滞留窗口（毫秒）。
 * 覆盖多步 Agent 工具调用、思考与连续对话的常见空档，避免卡片在释放与重选之间来回折返。
 */
export const ACTIVE_PROMOTION_HOLD_MS = 18_000;

export const EMPTY_PROMOTED_ORDER: ReadonlyMap<string, number> = new Map();

export interface ActivePromotionEntry {
  /** 首次进入活跃区分配的单调递增序号（保证活跃区 FIFO 稳定排位，多账号并发不互换） */
  readonly orderSeq: number;
  /** 当前是否仍有真实在途请求 */
  readonly isActive: boolean;
  /** 进入热滞留的时间戳（毫秒）；仍在活跃时为 null */
  readonly releasedAtMs: number | null;
}

export interface ActivePromotionState {
  readonly tab: AccountModelTab;
  readonly entries: ReadonlyMap<string, ActivePromotionEntry>;
  readonly nextSeq: number;
}

export interface ReconcilePromotionOptions {
  holdMs?: number;
  freezeDemotion?: boolean;
  validAccountIds?: ReadonlySet<string>;
}

export function createEmptyPromotionState(tab: AccountModelTab): ActivePromotionState {
  return {
    tab,
    entries: new Map(),
    nextSeq: 1,
  };
}

/** 提取指定模型 Tab 当前正在执行请求的账号 ID 集合。 */
export function collectTabActiveAccountIds(
  accountActivity: ReadonlyMap<string, AccountModelActivity>,
  modelTab: AccountModelTab
): Set<string> {
  const activeIds = new Set<string>();
  for (const [accountId, activity] of accountActivity) {
    const isTabActive =
      modelTab === 'GEMINI'
        ? Boolean(activity.gemini || activity.argon)
        : Boolean(activity.claude);
    if (isTabActive) {
      activeIds.add(accountId);
    }
  }
  return activeIds;
}

/**
 * 纯函数推进热滞留状态机：
 * - 新活跃账号：立即分配单调递增 `orderSeq` 上浮；
 * - 滞留中再次活跃：保留原 `orderSeq`，原地复亮流光且零位移；
 * - 刚释放账号：记录 `releasedAtMs`，进入 `holdMs` 热滞留期；
 * - 滞留到期：若未开启 `freezeDemotion`，平滑移出活跃提升区；开启冻结时暂缓退回。
 */
export function reconcileActivePromotionState(
  prev: ActivePromotionState,
  activeIds: ReadonlySet<string>,
  nowMs: number,
  options: ReconcilePromotionOptions = {}
): ActivePromotionState {
  const holdMs = options.holdMs ?? ACTIVE_PROMOTION_HOLD_MS;
  const freezeDemotion = options.freezeDemotion ?? false;
  const validIds = options.validAccountIds;

  let changed = false;
  let nextSeq = prev.nextSeq;
  const nextEntries = new Map<string, ActivePromotionEntry>();

  for (const [id, entry] of prev.entries) {
    if (validIds && !validIds.has(id)) {
      changed = true;
      continue;
    }

    if (activeIds.has(id)) {
      if (entry.isActive && entry.releasedAtMs === null) {
        nextEntries.set(id, entry);
      } else {
        changed = true;
        nextEntries.set(id, {
          orderSeq: entry.orderSeq,
          isActive: true,
          releasedAtMs: null,
        });
      }
      continue;
    }

    const releasedAtMs = entry.isActive ? nowMs : (entry.releasedAtMs ?? nowMs);
    if (!freezeDemotion && nowMs - releasedAtMs >= holdMs) {
      changed = true;
      continue;
    }

    if (!entry.isActive && entry.releasedAtMs === releasedAtMs) {
      nextEntries.set(id, entry);
    } else {
      changed = true;
      nextEntries.set(id, {
        orderSeq: entry.orderSeq,
        isActive: false,
        releasedAtMs,
      });
    }
  }

  for (const id of activeIds) {
    if (nextEntries.has(id)) continue;
    if (validIds && !validIds.has(id)) continue;
    changed = true;
    nextEntries.set(id, {
      orderSeq: nextSeq++,
      isActive: true,
      releasedAtMs: null,
    });
  }

  if (!changed) return prev;
  return {
    tab: prev.tab,
    entries: nextEntries,
    nextSeq,
  };
}

/** 计算最近一个热滞留条目的剩余等待毫秒数；无待到期条目时返回 null。 */
export function nextPromotionExpiryMs(
  state: ActivePromotionState,
  nowMs: number,
  holdMs: number = ACTIVE_PROMOTION_HOLD_MS
): number | null {
  let nearest: number | null = null;
  for (const entry of state.entries.values()) {
    if (entry.isActive || entry.releasedAtMs === null) continue;
    const remaining = Math.max(0, entry.releasedAtMs + holdMs - nowMs);
    if (nearest === null || remaining < nearest) {
      nearest = remaining;
    }
  }
  return nearest;
}

/** 导出给排序分区器的「账号 ID -> 首次上浮序号」只读映射。 */
export function buildPromotedOrderMap(state: ActivePromotionState): ReadonlyMap<string, number> {
  if (state.entries.size === 0) return EMPTY_PROMOTED_ORDER;
  const order = new Map<string, number>();
  for (const [id, entry] of state.entries) {
    order.set(id, entry.orderSeq);
  }
  return order;
}

/**
 * 追踪当前模型 Tab 正在活跃或处于热滞留期的账号顺序（FIFO）。
 * - 精准按最近到期时间设单次 `setTimeout`，无轮询；
 * - `freezeDemotion`（网格悬停）开启时暂缓退回，解除后立即结算已到期条目；
 * - 切换模型 Tab 时重置旧 Tab 的滞留态。
 */
export function useStickyActivePromotion(
  accountActivity: ReadonlyMap<string, AccountModelActivity>,
  modelTab: AccountModelTab,
  validAccountIds: ReadonlySet<string>,
  freezeDemotion: boolean,
  holdMs: number = ACTIVE_PROMOTION_HOLD_MS
): ReadonlyMap<string, number> {
  const activeIds = useMemo(
    () => collectTabActiveAccountIds(accountActivity, modelTab),
    [accountActivity, modelTab]
  );

  const [state, setState] = useState<ActivePromotionState>(() =>
    reconcileActivePromotionState(createEmptyPromotionState(modelTab), activeIds, Date.now(), {
      holdMs,
      freezeDemotion,
      validAccountIds,
    })
  );

  useLayoutEffect(() => {
    setState((prev) => {
      const base = prev.tab === modelTab ? prev : createEmptyPromotionState(modelTab);
      return reconcileActivePromotionState(base, activeIds, Date.now(), {
        holdMs,
        freezeDemotion,
        validAccountIds,
      });
    });
  }, [activeIds, modelTab, validAccountIds, freezeDemotion, holdMs]);

  useLayoutEffect(() => {
    if (freezeDemotion) return;
    const delayMs = nextPromotionExpiryMs(state, Date.now(), holdMs);
    if (delayMs === null) return;

    const timer = setTimeout(() => {
      setState((prev) => {
        if (prev.tab !== modelTab) return prev;
        return reconcileActivePromotionState(prev, activeIds, Date.now(), {
          holdMs,
          freezeDemotion: false,
          validAccountIds,
        });
      });
    }, Math.max(16, delayMs));

    return () => clearTimeout(timer);
  }, [state, activeIds, modelTab, validAccountIds, freezeDemotion, holdMs]);

  return useMemo(() => buildPromotedOrderMap(state), [state]);
}
