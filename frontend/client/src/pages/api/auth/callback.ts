import type { APIRoute } from 'astro';
import { handleHydraCallback, hydraEnabled } from '@/lib/hydra';

export const GET: APIRoute = async (ctx) =>
  hydraEnabled ? handleHydraCallback(ctx, 'client') : ctx.redirect('/auth/login', 302);
