import type { APIRoute } from 'astro';
import { hydraEnabled, startHydraLogin, type Surface } from '@/lib/hydra';

export const GET: APIRoute = async (ctx) => {
  if (!hydraEnabled) return ctx.redirect('/auth/login', 302);
  const raw = ctx.url.searchParams.get('surface') ?? 'client';
  const surface: Surface = raw === 'teacher' || raw === 'education' ? raw : 'client';
  return startHydraLogin(ctx, surface);
};
