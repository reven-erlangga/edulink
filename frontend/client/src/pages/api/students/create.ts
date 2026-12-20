import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const nis = String(form.get('nis') || '').trim();
  const fullName = String(form.get('fullName') || '').trim();
  const gender = String(form.get('gender') || '').trim() || null;
  const schoolId = String(form.get('schoolId') || '').trim() || null;
  const classId = String(form.get('classId') || '').trim() || null;
  const academicYearId = String(form.get('academicYearId') || '').trim() || null;
  if (!nis || !fullName) return redirect('/students/new?error=NIS+and+name+required', 303);
  const res = await gql(
    `mutation($a: CreateStudentArgs!) { createStudent(args: $a) { id } }`,
    { a: { nis, fullName, gender, schoolId } },
    accessToken,
  );
  if (res.errors?.length) {
    return redirect(`/students/new?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'FAILED')}`, 303);
  }
  const id = (res.data as { createStudent?: { id: string } })?.createStudent?.id;
  // enroll langsung bila kelas + TA dipilih (US-13 penempatan)
  if (id && classId && academicYearId) {
    await gql(
      `mutation($s: ID!, $c: ID!, $a: ID!) { createEnrollment(studentId: $s, classId: $c, academicYearId: $a) }`,
      { s: id, c: classId, a: academicYearId },
      accessToken,
    );
  }
  return redirect(id ? `/students/${id}?created=1` : '/students', 303);
};
