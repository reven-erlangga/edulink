/**
 * Single-flight + grace window for session refresh (BFF middleware).
 *
 * Race being fixed: a page load fires many parallel requests carrying the
 * same (soon-to-rotate) refresh-token cookie. Without dedup every request
 * rotates independently — the first rotation invalidates the token the
 * others present, and the upstream reuse detector (Hydra token family /
 * legacy session store) then revokes the whole session family.
 *
 * Semantics, per (mode, sha256(refreshToken)) — the raw token is never used
 * as a map key or logged:
 * - Concurrent calls share ONE upstream invocation (single-flight).
 * - A call arriving within the grace window after a successful rotation
 *   with the same old token returns the cached new pair, no upstream call.
 * - After the grace window the entry is gone: the upstream is called again
 *   and a genuinely reused token is rejected/detected there as before.
 * - Failures are never grace-cached, and a response that does not rotate
 *   the token (new rt === old rt) is not cached either — the next call must
 *   be free to rotate for real.
 */
import { createHash } from 'node:crypto';

export interface RefreshPair {
  at: string;
  rt: string;
  expiresIn?: number;
}

export type RefreshRunner = () => Promise<RefreshPair | null>;
export type RefreshMode = 'legacy' | 'hydra';

export interface RefreshFlightOptions {
  /** Grace window in ms after a rotation during which the old token still resolves to the new pair. 0 disables grace (single-flight still applies). */
  graceMs?: number;
  now?: () => number;
  /** Bound on retained grace entries; expired entries are pruned first. */
  maxEntries?: number;
}

export const DEFAULT_REFRESH_GRACE_MS = 10_000;
const DEFAULT_MAX_ENTRIES = 1024;

export function refreshFlightKey(mode: RefreshMode, refreshToken: string): string {
  return `${mode}:${createHash('sha256').update(refreshToken).digest('hex')}`;
}

interface GraceEntry {
  pair: RefreshPair;
  expiresAt: number;
}

export interface RefreshFlight {
  run(mode: RefreshMode, refreshToken: string, runner: RefreshRunner): Promise<RefreshPair | null>;
  /** Live grace entries (test/diagnostic introspection). */
  graceSize(): number;
  clear(): void;
}

export function createRefreshFlight(options: RefreshFlightOptions = {}): RefreshFlight {
  const graceMs = options.graceMs ?? DEFAULT_REFRESH_GRACE_MS;
  const now = options.now ?? (() => Date.now());
  const maxEntries = options.maxEntries ?? DEFAULT_MAX_ENTRIES;
  const inFlight = new Map<string, Promise<RefreshPair | null>>();
  const grace = new Map<string, GraceEntry>();

  function prune(): void {
    const t = now();
    for (const [key, entry] of grace) {
      if (entry.expiresAt <= t) grace.delete(key);
    }
    while (grace.size > maxEntries) {
      const oldest = grace.keys().next().value as string | undefined;
      if (oldest === undefined) break;
      grace.delete(oldest);
    }
  }

  return {
    graceSize: () => grace.size,
    clear: () => {
      inFlight.clear();
      grace.clear();
    },
    run(mode, refreshToken, runner) {
      const key = refreshFlightKey(mode, refreshToken);
      prune();

      const cached = grace.get(key);
      if (cached) return Promise.resolve(cached.pair);

      const existing = inFlight.get(key);
      if (existing) return existing;

      let promise!: Promise<RefreshPair | null>;
      promise = (async (): Promise<RefreshPair | null> => {
        try {
          const pair = await runner();
          if (pair && graceMs > 0 && pair.rt !== refreshToken) {
            prune();
            grace.set(key, { pair, expiresAt: now() + graceMs });
          }
          return pair;
        } finally {
          if (inFlight.get(key) === promise) inFlight.delete(key);
        }
      })();
      inFlight.set(key, promise);
      return promise;
    },
  };
}

function envGraceMs(): number {
  const raw =
    process.env.REFRESH_GRACE_MS ??
    (import.meta as { env?: Record<string, string | undefined> }).env?.REFRESH_GRACE_MS;
  if (raw === undefined) return DEFAULT_REFRESH_GRACE_MS;
  const parsed = Number(raw);
  return Number.isFinite(parsed) && parsed >= 0 ? parsed : DEFAULT_REFRESH_GRACE_MS;
}

/** Process-wide flight shared by all middleware requests. Tune with REFRESH_GRACE_MS. */
export const sharedRefreshFlight: RefreshFlight = createRefreshFlight({ graceMs: envGraceMs() });
