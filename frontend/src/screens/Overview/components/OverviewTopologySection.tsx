import React, { useEffect, useMemo, useRef, useState, useCallback } from 'react';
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
import { HostChannelColumn } from './HostChannelColumn';
import { StudioGatewayHub, type HubPinItem } from './StudioGatewayHub';
import { SessionCompactColumn } from './SessionCompactColumn';
import { TopologyTickerBar } from '../TopologyTickerBar';
import { resolveGatewayPort } from '../../../utils/gatewayPort';
import { DEFAULT_ACCOUNT_POOL_STRATEGY } from '../../../utils/accountPoolStrategy';
import { useAccountStore } from '../../../stores/useAccountStore';
import { useReducedMotion, prefersReducedMotion } from '../../../hooks/useReducedMotion';

const SORTED_HOST_KEYS: HostKey[] = ['app', 'extension', 'cli', 'ide'];

export interface OverviewTopologySectionProps {
  hosts: HostDetailedStatus[];
  activeSessions: any[];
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
  activeSessions: rawSessions,
  summary,
  recentLogs,
  latestEvent,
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
  const { s } = useTranslation();
  const reducedMotion = useReducedMotion();
  const containerRef = useRef<HTMLDivElement | null>(null);
  const hostColumnRef = useRef<HTMLDivElement | null>(null);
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
      }
    });
    setHostBounds((prev) => (sameBoundsMap(prev, nextHosts) ? prev : nextHosts));

    // 2. 同步所有目标卡片最新位置
    const nextTargets: Record<string, Bounds> = {};
    targetCardElementsMap.current.forEach((el, key) => {
      if (el.isConnected) {
        nextTargets[key] = toStableLocalBounds(el, container);
      }
    });
    setTargetCardBounds((prev) => (sameBoundsMap(prev, nextTargets) ? prev : nextTargets));

    // 3. 同步中枢卡片最新位置
    if (hubElementRef.current?.isConnected) {
      const nextHub = toStableLocalBounds(hubElementRef.current, container);
      setHubCenterBounds((prev) => (sameBounds(prev, nextHub) ? prev : nextHub));
    }

    // 4. 同步待命静息卡片位置
    if (idleElementRef.current?.isConnected) {
      const b = toStableLocalBounds(idleElementRef.current, container);
      const nextIdle = { x: b.x + 6, y: b.y + b.height / 2 };
      setIdleAnchor((prev) => (prev && prev.x === nextIdle.x && prev.y === nextIdle.y ? prev : nextIdle));
    }
  }, []);

  // 当宿主列表改变（如开启了 VS Code 代理变成 2 个宿主）、目标卡片列表改变、或会话数改变时，
  // 必须在浏览器完成 DOM 布局（Flexbox 重新居中）后的下一帧全量重新测量所有卡片真实位置，
  // 彻底根除宿主卡片位移而端点留在原地的脱节 Bug！
  const activeHostKeysSig = activeHostKeys.join(',');
  const targetCardsSig = targetCards.map((c) => c.key).join('|');
  useEffect(() => {
    const id = requestAnimationFrame(() => {
      syncAllBounds();
    });
    return () => cancelAnimationFrame(id);
  }, [activeHostKeysSig, targetCardsSig, normalizedSessions.length, syncAllBounds]);

  // 卡片增删/让位动效期间的逐帧坐标追踪。
  // 卡片入场、退场与 FLIP 让位都用 transform 位移，transform 不会触发 ResizeObserver，
  // 若只依赖静态测量，光缆端点会留在旧位置、与卡片脱节。此处按需拉起一段 rAF 轮询，
  // 由子列在起播补间时申请时长，动效结束自动停摆（空闲不产生任何开销）。
  const motionUntilRef = useRef(0);
  const motionRafRef = useRef<number | null>(null);

  const requestMotionSync = useCallback(
    (durationMs: number) => {
      if (prefersReducedMotion()) {
        syncAllBounds();
        return;
      }
      motionUntilRef.current = Math.max(motionUntilRef.current, performance.now() + durationMs);
      if (motionRafRef.current !== null) return;
      const step = () => {
        syncAllBounds();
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

  // 核心：调度底栏折叠/展开动画平滑同步（360ms 逐帧高频追踪，1:1 对齐 CMP 动画联动态）
  useEffect(() => {
    let animId: number;
    const startMs = performance.now();
    const durationMs = 360;

    const tick = (nowMs: number) => {
      syncAllBounds();
      if (!reducedMotion && nowMs - startMs < durationMs) {
        animId = requestAnimationFrame(tick);
      } else {
        syncAllBounds();
      }
    };

    animId = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(animId);
  }, [isTickerCollapsed, reducedMotion, syncAllBounds]);

  // 宿主抽屉改变左列高度时，大盘与卡片尺寸可能不变，仍需重测居中后的锚点。
  useEffect(() => {
    const container = containerRef.current;
    if (!container) return undefined;
    const ro = new ResizeObserver(() => syncAllBounds());
    ro.observe(container);
    if (hostColumnRef.current) ro.observe(hostColumnRef.current);
    window.addEventListener('resize', syncAllBounds);
    return () => {
      ro.disconnect();
      window.removeEventListener('resize', syncAllBounds);
    };
  }, [syncAllBounds]);

  // 宿主卡片消失后清理其陈旧边界
  useEffect(() => {
    setHostBounds((prev) => {
      const keys = Object.keys(prev);
      if (keys.length === 0) return prev;
      const keep = new Set<string>(activeHostKeys);
      if (keys.every((key) => keep.has(key))) return prev;
      const next: Record<string, Bounds> = {};
      for (const key of keys) {
        if (keep.has(key)) next[key] = prev[key];
        else hostElementsMap.current.delete(key as HostKey);
      }
      return next;
    });
  }, [activeHostKeys]);

  // 目标卡片退场后同理清理陈旧边界
  useEffect(() => {
    setTargetCardBounds((prev) => {
      const keys = Object.keys(prev);
      if (keys.length === 0) return prev;
      const keep = new Set(targetCards.map((card) => card.key));
      if (keys.every((key) => keep.has(key))) return prev;
      const next: Record<string, Bounds> = {};
      for (const key of keys) {
        if (keep.has(key)) next[key] = prev[key];
        else targetCardElementsMap.current.delete(key);
      }
      return next;
    });
  }, [targetCards]);

  const handleHostPositioned = useCallback((hostType: HostKey, el: HTMLElement) => {
    hostElementsMap.current.set(hostType, el);
    const container = containerRef.current;
    if (!container) return;
    const bounds = toStableLocalBounds(el, container);
    setHostBounds((prev) => {
      const old = prev[hostType];
      if (old && old.x === bounds.x && old.y === bounds.y && old.width === bounds.width && old.height === bounds.height) {
        return prev;
      }
      return { ...prev, [hostType]: bounds };
    });
  }, []);

  const handleHubPositioned = useCallback((el: HTMLElement) => {
    hubElementRef.current = el;
    const container = containerRef.current;
    if (!container) return;
    const bounds = toStableLocalBounds(el, container);
    setHubCenterBounds((prev) =>
      prev && prev.x === bounds.x && prev.y === bounds.y && prev.width === bounds.width && prev.height === bounds.height
        ? prev
        : bounds
    );
  }, []);

  const handleTargetCardPositioned = useCallback((cardKey: string, el: HTMLElement) => {
    targetCardElementsMap.current.set(cardKey, el);
    const container = containerRef.current;
    if (!container) return;
    const bounds = toStableLocalBounds(el, container);
    setTargetCardBounds((prev) => {
      const old = prev[cardKey];
      if (old && old.x === bounds.x && old.y === bounds.y && old.width === bounds.width && old.height === bounds.height) {
        return prev;
      }
      return { ...prev, [cardKey]: bounds };
    });
  }, []);

  const handleIdleAnchorPositioned = useCallback((el: HTMLElement) => {
    idleElementRef.current = el;
    const container = containerRef.current;
    if (!container) return;
    const bounds = toStableLocalBounds(el, container);
    const nextIdle = { x: bounds.x + 6, y: bounds.y + bounds.height / 2 };
    setIdleAnchor((prev) => (prev && prev.x === nextIdle.x && prev.y === nextIdle.y ? prev : nextIdle));
  }, []);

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
   * 每个会话在两侧卡片边缘的纵向偏移（居中对称均分排布）。
   *
   * 采用组内稳定 slot 排序 + calculateEvenAnchorOffset 均分：
   * 1. 彻底解决二分法在 2 并发时严重偏心（一个在中心，一个在偏上）的问题；
   * 2. 彻底解决 3+ 并发时上密下疏、被顶到卡片顶沿导致连线异常向上拱起的问题；
   * 3. 纵向偏移严格单调递增，为全链路无交叉提供严格的几何基准。
   */
  const hostOffsetByRequest = useMemo(() => {
    const map = new Map<string, number>();
    const byHost = new Map<string, Array<{ sess: (typeof normalizedSessions)[number]; slot: number }>>();
    for (const sess of normalizedSessions) {
      const hostKey = normalizeHostKey(sess.sourceHost) ?? sess.sourceHost;
      if (!hostKey) continue;
      const slot = hostSlotMap.get(topologySlotKey(sess)) ?? 0;
      const list = byHost.get(hostKey) ?? [];
      list.push({ sess, slot });
      byHost.set(hostKey, list);
    }

    byHost.forEach((items, hostKey) => {
      const b = hostBounds[hostKey];
      if (!b) return;
      items.sort((a, b) => a.slot - b.slot);
      const total = items.length;
      items.forEach((item, rank) => {
        // 宿主微卡 52px 高，留白 8px，等距均分
        const offset = calculateEvenAnchorOffset(rank, total, b.height, 8);
        map.set(item.sess.requestId, offset);
      });
    });
    return map;
  }, [normalizedSessions, hostBounds, hostSlotMap]);

  const targetOffsetByRequest = useMemo(() => {
    const map = new Map<string, number>();
    const byTarget = new Map<string, Array<{ sess: (typeof normalizedSessions)[number]; slot: number }>>();
    for (const sess of normalizedSessions) {
      const cardKey = targetCardKey(sess);
      const slot = targetSlotMap.get(topologySlotKey(sess)) ?? 0;
      const list = byTarget.get(cardKey) ?? [];
      list.push({ sess, slot });
      byTarget.set(cardKey, list);
    }

    byTarget.forEach((items, cardKey) => {
      const b = targetCardBounds[cardKey];
      if (!b) return;
      items.sort((a, b) => a.slot - b.slot);
      const total = items.length;
      items.forEach((item, rank) => {
        // 目标卡片为固定 72px 高，留白 12px，等距均分
        const offset = calculateEvenAnchorOffset(rank, total, b.height, 12);
        map.set(item.sess.requestId, offset);
      });
    });
    return map;
  }, [normalizedSessions, targetCardBounds, targetSlotMap]);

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

  // 7. 计算各光缆与中枢引脚锚点（严格拓扑保序 Planar Routing + 14px 呼吸间距）
  const { hubLeftAnchors, sessionHubLeftAnchors } = useMemo(() => {
    if (!hubCenterBounds) return { hubLeftAnchors: [], sessionHubLeftAnchors: [] };
    const leftX = hubCenterBounds.x + 6;
    const centerY = hubCenterBounds.y + hubCenterBounds.height / 2;
    // 动态扩展中枢可用高度（最高 60% 约 160px），让多宿主、多会话在中枢边框充分舒展
    const spanH = Math.min(hubCenterBounds.height * 0.6, 165);

    const count = activeHostKeys.length;
    const leftPins: Point[] =
      count === 0
        ? []
        : count === 1
        ? [{ x: leftX, y: centerY }]
        : activeHostKeys.map((_, i) => ({
            x: leftX,
            y: centerY - spanH / 2 + (i * spanH) / (count - 1),
          }));

    // 每个会话在中枢左侧拥有独立物理接入点：
    // 关键：与宿主卡片端点的 Y 轴几何排序保持 100% 同向单调，彻底根除空中 "X" 形交叉！
    const sessionLeftPins: Point[] = new Array(normalizedSessions.length);
    const PIN_GAP = 14; // 14px 呼吸间距，保证光晕与背景描边绝不粘连叠死

    activeHostKeys.forEach((hostKey, hIdx) => {
      const basePin = hIdx < leftPins.length ? leftPins[hIdx] : { x: leftX, y: centerY };
      const groupItems: Array<{ globalIdx: number; slot: number }> = [];
      normalizedSessions.forEach((sess, gIdx) => {
        const hk = normalizeHostKey(sess.sourceHost) ?? sess.sourceHost;
        if (hk === hostKey) {
          const slot = hostSlotMap.get(topologySlotKey(sess)) ?? 0;
          groupItems.push({ globalIdx: gIdx, slot });
        }
      });

      // 严格按 slot 升序排序，与卡片端点从上到下的 rank 顺序严格一致
      groupItems.sort((a, b) => a.slot - b.slot);
      const subCount = groupItems.length;

      groupItems.forEach((item, localRank) => {
        const rankOffset = (localRank - (subCount - 1) / 2) * PIN_GAP;
        sessionLeftPins[item.globalIdx] = {
          x: leftX,
          y: basePin.y + rankOffset,
        };
      });
    });

    for (let i = 0; i < normalizedSessions.length; i += 1) {
      if (!sessionLeftPins[i]) {
        sessionLeftPins[i] = { x: leftX, y: centerY };
      }
    }

    return { hubLeftAnchors: leftPins, sessionHubLeftAnchors: sessionLeftPins };
  }, [hubCenterBounds, activeHostKeys, normalizedSessions, hostSlotMap]);

  const hubRightAnchors = useMemo<Point[]>(() => {
    if (!hubCenterBounds) return [];
    const rightX = hubCenterBounds.x + hubCenterBounds.width - 6;
    const centerY = hubCenterBounds.y + hubCenterBounds.height / 2;
    if (normalizedSessions.length === 0) {
      return [{ x: rightX, y: centerY }];
    }

    // 中枢右侧出点：结合左侧入点 Y 与右侧目标卡片端点 Y，平滑导流并严格保证右段单调保序
    const rightPins: Point[] = new Array(normalizedSessions.length);

    // 按目标卡片分组，使连向同一目标卡片的光缆在中枢出点端也是严格单调排布，彻底消除右侧自交叉
    const byTarget = new Map<string, Array<{ globalIdx: number; slot: number }>>();
    normalizedSessions.forEach((sess, gIdx) => {
      const cardKey = targetCardKey(sess);
      const slot = targetSlotMap.get(topologySlotKey(sess)) ?? 0;
      const list = byTarget.get(cardKey) ?? [];
      list.push({ globalIdx: gIdx, slot });
      byTarget.set(cardKey, list);
    });

    const PIN_GAP = 14;
    byTarget.forEach((items) => {
      // 按 targetSlot 升序排序，与目标卡片端点的 rank 一致
      items.sort((a, b) => a.slot - b.slot);
      const subCount = items.length;

      // 计算该组在中枢右侧的基准高度：融合入点高度均值与目标卡片端点高度
      const avgLeftY =
        items.reduce((sum, item) => sum + (sessionHubLeftAnchors[item.globalIdx]?.y ?? centerY), 0) / subCount;
      const firstTargetAnchor = sessionAnchors[items[0].globalIdx];
      const targetY = firstTargetAnchor && firstTargetAnchor.y > 0 ? firstTargetAnchor.y : avgLeftY;
      // 向右侧目标卡片方向做 30% 平滑倾斜引导
      const baseY = avgLeftY * 0.7 + targetY * 0.3;

      items.forEach((item, localRank) => {
        const rankOffset = (localRank - (subCount - 1) / 2) * PIN_GAP;
        rightPins[item.globalIdx] = {
          x: rightX,
          y: baseY + rankOffset,
        };
      });
    });

    for (let i = 0; i < normalizedSessions.length; i += 1) {
      if (!rightPins[i]) {
        const leftPin = sessionHubLeftAnchors[i];
        rightPins[i] = { x: rightX, y: leftPin ? leftPin.y : centerY };
      }
    }

    return rightPins;
  }, [hubCenterBounds, normalizedSessions, sessionHubLeftAnchors, sessionAnchors, targetSlotMap]);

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

  const gatewayPort = resolveGatewayPort(summary?.proxy_port);
  const isGatewayRunning = summary?.is_running ?? true;
  const totalRequestsToday = summary?.today_requests ?? (summary?.total_requests ?? 0);
  const avgLatencyText = summary?.avg_latency || '--';
  const activeChannelsCount = summary?.active_reqs ?? normalizedSessions.length;
  const routingStrategyName = summary?.strategy || DEFAULT_ACCOUNT_POOL_STRATEGY;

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
      <div className="relative z-10 flex-1 grid grid-cols-[1fr_auto_1fr] items-center px-6 py-6 xl:py-7 min-h-[360px] xl:min-h-[380px] max-w-[1360px] 2xl:max-w-[1480px] mx-auto w-full">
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
        <div className="justify-self-end">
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
            className={`absolute bottom-full right-6 z-30 px-3 py-1 rounded-t-md text-xs font-medium flex items-center gap-1 shadow-sm transition-colors cursor-pointer ${
              isDark
                ? 'bg-slate-800 text-slate-300 hover:bg-slate-700'
                : 'bg-slate-100 text-slate-600 hover:bg-slate-200'
            }`}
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
