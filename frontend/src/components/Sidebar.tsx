import React from 'react';
import { ChevronLeft, LayoutGrid, Users, Layers, MessageCircle, ChartColumn, FileText, Settings } from 'lucide-react';
import type { Animation } from 'react-useanimations';
import grid from 'react-useanimations/lib/grid';
import users from 'react-useanimations/lib/users';
import layers from 'react-useanimations/lib/layers';
import messageCircle from 'react-useanimations/lib/messageCircle';
import barChart from 'react-useanimations/lib/barChart';
import fileText from 'react-useanimations/lib/fileText';
import settings from 'react-useanimations/lib/settings';
import { StudioAnimatedIcon } from './StudioAnimatedIcon';
import { StudioBrandMark } from './StudioBrandMark';
import type { NavTab } from '../types';
import { useTranslation } from '../i18n';
import { dragRegionStyle, noDragStyle } from '../utils/windowControls';
import { StudioTooltip } from './StudioTooltip';
import { useThemeStore } from '../stores/useThemeStore';

interface SidebarProps {
  currentTab: NavTab;
  onSelectTab: (tab: NavTab) => void;
  isCollapsed: boolean;
  onToggleCollapse: () => void;
  showUpdateBadge?: boolean;
  /** 0–1 下载进度（null = 未在下载） */
  downloadProgress?: number | null;
}

/** 侧栏设置图标上的更新状态指示：下载中显示进度环，否则显示红点 */
const UpdateIndicator: React.FC<{ downloading: boolean; progress: number }> = ({ downloading, progress }) => {
  if (!downloading) {
    return <span className="absolute -top-1 -right-1 w-2 h-2 rounded-full bg-[var(--md-sys-color-error)]" />;
  }
  // 10px SVG 圆环进度指示器
  const r = 3.5;
  const c = 2 * Math.PI * r;
  const offset = c * (1 - Math.min(Math.max(progress, 0.05), 1));
  return (
    <svg className="absolute -top-1.5 -right-1.5" width="12" height="12" viewBox="0 0 12 12">
      <circle cx="6" cy="6" r={r} fill="none" stroke="var(--md-sys-color-outline-variant)" strokeWidth="1.5" opacity="0.5" />
      <circle cx="6" cy="6" r={r} fill="none" stroke="var(--md-sys-color-primary)" strokeWidth="1.5"
        strokeDasharray={c} strokeDashoffset={offset} strokeLinecap="round"
        style={{ transform: 'rotate(-90deg)', transformOrigin: 'center', transition: 'stroke-dashoffset 300ms ease-out' }}
      />
    </svg>
  );
};

/**
 * Antigravity Studio 侧边栏组件
 * 
 * 1:1 像素级对齐 CMP AppSidebar.kt：
 * • 尺寸与间距：展开 228dp (px-3/12px) ↔ 折叠 72dp (px-2/8px)，top=36dp，bottom=16dp
 * • 贴边浮动手柄：以右上边缘为原点，translateX(0) ↔ translateX(20px)，旋转 0° ↔ 180°
 * • Brand Header：Logo 64dp ↔ 44dp 平滑过渡，折叠点击展开；标题文字 22dp ↔ 0dp 高度收敛与横向三色渐变
 * • 滑动指示器胶囊：主导航条目间物理平滑滑动 (250ms spatial spring)，切换设置时优雅淡出
 * • 导航条目：高 46dp，图标 22dp，圆角 10dp，字体 14px 加粗/半加粗
 */
export const Sidebar: React.FC<SidebarProps> = ({
  currentTab,
  onSelectTab,
  isCollapsed,
  onToggleCollapse,
  showUpdateBadge = false,
  downloadProgress = null,
}) => {
  const { t } = useTranslation();
  const themeMode = useThemeStore((s) => s.themeMode);
  const isDark =
    themeMode === 'dark' ||
    (themeMode === 'system' &&
      typeof window !== 'undefined' &&
      Boolean(window.matchMedia?.('(prefers-color-scheme: dark)').matches));

  const mainNavItems: { tab: NavTab; label: string; animation: Animation; icon: React.ReactNode }[] = [
    { tab: 'overview', label: t('navOverview'), animation: grid, icon: <LayoutGrid size={22} /> },
    { tab: 'accounts', label: t('navAccounts'), animation: users, icon: <Users size={22} /> },
    { tab: 'models', label: t('navModels'), animation: layers, icon: <Layers size={22} /> },
    { tab: 'sessions', label: t('navSessions'), animation: messageCircle, icon: <MessageCircle size={22} /> },
    { tab: 'usage', label: t('navUsage'), animation: barChart, icon: <ChartColumn size={22} /> },
    { tab: 'activity', label: t('navActivity'), animation: fileText, icon: <FileText size={22} /> },
  ];

  const activeIndex = mainNavItems.findIndex((item) => item.tab === currentTab);
  const isSettingsActive = currentTab === 'settings';
  const navRef = React.useRef<HTMLElement | null>(null);
  const itemRefs = React.useRef(new Map<NavTab, HTMLButtonElement>());
  const [indicatorBounds, setIndicatorBounds] = React.useState({ top: 0, height: 46 });

  React.useLayoutEffect(() => {
    const nav = navRef.current;
    const activeItem = itemRefs.current.get(currentTab);
    if (!nav || !activeItem || activeIndex < 0) return;

    const updateBounds = () => {
      const navRect = nav.getBoundingClientRect();
      const itemRect = activeItem.getBoundingClientRect();
      setIndicatorBounds({ top: itemRect.top - navRect.top, height: itemRect.height });
    };
    updateBounds();
    const observer = new ResizeObserver(updateBounds);
    observer.observe(nav);
    observer.observe(activeItem);
    return () => observer.disconnect();
  }, [activeIndex, currentTab, isCollapsed]);

  return (
    <aside
      className="h-full flex flex-col justify-between bg-transparent border-r select-none relative z-20 shrink-0"
      style={{
        width: isCollapsed ? '72px' : '228px',
        paddingLeft: isCollapsed ? '8px' : '12px',
        paddingRight: isCollapsed ? '8px' : '12px',
        paddingTop: '0px',
        paddingBottom: '16px',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)',
        transition:
          'width 280ms cubic-bezier(0.4, 0.0, 0.2, 1.0), padding 280ms cubic-bezier(0.4, 0.0, 0.2, 1.0)',
      }}
    >
      {/* 统一贴边折叠/展开把手 (1:1 对齐 CMP SidebarUnifiedEdgeHandle) */}
      <div
        className="absolute top-9 right-0 z-30 pointer-events-auto"
        style={{
          transform: isCollapsed ? 'translateX(20px)' : 'translateX(0px)',
          transition: 'transform 280ms cubic-bezier(0.4, 0.0, 0.2, 1.0)',
        }}
      >
        <StudioTooltip
          text={isCollapsed ? t('sidebarExpand') : t('sidebarCollapse')}
          position={isCollapsed ? 'right' : 'left'}
        >
          <button
            type="button"
            onClick={onToggleCollapse}
            data-app-region="no-drag"
            style={noDragStyle}
            className={`group w-[22px] h-[28px] flex items-center justify-center cursor-pointer border transition-colors duration-150 ${
              isCollapsed
                ? 'rounded-r-[6px] rounded-l-none border-l-0'
                : 'rounded-l-[6px] rounded-r-none border-r-0'
            } bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-high)_90%,transparent)] hover:bg-[var(--md-sys-color-primary-container)] border-[var(--md-sys-color-outline-variant)] hover:border-[var(--md-sys-color-primary)] shadow-2xs hover:shadow-xs`}
            aria-label={isCollapsed ? t('sidebarExpand') : t('sidebarCollapse')}
          >
            <ChevronLeft
              size={16}
              style={{
                transform: isCollapsed ? 'rotate(180deg)' : 'rotate(0deg)',
                transition:
                  'transform 280ms cubic-bezier(0.4, 0.0, 0.2, 1.0), color 150ms ease-out',
              }}
              className="text-[var(--md-sys-color-on-surface-variant)] group-hover:text-[var(--md-sys-color-primary)]"
            />
          </button>
        </StudioTooltip>
      </div>

      {/* 顶部 Brand 与主导航 */}
      <div className="flex flex-col w-full">
        {/* 顶部 Header: Logo 与品牌标题 */}
        <div
          className="flex flex-col items-center justify-center pt-9 app-region-drag cursor-default"
          data-app-region="drag"
          style={dragRegionStyle}
        >
          {/* Logo 容器 (64dp <-> 44dp 平滑过渡，折叠时点击触发展开) */}
          <div
            onClick={() => {
              if (isCollapsed) onToggleCollapse();
            }}
            data-app-region="no-drag"
            className={`flex items-center justify-center select-none ${
              isCollapsed ? 'cursor-pointer hover:scale-105' : ''
            }`}
            style={{
              ...noDragStyle,
              width: isCollapsed ? '44px' : '64px',
              height: isCollapsed ? '44px' : '64px',
              transition:
                'width 280ms cubic-bezier(0.4, 0.0, 0.2, 1.0), height 280ms cubic-bezier(0.4, 0.0, 0.2, 1.0), transform 150ms ease-out',
            }}
          >
            <StudioBrandMark
              ariaLabel="Antigravity Logo"
              className="h-full w-full"
            />
          </div>

          {/* 品牌标题文字 (高度收缩与透明度/缩放联动，1:1 对齐 CMP) */}
          <div
            className="flex items-center justify-center overflow-hidden"
            style={{
              height: isCollapsed ? '0px' : '22px',
              marginTop: isCollapsed ? '0px' : '8px',
              opacity: isCollapsed ? 0 : 1,
              transform: isCollapsed ? 'scale(0.85)' : 'scale(1)',
              transition:
                'height 280ms cubic-bezier(0.4, 0.0, 0.2, 1.0), margin-top 280ms cubic-bezier(0.4, 0.0, 0.2, 1.0), opacity 180ms cubic-bezier(0.4, 0.0, 0.2, 1.0), transform 280ms cubic-bezier(0.4, 0.0, 0.2, 1.0)',
            }}
          >
            <h1
              className="text-[15px] font-bold tracking-tight text-center leading-none whitespace-nowrap"
              style={{
                backgroundImage:
                  'linear-gradient(to right, var(--md-sys-color-primary, #0284C7), var(--md-sys-color-tertiary, #0D9488), var(--md-sys-color-secondary, #334155))',
                WebkitBackgroundClip: 'text',
                WebkitTextFillColor: 'transparent',
              }}
            >
              Antigravity Studio
            </h1>
          </div>
        </div>

        {/* 分割线 (Logo 与主导航之间：上 18px / 下 12px) */}
        <div
          className="w-full h-px bg-[var(--md-sys-color-outline-variant)]/40"
          style={{ marginTop: '18px', marginBottom: '12px' }}
        />

        {/* 主导航条目列表 (带 1:1 对齐 CMP 的物理滑动胶囊指示器) */}
        <nav ref={navRef} className="relative flex flex-col space-y-1 w-full">
          {/* 滑动胶囊指示器 (drawBehind 胶囊动画仿真) */}
          <div
            className="absolute left-0 right-0 rounded-[10px] pointer-events-none z-0"
            style={{
              height: `${indicatorBounds.height}px`,
              backgroundColor: 'var(--md-sys-color-primary-container)',
              opacity: activeIndex >= 0 ? (isDark ? 0.65 : 0.85) : 0,
              transform: `translateY(${indicatorBounds.top}px)`,
              transition:
                'transform 250ms cubic-bezier(0.2, 0.0, 0.0, 1.0), height 250ms cubic-bezier(0.2, 0.0, 0.0, 1.0), opacity 150ms ease-out',
            }}
          />

          {mainNavItems.map((item) => {
            const isActive = currentTab === item.tab;
            const buttonElement = (
              <StudioAnimatedIcon
                key={item.tab}
                animation={item.animation}
                fallback={item.icon}
                render={(events, icon) => (
                  <button
                    {...events}
                    type="button"
                    ref={(node) => {
                      if (node) itemRefs.current.set(item.tab, node);
                      else itemRefs.current.delete(item.tab);
                    }}
                    onClick={() => onSelectTab(item.tab)}
                    data-app-region="no-drag"
                    style={noDragStyle}
                    className={`relative z-10 flex items-center w-full h-[46px] rounded-[10px] cursor-pointer select-none transition-colors duration-150 ${
                      isCollapsed ? 'justify-center px-0' : 'px-3 space-x-3'
                    } ${
                      isActive
                        ? 'text-[var(--studio-text-accent)] font-semibold'
                        : 'text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)] font-medium hover:bg-[var(--md-sys-color-surface-container)]/50'
                    }`}
                    aria-label={item.label}
                    aria-current={isActive ? 'page' : undefined}
                  >
                    <span
                      className={`flex items-center justify-center shrink-0 transition-colors ${
                        isActive
                          ? 'text-[var(--studio-text-accent)]'
                          : 'text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]'
                      }`}
                    >
                      {icon}
                    </span>
                    {!isCollapsed && (
                      <span className="text-sm font-medium tracking-tight truncate leading-none">{item.label}</span>
                    )}
                  </button>
                )}
              />
            );

            if (isCollapsed) {
              return (
                <StudioTooltip key={item.tab} text={item.label} position="right" className="w-full">
                  {buttonElement}
                </StudioTooltip>
              );
            }
            return buttonElement;
          })}
        </nav>
      </div>

      {/* 底部设置入口 */}
      <div className="w-full flex flex-col items-center">
        {/* 设置项上方分割线 (间距 8px) */}
        <div className="w-full h-px bg-[var(--md-sys-color-outline-variant)]/40 mb-2" />
        {isCollapsed ? (
          <StudioTooltip text={t('navSettings')} position="right" className="w-full">
            <StudioAnimatedIcon
              animation={settings}
              fallback={<Settings size={22} />}
              render={(events, icon) => (
                <button
                  {...events}
                  type="button"
                  onClick={() => onSelectTab('settings')}
                  data-app-region="no-drag"
                  style={noDragStyle}
                  className={`flex items-center justify-center w-full rounded-[10px] transition-colors duration-150 cursor-pointer h-[46px] select-none ${
                    isSettingsActive
                      ? 'bg-[var(--md-sys-color-primary-container)] text-[var(--studio-text-accent)] font-semibold shadow-xs'
                      : 'text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)] hover:bg-[var(--md-sys-color-surface-container)] font-medium'
                  }`}
                  aria-label={t('navSettings')}
                >
                  <div className="relative flex items-center justify-center">
                    <span
                      className={`flex items-center justify-center shrink-0 transition-colors ${
                        isSettingsActive
                          ? 'text-[var(--studio-text-accent)]'
                          : 'text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]'
                      }`}
                    >
                      {icon}
                    </span>
                    {(showUpdateBadge || downloadProgress != null) && (
                      <UpdateIndicator downloading={downloadProgress != null} progress={downloadProgress ?? 0} />
                    )}
                  </div>
                </button>
              )}
            />
          </StudioTooltip>
        ) : (
          <StudioAnimatedIcon
            animation={settings}
            fallback={<Settings size={22} />}
            render={(events, icon) => (
              <button
                {...events}
                type="button"
                onClick={() => onSelectTab('settings')}
                data-app-region="no-drag"
                style={noDragStyle}
                className={`flex items-center w-full rounded-[10px] transition-colors duration-150 cursor-pointer h-[46px] px-3 space-x-3 select-none ${
                  isSettingsActive
                    ? 'bg-[var(--md-sys-color-primary-container)] text-[var(--studio-text-accent)] font-semibold shadow-xs'
                    : 'text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)] hover:bg-[var(--md-sys-color-surface-container)] font-medium'
                }`}
              >
                <div className="relative flex items-center justify-center">
                  <span
                    className={`flex items-center justify-center shrink-0 transition-colors ${
                      isSettingsActive
                        ? 'text-[var(--studio-text-accent)]'
                        : 'text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]'
                    }`}
                  >
                    {icon}
                  </span>
                  {(showUpdateBadge || downloadProgress != null) && (
                    <UpdateIndicator downloading={downloadProgress != null} progress={downloadProgress ?? 0} />
                  )}
                </div>
                <span className="text-sm font-medium tracking-tight truncate leading-none">{t('navSettings')}</span>
              </button>
            )}
          />
        )}
      </div>
    </aside>
  );
};
