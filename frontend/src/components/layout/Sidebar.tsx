import React from 'react';
import { clsx } from 'clsx';
import { ChevronLeft, LayoutGrid, Users, Layers, MessageCircle, ChartColumn, FileText, CloudUpload, Settings, Sparkles } from 'lucide-react';
import type { Animation } from 'react-useanimations';
import grid from 'react-useanimations/lib/grid';
import users from 'react-useanimations/lib/users';
import layers from 'react-useanimations/lib/layers';
import messageCircle from 'react-useanimations/lib/messageCircle';
import barChart from 'react-useanimations/lib/barChart';
import fileText from 'react-useanimations/lib/fileText';
import uploadCloud from 'react-useanimations/lib/uploadCloud';
import settings from 'react-useanimations/lib/settings';
import { StudioAnimatedIcon } from '../ui/StudioAnimatedIcon';
import { StudioBrandMark } from '../ui/StudioBrandMark';
import type { NavTab } from '../../types';
import { useTranslation } from '../../i18n';
import { dragRegionStyle, noDragStyle } from '../../utils/windowControls';
import { StudioTooltip } from '../ui/StudioTooltip';
import { UpdateBeacon } from '../update/UpdateBeacon';
import { SidebarNetworkBeacon } from '../network/SidebarNetworkBeacon';
import { useIsDarkTheme } from '../../hooks/useIsDarkTheme';

const collapseTransition = '280ms cubic-bezier(0.4, 0.0, 0.2, 1.0)';

interface SidebarItem {
  tab: NavTab;
  label: string;
  animation: Animation;
  icon: React.ReactNode;
}

interface SidebarProps {
  currentTab: NavTab;
  onSelectTab: (tab: NavTab) => void;
  onOpenNetworkSettings: () => void;
  onOpenWelcomeGuide: () => void;
  isCollapsed: boolean;
  onToggleCollapse: () => void;
}

/**
 * Antigravity Studio 侧边栏组件
 *
 * • 尺寸与间距：展开 228dp (px-3/12px) ↔ 折叠 72dp (px-2/8px)，top=36dp，bottom=16dp
 * • 贴边浮动手柄：以右上边缘为原点，translateX(0) ↔ translateX(20px)，旋转 0° ↔ 180°
 * • Brand Header：Logo 64dp ↔ 44dp 平滑过渡，折叠点击展开；标题文字 22dp ↔ 0dp 高度收敛与横向三色渐变
 * • 滑动指示器胶囊：主导航条目间物理平滑滑动 (250ms spatial spring)，切换设置时优雅淡出
 * • 导航条目：高 46dp，图标 22dp，圆角 10dp，字体 14px 加粗/半加粗
 */
export const Sidebar: React.FC<SidebarProps> = ({
  currentTab,
  onSelectTab,
  onOpenNetworkSettings,
  onOpenWelcomeGuide,
  isCollapsed,
  onToggleCollapse,
}) => {
  const { t } = useTranslation();
  const isSettingsActive = currentTab === 'settings';
  const gutter = isCollapsed ? 8 : 12;
  const toggleLabel = isCollapsed ? t('sidebarExpand') : t('sidebarCollapse');

  return (
    <aside
      className="h-full flex flex-col justify-between bg-transparent border-r select-none relative z-20 shrink-0"
      style={{
        width: isCollapsed ? '72px' : '228px',
        paddingInline: gutter,
        paddingTop: '0px',
        paddingBottom: '16px',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)',
        transition: `width ${collapseTransition}, padding ${collapseTransition}`,
      }}
    >
      {/* 统一贴边折叠/展开把手 */}
      <div
        className="absolute top-9 right-0 z-30 pointer-events-auto"
        style={{
          transform: isCollapsed ? 'translateX(20px)' : 'translateX(0px)',
          transition: `transform ${collapseTransition}`,
        }}
      >
        <StudioTooltip
          text={toggleLabel}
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
            aria-label={toggleLabel}
          >
            <ChevronLeft
              size={16}
              style={{
                transform: isCollapsed ? 'rotate(180deg)' : 'rotate(0deg)',
                transition: `transform ${collapseTransition}, color 150ms ease-out`,
              }}
              className="text-[var(--md-sys-color-on-surface-variant)] group-hover:text-[var(--md-sys-color-on-primary-container)]"
            />
          </button>
        </StudioTooltip>
      </div>

      {/* 独立于滚动区，折叠侧栏后仍保留窗口顶部的拖动区。 */}
      <div
        aria-hidden="true"
        data-app-region="drag"
        className="h-10 shrink-0"
        style={{ marginLeft: -gutter, marginRight: -gutter - 1, transition: `margin ${collapseTransition}` }}
      />

      {/* 顶部 Brand 与主导航 */}
      <div className="flex min-h-0 flex-1 flex-col w-full overflow-y-auto">
        {/* 顶部 Header: Logo 与品牌标题 */}
        <SidebarBrand isCollapsed={isCollapsed} onToggleCollapse={onToggleCollapse} />

        {/* 分割线 (Logo 与主导航之间：上 18px / 下 12px) */}
        <div
          className="w-full h-px bg-[var(--md-sys-color-outline-variant)]/40"
          style={{ marginTop: '18px', marginBottom: '12px' }}
        />

        {/* 主导航条目列表（带滑动胶囊指示器） */}
        <SidebarNavigation currentTab={currentTab} isCollapsed={isCollapsed} onSelectTab={onSelectTab} />
      </div>

      {/* 底部：升级信标槽 + 快速上手入口 + 常驻网络状态槽 + 设置入口 */}
      <SidebarFooter
        isCollapsed={isCollapsed}
        onSelectTab={onSelectTab}
        onOpenNetworkSettings={onOpenNetworkSettings}
        onOpenWelcomeGuide={onOpenWelcomeGuide}
        isSettingsActive={isSettingsActive}
      />
    </aside>
  );
};

function SidebarBrand({isCollapsed, onToggleCollapse}: {
  isCollapsed: boolean;
  onToggleCollapse: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div
      className="flex flex-col items-center justify-center app-region-drag cursor-default"
      data-app-region="drag"
      style={dragRegionStyle}
    >
      {/* Logo 容器 (64dp <-> 44dp 平滑过渡，折叠时点击触发展开) */}
      <button type="button" disabled={!isCollapsed} onClick={onToggleCollapse}
        aria-label={t('sidebarExpand')}
        data-app-region="no-drag"
        className={`flex items-center justify-center select-none ${
          isCollapsed ? 'cursor-pointer hover:scale-105' : ''
        }`}
        style={{
          ...noDragStyle,
          width: isCollapsed ? '44px' : '64px',
          height: isCollapsed ? '44px' : '64px',
          transition: `width ${collapseTransition}, height ${collapseTransition}, transform 150ms ease-out`,
        }}
      >
        <StudioBrandMark
          ariaLabel="Antigravity Logo"
          className="h-full w-full"
        />
      </button>

      {/* 品牌标题文字（高度收缩与透明度/缩放联动） */}
      <div
        className="flex items-center justify-center overflow-hidden"
        style={{
          height: isCollapsed ? '0px' : '22px',
          marginTop: isCollapsed ? '0px' : '8px',
          opacity: isCollapsed ? 0 : 1,
          transform: isCollapsed ? 'scale(0.85)' : 'scale(1)',
          transition: `height ${collapseTransition}, margin-top ${collapseTransition}, opacity 180ms cubic-bezier(0.4, 0.0, 0.2, 1.0), transform ${collapseTransition}`,
        }}
      >
        <h1
          className="text-[15px] font-bold tracking-tight text-center leading-none whitespace-nowrap"
          style={{
            backgroundImage:
              'linear-gradient(to right, var(--studio-text-accent), var(--md-sys-color-on-tertiary-container), var(--studio-text-primary))',
            WebkitBackgroundClip: 'text',
            WebkitTextFillColor: 'transparent',
          }}
        >
          Antigravity Studio
        </h1>
      </div>
    </div>
  );
}


function SidebarFooter({isCollapsed, onSelectTab, onOpenNetworkSettings, onOpenWelcomeGuide, isSettingsActive}: {
  isCollapsed: boolean;
  onSelectTab: (tab: NavTab) => void;
  onOpenNetworkSettings: () => void;
  onOpenWelcomeGuide: () => void;
  isSettingsActive: boolean;
}) {
  const { t, s } = useTranslation();
  const guideButton = (
    <button
      type="button"
      onClick={onOpenWelcomeGuide}
      data-app-region="no-drag"
      style={noDragStyle}
      aria-label={s.sidebarGuideTrigger}
      className={clsx(
        'mb-2 flex h-[38px] w-full cursor-pointer items-center rounded-[10px] border transition-colors duration-150',
        'border-[color-mix(in_srgb,var(--md-sys-color-primary)_26%,var(--md-sys-color-outline-variant))]',
        'bg-[color-mix(in_srgb,var(--md-sys-color-primary)_7%,var(--md-sys-color-surface-container-low))]',
        'text-[var(--md-sys-color-primary)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_13%,var(--md-sys-color-surface-container))]',
        isCollapsed ? 'justify-center px-0' : 'gap-2 px-2.5',
      )}
    >
      <Sparkles size={15} className="shrink-0" />
      {!isCollapsed && (
        <span className="truncate text-xs font-semibold leading-none">{s.sidebarGuideTrigger}</span>
      )}
    </button>
  );
  return (
    <div className="w-full shrink-0 flex flex-col items-center pt-2">
      <UpdateBeacon isCollapsed={isCollapsed} />
      <StudioTooltip text={s.sidebarGuideTooltip} position="right" delay={isCollapsed ? 0 : 420} className="w-full">
        {guideButton}
      </StudioTooltip>
      <SidebarNetworkBeacon isCollapsed={isCollapsed} onOpenNetworkSettings={onOpenNetworkSettings} />
      {/* 设置项上方分割线 (间距 8px) */}
      <div className="w-full h-px bg-[var(--md-sys-color-outline-variant)]/40 mb-2" />
      <SidebarButton
        item={{ tab: 'settings', label: t('navSettings'), animation: settings, icon: <Settings size={22} /> }}
        isActive={isSettingsActive}
        isCollapsed={isCollapsed}
        onSelectTab={onSelectTab}
      />
    </div>
  );
}

interface SidebarButtonProps {
  item: SidebarItem;
  isActive: boolean;
  isCollapsed: boolean;
  onSelectTab: (tab: NavTab) => void;
  buttonRef?: React.Ref<HTMLButtonElement>;
}

function SidebarButton({ item, isActive, isCollapsed, onSelectTab, buttonRef }: SidebarButtonProps) {
  const isSettings = item.tab === 'settings';
  // 主导航的选中背景由滑动指示器绘制，设置入口独立高亮。
  const color = isActive
    ? 'text-[var(--md-sys-color-on-primary-container)]'
    : 'text-[var(--studio-text-secondary)] dark:text-[var(--studio-text-secondary)]';
  const hover = isSettings
    ? 'hover:bg-[var(--md-sys-color-surface-container)]'
    : 'hover:bg-[var(--md-sys-color-surface-container)]/50';
  const button = (
    <StudioAnimatedIcon
      animation={item.animation}
      fallback={item.icon}
      interaction={isSettings ? undefined : 'hover-replay'}
      onActivate={() => onSelectTab(item.tab)}
      render={(events, icon) => (
        <button
          {...events}
          type="button"
          ref={buttonRef}
          data-app-region="no-drag"
          style={noDragStyle}
          className={clsx(
            'flex items-center w-full h-[46px] rounded-[10px] cursor-pointer select-none transition-colors duration-150',
            !isSettings && 'relative z-10',
            isCollapsed ? 'justify-center' : 'px-3 space-x-3',
            isCollapsed && !isSettings && 'px-0',
            color,
            isActive ? 'font-semibold' : 'font-medium',
            isActive && isSettings && 'bg-[var(--md-sys-color-primary-container)] shadow-xs',
            !isActive && hover,
          )}
          aria-label={isSettings && !isCollapsed ? undefined : item.label}
          aria-current={!isSettings && isActive ? 'page' : undefined}
        >
          <span className={`flex items-center justify-center shrink-0 transition-colors ${color}`}>{icon}</span>
          {!isCollapsed && (
            <span className="text-sm font-medium tracking-tight truncate leading-none">{item.label}</span>
          )}
        </button>
      )}
    />
  );

  return isCollapsed ? (
    <StudioTooltip text={item.label} position="right" className="w-full">
      {button}
    </StudioTooltip>
  ) : button;
}

function SidebarNavigation({ currentTab, isCollapsed, onSelectTab }: Pick<SidebarProps, "currentTab" | "isCollapsed" | "onSelectTab">) {
  const { t } = useTranslation();
  const isDark = useIsDarkTheme();

  const mainNavItems: SidebarItem[] = [
    { tab: 'overview', label: t('navOverview'), animation: grid, icon: <LayoutGrid size={22} /> },
    { tab: 'accounts', label: t('navAccounts'), animation: users, icon: <Users size={22} /> },
    { tab: 'models', label: t('navModels'), animation: layers, icon: <Layers size={22} /> },
    { tab: 'sessions', label: t('navSessions'), animation: messageCircle, icon: <MessageCircle size={22} /> },
    { tab: 'usage', label: t('navUsage'), animation: barChart, icon: <ChartColumn size={22} /> },
    { tab: 'activity', label: t('navActivity'), animation: fileText, icon: <FileText size={22} /> },
    { tab: 'backup', label: t('navBackup'), animation: uploadCloud, icon: <CloudUpload size={22} /> },
  ];

  const activeIndex = mainNavItems.findIndex((item) => item.tab === currentTab);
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

      {mainNavItems.map((item) => (
        <SidebarButton
          key={item.tab}
          item={item}
          isActive={currentTab === item.tab}
          isCollapsed={isCollapsed}
          onSelectTab={onSelectTab}
          buttonRef={(node) => {
            if (node) itemRefs.current.set(item.tab, node);
            else itemRefs.current.delete(item.tab);
          }}
        />
      ))}
    </nav>
  );
}
