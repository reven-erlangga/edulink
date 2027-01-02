/**
 * One-time handoff codes (server-only) — lihat docs/auth-bff-spa-unification.md.
 *
 * Setelah login sukses di BFF (credentials atau callback Hydra), BFF
 * menerbitkan code sekali pakai berumur 60 detik dan mengarahkan browser ke
 * origin SPA dengan code di URL fragment (`#handoff=...`). SPA menukarnya
 * di POST /api/auth/handoff untuk mendapatkan access token yang hanya
 * disimpan di memori. Refresh/ID token tidak pernah meninggalkan BFF
 * (cookie httpOnly), code disimpan sebagai hash dan hangus pada upaya
 * penukaran pertama — termasuk saat surface tidak cocok.
 *
 * Penyimpanan in-memory per proses: cukup untuk deployment satu instance;
 * multi-instance memerlukan store bersama (mis. Redis) — lihat dokumen.
 */
import { createHash, randomBytes } from 'node:crypto';
import type { Surface } from './hydra';

export const HANDOFF_TTL_MS = 60_000;

interface HandoffRecord {
  accessToken: string;
  expiresIn: number;
  surface: Surface;
  expiresAt: number;
}

const store = new Map<string, HandoffRecord>();

function hashCode(code: string): string {
  return createHash('sha256').update(code).digest('hex');
}

function sweep(now: number): void {
  for (const [key, record] of store) {
    if (record.expiresAt <= now) store.delete(key);
  }
}

/** Terbitkan code baru untuk access token yang baru saja didapat BFF. */
export function issueHandoff(surface: Surface, accessToken: string, expiresIn: number): string {
  const now = Date.now();
  sweep(now);
  const code = randomBytes(32).toString('base64url');
  store.set(hashCode(code), {
    accessToken,
    expiresIn,
    surface,
    expiresAt: now + HANDOFF_TTL_MS,
  });
  return code;
}

export interface HandoffExchange {
  accessToken: string;
  expiresIn: number;
}

/**
 * Tukar code (sekali pakai). Kegagalan apa pun — tidak dikenal, kedaluwarsa,
 * atau surface tidak cocok — menghanguskan code dan mengembalikan null.
 */
export function exchangeHandoff(code: string, surface: Surface): HandoffExchange | null {
  const trimmed = String(code ?? '').trim();
  if (!trimmed) return null;
  const key = hashCode(trimmed);
  const record = store.get(key);
  if (!record) return null;
  store.delete(key);
  if (record.expiresAt <= Date.now()) return null;
  if (record.surface !== surface) return null;
  return { accessToken: record.accessToken, expiresIn: record.expiresIn };
}
