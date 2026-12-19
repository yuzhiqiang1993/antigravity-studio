import React from 'react';

interface IconProps {
  size?: number;
  className?: string;
  style?: React.CSSProperties;
}

function renderIcon(props: IconProps, defaultSize: number, children: React.ReactNode) {
  const { size = defaultSize, className = '', style } = props;
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="currentColor"
      className={className}
      style={style}
    >
      {children}
    </svg>
  );
}

/**
 * 列表顺位排序图标
 */
export const SortIcon: React.FC<IconProps> = (props) =>
  renderIcon(props, 16,
    <path d="M3 18h6v-2H3v2zM3 6v2h18V6H3zm0 7h12v-2H3v2z" />
  );

/**
 * 刷新图标
 */
export const RefreshIcon: React.FC<IconProps> = (props) =>
  renderIcon(props, 16,
    <path d="M17.65 6.35A7.958 7.958 0 0 0 12 4c-4.42 0-7.99 3.58-7.99 8s3.57 8 7.99 8c3.73 0 6.84-2.55 7.73-6h-2.08A5.99 5.99 0 0 1 12 18c-3.31 0-6-2.69-6-6s2.69-6 6-6c1.66 0 3.14.69 4.22 1.78L13 11h7V4l-2.35 2.35z" />
  );

/**
 * 搜索放大镜
 */
export const SearchIcon: React.FC<IconProps> = (props) =>
  renderIcon(props, 16,
    <path d="M15.5 14h-.79l-.28-.27A6.471 6.471 0 0 0 16 9.5 6.5 6.5 0 1 0 9.5 16c1.61 0 3.09-.59 4.23-1.57l.27.28v.79l5 4.99L20.49 19l-4.99-5zm-6 0C7.01 14 5 11.99 5 9.5S7.01 5 9.5 5 14 7.01 14 9.5 11.99 14 9.5 14z" />
  );

/**
 * 标签徽标
 */
export const LocalOfferIcon: React.FC<IconProps> = (props) =>
  renderIcon(props, 16,
    <>
      <path d="m21.41 11.58-9-9C12.05 2.22 11.55 2 11 2H4c-1.1 0-2 .9-2 2v7c0 .55.22 1.05.59 1.42l9 9c.36.36.86.58 1.41.58.55 0 1.05-.22 1.41-.59l7-7c.37-.36.59-.86.59-1.41 0-.55-.23-1.06-.59-1.42zM13 20.01 4 11V4h7v-.01l9 9-7 7.02z" />
      <circle cx="6.5" cy="6.5" r="1.5" />
    </>
  );

/**
 * 升序与降序箭头
 */
export const ArrowDownwardIcon: React.FC<IconProps> = (props) =>
  renderIcon(props, 14,
    <path d="m20 12-1.41-1.41L13 16.17V4h-2v12.17l-5.58-5.59L4 12l8 8 8-8z" />
  );

export const ArrowUpwardIcon: React.FC<IconProps> = (props) =>
  renderIcon(props, 14,
    <path d="m4 12 1.41 1.41L11 7.83V20h2V7.83l5.58 5.59L20 12l-8-8-8 8z" />
  );

/**
 * 下拉箭头
 */
export const ChevronDownIcon: React.FC<IconProps> = (props) =>
  renderIcon(props, 14,
    <path d="M7.41 8.59L12 13.17l4.59-4.58L18 10l-6 6-6-6 1.41-1.41z" />
  );
