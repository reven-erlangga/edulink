import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const id = String(form.get('notificationId') || '');
  const back = String(form.get('back') || '/notifications');
  await gql(`mutation($id: ID!) { markNotificationRead(notificationId: $id) }`, { id }, accessToken);
  return redirect(back, 303);
};
