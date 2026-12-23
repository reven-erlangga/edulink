import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

/** Terbitkan pengumuman (hierarki audiens ditegakkan backend). */
export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const title = String(form.get('title') || '').trim();
  const body = String(form.get('body') || '').trim();
  const audience = String(form.get('audience') || 'all');
  const schoolId = String(form.get('schoolId') || '');
  const classId = String(form.get('classId') || '');
  const isPinned = form.get('isPinned') === 'true';
  if (!title || !body) return redirect('/announcements?error=DATA_REQUIRED', 303);
  const res = await gql(
    `mutation($t:String!,$b:String!,$a:String!,$s:ID,$c:ID,$p:Boolean!){
       createAnnouncement(title:$t,body:$b,audience:$a,schoolId:$s,classId:$c,isPinned:$p){ id }
     }`,
    { t: title, b: body, a: audience, s: schoolId || null, c: classId || null, p: isPinned },
    accessToken,
  );
  const code = (res.errors?.[0]?.extensions as { code?: string } | undefined)?.code;
  if (code || !res.data) return redirect(`/announcements?error=${encodeURIComponent(code ?? 'FAILED')}`, 303);
  return redirect('/announcements?created=1', 303);
};
