import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const GET: APIRoute = async ({ url, cookies }) => {
  const q = url.searchParams.get('q') ?? '';
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) {
    return new Response(JSON.stringify({ hits: [] }), { status: 401 });
  }
  const QUERY = `query($q: String!) { globalSearch(q: $q) { entity id title subtitle } }`;
  const res = await gql<{ globalSearch?: any[] }>(QUERY, { q }, accessToken);
  return new Response(JSON.stringify({ hits: res.data?.globalSearch ?? [] }), {
    status: 200,
    headers: { 'Content-Type': 'application/json' },
  });
};
