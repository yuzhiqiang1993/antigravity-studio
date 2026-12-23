import React, { useEffect, useMemo, useRef } from 'react';
import { clsx } from 'clsx';
import { useReducedMotion } from '../../hooks/useReducedMotion';
import { useIsDarkTheme } from '../../hooks/useIsDarkTheme';
import type { ActiveComposerPet, ActiveComposerPetSlot, HostComposerPetPreview } from '../../types/ipc';

const BUILTIN_OCTOPUS_URL = '/composer-pet-octopus.png';

export interface ResolvedPetStageSprite {
  index: number;
  id: string;
  spriteUrl: string;
  totalRows: number;
  rowOffset: number;
  displaySize: number;
  facing: 'left' | 'right';
  rendering: 'pixelated' | 'auto';
  groundOffsetY: number;
  minContextPct: number;
  stationaryWalk: boolean;
  paceRate: number;
  strideBaseSec: number;
}

export interface ResolvedPetPreviewModel {
  mode: 'light' | 'dark';
  hasStages: boolean;
  stages: ResolvedPetStageSprite[];
  defaultThresholdPair: [number, number];
}

function clampStagePair(a: number, b: number): [number, number] {
  const p1 = Math.max(1, Math.min(98, Math.round(a)));
  const p2 = Math.max(p1 + 1, Math.min(99, Math.round(b)));
  return [p1, p2];
}

/** 选定当前预览应当渲染的明暗槽位：优先跟随宿主设定，宿主跟系统时再随 Studio 当前外观。 */
export function resolvePreviewAppearanceMode(
  preview: HostComposerPetPreview | null | undefined,
  studioIsDark: boolean,
): 'light' | 'dark' {
  const pet = preview?.pet;
  if (!pet) return studioIsDark ? 'dark' : 'light';
  const hasLight = Boolean(pet.light);
  const hasDark = Boolean(pet.dark);
  if (hasLight && !hasDark) return 'light';
  if (hasDark && !hasLight) return 'dark';
  if (preview?.host_theme_mode === 'dark') return 'dark';
  if (preview?.host_theme_mode === 'light') return 'light';
  return studioIsDark ? 'dark' : 'light';
}

function resolveSlotSprite(
  pet: ActiveComposerPet,
  slot: ActiveComposerPetSlot,
  mode: 'light' | 'dark',
): ResolvedPetStageSprite {
  const builtin = Boolean(slot.builtin);
  const spriteUrl = builtin ? BUILTIN_OCTOPUS_URL : (slot.sprite_data_url || pet.shared_sprite || BUILTIN_OCTOPUS_URL);
  const dual = builtin || Boolean(slot.dual_sheet);
  const rowsPerMode = !builtin && slot.rows_per_mode === 5 ? 5 : 4;
  const steady = slot.pace_mode === 'steady';
  const customSpeed = typeof slot.normal_speed === 'number' && Number.isFinite(slot.normal_speed) && slot.normal_speed > 0
    ? Math.max(0.25, Math.min(1.5, slot.normal_speed))
    : 0;
  return {
    index: 0,
    id: 'base',
    spriteUrl,
    totalRows: dual ? rowsPerMode * 2 : rowsPerMode,
    rowOffset: dual && mode === 'dark' ? rowsPerMode : 0,
    displaySize: slot.display_size || 44,
    facing: slot.facing === 'right' ? 'right' : 'left',
    rendering: slot.rendering === 'auto' ? 'auto' : 'pixelated',
    groundOffsetY: typeof slot.ground_offset_y === 'number' ? slot.ground_offset_y : 9,
    minContextPct: 0,
    stationaryWalk: Array.isArray(slot.stationary_poses) && slot.stationary_poses.includes('walk'),
    paceRate: steady ? (customSpeed || 0.65) : (customSpeed || 1.1),
    strideBaseSec: steady ? 1.85 : 1.3,
  };
}

/** 将后端活跃宠物快照归一化为可直接渲染的预览模型（包含基础形态与最多 2 个升级形态）。 */
export function resolveActivePetPreviewModel(
  preview: HostComposerPetPreview | null | undefined,
  studioIsDark: boolean,
): ResolvedPetPreviewModel | null {
  const pet = preview?.pet;
  if (!pet || preview?.status !== 'supported') return null;
  const mode = resolvePreviewAppearanceMode(preview, studioIsDark);
  const slot = (mode === 'dark' ? pet.dark : pet.light) || pet.light || pet.dark;
  if (!slot) return null;

  const base = resolveSlotSprite(pet, slot, mode);
  const rawStages = Array.isArray(slot.stages) ? slot.stages.slice(0, 2) : [];
  const stages: ResolvedPetStageSprite[] = [base];
  for (let i = 0; i < rawStages.length; i++) {
    const st = rawStages[i];
    if (!st) continue;
    const url = st.sprite_data_url || (st.id ? pet.shared_stage_sprites?.[st.id] : '') || base.spriteUrl;
    const dual = Boolean(st.dual_sheet);
    const rpm = st.rows_per_mode === 5 ? 5 : 4;
    stages.push({
      index: i + 1,
      id: st.id || `stage-${i + 1}`,
      spriteUrl: url,
      totalRows: dual ? rpm * 2 : rpm,
      rowOffset: dual && mode === 'dark' ? rpm : 0,
      displaySize: st.display_size || base.displaySize,
      facing: st.facing === 'right' ? 'right' : st.facing === 'left' ? 'left' : base.facing,
      rendering: st.rendering === 'auto' ? 'auto' : st.rendering === 'pixelated' ? 'pixelated' : base.rendering,
      groundOffsetY: typeof st.ground_offset_y === 'number' ? st.ground_offset_y : base.groundOffsetY,
      minContextPct: st.min_context_pct || 0,
      stationaryWalk: Array.isArray(st.stationary_poses) ? st.stationary_poses.includes('walk') : base.stationaryWalk,
      paceRate: base.paceRate,
      strideBaseSec: base.strideBaseSec,
    });
  }

  const p1 = rawStages[0]?.min_context_pct || 40;
  const p2 = rawStages[1]?.min_context_pct || Math.max(p1 + 10, 70);
  return {
    mode,
    hasStages: stages.length > 1,
    stages,
    defaultThresholdPair: clampStagePair(p1, p2),
  };
}

function usePetPatrolLoop(
  stageRef: React.RefObject<HTMLDivElement | null>,
  walkerRef: React.RefObject<HTMLDivElement | null>,
  spriteWrapRef: React.RefObject<HTMLDivElement | null>,
  motion: { sizeScale: number; speedScale: number; paceRate: number; facing: 'left' | 'right'; displaySize: number },
  px: number,
  reducedMotion: boolean,
  stationary: boolean,
) {
  const motionRef = useRef(motion);
  motionRef.current = motion;

  useEffect(() => {
    const stageEl = stageRef.current;
    const walkerEl = walkerRef.current;
    const wrapEl = spriteWrapRef.current;
    if (!stageEl || !walkerEl || !wrapEl) return;

    if (reducedMotion || stationary) {
      const centerX = Math.max(12, Math.round((stageEl.clientWidth - px) / 2));
      walkerEl.style.transform = `translate3d(${centerX}px, 0, 0)`;
      wrapEl.style.transform = '';
      return;
    }

    let x = 22;
    let dir = 1;
    let last = performance.now();
    let rafId = 0;

    const tick = (now: number) => {
      const dt = Math.min(0.05, Math.max(0, (now - last) / 1000));
      last = now;
      const cur = motionRef.current;
      const curPx = Math.max(24, Math.min(82, Math.round((cur.displaySize * cur.sizeScale) / 100)));
      const maxX = Math.max(24, stageEl.clientWidth - curPx - 20);
      // 与 HUD 实际巡游周期对齐：基准单程 10.4s，按 paceRate 与 petSpeedScale 等比缩放。
      x += dir * (maxX / 10.4) * cur.paceRate * (cur.speedScale / 100) * dt;
      if (x >= maxX) {
        x = maxX;
        dir = -1;
      } else if (x <= 14) {
        x = 14;
        dir = 1;
      }
      walkerEl.style.transform = `translate3d(${x.toFixed(1)}px, 0, 0)`;
      const flip = (cur.facing === 'left' && dir > 0) || (cur.facing === 'right' && dir < 0);
      wrapEl.style.transform = flip ? 'scaleX(-1)' : '';
      rafId = requestAnimationFrame(tick);
    };

    rafId = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(rafId);
  }, [reducedMotion, stationary, px, stageRef, walkerRef, spriteWrapRef]);
}

interface HostPetPreviewStageProps {
  model: ResolvedPetPreviewModel;
  activeStageIndex: number;
  sizeScale: number;
  speedScale: number;
  stageLabels: readonly string[];
  onSelectStage: (idx: number) => void;
}

/** 实时巡游预览舞台：使用当前宿主生效主题的真实精灵图演示尺寸、行走速度与成长形态。 */
export const HostPetPreviewStage: React.FC<HostPetPreviewStageProps> = ({
  model,
  activeStageIndex,
  sizeScale,
  speedScale,
  stageLabels,
  onSelectStage,
}) => {
  const reducedMotion = useReducedMotion();
  const studioDark = useIsDarkTheme();
  const stageRef = useRef<HTMLDivElement>(null);
  const walkerRef = useRef<HTMLDivElement>(null);
  const spriteWrapRef = useRef<HTMLDivElement>(null);

  const clampedIdx = Math.max(0, Math.min(model.stages.length - 1, activeStageIndex));
  const activeStage = model.stages[clampedIdx] || model.stages[0];
  const px = Math.max(24, Math.min(82, Math.round((activeStage.displaySize * sizeScale) / 100)));
  const strideSec = Number((activeStage.strideBaseSec / Math.max(0.5, speedScale / 100)).toFixed(2));
  const walkRow = activeStage.rowOffset + 1;

  usePetPatrolLoop(
    stageRef,
    walkerRef,
    spriteWrapRef,
    { sizeScale, speedScale, paceRate: activeStage.paceRate, facing: activeStage.facing, displaySize: activeStage.displaySize },
    px,
    reducedMotion,
    activeStage.stationaryWalk,
  );

  const spriteStyle = useMemo(
    () =>
      ({
        width: `${px}px`,
        height: `${px}px`,
        backgroundImage: `url("${activeStage.spriteUrl}")`,
        backgroundRepeat: 'no-repeat',
        backgroundSize: `800% ${activeStage.totalRows * 100}%`,
        backgroundPositionY: `${-walkRow * px}px`,
        imageRendering: activeStage.rendering === 'auto' ? 'auto' : 'pixelated',
        '--pet-px': `${px}px`,
        '--pet-dur': `${strideSec}s`,
      }) as React.CSSProperties,
    [activeStage.spriteUrl, activeStage.totalRows, activeStage.rendering, walkRow, px, strideSec],
  );

  return (
    <div className="flex flex-col gap-2">
      <div
        ref={stageRef}
        data-testid="pet-preview-stage"
        className={clsx(
          'relative h-[86px] w-full overflow-hidden rounded-xl border',
          studioDark ? 'border-sky-300/20 bg-slate-950/35' : 'border-sky-200/20 bg-white/[0.08]',
        )}
      >
        <div
          ref={walkerRef}
          className="absolute bottom-[10px] left-0 will-change-transform"
          style={{ transform: 'translate3d(22px, 0, 0)' }}
        >
          <div ref={spriteWrapRef} style={{ transform: `translateY(${activeStage.groundOffsetY}%)` }}>
            <div className={clsx(!reducedMotion && 'studio-pet-preview-sprite')} style={spriteStyle} />
          </div>
        </div>
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-x-0 bottom-0 h-[11px] border-t border-sky-200/30 bg-sky-200/15"
        />
      </div>

      {model.hasStages && (
        <div className="flex items-center justify-center gap-1.5">
          {model.stages.map((st, idx) => (
            <button
              key={st.id}
              type="button"
              onClick={() => onSelectStage(idx)}
              className={clsx(
                'cursor-pointer rounded-md px-2 py-0.5 text-[11px] font-medium transition-colors',
                clampedIdx === idx
                  ? 'bg-white/22 text-white shadow-2xs'
                  : 'bg-white/8 text-sky-100/80 hover:bg-white/15 hover:text-white',
              )}
            >
              {stageLabels[idx] || `#${idx + 1}`}
            </button>
          ))}
        </div>
      )}
    </div>
  );
};
