import React from 'react';
import { Compass, Flame, Globe, Shield } from 'lucide-react';

interface BrowserBrandIconProps {
  browserId?: string | null;
  engine?: string | null;
  size?: number;
  withBadge?: boolean;
}

interface BrandVisual {
  accent: string;
  label: string;
  glyph: 'chrome' | 'edge' | 'brave' | 'firefox' | 'chromium' | 'globe';
}

function resolveBrandVisual(browserId?: string | null, engine?: string | null): BrandVisual {
  const id = (browserId ?? '').toLowerCase();
  if (id.includes('chrome')) {
    return { accent: '#1A73E8', label: 'C', glyph: 'chrome' };
  }
  if (id.includes('edge')) {
    return { accent: '#0078D4', label: 'E', glyph: 'edge' };
  }
  if (id.includes('brave')) {
    return { accent: '#FB542B', label: 'B', glyph: 'brave' };
  }
  if (id.includes('firefox') || id.includes('zen') || id.includes('librewolf') || engine === 'gecko') {
    return { accent: '#FF7139', label: 'F', glyph: 'firefox' };
  }
  if (id.includes('vivaldi') || id.includes('opera')) {
    return { accent: '#EF3939', label: 'V', glyph: 'chromium' };
  }
  if (id.includes('chromium') || engine === 'chromium') {
    return { accent: '#4285F4', label: 'C', glyph: 'chromium' };
  }
  return { accent: 'var(--md-sys-color-primary)', label: '', glyph: 'globe' };
}

function BrowserGlyph({ glyph, size, color }: { glyph: BrandVisual['glyph']; size: number; color: string }) {
  switch (glyph) {
    case 'chrome':
    case 'chromium':
      return (
        <svg width={size} height={size} viewBox="0 0 24 24" fill="none" aria-hidden="true">
          <circle cx="12" cy="12" r="9.2" stroke={color} strokeWidth="2" />
          <circle cx="12" cy="12" r="3.4" fill={color} />
          <path d="M12 8.6H20.8M9 13.7L4.6 6.2M14.9 13.7L10.6 21.2" stroke={color} strokeWidth="1.8" strokeLinecap="round" />
        </svg>
      );
    case 'edge':
      return <Compass size={size} style={{ color }} />;
    case 'brave':
      return <Shield size={size} style={{ color }} />;
    case 'firefox':
      return <Flame size={size} style={{ color }} />;
    default:
      return <Globe size={size} style={{ color }} />;
  }
}

/** 轻量矢量浏览器标识，自动贴合 Studio 语义配色。 */
export const BrowserBrandIcon: React.FC<BrowserBrandIconProps> = ({
  browserId,
  engine,
  size = 14,
  withBadge = false,
}) => {
  const visual = resolveBrandVisual(browserId, engine);
  if (!withBadge) {
    return <BrowserGlyph glyph={visual.glyph} size={size} color={visual.accent} />;
  }
  return (
    <span
      className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border"
      style={{
        backgroundColor: `color-mix(in srgb, ${visual.accent} 12%, transparent)`,
        borderColor: `color-mix(in srgb, ${visual.accent} 24%, transparent)`,
      }}
    >
      <BrowserGlyph glyph={visual.glyph} size={size} color={visual.accent} />
    </span>
  );
};
