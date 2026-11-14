import React, { useEffect, useLayoutEffect, useMemo, useRef, useState, useCallback } from 'react';
import { flushSync } from 'react-dom';
import { ChevronDown } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import type { ActivityLog, HostDetailedStatus } from '../../../types';
import type {
  HostKey,
  Point,
  Bounds,
  TargetCardNode,
} from '../types';
import {
  normalizeTopologySessions,
  normalizeHostKey,
  targetCardKey,
  topologySlotKey,
  aggregateByAccountAndModel,
  toStableLocalBounds,
  centerRight,
  ZERO_POINT,
} from '../types';
import {
  calculateEvenAnchorOffset,
  TopologySlotAllocator,
  StableCardOrder,
} from './TopologyAnchorGeometry';
import { resolveSessionColorMap } from './sessionColors';
import { TopologyCanvas } from './TopologyCanvas';
import { HostChannelColumn, SORTED_HOST_KEYS } from './HostChannelColumn';
import { StudioGatewayHub, type HubPinItem } from './StudioGatewayHub';
import { SessionCompactColumn } from './SessionCompactColumn';
import { TopologyTickerBar } from '../TopologyTickerBar';
import { resolveGatewayPort } from '../../../utils/gatewayPort';
import { DEFAULT_ACCOUNT_POOL_STRATEGY } from '../../../utils/accountPoolStrategy';
import { useAccountStore } from '../../../stores/useAccountStore';
import { useModelStore } from '../../../stores/useModelStore';
import { useInFlightSessionStore } from '../../../stores/useInFlightSessionStore';
import { useReducedMotion, prefersReducedMotion } from '../../../hooks/useReducedMotion';

export interface OverviewTopologySectionProps {
  hosts: HostDetailedStatus[];
  activeSessions?: any[];
  summary: any;
  recentLogs?: ActivityLog[];
  latestEvent?: any;
  isDark?: boolean;
  isPrivacy?: boolean;
  isTickerCollapsed?: boolean;
  onTickerCollapseChange?: (collapsed: boolean) => void;
  onCopyAddress?: () => void;
  actualPort?: number;
  operatingHost?: string | null;
  refreshingHost?: string | null;
  selectedHost?: HostKey | null;
  onSelectHost?: (key: HostKey) => void;
  onToggleProxy?: (hostKey: HostKey, currentActive: boolean) => void;
  onControlHost?: (hostKey: HostKey, action: string) => void;
  onRefreshHost?: (hostKey: HostKey) => void;
  onConfigurePath?: (hostKey: HostKey) => void;
  onViewAllLogs?: () => void;
  className?: string;
}

export const OverviewTopologySection: React.FC<OverviewTopologySectionProps> = ({
  hosts,
  activeSessions: rawSessionsProp,
  summary,
  recentLogs,
  latestEvent: latestEventProp,
  isDark = false,
  isPrivacy = false,
  isTickerCollapsed = false,
  onTickerCollapseChange,
  onCopyAddress,
  actualPort = 8321,
  operatingHost,
  refreshingHost,
  selectedHost,
  onSelectHost,
  onToggleProxy = () => {},
  onControlHost = () => {},
  onRefreshHost = () => {},
  onConfigurePath,
  onViewAllLogs,
  className,
}) => {
  const storeActiveSessions = useInFlightSessionStore((st) => st.activeSessions);
  const storeLatestEvent = useInFlightSessionStore((st) => st.latestEvent);
  const rawSessions = rawSessionsProp ?? storeActiveSessions;
  const latestEvent = latestEventProp ?? storeLatestEvent;
  const { s } = useTranslation();
  const reducedMotion = useReducedMotion();
  const containerRef = useRef<HTMLDivElement | null>(null);
  const hostColumnRef = useRef<HTMLDivElement | null>(null);
  const targetColumnRef = useRef<HTMLDivElement | null>(null);
  const gridRef = useRef<HTMLDivElement | null>(null);
  const startedAtMapRef = useRef<Map<string, number>>(new Map());

  // 1. 规范化会话与目标聚合
  const normalizedSessions = useMemo(() => {
    // startedAt 解析器：真实按请求 ID 固化起始时刻，确保飞行粒子动画平滑连续
    const now = Date.now();
    const map = startedAtMapRef.current;
    const activeIds = new Set<string>();
    const sessions = normalizeTopologySessions(rawSessions, (requestId, elapsedSeconds) => {
      const key = requestId || 'default';
      activeIds.add(key);
      const cached = map.get(key);
      if (cached !== undefined) return cached;
      const computed = now - Math.max(0, elapsedSeconds) * 1000;
      map.set(key, computed);
      return computed;
    });
    for (const k of Array.from(map.keys())) {
      if (!activeIds.has(k)) map.delete(k);
    }
    return sessions;
  }, [rawSessions]);

  // 2. 稳定卡片排序保持器（1:1 对齐 CMP `stableCardKeys`）
  const cardOrderRef = useRef(new StableCardOrder());

  // 左列宿主：1:1 对齐 CMP `RouteTopologyCoordinator` 的过滤口径
  //   proxyActiveMap[hostType] == true || hostPhases.containsKey(hostType)
  // 即「已开启代理」或「当前有活跃会话」的宿主才展示。
  // 后者是必要的兜底：宿主接管状态依赖磁盘收据探测，可能滞后于真实流量；
  // 只要该宿主确实有请求经过本代理，就必须有卡片与光缆，否则连线会指向不存在的端点。
  const activeHostKeys = useMemo(() => {
    const proxyActive = new Set(
      (hosts ?? [])
        .filter(
          (host) =>
            host?.integration_state === 'MANAGED' &&
            host?.configuration_state !== 'NEEDS_UPDATE'
        )
        .map((host) => normalizeHostKey(host.type) ?? String(host.type))
    );
    const withSessions = new Set<string>();
    for (const session of normalizedSessions) {
      const key = normalizeHostKey(session.sourceHost) ?? session.sourceHost;
      if (key) withSessions.add(key);
    }
    return SORTED_HOST_KEYS.filter((key) => proxyActive.has(key) || withSessions.has(key));
  }, [hosts, normalizedSessions]);

  const activeSessionCounts = useMemo(() => {
    const counts: Record<string, number> = { app: 0, extension: 0, cli: 0, ide: 0 };
    normalizedSessions.forEach((s) => {
      const key = normalizeHostKey(s.sourceHost) ?? s.sourceHost;
      if (key && counts[key] !== undefined) {
        counts[key] += 1;
      }
    });
    return counts;
  }, [normalizedSessions]);

  const hostIndexMap = useMemo(() => {
    const map = new Map<string, number>();
    activeHostKeys.forEach((key, idx) => map.set(key, idx));
    return map;
  }, [activeHostKeys]);

  const accounts = useAccountStore((s) => s.accounts);
  const quotas = useAccountStore((s) => s.quotas);

  const rawTargetCards = useMemo(() => {
    return aggregateByAccountAndModel(normalizedSessions, accounts, quotas);
  }, [normalizedSessions, accounts, quotas]);

  const targetCards = useMemo(() => {
    const orderedKeys = cardOrderRef.current.resolve(
      rawTargetCards.map((c) => ({ key: c.key, sourceHost: c.sourceHost })),
      hostIndexMap
    );
    const cardMap = new Map(rawTargetCards.map((c) => [c.key, c]));
    return orderedKeys.map((k) => cardMap.get(k)).filter((c): c is TargetCardNode => Boolean(c));
  }, [rawTargetCards, hostIndexMap]);

  const cardOrderMap = useMemo(() => {
    const map = new Map<string, number>();
    targetCards.forEach((card, idx) => {
      map.set(card.key, idx);
    });
    return map;
  }, [targetCards]);

  // 3. DOM 测量与锚点采集（全局动态联动同步体系）
  const [hostBounds, setHostBounds] = useState<Record<string, Bounds>>({});
  const [hubCenterBounds, setHubCenterBounds] = useState<Bounds | null>(null);
  const [targetCardBounds, setTargetCardBounds] = useState<Record<string, Bounds>>({});
  const [idleAnchor, setIdleAnchor] = useState<Point | null>(null);
  const [hoveredRequestId, setHoveredRequestId] = useState<string | null>(null);

  // 维护活跃 DOM 节点的实时引用字典
  const hostElementsMap = useRef<Map<HostKey, HTMLElement>>(new Map());
  const targetCardElementsMap = useRef<Map<string, HTMLElement>>(new Map());
  const hubElementRef = useRef<HTMLElement | null>(null);
  const idleElementRef = useRef<HTMLElement | null>(null);

  /**
   * 全量同步所有卡片的最新坐标位置（解决兄弟卡片增加/减少、列表垂直居中位移时的漂移问题）
   */
  const syncAllBounds = useCallback(() => {
    const container = containerRef.current;
    if (!container) return;

    const sameBounds = (a?: Bounds | null, b?: Bounds | null) =>
      Boolean(a && b && a.x === b.x && a.y === b.y && a.width === b.width && a.height === b.height);
    const sameBoundsMap = (a: Record<string, Bounds>, b: Record<string, Bounds>) => {
      const aKeys = Object.keys(a);
      const bKeys = Object.keys(b);
      if (aKeys.length !== bKeys.length) return false;
      for (const k of aKeys) {
        if (!sameBounds(a[k], b[k])) return false;
      }
      return true;
    };

    // 1. 同步所有宿主卡片最新位置
    const nextHosts: Record<string, Bounds> = {};
    hostElementsMap.current.forEach((el, key) => {
      if (el.isConnected) {
        nextHosts[key] = toStableLocalBounds(el, container);
      } else {
        hostElementsMap.current.delete(key);
      }
    });
    setHostBounds((prev) => (sameBoundsMap(prev, nextHosts) ? prev : nextHosts));

    // 2. 同步所有目标卡片最新位置
    const nextTargets: Record<string, Bounds> = {};
    targetCardElementsMap.current.forEach((el, key) => {
      if (el.isConnected) {
        nextTargets[key] = toStableLocalBounds(el, container);
      } else {
        targetCardElementsMap.current.delete(key);
      }
    });
    setTargetCardBounds((prev) => (sameBoundsMap(prev, nextTargets) ? prev : nextTargets));

    // 3. 同步中枢卡片最新位置
    if (hubElementRef.current?.isConnected) {
      const nextHub = toStableLocalBounds(hubElementRef.current, container);
      setHubCenterBounds((prev) => (sameBounds(prev, nextHub) ? prev : nextHub));
    } else {
      hubElementRef.current = null;
      setHubCenterBounds(null);
    }

    // 4. 同步待命静息卡片位置
    if (idleElementRef.current?.isConnected) {
      const b = toStableLocalBounds(idleElementRef.current, container);
      const nextIdle = { x: b.x + 6, y: b.y };
      setIdleAnchor((prev) => (prev && prev.x === nextIdle.x && prev.y === nextIdle.y ? prev : nextIdle));
    } else {
      idleElementRef.current = null;
      setIdleAnchor(null);
    }
  }, []);

  // 子节点完成布局后、浏览器绘制前采集整张拓扑，避免先显示新卡片再补旧连线。
  const activeHostKeysSig = activeHostKeys.join(',');
  const targetCardsSig = targetCards.map((c) => c.key).join('|');
  useLayoutEffect(() => {
    syncAllBounds();
  }, [activeHostKeysSig, targetCardsSig, normalizedSessions.length, syncAllBounds]);

  // 卡片增删/让位动效期间的逐帧坐标追踪。
  // 卡片入场、退场与 FLIP 让位都用 transform 位移，transform 不会触发 ResizeObserver，
  // 若只依赖静态测量，光缆端点会留在旧位置、与卡片脱节。此处按需拉起一段 rAF 轮询，
  // 由子列在起播补间时申请时长，动效结束自动停摆（空闲不产生任何开销）。
  const motionUntilRef = useRef(0);
  const motionRafRef = useRef<number | null>(null);

  const requestMotionSync = useCallback(
    (durationMs: number) => {
      motionUntilRef.current = Math.max(
        motionUntilRef.current,
        performance.now() + (prefersReducedMotion() ? 0 : durationMs)
      );
      if (motionRafRef.current !== null) return;
      const step = () => {
        // rAF 中的 state 更新不能等下一次 React 调度，否则 DOM pin 和画布会落后一帧。
        flushSync(syncAllBounds);
        if (performance.now() < motionUntilRef.current) {
          motionRafRef.current = requestAnimationFrame(step);
        } else {
          motionRafRef.current = null;
        }
      };
      motionRafRef.current = requestAnimationFrame(step);
    },
    [syncAllBounds]
  );

  useEffect(() => {
    if (reducedMotion) {
      if (motionRafRef.current !== null) cancelAnimationFrame(motionRafRef.current);
      motionRafRef.current = null;
      motionUntilRef.current = 0;
      syncAllBounds();
    }
    return () => {
      if (motionRafRef.current !== null) cancelAnimationFrame(motionRafRef.current);
      motionRafRef.current = null;
    };
  }, [reducedMotion, syncAllBounds]);

  useEffect(() => {
    requestMotionSync(360);
  }, [isTickerCollapsed, reducedMotion, requestMotionSync]);

  // 任一列尺寸变化都可能挪动其它列；只观察卡片自身会漏掉「大小不变、位置改变」。
  useLayoutEffect(() => {
    const container = containerRef.current;
    if (!container) return undefined;
    const ro = new ResizeObserver(() => syncAllBounds());
    for (const element of [container, gridRef.current, hostColumnRef.current, targetColumnRef.current]) {
      if (element) ro.observe(element);
    }
    window.addEventListener('resize', syncAllBounds);
    document.addEventListener('visibilitychange', syncAllBounds);
    return () => {
      ro.disconnect();
      window.removeEventListener('resize', syncAllBounds);
      document.removeEventListener('visibilitychange', syncAllBounds);
    };
  }, [syncAllBounds]);

  // 回调只注册节点，几何始终全量采集；退场节点保留到真正卸载，再由采集过程清理。
  const handleHostPositioned = useCallback((hostType: HostKey, el: HTMLElement) => {
    hostElementsMap.current.set(hostType, el);
    syncAllBounds();
  }, [syncAllBounds]);

  const handleHubPositioned = useCallback((el: HTMLElement) => {
    hubElementRef.current = el;
    syncAllBounds();
  }, [syncAllBounds]);

  const handleTargetCardPositioned = useCallback((cardKey: string, el: HTMLElement) => {
    targetCardElementsMap.current.set(cardKey, el);
    syncAllBounds();
  }, [syncAllBounds]);

  const handleIdleAnchorPositioned = useCallback((el: HTMLElement) => {
    idleElementRef.current = el;
    syncAllBounds();
  }, [syncAllBounds]);

  // 5. 稳定槽位分配器（1:1 对齐 CMP `TopologySlotAllocator`）
  const hostSlotAllocatorRef = useRef(new TopologySlotAllocator());
  const targetSlotAllocatorRef = useRef(new TopologySlotAllocator());

  // 槽位键必须是「会话级」的 topologySlotKey（sessionId + 账号 + 模型），对齐 CMP：
  // 一次会话里发起新请求会换 requestId，若用 requestId 做键，端点会当场跳到一个新槽位。
  const hostSlotMap = useMemo(() => {
    return hostSlotAllocatorRef.current.allocate(
      normalizedSessions.map((s) => ({
        slotKey: topologySlotKey(s),
        groupKey: s.sourceHost ?? 'app',
      }))
    );
  }, [normalizedSessions]);

  const targetSlotMap = useMemo(() => {
    return targetSlotAllocatorRef.current.allocate(
      normalizedSessions.map((s) => ({
        slotKey: topologySlotKey(s),
        groupKey: targetCardKey(s),
      }))
    );
  }, [normalizedSessions]);

  // 6. 计算各光缆锚点坐标
  const hostAnchors = useMemo<Point[]>(() => {
    return activeHostKeys.map((key) => {
      const b = hostBounds[key];
      return b ? centerRight(b) : ZERO_POINT;
    });
  }, [hostBounds, activeHostKeys]);

  /**
   * 每个会话在两侧卡片边缘的纵向偏移（全链路拓扑单调保序排布）。
   *
   * 采用全局拓扑比较器：同一宿主内的会话严格按照其连向的目标卡片顺序（cardOrder）及卡片内槽位（targetSlot）排序。
   * 从物理起点根除交叉，确保宿主引出端点与中枢接入端点的几何顺序 100% 同向单调，彻底杜绝空中 "X" 形缠绕。
   */
  const hostOffsetByRequest = useMemo(() => {
    const map = new Map<string, number>();
    const byHost = new Map<string, Array<{ sess: (typeof normalizedSessions)[number]; targetSlot: number; hostSlot: number; cardOrder: number }>>();

    for (const sess of normalizedSessions) {
      const hostKey = normalizeHostKey(sess.sourceHost) ?? sess.sourceHost;
      if (!hostKey) continue;
      const cardKey = targetCardKey(sess);
      const cardOrder = cardOrderMap.get(cardKey) ?? 999;
      const targetSlot = targetSlotMap.get(topologySlotKey(sess)) ?? 0;
      const hostSlot = hostSlotMap.get(topologySlotKey(sess)) ?? 0;
      const list = byHost.get(hostKey) ?? [];
      list.push({ sess, targetSlot, hostSlot, cardOrder });
      byHost.set(hostKey, list);
    }

    byHost.forEach((items, hostKey) => {
      const b = hostBounds[hostKey];
      if (!b) return;

      // 严格拓扑保序：目标卡片靠上的会话在宿主端点也排在上方，消除宿主到中枢的交叉线
      items.sort((a, b) => {
        if (a.cardOrder !== b.cardOrder) return a.cardOrder - b.cardOrder;
        if (a.targetSlot !== b.targetSlot) return a.targetSlot - b.targetSlot;
        if (a.hostSlot !== b.hostSlot) return a.hostSlot - b.hostSlot;
        return a.sess.requestId.localeCompare(b.sess.requestId);
      });

      const total = items.length;
      items.forEach((item, rank) => {
        // 宿主微卡 52px 高，留白 8px，等距均分
        const offset = calculateEvenAnchorOffset(rank, total, b.height, 8);
        map.set(item.sess.requestId, offset);
      });
    });
    return map;
  }, [normalizedSessions, hostBounds, cardOrderMap, targetSlotMap, hostSlotMap]);

  const targetOffsetByRequest = useMemo(() => {
    const map = new Map<string, number>();
    const byTarget = new Map<string, Array<{ sess: (typeof normalizedSessions)[number]; targetSlot: number; hostSlot: number; hostOrder: number }>>();

    for (const sess of normalizedSessions) {
      const cardKey = targetCardKey(sess);
      const hostKey = normalizeHostKey(sess.sourceHost) ?? sess.sourceHost ?? '';
      const hostOrder = hostIndexMap.get(hostKey) ?? 999;
      const targetSlot = targetSlotMap.get(topologySlotKey(sess)) ?? 0;
      const hostSlot = hostSlotMap.get(topologySlotKey(sess)) ?? 0;
      const list = byTarget.get(cardKey) ?? [];
      list.push({ sess, targetSlot, hostSlot, hostOrder });
      byTarget.set(cardKey, list);
    }

    byTarget.forEach((items, cardKey) => {
      const b = targetCardBounds[cardKey];
      if (!b) return;

      // 严格拓扑保序：与宿主端点、中枢端点完全一致的单调次序
      items.sort((a, b) => {
        if (a.hostOrder !== b.hostOrder) return a.hostOrder - b.hostOrder;
        if (a.targetSlot !== b.targetSlot) return a.targetSlot - b.targetSlot;
        if (a.hostSlot !== b.hostSlot) return a.hostSlot - b.hostSlot;
        return a.sess.requestId.localeCompare(b.sess.requestId);
      });

      const total = items.length;
      items.forEach((item, rank) => {
        // 目标卡片为固定 94px 高，留白 12px，等距均分
        const offset = calculateEvenAnchorOffset(rank, total, b.height, 12);
        map.set(item.sess.requestId, offset);
      });
    });
    return map;
  }, [normalizedSessions, targetCardBounds, hostIndexMap, targetSlotMap, hostSlotMap]);

  const sessionHostAnchors = useMemo<Point[]>(() => {
    return normalizedSessions.map((sess) => {
      const hostKey = normalizeHostKey(sess.sourceHost) ?? sess.sourceHost;
      const b = hostKey ? hostBounds[hostKey] : null;
      if (!b) return ZERO_POINT;
      const offset = hostOffsetByRequest.get(sess.requestId) ?? 0;
      // 向卡片内重叠 6px：卡片绘制在画布之上，重叠段被遮住，杜绝视觉缝隙
      return { x: b.x + b.width - 6, y: b.y + b.height / 2 + offset };
    });
  }, [normalizedSessions, hostBounds, hostOffsetByRequest]);

  const sessionAnchors = useMemo<Point[]>(() => {
    return normalizedSessions.map((sess) => {
      const b = targetCardBounds[targetCardKey(sess)];
      if (!b) return ZERO_POINT;
      const offset = targetOffsetByRequest.get(sess.requestId) ?? 0;
      return { x: b.x + 6, y: b.y + b.height / 2 + offset };
    });
  }, [normalizedSessions, targetCardBounds, targetOffsetByRequest]);

  // 7. 计算各光缆与中枢引脚锚点（严格水平贯通 Planar Bus 对齐 + 拓扑保序 + 呼吸间距）
  const { hubLeftAnchors, sessionHubLeftAnchors, hubRightAnchors } = useMemo(() => {
    if (!hubCenterBounds) {
      return { hubLeftAnchors: [], sessionHubLeftAnchors: [], hubRightAnchors: [] };
    }
    const leftX = hubCenterBounds.x + 6;
    const rightX = hubCenterBounds.x + hubCenterBounds.width - 6;
    const centerY = hubCenterBounds.y + hubCenterBounds.height / 2;
    const count = normalizedSessions.length;

    // 1. 中枢平直安全可用区域：上下各留白 32px（中枢高 268px，20px 圆角，安全区高 204px）
    const SAFE_INSET = 32;
    const minY = hubCenterBounds.y + SAFE_INSET;
    const maxY = hubCenterBounds.y + hubCenterBounds.height - SAFE_INSET;
    const usableHeight = Math.max(20, maxY - minY);

    // 2. 宿主待机虚线引出端点（供无活跃会话的宿主展示微光待机虚线）
    const hostCount = activeHostKeys.length;
    const spanH = Math.min(hubCenterBounds.height * 0.6, 165);
    const leftPins: Point[] =
      hostCount === 0
        ? []
        : hostCount === 1
        ? [{ x: leftX, y: centerY }]
        : activeHostKeys.map((_, i) => ({
            x: leftX,
            y: centerY - spanH / 2 + (i * spanH) / (hostCount - 1),
          }));

    if (count === 0) {
      return {
        hubLeftAnchors: leftPins,
        sessionHubLeftAnchors: [],
        hubRightAnchors: [{ x: rightX, y: centerY }],
      };
    }

    // 3. 将所有会话按「宿主顺序 -> 目标卡片顺序 -> 槽位顺序」建立全局从上到下的确定性单调次序
    const sessionItems = normalizedSessions.map((sess, globalIdx) => {
      const hostKey = normalizeHostKey(sess.sourceHost) ?? sess.sourceHost ?? '';
      const hostOrder = hostIndexMap.get(hostKey) ?? 999;
      const cardKey = targetCardKey(sess);
      const cardOrder = cardOrderMap.get(cardKey) ?? 999;
      const targetSlot = targetSlotMap.get(topologySlotKey(sess)) ?? 0;
      const hostSlot = hostSlotMap.get(topologySlotKey(sess)) ?? 0;
      return { globalIdx, hostOrder, cardOrder, targetSlot, hostSlot, requestId: sess.requestId };
    });

    sessionItems.sort((a, b) => {
      if (a.hostOrder !== b.hostOrder) return a.hostOrder - b.hostOrder;
      if (a.cardOrder !== b.cardOrder) return a.cardOrder - b.cardOrder;
      if (a.targetSlot !== b.targetSlot) return a.targetSlot - b.targetSlot;
      if (a.hostSlot !== b.hostSlot) return a.hostSlot - b.hostSlot;
      return a.requestId.localeCompare(b.requestId);
    });

    // 5. 自适应呼吸排布：在中枢安全区间内舒缓均分排布
    const idealGap = Math.min(22, Math.max(14, count > 1 ? usableHeight / (count - 1) : 20));
    const totalSpread = Math.min(usableHeight, (count - 1) * idealGap);
    const startY = centerY - totalSpread / 2;
    const stepY = count > 1 ? totalSpread / (count - 1) : 0;

    // 6. 双侧端点水平对齐贯通（Y_left === Y_right，消除上下折角，实现极致端到端连贯性）
    const sessionLeftPins: Point[] = new Array(count);
    const rightPins: Point[] = new Array(count);

    sessionItems.forEach((item, rank) => {
      const computedY = count === 1 ? centerY : startY + rank * stepY;
      const clampedY = Math.min(maxY, Math.max(minY, computedY));
      sessionLeftPins[item.globalIdx] = {
        x: leftX,
        y: clampedY,
      };
      rightPins[item.globalIdx] = {
        x: rightX,
        y: clampedY,
      };
    });

    for (let i = 0; i < count; i += 1) {
      if (!sessionLeftPins[i]) {
        sessionLeftPins[i] = { x: leftX, y: centerY };
      }
      if (!rightPins[i]) {
        rightPins[i] = { x: rightX, y: centerY };
      }
    }

    return { hubLeftAnchors: leftPins, sessionHubLeftAnchors: sessionLeftPins, hubRightAnchors: rightPins };
  }, [
    hubCenterBounds,
    activeHostKeys,
    normalizedSessions,
    targetCards,
    cardOrderMap,
    hostIndexMap,
    targetSlotMap,
    hostSlotMap,
  ]);

  const activeHostIndices = useMemo(() => {
    const set = new Set<number>();
    normalizedSessions.forEach((s) => {
      const hostKey = normalizeHostKey(s.sourceHost) ?? s.sourceHost;
      if (hostKey) {
        const idx = hostIndexMap.get(hostKey);
        if (idx !== undefined) set.add(idx);
      }
    });
    return set;
  }, [normalizedSessions, hostIndexMap]);

  const sessionSlotKeys = useMemo(() => {
    return normalizedSessions.map((s) => s.requestId);
  }, [normalizedSessions]);

  // 每条会话一个稳定独立颜色，避免同宿主多会话共用宿主色而无法区分
  const sessionColorMap = useMemo(
    () => resolveSessionColorMap(normalizedSessions.map((s) => ({ key: s.requestId })), isDark),
    [normalizedSessions, isDark]
  );

  // 8. 映射各宿主当前的活跃会话请求 ID 集合
  const activeRequestsByHost = useMemo(() => {
    const map: Record<string, string[]> = { app: [], extension: [], cli: [], ide: [] };
    for (const sess of normalizedSessions) {
      const hostKey = normalizeHostKey(sess.sourceHost) ?? sess.sourceHost;
      if (hostKey && map[hostKey]) {
        map[hostKey].push(sess.requestId);
      }
    }
    return map;
  }, [normalizedSessions]);

  // 9. 计算中枢左右边缘物理引脚端点（严格跟随实际绘制的光缆或虚线，无光缆绝不渲染无头半圆）
  const { hubLeftPins, hubRightPins } = useMemo(() => {
    if (!hubCenterBounds || hubCenterBounds.height <= 0) {
      return { hubLeftPins: [], hubRightPins: [] };
    }

    const hubTop = hubCenterBounds.y;
    const leftPins: HubPinItem[] = [];
    const rightPins: HubPinItem[] = [];

    // --- 中枢左侧引脚 ---
    if (normalizedSessions.length > 0) {
      // 存在活跃会话：每个会话在左侧光缆穿入点渲染专属引脚（带工作波纹）
      normalizedSessions.forEach((sess, idx) => {
        const anchor = sessionHubLeftAnchors[idx];
        if (anchor && anchor.y > 0) {
          const topPx = anchor.y - hubTop;
          const color = sessionColorMap.get(sess.requestId) ?? 'var(--md-sys-color-primary)';
          leftPins.push({
            id: `hub-left-session-${sess.requestId}`,
            top: topPx,
            ringColor: `color-mix(in srgb, ${color} 90%, transparent)`,
            dotColor: color,
            requestId: sess.requestId,
            isActive: true,
          });
        }
      });
    }

    // 宿主待机虚线接入点（仅对没有活跃会话但已接入中枢的宿主展示，无工作波纹）
    activeHostKeys.forEach((hostKey, idx) => {
      const hasActive = activeHostIndices.has(idx) || (activeSessionCounts[hostKey] ?? 0) > 0;
      if (!hasActive && idx < hubLeftAnchors.length) {
        const anchor = hubLeftAnchors[idx];
        if (anchor && anchor.y > 0) {
          const topPx = anchor.y - hubTop;
          leftPins.push({
            id: `hub-left-idle-${hostKey}`,
            top: topPx,
            ringColor: 'color-mix(in srgb, var(--md-sys-color-primary) 70%, transparent)',
            dotColor: 'var(--md-sys-color-primary)',
            isActive: false,
          });
        }
      }
    });

    // --- 中枢右侧引脚 ---
    if (normalizedSessions.length > 0) {
      // 存在活跃会话：每个会话在右侧光缆引出点渲染专属引脚（带工作波纹）
      normalizedSessions.forEach((sess, idx) => {
        const anchor = hubRightAnchors[idx];
        if (anchor && anchor.y > 0) {
          const topPx = anchor.y - hubTop;
          const color = sessionColorMap.get(sess.requestId) ?? 'var(--md-sys-color-primary)';
          rightPins.push({
            id: `hub-right-session-${sess.requestId}`,
            top: topPx,
            ringColor: `color-mix(in srgb, ${color} 90%, transparent)`,
            dotColor: color,
            requestId: sess.requestId,
            isActive: true,
          });
        }
      });
    } else if (idleAnchor && hubRightAnchors.length > 0) {
      // 全场无会话，连接静息待命卡片：渲染唯一右侧待机出站引脚（无工作波纹）
      const anchor = hubRightAnchors[0];
      if (anchor && anchor.y > 0) {
        const topPx = anchor.y - hubTop;
        rightPins.push({
          id: 'hub-right-idle',
          top: topPx,
          ringColor: 'color-mix(in srgb, var(--md-sys-color-primary) 70%, transparent)',
          dotColor: 'var(--md-sys-color-primary)',
          isActive: false,
        });
      }
    }

    return { hubLeftPins: leftPins, hubRightPins: rightPins };
  }, [
    hubCenterBounds,
    normalizedSessions,
    sessionHubLeftAnchors,
    sessionColorMap,
    activeHostKeys,
    activeHostIndices,
    activeSessionCounts,
    hubLeftAnchors,
    hubRightAnchors,
    idleAnchor,
  ]);

  const relayEnabled = useModelStore((st) => st.config?.account_pool_relay_config?.enabled);
  const gatewayPort = resolveGatewayPort(summary?.proxy_port);
  const isGatewayRunning = summary?.is_running ?? true;
  const totalRequestsToday = summary?.today_requests ?? (summary?.total_requests ?? 0);
  const avgLatencyText = summary?.avg_latency || '--';
  const activeChannelsCount = summary?.active_reqs ?? normalizedSessions.length;
  const routingStrategyName =
    relayEnabled === false
      ? s.accountsPoolDisabledStatus
      : summary?.strategy || DEFAULT_ACCOUNT_POOL_STRATEGY;

  return (
    <div
      ref={containerRef}
      data-topology-section="true"
      className={`relative w-full rounded-2xl border transition-all duration-300 overflow-hidden min-h-[440px] xl:min-h-[460px] flex flex-col justify-between shadow-2xs ${className ?? ''}`}
      style={{
        backgroundColor: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container) 70%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-container-high, #FFFFFF) 88%, transparent)',
        borderColor: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-outline) 65%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 80%, transparent)',
        backdropFilter: 'blur(16px)',
      }}
    >
      {/* 1. 动效画布：端到端 S 阶贝塞尔光缆与彗星流星 */}
      <div className="absolute inset-0 pointer-events-none z-0">
        <TopologyCanvas
          hostAnchors={hostAnchors}
          sessionHostAnchors={sessionHostAnchors}
          hubLeftAnchors={hubLeftAnchors}
          sessionHubLeftAnchors={sessionHubLeftAnchors}
          hubRightAnchors={hubRightAnchors}
          sessionAnchors={sessionAnchors}
          sessions={normalizedSessions}
          sessionSlotKeys={sessionSlotKeys}
          idleSessionAnchor={idleAnchor}
          isDark={isDark}
          activeHostIndices={activeHostIndices}
          hostTypes={activeHostKeys}
          motionEnabled={!reducedMotion}
          sessionColors={sessionColorMap}
          highlightedRequestId={normalizedSessions.some((session) => session.requestId === hoveredRequestId) ? hoveredRequestId : null}
        />
      </div>

      {/* 2. 上层三列黄金节点布局：等比三栏对称网格，确保中央中枢绝对水平居中，超宽屏自适应凝聚 */}
      <div ref={gridRef} className="relative z-10 flex-1 grid grid-cols-[1fr_auto_1fr] items-center px-6 py-6 xl:py-7 min-h-[360px] xl:min-h-[380px] max-w-[1360px] 2xl:max-w-[1480px] mx-auto w-full">
        {/* 左列：开发工具接入通道机架 (靠左对齐，宽 288px 紧凑机架) */}
        <div ref={hostColumnRef} className="justify-self-start">
          <HostChannelColumn
            hosts={hosts}
            activeSessionCounts={activeSessionCounts}
            actualPort={actualPort}
            isDark={isDark}
            operatingHost={operatingHost}
            refreshingHost={refreshingHost}
            selectedHost={selectedHost}
            onSelectHost={onSelectHost}
            onToggleProxy={onToggleProxy}
            onControlHost={onControlHost}
            onRefreshHost={onRefreshHost}
            onConfigurePath={onConfigurePath}
            onAnchorPositioned={handleHostPositioned}
            anchorOffsets={hostOffsetByRequest}
            sessionColors={sessionColorMap}
            activeRequestsByHost={activeRequestsByHost}
            onRequestHover={setHoveredRequestId}
            onMotion={requestMotionSync}
          />
        </div>

        {/* 中列：Studio 调度中枢 (精准水平居中，宽 176px x 高 268px) */}
        <div className="justify-self-center">
          <StudioGatewayHub
            gatewayPort={gatewayPort}
            isGatewayRunning={isGatewayRunning}
            totalRequestsToday={totalRequestsToday}
            avgLatencyText={avgLatencyText}
            activeChannelsCount={activeChannelsCount}
            activeSessionCount={normalizedSessions.length}
            routingStrategyName={routingStrategyName}
            isDark={isDark}
            onHubPositioned={handleHubPositioned}
            onCopyAddress={onCopyAddress}
            leftPins={hubLeftPins}
            rightPins={hubRightPins}
            onRequestHover={setHoveredRequestId}
          />
        </div>

        {/* 右列：目标账号与模型卡片 (靠右对齐，紧凑宽 250px) */}
        <div ref={targetColumnRef} className="justify-self-end">
          <SessionCompactColumn
            cards={targetCards}
            isDark={isDark}
            isPrivacy={isPrivacy}
            anchorOffsets={targetOffsetByRequest}
            sessionColors={sessionColorMap}
            onRequestHover={setHoveredRequestId}
            onAnchorPositioned={handleTargetCardPositioned}
            onIdleAnchorPositioned={handleIdleAnchorPositioned}
            onMotion={requestMotionSync}
          />
        </div>
      </div>

      {/* 3. 调度情报底栏 (TopologyTickerBar) 与最近调度记录 */}
      <div className="relative z-20 shrink-0">
        {/* 折叠态贴边展开把手：仅在顶部调度信息折叠时贴合在其所属分界线上沿，不影响下方调度记录表格 */}
        {isTickerCollapsed && (
          <button
            type="button"
            onClick={() => onTickerCollapseChange?.(false)}
            className="absolute bottom-full right-6 z-30 px-3 py-1 rounded-t-md text-xs font-medium flex items-center gap-1 shadow-sm transition-colors cursor-pointer bg-[var(--md-sys-color-surface-container-high)] text-[var(--studio-text-secondary)] hover:bg-[var(--md-sys-color-surface-container-highest)] border border-b-0 border-[var(--md-sys-color-outline-variant)]"
            title="展开调度情报栏"
          >
            <span>{s.topologyTickerExpand || '展开调度信息'}</span>
            <ChevronDown size={12} />
          </button>
        )}

        <TopologyTickerBar
          activeSessions={normalizedSessions}
          recentLogs={recentLogs ?? summary?.recent_logs ?? []}
          latestEvent={latestEvent ?? summary?.latest_event ?? null}
          proxyPort={gatewayPort}
          isGatewayRunning={summary?.is_running}
          isDark={isDark}
          isPrivacy={isPrivacy}
          onCollapseClick={() => onTickerCollapseChange?.(!isTickerCollapsed)}
          onViewAllLogs={onViewAllLogs}
          onLayoutMotion={requestMotionSync}
          isCollapsed={isTickerCollapsed}
        />
      </div>
    </div>
  );
};
