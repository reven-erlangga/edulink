/**
 * Pattern latar dekoratif kartu ringkasan (StatCard/SummaryTiles).
 * Warna pattern & tint mengikuti aksen kartu (selaras background chip ikon)
 * dan memakai token CSS var + color-mix sehingga otomatis mengikuti
 * light/dark theme tanpa kelas dark: terpisah.
 */
export type StatCardPattern = 'none' | 'dots' | 'grid' | 'diagonal' | 'rings';

export const ACCENT_CSS_VAR: Record<string, string> = {
  brand: 'var(--color-brand-500)',
  success: 'var(--color-success-500)',
  warning: 'var(--color-warning-500)',
  danger: 'var(--color-danger-500)',
  info: 'var(--color-info-500)',
  neutral: 'var(--color-neutral-400)',
  accent: 'var(--color-info-500)',
  violet: 'var(--color-violet-500)',
};

function mix(varExpr: string, pct: number): string {
  return `color-mix(in srgb, ${varExpr} ${pct}%, transparent)`;
}

/** CSS background-image pattern untuk aksen tertentu; 'none' → undefined. */
export function patternBackground(tone: string, pattern: StatCardPattern): string | undefined {
  const c = mix(ACCENT_CSS_VAR[tone] ?? ACCENT_CSS_VAR.brand!, 16);
  switch (pattern) {
    case 'dots':
      return `radial-gradient(circle, ${c} 1px, transparent 1.6px)`;
    case 'grid':
      return `linear-gradient(${c} 1px, transparent 1px), linear-gradient(90deg, ${c} 1px, transparent 1px)`;
    case 'diagonal':
      return `repeating-linear-gradient(45deg, ${c} 0 1px, transparent 1px 10px)`;
    case 'rings':
      return `repeating-radial-gradient(circle at 85% -10%, ${c} 0 1.5px, transparent 1.5px 16px)`;
    default:
      return undefined;
  }
}

/** Ukuran ubin pattern (pasangan dengan patternBackground). */
export function patternSize(pattern: StatCardPattern): string | undefined {
  switch (pattern) {
    case 'dots':
      return '14px 14px';
    case 'grid':
      return '16px 16px';
    case 'diagonal':
    case 'rings':
      return undefined;
    default:
      return undefined;
  }
}

/** Tint permukaan kartu mengikuti aksen ikon (halus, readable di light & dark). */
export function accentTint(tone: string): string {
  return mix(ACCENT_CSS_VAR[tone] ?? ACCENT_CSS_VAR.brand!, 6);
}
