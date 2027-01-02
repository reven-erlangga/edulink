import type { APIRoute } from 'astro';
import { fetchPasswordPolicy } from '@/lib/auth-service';
import { jsonResponse, publicAuthCors } from '@/lib/cors';

export const OPTIONS: APIRoute = async ({ request }) => {
  return new Response(null, { status: 204, headers: publicAuthCors(request) });
};

export const GET: APIRoute = async ({ request }) => {
  const policy = await fetchPasswordPolicy();
  if (!policy) return jsonResponse(request, { reason: 'SERVICE_UNAVAILABLE' }, 503);
  return jsonResponse(request, policy);
};
