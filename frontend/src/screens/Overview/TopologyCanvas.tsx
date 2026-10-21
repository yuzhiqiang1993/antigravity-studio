import React, { useEffect, useRef } from 'react';
import gsap from 'gsap';
import type { ActiveSessionTrack } from '../../types';
import { getHostColor } from '../../utils/colors';

interface AnchorPoint {
  x: number;
  y: number;
}

interface TopologyCanvasProps {
  hostAnchors: Record<string, AnchorPoint>;
  targetAnchors: Record<string, AnchorPoint>;
  hubCenter: AnchorPoint;
  activeSessions: ActiveSessionTrack[];
  idleAnchor?: AnchorPoint;
}

interface CometParticle {
  id: string;
  from: AnchorPoint;
  to: AnchorPoint;
  progress: number;
  speed: number;
  isForward: boolean;
  color: string;
}

const COMET_TAIL_SPECS = [
  { offset: 0.02, radius: 2.8, alphaRatio: 0.60 },
  { offset: 0.05, radius: 2.3, alphaRatio: 0.46 },
  { offset: 0.09, radius: 1.9, alphaRatio: 0.34 },
  { offset: 0.14, radius: 1.5, alphaRatio: 0.24 },
  { offset: 0.20, radius: 1.1, alphaRatio: 0.15 },
  { offset: 0.27, radius: 0.7, alphaRatio: 0.08 },
];

export const TopologyCanvas: React.FC<TopologyCanvasProps> = ({
  hostAnchors,
  targetAnchors,
  hubCenter,
  activeSessions,
  idleAnchor,
}) => {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const particlesRef = useRef<CometParticle[]>([]);
  const sessionsRef = useRef<ActiveSessionTrack[]>(activeSessions);
  const anchorsRef = useRef({ hostAnchors, targetAnchors, hubCenter });

  sessionsRef.current = activeSessions;
  anchorsRef.current = { hostAnchors, targetAnchors, hubCenter };

  // 计算贝塞尔曲线上的坐标点
  const getPointOnCubicBezier = (p0: AnchorPoint, p1: AnchorPoint, t: number): AnchorPoint => {
    const clampedT = Math.max(0, Math.min(1, t));
    const dx = (p1.x - p0.x) * 0.5;
    const cp0 = { x: p0.x + dx, y: p0.y };
    const cp1 = { x: p1.x - dx, y: p1.y };

    const u = 1 - clampedT;
    const tt = clampedT * clampedT;
    const uu = u * u;
    const uuu = uu * u;
    const ttt = tt * clampedT;

    const x = uuu * p0.x + 3 * uu * clampedT * cp0.x + 3 * u * tt * cp1.x + ttt * p1.x;
    const y = uuu * p0.y + 3 * uu * clampedT * cp0.y + 3 * u * tt * cp1.y + ttt * p1.y;
    return { x, y };
  };

  // 生成三次贝塞尔曲线路径
  const getCubicBezierPath = (p0: AnchorPoint, p1: AnchorPoint) => {
    const dx = (p1.x - p0.x) * 0.5;
    return `M ${p0.x} ${p0.y} C ${p0.x + dx} ${p0.y}, ${p1.x - dx} ${p1.y}, ${p1.x} ${p1.y}`;
  };

  // GSAP 硬件加速粒子动画驱动引擎（零 React 组件重渲染，空闲 0 FPS 休眠）
  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;

    const ctx = canvas.getContext('2d');
    if (!ctx) return;

    let latchUntil = 0;
    let isRunning = false;

    const updateCanvasSize = () => {
      const rect = canvas.getBoundingClientRect();
      const dpr = window.devicePixelRatio || 1;
      canvas.width = rect.width * dpr;
      canvas.height = rect.height * dpr;
      ctx.resetTransform?.();
      ctx.scale(dpr, dpr);
    };

    updateCanvasSize();
    window.addEventListener('resize', updateCanvasSize);

    const tick = (_time: number, deltaTime: number) => {
      const dt = Math.min(deltaTime / 1000, 0.1);
      const currentSessions = sessionsRef.current;
      const { hostAnchors: hosts, targetAnchors: targets, hubCenter: hub } = anchorsRef.current;

      const hasActive = currentSessions.length > 0;
      if (hasActive) {
        latchUntil = performance.now() + 1500;
      }

      // 如果全场无活跃且退场锁存已过，清空画布并休眠
      if (!hasActive && performance.now() > latchUntil) {
        if (particlesRef.current.length > 0) {
          particlesRef.current = [];
          ctx.clearRect(0, 0, canvas.width, canvas.height);
        }
        if (isRunning) {
          gsap.ticker.remove(tick);
          isRunning = false;
        }
        return;
      }

      // 推进现有粒子
      const updated: CometParticle[] = [];
      for (const p of particlesRef.current) {
        p.progress += p.speed * dt;
        if (p.progress < 1.0) {
          updated.push(p);
        }
      }

      // 按需发射流星
      currentSessions.forEach((session) => {
        const from = hosts[session.sourceHost];
        const to = targets[session.id] || hub;
        if (!from || !to) return;

        const hasFwd = updated.some((p) => p.id.startsWith(`${session.id}_fwd`));
        if (!hasFwd) {
          const hostColor = getHostColor(session.sourceHost);
          updated.push({
            id: `${session.id}_fwd_${Date.now()}`,
            from,
            to,
            progress: 0,
            speed: 1.5,
            isForward: true,
            color: hostColor,
          });
        }

        if (session.phase === 'streaming' || session.phase === 'completed') {
          const hasRet = updated.some((p) => p.id.startsWith(`${session.id}_ret`));
          if (!hasRet) {
            updated.push({
              id: `${session.id}_ret_${Date.now()}`,
              from: to,
              to: from,
              progress: 0.05,
              speed: 1.8,
              isForward: false,
              color: '#10b981',
            });
          }
        }
      });

      particlesRef.current = updated;

      // 绘制粒子与彗星拖尾
      const width = canvas.width / (window.devicePixelRatio || 1);
      const height = canvas.height / (window.devicePixelRatio || 1);
      ctx.clearRect(0, 0, width, height);

      for (const p of updated) {
        const head = getPointOnCubicBezier(p.from, p.to, p.progress);

        // 6 级渐层彗星拖尾
        for (const spec of COMET_TAIL_SPECS) {
          const tailProg = p.isForward
            ? Math.max(0, p.progress - spec.offset)
            : Math.min(1, p.progress + spec.offset);
          const tailPos = getPointOnCubicBezier(p.from, p.to, tailProg);

          ctx.beginPath();
          ctx.arc(tailPos.x, tailPos.y, spec.radius, 0, Math.PI * 2);
          ctx.fillStyle = p.color;
          ctx.globalAlpha = spec.alphaRatio * 0.75;
          ctx.fill();
        }

        // 核心外圈主晕轮
        ctx.beginPath();
        ctx.arc(head.x, head.y, 4.5, 0, Math.PI * 2);
        ctx.fillStyle = p.color;
        ctx.globalAlpha = 0.95;
        ctx.shadowColor = p.color;
        ctx.shadowBlur = 8;
        ctx.fill();

        // 核心纯白高能中心
        ctx.beginPath();
        ctx.arc(head.x, head.y, 2.0, 0, Math.PI * 2);
        ctx.fillStyle = '#ffffff';
        ctx.globalAlpha = 1.0;
        ctx.shadowBlur = 0;
        ctx.fill();
      }

      ctx.globalAlpha = 1.0;
    };

    const checkAndStart = () => {
      if (!isRunning && (sessionsRef.current.length > 0 || performance.now() < latchUntil)) {
        isRunning = true;
        gsap.ticker.add(tick);
      }
    };

    checkAndStart();

    return () => {
      window.removeEventListener('resize', updateCanvasSize);
      if (isRunning) {
        gsap.ticker.remove(tick);
      }
    };
  }, [activeSessions]);

  const hostKeys = Object.keys(hostAnchors);
  const activeHostSet = new Set(activeSessions.map((s) => s.sourceHost));

  return (
    <div className="absolute inset-0 w-full h-full pointer-events-none overflow-hidden z-0">
      {/* 底层 SVG：三次贝塞尔光缆与思考呼吸聚能端点 */}
      <svg className="absolute inset-0 w-full h-full overflow-visible">
        <defs>
          <filter id="cable-glow" x="-20%" y="-20%" width="140%" height="140%">
            <feGaussianBlur stdDeviation="3" result="blur" />
            <feMerge>
              <feMergeNode in="blur" />
              <feMergeNode in="SourceGraphic" />
            </feMerge>
          </filter>
        </defs>

        {/* 1. 待机静息虚线：对于无活跃会话的宿主，展示从宿主至中枢的微光虚线 */}
        {hostKeys.map((hostKey) => {
          if (activeHostSet.has(hostKey as any)) return null;
          const p0 = hostAnchors[hostKey];
          if (!p0 || !hubCenter || p0.x >= hubCenter.x) return null;

          const pathData = getCubicBezierPath(p0, hubCenter);
          return (
            <path
              key={`idle_${hostKey}`}
              d={pathData}
              fill="none"
              stroke="rgba(148, 163, 184, 0.22)"
              strokeWidth="1.5"
              strokeDasharray="6 4"
            />
          );
        })}

        {/* 2. 中枢至右侧待机卡片的微光虚线（仅当全场无活跃会话时展示） */}
        {activeSessions.length === 0 && idleAnchor && hubCenter && hubCenter.x < idleAnchor.x && (
          <path
            d={getCubicBezierPath(hubCenter, idleAnchor)}
            fill="none"
            stroke="rgba(56, 189, 248, 0.25)"
            strokeWidth="1.5"
            strokeDasharray="6 4"
          />
        )}

        {/* 3. 活跃会话贯通光缆 (S 阶高精贝塞尔) */}
        {activeSessions.map((session) => {
          const p0 = hostAnchors[session.sourceHost];
          const p1 = targetAnchors[session.id] || hubCenter;
          if (!p0 || !p1 || p0.x >= p1.x) return null;

          const pathData = getCubicBezierPath(p0, p1);
          const hostColor = getHostColor(session.sourceHost);

          const isStreaming = session.phase === 'streaming';
          const isThinking = session.phase === 'thinking';

          return (
            <g key={`cable_${session.id}`}>
              {/* 外层微柔光 */}
              <path
                d={pathData}
                fill="none"
                stroke={isStreaming ? '#10b981' : hostColor}
                strokeWidth={isStreaming ? '4' : '3'}
                strokeOpacity="0.35"
                filter="url(#cable-glow)"
              />
              {/* 内层纤细主管道 */}
              <path
                d={pathData}
                fill="none"
                stroke={isStreaming ? '#34d399' : hostColor}
                strokeWidth="1.8"
                strokeOpacity="0.85"
              />
              {/* 核心白光细丝 */}
              {isStreaming && (
                <path
                  d={pathData}
                  fill="none"
                  stroke="#ffffff"
                  strokeWidth="0.8"
                  strokeOpacity="0.6"
                />
              )}

              {/* 模型思考期：目标端点呼吸聚能光环 */}
              {isThinking && (
                <g>
                  <circle
                    cx={p1.x}
                    cy={p1.y}
                    r="12"
                    fill="none"
                    stroke={hostColor}
                    strokeWidth="1.5"
                    className="animate-ping opacity-60"
                  />
                  <circle
                    cx={p1.x}
                    cy={p1.y}
                    r="8"
                    fill="none"
                    stroke={hostColor}
                    strokeWidth="1.5"
                    className="animate-pulse opacity-90"
                  />
                  <circle
                    cx={p1.x}
                    cy={p1.y}
                    r="4"
                    fill={hostColor}
                  />
                </g>
              )}
            </g>
          );
        })}
      </svg>

      {/* 顶层 Canvas：GSAP 硬件加速高能流星与 6 阶拖尾 */}
      <canvas
        ref={canvasRef}
        className="absolute inset-0 w-full h-full pointer-events-none"
      />
    </div>
  );
};
