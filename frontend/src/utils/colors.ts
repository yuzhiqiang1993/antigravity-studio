export function getQuotaColor(fraction: number): {
  bar: string;
  bg: string;
  text: string;
} {
  const percentage = Math.round(fraction * 100);
  if (percentage >= 70) {
    // 沉稳暗森林绿 (Healthy)
    return {
      bar: '#10b981',
      bg: 'rgba(16, 185, 129, 0.15)',
      text: '#34d399',
    };
  }
  if (percentage >= 30) {
    // 沉稳暗琥珀色 (Warning)
    return {
      bar: '#f59e0b',
      bg: 'rgba(245, 158, 11, 0.15)',
      text: '#fbbf24',
    };
  }
  // 沉稳暗酒红 (Critical)
  return {
    bar: '#ef4444',
    bg: 'rgba(239, 68, 68, 0.15)',
    text: '#f87171',
  };
}

export function getModelBrandColor(modelId?: string | null): {
  color: string;
  badgeBg: string;
  badgeBorder: string;
  badgeText: string;
} {
  const m = (modelId || '').toLowerCase();
  if (m.includes('gemini')) {
    return {
      color: '#38bdf8',
      badgeBg: 'rgba(56, 189, 248, 0.12)',
      badgeBorder: 'rgba(56, 189, 248, 0.3)',
      badgeText: '#38bdf8',
    };
  }
  if (m.includes('claude')) {
    return {
      color: '#f59e0b',
      badgeBg: 'rgba(245, 158, 11, 0.12)',
      badgeBorder: 'rgba(245, 158, 11, 0.3)',
      badgeText: '#fbbf24',
    };
  }
  if (m.includes('gpt') || m.includes('o3') || m.includes('o1')) {
    return {
      color: '#10b981',
      badgeBg: 'rgba(16, 185, 129, 0.12)',
      badgeBorder: 'rgba(16, 185, 129, 0.3)',
      badgeText: '#34d399',
    };
  }
  if (m.includes('deepseek')) {
    return {
      color: '#818cf8',
      badgeBg: 'rgba(129, 140, 248, 0.12)',
      badgeBorder: 'rgba(129, 140, 248, 0.3)',
      badgeText: '#818cf8',
    };
  }
  return {
    color: '#c084fc',
    badgeBg: 'rgba(192, 132, 252, 0.12)',
    badgeBorder: 'rgba(192, 132, 252, 0.3)',
    badgeText: '#c084fc',
  };
}

export function getHostColor(hostType: string): string {
  switch (hostType.toLowerCase()) {
    case 'ide':
      return '#38bdf8'; // Sky blue
    case 'cursor':
      return '#a855f7'; // Purple
    case 'vscode':
      return '#0284c7'; // Deep blue
    case 'cli':
      return '#10b981'; // Green
    case 'app':
      return '#ec4899'; // Pink
    default:
      return '#94a3b8';
  }
}
