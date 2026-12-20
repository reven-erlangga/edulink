import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const slotId = String(form.get('slotId') || '').trim();
  const accessToken = cookies.get(AT_COOKIE)?.value;

  if (!slotId) return redirect('/schedule?error=MissingId', 303);

  const res = await gql(
    'mutation($id: ID!) { deleteTimetableSlot(slotId: $id) }',
    { id: slotId },
    accessToken ?? undefined,
  );

  if (res.errors?.length) {
    const code = res.errors[0]?.extensions?.code ?? 'DELETE_FAILED';
    return redirect(`/schedule?error=${encodeURIComponent(code)}`, 303);
  }
  return redirect('/schedule?deleted=1', 303);
};
