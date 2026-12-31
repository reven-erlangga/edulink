/**
 * Pemuatan konteks akademik reusable untuk app guru.
 * Backend (`academicContext`) tetap sumber resolusi default/validasi; modul ini
 * menyimpan pilihan yang sudah di-resolve lalu menyediakan opsi filter
 * (sekolah → tahun ajaran → semester) untuk seluruh halaman.
 */
import {
  clearAcademicSelection,
  getAcademicSelection,
  saveAcademicSelection,
  selectionFromContext,
  type AcademicContext,
  type AcademicContextSelection,
} from '@edulink/mobile-core';
import {
  getAcademicContext,
  getAcademicYears,
  getSchools,
  getSemesters,
  setAcademicClock,
  setAcademicToday,
  type AcademicYear,
  type School,
  type Semester,
} from './data';

export interface AcademicContextBundle {
  context: AcademicContext;
  schools: School[];
  years: AcademicYear[];
  semesters: Semester[];
}

function mergeSelection(patch?: AcademicContextSelection): AcademicContextSelection {
  const current = getAcademicSelection();
  if (!patch) return current;
  const next: AcademicContextSelection = { ...current, ...patch };
  // Turunan yang tidak lagi relevan dihapus agar server me-resolve default baru.
  if (patch.schoolId && patch.schoolId !== current.schoolId) {
    delete next.academicYearId;
    delete next.semesterId;
  }
  if (patch.academicYearId && patch.academicYearId !== current.academicYearId) {
    delete next.semesterId;
  }
  return next;
}

export async function loadAcademicContextBundle(
  patch?: AcademicContextSelection,
): Promise<AcademicContextBundle> {
  let selection = mergeSelection(patch);
  let context: AcademicContext;
  try {
    context = await getAcademicContext(selection);
  } catch (err) {
    // Pilihan tersimpan bisa basi (mis. tahun/semester dihapus). Hanya saat
    // memuat awal tanpa patch eksplisit: bersihkan lalu pakai default server.
    if (patch && Object.keys(patch).length > 0) throw err;
    clearAcademicSelection();
    selection = {};
    context = await getAcademicContext(selection);
  }

  saveAcademicSelection(selectionFromContext(context));
  setAcademicClock(Number.isFinite(context.nowMinutes) ? context.nowMinutes : null);
  setAcademicToday(context.today || null);

  const [schools, years] = await Promise.all([
    getSchools().catch(() => [] as School[]),
    getAcademicYears(context.schoolId).catch(() => [] as AcademicYear[]),
  ]);
  const semesters = context.academicYearId
    ? await getSemesters(context.academicYearId).catch(() => [] as Semester[])
    : [];

  // Pastikan opsi aktif selalu ada di daftar select walau data master terlambat sinkron.
  if (context.schoolId && !schools.some((s) => s.id === context.schoolId)) {
    schools.unshift({ id: context.schoolId, name: context.schoolName, code: '' });
  }
  if (context.academicYearId && !years.some((y) => y.id === context.academicYearId)) {
    years.unshift({
      id: context.academicYearId,
      name: context.academicYearName ?? '',
      isActive: context.academicYearIsActive,
      startDate: context.academicYearStart,
      endDate: context.academicYearEnd,
    });
  }
  if (context.semesterId && !semesters.some((s) => s.id === context.semesterId)) {
    semesters.unshift({
      id: context.semesterId,
      name: context.semesterName ?? '',
      isActive: context.semesterIsActive,
      startDate: context.semesterStart,
      endDate: context.semesterEnd,
    });
  }

  return { context, schools, years, semesters };
}
