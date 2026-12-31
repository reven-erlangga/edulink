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

function parseNumericInput(value: string | number | null | undefined): Date | null {
  if (value === null || value === undefined || value === '') return null;
  if (typeof value === 'number') {
    if (!Number.isFinite(value)) return null;
    const d = new Date(value);
    return Number.isNaN(d.getTime()) ? null : d;
  }
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(value);
  if (m) {
    const d = new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
    return Number.isNaN(d.getTime()) ? null : d;
  }
  return parse(value);
}

/** "31/12/2026" — format tanggal numerik Indonesia (DD/MM/YYYY). */
export function fmtDateNumeric(value: string | number | null | undefined, fallback = '—'): string {
  const d = parseNumericInput(value);
  if (!d) return value === null || value === undefined || value === '' ? fallback : String(value);
  const dd = String(d.getDate()).padStart(2, '0');
  const mm = String(d.getMonth() + 1).padStart(2, '0');
  return `${dd}/${mm}/${d.getFullYear()}`;
}

/** "31/12/2026 22.05" — tanggal + jam numerik Indonesia. */
export function fmtDateTimeNumeric(value: string | number | null | undefined, fallback = '—'): string {
  const d = parseNumericInput(value);
  if (!d) return value === null || value === undefined || value === '' ? fallback : String(value);
  const dd = String(d.getDate()).padStart(2, '0');
  const mm = String(d.getMonth() + 1).padStart(2, '0');
  const hh = String(d.getHours()).padStart(2, '0');
  const min = String(d.getMinutes()).padStart(2, '0');
  return `${dd}/${mm}/${d.getFullYear()} ${hh}:${min}`;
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
