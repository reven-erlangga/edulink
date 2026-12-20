/**
 * Server-only GraphQL client untuk backend EduLink (plans/03 §3.8).
 * ⚠️ Jangan di-import oleh Svelte yang akan hydrate ke browser (secret) —
 * file ini dibaca ASTRO server-side saja.
 */

// Astro dev hanya mengisi import.meta.env dari .env (process.env kosong untuk var .env)
const BACKEND_URL =
  process.env.EDULINK_BACKEND_URL ??
  (import.meta.env as Record<string, string | undefined>).EDULINK_BACKEND_URL ??
  'http://localhost:8100/graphql';

export { AT_COOKIE, RT_COOKIE, SD_COOKIE } from '@/lib/session-cookies';

/** Origin backend (tanpa path /graphql) untuk endpoint upload/streaming. */
export const BACKEND_ORIGIN = BACKEND_URL.replace(/\/graphql\/?$/, '');

/** GraphQL POST — Authorization dari cookie access token (bila ada). */
export async function gql<T = any, V = Record<string, unknown>>(
  query: string,
  variables?: V,
  accessToken?: string | null,
): Promise<{ data?: T; errors?: Array<{ message: string; extensions?: { code?: string } }> }> {
  const res = await fetch(BACKEND_URL, {
    method: 'POST',
    headers: {
      'content-type': 'application/json',
      ...(accessToken ? { authorization: `Bearer ${accessToken}` } : {}),
    },
    body: JSON.stringify({ query, variables: variables as any }),
  });
  if (!res.ok) {
    return { errors: [{ message: `backend ${res.status}` }] };
  }
  return (await res.json()) as { data?: T; errors?: any[] };
}
