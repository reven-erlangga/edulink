import type { APIRoute } from 'astro';
import { handleHydraCallback, hydraEnabled, type Surface } from '@/lib/hydra';

/**
 * Callback Hydra bersama semua surface (redirect URI terdaftar di Hydra
 * untuk client/teacher/education semuanya ke path ini di origin BFF).
 * Surface ditentukan dari cookie state per-surface yang cocok dengan
 * parameter state — bukan dari input bebas. Default: client.
 */
const SURFACES: Surface[] = ['teacher', 'education', 'client'];

export const GET: APIRoute = async (ctx) => {
  if (!hydraEnabled) return ctx.redirect('/auth/login', 302);
  const state = ctx.url.searchParams.get('state');
  const surface =
    SURFACES.find((s) => state && ctx.cookies.get(`edulink_oauth_state_${s}`)?.value === state) ?? 'client';
  return handleHydraCallback(ctx, surface);
};
