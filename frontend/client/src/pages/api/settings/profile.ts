import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const fullName = String(form.get('fullName') || '');
  const phone = String(form.get('phone') || '');
  const photoUrl = String(form.get('photoUrl') || '');
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const res = await gql(
    `mutation($fn:String,$p:String,$ph:String) { updateMyProfile(fullName:$fn, phone:$p, photoUrl:$ph) { userId } }`,
    { fn: fullName, p: phone, ph: photoUrl },
    accessToken,
  );
  if (res.errors?.length) {
    const c = res.errors[0]?.extensions?.code ?? 'FAILED';
    return redirect(`/settings/profile?error=${encodeURIComponent(c)}`, 303);
  }
  return redirect('/settings/profile?ok=1', 303);
};
