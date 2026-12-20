/** Helper format bersama (satu sumber; halaman tidak menulis ulang Intl/initial). */
const LOCALE = 'id-ID';

export function initialsOf(name: string | null | undefined): string {
  return String(name ?? '')
    .trim()
    .split(/\s+/)
    .filter((w) => /^[A-Za-z]/.test(w))
    .slice(0, 2)
    .map((w) => w[0]?.toUpperCase() ?? '')
    .join('');
}

function parse(iso: string | null | undefined): Date | null {
  if (!iso) return null;
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? null : d;
}

/** "20 Des 2026" */
export function fmtDateOnly(iso: string | null | undefined, fallback = '—'): string {
  const d = parse(iso);
  if (!d) return iso ? String(iso) : fallback;
  return new Intl.DateTimeFormat(LOCALE, { day: 'numeric', month: 'short', year: 'numeric' }).format(d);
}

/** "20 Des 2026, 14.05" */
export function fmtDateTime(iso: string | null | undefined, fallback = '—'): string {
  const d = parse(iso);
  if (!d) return iso ? String(iso) : fallback;
  return new Intl.DateTimeFormat(LOCALE, {
    day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit',
  }).format(d);
}

/** "20 Des, 14.05" */
export function fmtShortDateTime(iso: string | null | undefined, fallback = '—'): string {
  const d = parse(iso);
  if (!d) return iso ? String(iso) : fallback;
  return new Intl.DateTimeFormat(LOCALE, {
    day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit',
  }).format(d);
}

/** Ukuran file ramah pengguna: "820 B", "48 KB", "2.4 MB". */
export function fmtFileSize(bytes: number | null | undefined): string {
  const n = Number(bytes ?? 0);
  if (!Number.isFinite(n) || n <= 0) return '0 KB';
  if (n < 1024) return `${Math.round(n)} B`;
  const kb = n / 1024;
  if (kb < 1024) return `${kb < 10 ? kb.toFixed(1) : Math.round(kb)} KB`;
  return `${(kb / 1024).toFixed(1)} MB`;
}
