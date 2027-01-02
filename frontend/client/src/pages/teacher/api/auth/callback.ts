import type { APIRoute } from 'astro';
import { handleHydraCallback, hydraEnabled } from '@/lib/hydra';

/** Callback Hydra surface guru (BFF): set cookie sesi, redirect handoff ke app guru. */
export const GET: APIRoute = async (ctx) =>
  hydraEnabled ? handleHydraCallback(ctx, 'teacher') : ctx.redirect('/auth/login', 302);
