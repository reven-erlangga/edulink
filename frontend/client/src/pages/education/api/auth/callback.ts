import type { APIRoute } from 'astro';
import { handleHydraCallback, hydraEnabled } from '@/lib/hydra';

/** Callback Hydra surface belajar (BFF): set cookie sesi, redirect handoff ke app belajar. */
export const GET: APIRoute = async (ctx) =>
  hydraEnabled ? handleHydraCallback(ctx, 'education') : ctx.redirect('/auth/login', 302);
