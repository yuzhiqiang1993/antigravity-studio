import React, { useLayoutEffect, useRef, useState } from 'react';
import { webMotion } from '../../../utils/webMotion';
import { ChevronDown, Plus, RotateCw } from 'lucide-react';
import { HOST_DISPLAY_NAME, type HostKey } from '../../../domain/topology/types';
import type { HostDetailedStatus } from '../../../types';
import { useReducedMotion } from '../../../hooks/useReducedMotion';
import type { TopologyMotionScheduler } from './TopologyCardMotion';

interface IdleHostDrawerProps {
  idleKeys: HostKey[];
  hostMap: Record<string, HostDetailedStatus | undefined>;
  isDetecting: boolean;
  onRefreshHost: (hostKey: HostKey) => void;
  onMotion?: TopologyMotionScheduler;
  children: React.ReactNode;
}

function useDrawerMotion(expanded: boolean, onMotion?: TopologyMotionScheduler) {
  const drawerRef = useRef<HTMLDivElement | null>(null);
  const drawerContentRef = useRef<HTMLDivElement | null>(null);
  const arrowIconRef = useRef<SVGSVGElement | null>(null);
  const previousDrawerExpanded = useRef(expanded);
  const reducedMotion = useReducedMotion();

  useLayoutEffect(() => {
    const el = drawerRef.current;
    const arrow = arrowIconRef.current;
    if (!el) return;

    const children = Array.from(drawerContentRef.current?.children ?? []);
    const changed = previousDrawerExpanded.current !== expanded;
    previousDrawerExpanded.current = expanded;
    if (!changed || reducedMotion) {
      if (!expanded) {
        webMotion.set(el, { height: 0, autoAlpha: 0, display: 'none', overflow: 'hidden' });
        if (arrow) webMotion.set(arrow, { rotation: 0 });
      } else {
        webMotion.set(el, { height: 'auto', autoAlpha: 1, display: 'block', overflow: 'visible' });
        if (arrow) webMotion.set(arrow, { rotation: 180 });
      }
      webMotion.set(children, { y: 0, autoAlpha: 1 });
      return;
    }

    if (arrow) {
      webMotion.to(arrow, { rotation: expanded ? 180 : 0, duration: 0.28, ease: 'power2.out', overwrite: 'auto' });
    }
    if (expanded) {
      el.style.display = 'block';
      el.style.overflow = 'hidden';
      webMotion.set(el, { height: 'auto', autoAlpha: 0 });
      const targetHeight = el.scrollHeight;
      webMotion.set(el, { height: 0, autoAlpha: 0 });

      onMotion?.(320);

      webMotion.to(el, {
        height: targetHeight,
        autoAlpha: 1,
        duration: 0.32,
        ease: 'power3.out',
        overwrite: 'auto',
        onComplete: () => {
          if (drawerRef.current) {
            drawerRef.current.style.height = 'auto';
            drawerRef.current.style.overflow = 'visible';
          }
        },
      });

      if (children.length > 0) {
        webMotion.fromTo(children, { y: -6, autoAlpha: 0 }, {
          y: 0, autoAlpha: 1, duration: 0.22, stagger: 0.04, delay: 0.04,
          ease: 'power2.out', overwrite: 'auto', clearProps: 'transform,opacity,visibility',
        });
      }
    } else {
      const currentHeight = el.offsetHeight;
      el.style.overflow = 'hidden';
      onMotion?.(260);

      webMotion.fromTo(
        el,
        { height: currentHeight, autoAlpha: 1 },
        {
          height: 0,
          autoAlpha: 0,
          duration: 0.26,
          ease: 'power3.inOut',
          overwrite: 'auto',
          onComplete: () => {
            if (drawerRef.current) {
              drawerRef.current.style.display = 'none';
            }
          },
        }
      );
    }
    return () => {
      webMotion.killTweensOf([el, ...children, ...(arrow ? [arrow] : [])]);
      webMotion.set(children, { y: 0, autoAlpha: 1 });
    };
  }, [expanded, onMotion, reducedMotion]);
  return { drawerRef, drawerContentRef, arrowIconRef };
}

export function IdleHostDrawer({ idleKeys, hostMap, isDetecting, onRefreshHost, onMotion, children }: IdleHostDrawerProps) {
  const [expanded, setExpanded] = useState(false);
  const { drawerRef, drawerContentRef, arrowIconRef } = useDrawerMotion(expanded, onMotion);
  if (!idleKeys.length) return null;

  return (
    <div className="mt-2 w-full min-w-0 rounded-xl border border-dashed border-[var(--md-sys-color-outline-variant)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-low)_74%,transparent)] overflow-hidden shadow-2xs">
      <div className="w-full flex items-center justify-between px-3 py-1.5 hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_60%,transparent)] transition-colors">
        <button
          type="button"
          onClick={() => setExpanded((prev) => !prev)}
          className="flex-1 flex items-center gap-1.5 min-w-0 overflow-hidden text-left text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)] text-[11px] font-medium cursor-pointer group"
          title="接入其他未接入的开发工具"
        >
          <Plus size={12} className="text-[var(--studio-text-tertiary)] group-hover:text-[var(--studio-text-accent)] transition-colors shrink-0" />
          <span className="shrink-0 whitespace-nowrap">接入其他工具</span>
          {idleKeys.some((k) => hostMap[k]?.has_update) ? (
            <span className="inline-flex items-center gap-1 px-1.5 py-0.2 rounded-full text-[9px] font-semibold studio-badge-warning border shrink-0 whitespace-nowrap">
              <span>↑ 有新版本</span>
            </span>
          ) : idleKeys.some((k) => hostMap[k]?.is_running) ? (
            <span className="inline-flex items-center gap-1 px-1.5 py-0.2 rounded-full text-[9px] font-semibold studio-badge-active border shrink-0 whitespace-nowrap">
              <span className="w-1.5 h-1.5 rounded-full bg-[var(--studio-badge-active-dot)]" />
              <span>有运行中工具</span>
            </span>
          ) : (
            <span className="min-w-0 truncate text-[10px] text-[var(--studio-text-muted)] font-mono">
              ({idleKeys.map((k) => HOST_DISPLAY_NAME[k].replace('Antigravity ', '')).join(', ')})
            </span>
          )}
        </button>
        <div className="flex items-center gap-1 shrink-0 ml-1">
          <button
            type="button"
            disabled={isDetecting}
            onClick={(e) => {
              e.stopPropagation();
              onRefreshHost(idleKeys[0] ?? 'cli');
            }}
            className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-[10px] text-[var(--studio-text-tertiary)] hover:text-[var(--studio-text-accent)] hover:bg-[var(--md-sys-color-surface-variant)] transition-colors cursor-pointer disabled:opacity-60 disabled:cursor-not-allowed"
            title="重新检测宿主安装与版本更新状态"
          >
            <RotateCw
              size={10}
              className={isDetecting ? 'animate-spin text-[var(--studio-text-accent)]' : ''}
            />
            <span>{isDetecting ? '检测中…' : '检测'}</span>
          </button>
          <button
            type="button"
            onClick={() => setExpanded((prev) => !prev)}
            className="p-0.5 text-[var(--studio-text-tertiary)] hover:text-[var(--studio-text-accent)] transition-colors cursor-pointer"
            aria-label="展开或收起其他工具"
          >
            <ChevronDown
              ref={arrowIconRef}
              size={12}
              className="shrink-0"
            />
          </button>
        </div>
      </div>

      {/* 就地展开的轻量抽屉列表 (在文档流内自适应自然展开，无需限高与滚动条，GSAP 驱动平滑手风琴折叠展开) */}
      <div
        ref={drawerRef}
        style={{ height: 0, opacity: 0, display: 'none', overflow: 'hidden' }}
      >
        <div
          ref={drawerContentRef}
          className="px-2 pb-2 pt-1.5 border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)] flex flex-col gap-1.5"
        >
          {children}
        </div>
      </div>
    </div>
  );
}
