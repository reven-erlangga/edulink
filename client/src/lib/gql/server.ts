/**
 * Server-only GraphQL client untuk backend EduLink (plans/03 §3.8).
 * ⚠️ Jangan di-import oleh Svelte yang akan hydrate ke browser (secret) —
 * file ini dibaca ASTRO server-side saja.
 */

const BACKEND_URL =
  process.env.EDULINK_BACKEND_URL ?? 'http://localhost:8100/graphql';

export const AT_COOKIE = 'edulink_at';
export const RT_COOKIE = 'edulink_rt';
export const SD_COOKIE = 'edulink_sd';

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
