import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies }) => {
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) {
    return new Response(JSON.stringify({ error: 'UNAUTHENTICATED' }), { status: 401 });
  }
  const body = await request.json();
  const MUTATION = `mutation($schoolId: ID!, $sessionId: ID!, $idempotencyKey: String!, $items: [OfflineAttendanceItemInput!]!) {
    syncAttendance(schoolId: $schoolId, sessionId: $sessionId, idempotencyKey: $idempotencyKey, items: $items) {
      idempotencyKey status syncedCount conflictCount conflictsJson
    }
  }`;
  const res = await gql(MUTATION, body, accessToken);
  if (res.errors?.length) {
    return new Response(JSON.stringify({ errors: res.errors }), { status: 400 });
  }
  return new Response(JSON.stringify(res.data), {
    status: 200,
    headers: { 'Content-Type': 'application/json' },
  });
};
