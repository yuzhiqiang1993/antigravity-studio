import React, { useMemo } from 'react';

interface WallpaperSurfaceProps {
  src: string;
  opacity?: number;
  rendering?: 'auto' | 'pixelated';
  objectFit?: 'cover' | 'fill';
  className?: string;
}

const SVG_BASE64_PREFIX = 'data:image/svg+xml;base64,';

function decodeBase64UTF8(b64: string): string | null {
  try {
    const bin = atob(b64);
    const bytes = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) {
      bytes[i] = bin.charCodeAt(i);
    }
    return new TextDecoder('utf-8').decode(bytes);
  } catch {
    return null;
  }
}

function buildSandboxedSvgDoc(
  svgRaw: string,
  objectFit: 'cover' | 'fill',
  rendering: 'auto' | 'pixelated',
): string {
  const preserve = objectFit === 'fill' ? 'none' : 'xMidYMid slice';
  const normalizedSvg = svgRaw.replace(/<svg\b([^>]*)>/i, (_match, attrs: string) => {
    const withoutPreserve = attrs.replace(/\s+preserveAspectRatio\s*=\s*(?:"[^"]*"|'[^']*')/i, '');
    return `<svg${withoutPreserve} preserveAspectRatio="${preserve}">`;
  });
  const imgRender = rendering === 'pixelated' ? 'pixelated' : 'auto';
  return `<!doctype html><html><head><meta charset="utf-8"><style>html,body{margin:0;padding:0;width:100%;height:100%;overflow:hidden;background:transparent;}svg{display:block;width:100%;height:100%;image-rendering:${imgRender};}</style></head><body>${normalizedSvg}</body></html>`;
}

/**
 * 安全壁纸渲染层：
 * - 位图（WebP/PNG/JPG）使用原生 <img>
 * - 动态 SVG 使用空 sandbox="" iframe 隔离渲染（零脚本/零同源权限），彻底解决 macOS WKWebView 下
 *   <img src="data:image/svg+xml"> 将 CSS @keyframes 冻结为静态图的问题。
 */
export const WallpaperSurface: React.FC<WallpaperSurfaceProps> = ({
  src,
  opacity = 1,
  rendering = 'auto',
  objectFit = 'cover',
  className = 'h-full w-full',
}) => {
  const svgSrcDoc = useMemo(() => {
    if (!src.startsWith(SVG_BASE64_PREFIX)) return null;
    const decoded = decodeBase64UTF8(src.slice(SVG_BASE64_PREFIX.length));
    if (!decoded) return null;
    return buildSandboxedSvgDoc(decoded, objectFit, rendering);
  }, [objectFit, rendering, src]);

  if (svgSrcDoc) {
    return (
      <iframe
        title=""
        aria-hidden="true"
        tabIndex={-1}
        sandbox=""
        srcDoc={svgSrcDoc}
        className={`pointer-events-none block border-0 bg-transparent ${className}`}
        style={{ opacity }}
      />
    );
  }

  return (
    <img
      src={src}
      alt=""
      draggable={false}
      className={className}
      style={{
        opacity,
        objectFit,
        objectPosition: 'center',
        imageRendering: rendering === 'pixelated' ? 'pixelated' : 'auto',
      }}
    />
  );
};
