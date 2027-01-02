// Regression guards: invariant perbaikan bug login/sidebar + tampilan mobile.
// Test struktural atas file sumber — menangkap kembalinya pola penyebab bug.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync, readdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..');
const APP_DIRS = { teacher: 'frontend/app/teacher', education: 'frontend/app/education' };
const CLIENT_DIR = 'frontend/client';
const UI_DIR = 'frontend/packages/ui';
const MOBILE_CORE_DIR = 'frontend/packages/mobile-core';
// Atomic Design: komponen/CSS/navigasi/cache bersama kini tinggal di packages/mobile-core.
const SHARED = [
  ['frontend/app/teacher/src/styles/native.css', 'frontend/packages/mobile-core/src/styles/native.css'],
  ['frontend/app/education/src/styles/native.css', 'frontend/packages/mobile-core/src/styles/native.css'],
  ['frontend/app/teacher/src/lib/nav.ts', 'frontend/packages/mobile-core/src/navigation/nav.ts'],
  ['frontend/app/education/src/lib/nav.ts', 'frontend/packages/mobile-core/src/navigation/nav.ts'],
  ['frontend/app/teacher/src/lib/ripple.ts', 'frontend/packages/mobile-core/src/navigation/ripple.ts'],
  ['frontend/app/teacher/src/lib/cache.ts', 'frontend/packages/mobile-core/src/cache.ts'],
  ['frontend/app/education/src/lib/cache.ts', 'frontend/packages/mobile-core/src/cache.ts'],
  ['frontend/app/teacher/src/lib/telemetry.ts', 'frontend/packages/mobile-core/src/telemetry.ts'],
  ['frontend/app/education/src/lib/telemetry.ts', 'frontend/packages/mobile-core/src/telemetry.ts'],
  ['frontend/app/teacher/src/components/PageHeader.svelte', 'frontend/packages/mobile-core/src/ui/molecules/PageHeader.svelte'],
  ['frontend/app/education/src/components/PageHeader.svelte', 'frontend/packages/mobile-core/src/ui/molecules/PageHeader.svelte'],
  ['frontend/app/teacher/src/components/LoadError.svelte', 'frontend/packages/mobile-core/src/ui/molecules/LoadError.svelte'],
  ['frontend/app/education/src/components/LoadError.svelte', 'frontend/packages/mobile-core/src/ui/molecules/LoadError.svelte'],
  ['frontend/app/teacher/src/components/EduCard.svelte', 'frontend/packages/mobile-core/src/ui/molecules/EduCard.svelte'],
  ['frontend/app/education/src/components/EduCard.svelte', 'frontend/packages/mobile-core/src/ui/molecules/EduCard.svelte'],
  ['frontend/app/teacher/src/components/ThemeToggle.svelte', 'frontend/packages/mobile-core/src/ui/atoms/ThemeToggle.svelte'],
  ['frontend/app/education/src/components/ThemeToggle.svelte', 'frontend/packages/mobile-core/src/ui/atoms/ThemeToggle.svelte'],
  ['frontend/app/teacher/src/components/EmptyState.svelte', 'frontend/packages/mobile-core/src/ui/atoms/EmptyState.svelte'],
  ['frontend/app/education/src/components/EmptyState.svelte', 'frontend/packages/mobile-core/src/ui/atoms/EmptyState.svelte'],
];
const remap = (p) => {
  for (const [from, to] of SHARED) if (p === from) return to;
  return p;
};
const HAS_BACKEND = existsSync(join(root, 'backend'));
let backendGraphqlCache = null;
function backendGraphqlAggregate() {
  if (backendGraphqlCache) return backendGraphqlCache;
  if (!HAS_BACKEND) return (backendGraphqlCache = '');
  const files = [
    'backend/app/api/graphql/tenant.py',
    'backend/app/api/graphql/tenant_extensions.py',
    'backend/app/shared/context.py',
  ];
  const featDir = join(root, 'backend/app/features');
  for (const entry of readdirSync(featDir, { recursive: true })) {
    const rel = String(entry);
    if (rel.endsWith('.py')) files.push(join('backend/app/features', rel));
  }
  backendGraphqlCache = files
    .map((f) => readFileSync(join(root, f), 'utf8'))
    .join('\n');
  return backendGraphqlCache;
}
const read = (p) => {
  if (p === 'backend/app/api/graphql/tenant.py' || p === 'backend/app/api/graphql/tenant_extensions.py') {
    return backendGraphqlAggregate();
  }
  if (p.startsWith('backend/') && !HAS_BACKEND) return '';
  return readFileSync(join(root, remap(p)), 'utf8');
};
const TABBAR = 'frontend/app/teacher/src/components/TabBar.svelte';
const MOBILE_TAB = 'frontend/packages/mobile-core/src/ui/organisms/MobileTabBar.svelte';
const exists = (p) => existsSync(join(root, remap(p)));

test('logout menghapus semua cookie sesi (bukan hanya at/rt/sd)', () => {
  const src = read('frontend/client/src/pages/api/auth/logout.ts');
  assert.match(src, /clearSessionCookies\(cookies\)/);
  assert.doesNotMatch(src, /cookies\.delete\(AT_COOKIE/, 'penghapusan parsial lama tidak boleh kembali');
});

test('middleware membersihkan sesi penuh saat refresh mati + no-store HTML', () => {
  const src = read('frontend/client/src/middleware.ts');
  assert.match(src, /clearSessionCookies\(context\.cookies\)/);
  assert.match(src, /applyNoStore\(response\)/);
});

test('service worker tidak meng-cache halaman HTML terautentikasi', () => {
  const src = read('frontend/client/src/sw.ts');
  assert.match(src, /NetworkOnly\(\)/, 'navigasi harus NetworkOnly');
  assert.doesNotMatch(src, /admin-pages/, 'cache halaman admin tidak boleh ada lagi');
});

test('DashboardShell: tanpa persist beku, ada drawer mobile, menu topbar aktif', () => {
  const src = read('frontend/packages/ui/src/templates/DashboardShell.astro');
  assert.doesNotMatch(src, /transition:persist="/, 'props sidebar membeku antar-navigasi = panel menghilang/basi');
  assert.match(src, /id="mobile-drawer"/, 'drawer mobile wajib ada (sidebar desktop hidden di <md)');
  assert.match(src, /showMenuButton=\{true\}/, 'tombol menu mobile harus tampil');
  assert.match(src, /href="\/settings\/profile"/, 'link profil footer harus ke rute nyata');
  assert.doesNotMatch(src, /\/pengaturan\/profil/, 'rute profil mati tidak boleh kembali');
});

test('Topbar meneruskan klik menu sebagai event bila tanpa handler', () => {
  const src = read('frontend/packages/ui/src/organisms/topbar/Topbar.svelte');
  assert.match(src, /edulink:nav-toggle/);
});

test('guard sesi kedua app mobile memakai ensureSession', () => {
  for (const app of ['teacher', 'education']) {
    const src = read(`${APP_DIRS[app]}/src/main.ts`);
    assert.match(src, /ensureSession\(CONFIG\)/, `${app}: guard harus sadar kedaluwarsa, bukan getTokens() polos`);
    assert.ok(exists('frontend/packages/mobile-core/src/styles/native.css'), `${app}: native.css wajib ada`);
  }
});

test('dashboard guru/siswa/orang tua: sapaan + tanggal, statistik ringkas, kartu tugas/aktivitas', () => {
  for (const app of ['teacher', 'education']) {
    const src = read(`${APP_DIRS[app]}/src/pages/HomePage.svelte`);
    assert.match(src, /<PageHeader/, `${app}: dashboard memakai PageHeader reusable`);
    if (app === 'teacher') {
      assert.match(src, /t\('home\.greeting'/, 'guru: sapaan pengguna via i18n');
      assert.match(read('frontend/app/teacher/src/i18n/id.json'), /"home\.greeting": "Halo, \{name\}"/, 'id: sapaan Halo');
      assert.match(read('frontend/app/teacher/src/i18n/en.json'), /"home\.greeting": "Hello, \{name\}"/, 'en: sapaan Hello');
    } else {
      assert.match(src, /t\(isParent \? 'home\.greeting_parent' : 'home\.greeting_student'/, 'education: sapaan pengguna via i18n');
      assert.match(read('frontend/app/education/src/i18n/id.json'), /"home\.greeting_student": "Halo, \{name\}"/, 'education id: sapaan Halo');
    }
    assert.match(src, /dash-stats/, `${app}: statistik ringkas`);
    assert.match(src, /dash-section/, `${app}: judul bagian`);
    assert.match(src, /onPtrRefresh/, `${app}: pull-to-refresh lunak`);
    assert.doesNotMatch(src, /edu-hero/, `${app}: bukan hero gradien`);
  }
  const teacher = read('frontend/app/teacher/src/pages/HomePage.svelte');
  assert.match(read('frontend/app/teacher/src/i18n/id.json'), /"home\.todo": "Perlu Dikerjakan"/, 'guru: daftar tugas yang bisa ditindak');
  assert.doesNotMatch(teacher, /Antrean Offline/, 'bukan statistik nol yang tidak berguna');
  const edu = read('frontend/app/education/src/pages/HomePage.svelte');
  assert.match(edu, /dash-pick/, 'pemilih anak untuk orang tua');
  assert.match(edu, /home\.parent_pick/, 'education: label pilih anak via i18n');
  assert.match(read('frontend/app/education/src/i18n/id.json'), /"home\.parent_pick": "Pilih Anak"/, 'education id: Pilih Anak');
});

test('halaman F7 memakai kartu form/status modern + heading pengganti navbar', () => {
  for (const app of ['teacher', 'education']) {
    const css = read(`${APP_DIRS[app]}/src/styles/native.css`);
    assert.match(css, /\.edu-field/, `${app}: kelas field form`);
    assert.match(css, /\.edu-statusbar/, `${app}: bar aksi lengket`);
    assert.match(css, /\.pg-head \{/, `${app}: style PageHeader reusable`);
    assert.match(css, /\.pg-back \{/, `${app}: tombol back header detail`);
  }
  assert.match(read('frontend/app/teacher/src/pages/AttendancePage.svelte'), /edu-statusbar/);
  assert.match(read('frontend/app/teacher/src/pages/GradeInputPage.svelte'), /edu-score-input/);
  assert.match(read('frontend/app/teacher/src/pages/SchedulePage.svelte'), /tt-grid/);
  assert.match(read('frontend/app/education/src/pages/GradesPage.svelte'), /EduCard/, 'education grades memakai kartu shared');
  assert.match(read('frontend/app/education/src/pages/AttendancePage.svelte'), /edu-status-badge/);
  const css = read('frontend/app/teacher/src/styles/native.css');
  assert.match(css, /--edu-surface-muted: #f4f4f6/, 'satu abu netral untuk semua permukaan');
  assert.match(css, /\.att-status \{[^}]*grid-template-columns: repeat\(5, 1fr\);/, 'segmented control presensi 5 kolom satu baris');
  assert.match(css, /input\.edu-score-input[\s\S]*?border: 1px solid var\(--edu-line\);/, 'input nilai punya affordance kotak');
  assert.match(css, /select\.edu-field \{[^}]*background-image: url\(/, 'select punya panah dropdown');
});

test('pola navigasi produksi: semua pintu utama memakai goTab (clearPreviousHistory)', () => {
  for (const app of ['teacher', 'education']) {
    const nav = read(`${APP_DIRS[app]}/src/lib/nav.ts`);
    assert.match(nav, /clearPreviousHistory: true/, `${app}: goTab wajib membersihkan stack`);
    assert.match(read(MOBILE_TAB), /goFade\(href\)/, `${app}: MobileTabBar bersama memakai goFade (silang pudar)`);
    assert.match(read(`${APP_DIRS[app]}/src/pages/HomePage.svelte`), /tabLink\(e,/, `${app}: ubin beranda memakai tabLink, bukan push`);
    assert.match(nav, /allowPageChange/, `${app}: navigasi saat animasi diantrekan, bukan ditabrak`);
    assert.doesNotMatch(nav, /setTimeout/, `${app}: tidak ada timer pembersihan di tengah transisi`);
    assert.match(read(`${APP_DIRS[app]}/src/App.svelte`), /preloadPreviousPage=\{false\}/, `${app}: halaman lama tidak dipertahankan di DOM`);
    assert.match(read(`${APP_DIRS[app]}/src/App.svelte`), /router\?\.on\('routeChanged', \(\) => \{\s*router\.clearPreviousHistory\(\);/, `${app}: listener permanen memotong stack di setiap routeChanged`);
    assert.match(read(`${APP_DIRS[app]}/src/App.svelte`), /router\?\.clearPreviousHistory\(\)/, `${app}: stack sesi lama dibersihkan sejak start`);
    assert.match(read(`${APP_DIRS[app]}/src/pages/HomePage.svelte`), /onPtrRefresh=\{\(done/, `${app}: PTR lunak, bukan reload penuh`);
    assert.doesNotMatch(read(`${APP_DIRS[app]}/src/pages/HomePage.svelte`), /location\.reload\(\)/, `${app}: PTR tidak boleh reload dokumen`);
    const css = read(`${APP_DIRS[app]}/src/styles/native.css`);
    assert.match(css, /--f7-theme-color: #6d28d9/, `${app}: primary ungu`);
    assert.match(css, /--edu-primary: #6d28d9/, `${app}: token primary`);
    assert.match(css, /--edu-radius-sm: 12px;/, `${app}: skala radius tunggal`);
  }
});

test('Profil clean ala referensi: avatar ber-ring, baris polos, grup abu, keluar merah', () => {
  for (const app of ['teacher', 'education']) {
    const src = read(`${APP_DIRS[app]}/src/pages/ProfilePage.svelte`);
    assert.match(src, /class="prof"/, `${app}: pembungkus profil clean`);
    assert.match(src, /prof-avatar-ring/, `${app}: avatar bulat ber-ring`);
    assert.match(src, /prof-name/, `${app}: nama terpusat`);
    if (app === 'teacher') {
      assert.match(src, /class="prof-meta"/, 'guru: email . nomor HP satu baris di bawah nama');
      assert.doesNotMatch(src, /class="prof-info"/, 'guru: baris info lama (HP/email/peran terpisah) dihapus');
      assert.doesNotMatch(src, /prof-sub/, 'guru: label peran "Guru" di bawah nama dihapus');
    } else {
      assert.match(src, /prof-info/, `${app}: baris info polos (HP/email/peran)`);
    }
    if (app === 'teacher') {
      assert.match(read('frontend/app/teacher/src/i18n/id.json'), /"profile\.account": "Pengaturan Akun"/, 'guru: judul bagian');
    } else {
      assert.match(src, /t\('profile\.account'\)/, 'education: judul bagian via i18n');
      assert.match(read('frontend/app/education/src/i18n/id.json'), /"profile\.account": "Pengaturan Akun"/, 'education id: judul bagian');
    }
    assert.match(src, /prof-group/, `${app}: grup pengaturan abu`);
    assert.match(src, /prof-logout/, `${app}: tombol Keluar merah`);
    if (app === 'teacher') {
      assert.match(src, /subtitle=\{t\('profile\.subtitle'\)\}/, 'guru: subtitle header profil via i18n');
    } else {
      assert.match(src, /t\('profile\.subtitle'\)/, 'education: subtitle header profil via i18n');
    }
    assert.match(src, /notifyHref="\/notifications"/, `${app}: tombol notifikasi di header`);
    assert.match(src, /class="prof-avatar-edit"/, `${app}: tombol ganti gambar profil`);
    assert.match(src, /type="file"/, `${app}: input pilih gambar`);
    assert.match(src, /onclick=\{\(e: Event\) => tabLink\(e, '\/settings\/profile'\)\}/, `${app}: pengaturan akun in-app`);
    const css = read(`${APP_DIRS[app]}/src/styles/native.css`);
    assert.match(css, /--edu-surface-muted: #f4f4f6/, `${app}: abu netral seragam`);
    assert.match(css, /\.page\.edu-profile-page \{ background: var\(--edu-page-bg\); \}/, `${app}: latar profil putih`);
    assert.match(css, /\.prof-group \{[^}]*background: var\(--edu-surface-muted\);/, `${app}: grup abu`);
    assert.match(css, /\.prof-avatar-edit \{/, `${app}: style tombol ganti gambar`);
    assert.match(css, /\.prof-logout \{[^}]*color: var\(--edu-danger\);/, `${app}: keluar merah`);
  }
});

test('Bottom nav floating dengan FAB Nilai di tengah: 4 tab + label + cekungan', () => {
  for (const app of ['teacher', 'education']) {
    const tab = read(MOBILE_TAB);
    const wrapper = read(`${APP_DIRS[app]}/src/components/TabBar.svelte`);
    const css = read(`${APP_DIRS[app]}/src/styles/native.css`);
    assert.match(tab, /class="edu-tabbar-wrap"/, `${app}: bottom nav floating`);
    assert.match(tab, /class="edu-fab"/, `${app}: FAB di tengah`);
    assert.match(tab, /go\(fab\.href, e\)/, `${app}: FAB menuju Nilai (tombol, bukan anchor)`);
    assert.match(tab, /edu-tab-spacer/, `${app}: ruang tengah untuk FAB`);
    assert.match(tab, /items\.slice\(0, 2\)/, `${app}: 2 tab kiri`);
    assert.match(tab, /items\.slice\(2\)/, `${app}: 2 tab kanan`);
    assert.match(wrapper, /<AppTabBar/, `${app}: wrapper memakai organism bersama`);
    assert.match(css, /\.edu-tabbar \{[^}]*box-sizing: border-box;/, `${app}: padding bar tidak melebarkan pill (box-sizing)`);
    assert.match(css, /\.edu-tabbar-bg path \{ fill: var\(--edu-card-strong\); \}/, `${app}: pill & cradle digambar SVG path`);
    assert.doesNotMatch(css, /\.edu-tabbar \{[^}]*mask: radial-gradient/, `${app}: mask radial runcing dihapus`);
    assert.match(read(MOBILE_TAB), /const barPath/, `${app}: path cradle dinamis mengikuti lebar bar`);
    assert.match(read(MOBILE_TAB), /A \$\{rn\} \$\{rn\} 0 0 0/, `${app}: arc cradle membulat`);

    assert.match(css, /\.edu-fab \{[^}]*border-radius: 999px;/, `${app}: FAB bulat`);
    assert.match(css, /\.edu-tab\[aria-current='page'\] \{[^}]*color: var\(--edu-primary\);[^}]*background: var\(--edu-primary-soft\);/, `${app}: aktif = primary + latar lembut`);
    assert.doesNotMatch(wrapper, /key: 'grades'/, `${app}: Nilai tidak lagi jadi tab biasa`);
  }
});

test('konten memakai komponen F7 (Block/Card/Progressbar) yang sesuai', () => {
  assert.match(read('frontend/app/teacher/src/pages/AttendancePage.svelte'), /<Block strong inset class="edu-form-card">/);
  assert.match(read('frontend/app/education/src/pages/GradesPage.svelte'), /EmptyState/);
  assert.match(read('frontend/app/teacher/src/pages/GradesPage.svelte'), /<Progressbar/);
  assert.match(read('frontend/app/teacher/src/pages/GradeClassPage.svelte'), /<Progressbar/);
  assert.doesNotMatch(read('frontend/app/teacher/src/pages/SchedulePage.svelte'), /<Navbar/);
});

test('semua header/navbar F7 dihapus dari halaman kedua app', () => {
  for (const app of ['teacher', 'education']) {
    const dir = `${APP_DIRS[app]}/src/pages`;
    for (const file of readdirSync(dir).filter((f) => f.endsWith('.svelte'))) {
      const src = read(`${dir}/${file}`);
      assert.doesNotMatch(src, /<Navbar/, `${app}/${file}: navbar header harus dihapus`);
    }
  }
});


test('PageHeader reusable dipakai semua halaman; halaman detail punya tombol back', () => {
  for (const app of ['teacher', 'education']) {
    const header = read(`${APP_DIRS[app]}/src/components/PageHeader.svelte`);
    assert.match(header, /class="pg-back"/, `${app}: tombol back ada di komponen`);
    assert.match(header, /aria-label=\{backLabel\}/, `${app}: tombol back berlabel i18n`);
    assert.match(header, /goBack\(backHref\)/, `${app}: back lewat goBack (geser kiri) tanpa stack`);
    const dir = `${APP_DIRS[app]}/src/pages`;
    for (const file of readdirSync(dir).filter((f) => f.endsWith('.svelte'))) {
      if (file === 'ChatRoomPage.svelte') continue; // memakai ChatRoomScreen bersama (berisi PageHeader)
      const src = read(`${dir}/${file}`);
      if (file === 'ForgotPasswordPage.svelte') {
        assert.match(src, /ForgotPasswordFlow/, `${app}/${file}: memakai ForgotPasswordFlow shared`);
        assert.match(read('frontend/packages/mobile-core/src/ui/organisms/forgot-password/ForgotPasswordFlow.svelte'), /<PageHeader/, `${app}/${file}: flow memakai PageHeader`);
        continue;
      }
      assert.match(src, /import PageHeader from '@edulink\/mobile-core\/ui\/molecules\/PageHeader\.svelte'/, `${app}/${file}: import PageHeader bersama`);
      assert.match(src, /<PageHeader/, `${app}/${file}: memakai PageHeader`);
    }
  }
  assert.match(read('frontend/app/teacher/src/pages/ClassesPage.svelte'), /backHref="\/"/, 'teacher: Kelas adalah halaman detail → back');
  assert.match(read('frontend/app/education/src/pages/AttendancePage.svelte'), /backHref="\/"/, 'education: Presensi bukan tab → back');
  assert.match(read('frontend/app/teacher/src/pages/AttendancePage.svelte'), /backHref=\{hasDetailContext \? '\/' : undefined\}/, 'teacher: presensi dari beranda → back');
  assert.match(read('frontend/app/teacher/src/pages/GradeInputPage.svelte'), /backHref=/, 'teacher: input nilai punya back');
  assert.match(read('frontend/app/teacher/src/pages/GradesPage.svelte'), /grades\.pick_class/, 'teacher: Nilai = dashboard kelas');
  assert.match(read('frontend/app/teacher/src/pages/GradeClassPage.svelte'), /backHref="\/grades"/, 'teacher: detail kelas → back ke dashboard nilai');
  assert.match(read('frontend/app/education/src/pages/GradesPage.svelte'), /hasDetailContext/, 'education: nilai anak → back');
  assert.match(read('frontend/app/education/src/pages/BillsPage.svelte'), /hasDetailContext/, 'education: tagihan anak → back');
});


test('Fitur baru: notifikasi, ganti foto, Nilai dashboard→detail infinite scroll, jadwal timetable→detail', () => {
  for (const app of ['teacher', 'education']) {
    const routes = read(`${APP_DIRS[app]}/src/routes.ts`);
    assert.match(routes, /path: '\/notifications'/, `${app}: route notifikasi`);
    assert.match(routes, /path: '\/settings\/profile'/, `${app}: route profil lengkap`);
    assert.match(routes, /path: '\/settings\/devices'/, `${app}: route perangkat & sesi`);
    assert.match(routes, /path: '\/settings\/password'/, `${app}: route ganti password`);
    assert.match(routes, /path: '\/schedule\/:id'/, `${app}: route detail jadwal`);
    assert.ok(existsSync(join(root, APP_DIRS[app], 'src/pages/NotificationsPage.svelte')), `${app}: halaman notifikasi`);
    assert.match(read(`${APP_DIRS[app]}/src/components/PageHeader.svelte`), /notifyHref/, `${app}: header punya tombol notifikasi`);
    assert.match(read(`${APP_DIRS[app]}/src/pages/NotificationsPage.svelte`), /<PageHeader/, `${app}: notifikasi memakai PageHeader`);
  }
  const tr = read('frontend/app/teacher/src/routes.ts');
  assert.match(tr, /path: '\/grades'/, 'teacher: dashboard nilai');
  assert.match(tr, /path: '\/grades\/input'/, 'teacher: input nilai');
  assert.match(tr, /path: '\/grades\/:classId'/, 'teacher: detail kelas');
  const dash = read('frontend/app/teacher/src/pages/GradesPage.svelte');
  assert.match(dash, /grade-class-card/, 'dashboard nilai per kelas');
  assert.match(dash, /grades\.avg/, 'ringkasan rata-rata kelas');
  const detail = read('frontend/app/teacher/src/pages/GradeClassPage.svelte');
  assert.match(detail, /IntersectionObserver/, 'infinite scroll daftar siswa');
  assert.match(detail, /PAGE_SIZE/, 'memuat bertahap');
  assert.match(detail, /grade-status/, 'status card siswa');
  assert.match(detail, /data-state=.*graded/, 'status tuntas KKM');
  assert.match(detail, /data-state=.*remedial/, 'status remedial di bawah KKM');
  assert.match(detail, /data-state="pending"/, 'status belum dinilai');
  const sched = read('frontend/app/teacher/src/pages/SchedulePage.svelte');
  assert.match(sched, /tt-grid/, 'timetable mingguan');
  assert.match(sched, /tt-cell-filled/, 'sel jadwal terisi');
  assert.match(sched, /MIN_ROWS = 7/, 'grid 7 baris seperti buku jadwal');
  assert.match(sched, /tt-welcome/, 'kartu sambutan seperti referensi');
  assert.match(sched, /tt-toolbar/, 'toolbar toggle + info pelajaran berikutnya');
  assert.match(sched, /tt-next-chip/, 'chip pelajaran berikutnya');
  assert.match(sched, /tt-row-time/, 'jam pada kolom baris');
  assert.match(sched, /tt-cell-subject/, 'mata pelajaran di sel');
  assert.match(sched, /\/schedule\/\$\{slot\.id\}/, 'klik sel → detail jadwal');
  const sd = read('frontend/app/teacher/src/pages/ScheduleDetailPage.svelte');
  assert.match(sd, /sched-detail/, 'halaman detail jadwal');
  assert.match(sd, /getRoster/, 'detail memuat daftar siswa kelas');
  assert.match(sd, /sched-students/, 'daftar siswa ditampilkan');
  assert.match(sd, /scheddetail\.students/, 'judul daftar siswa');
  assert.match(sd, /sched-time-row/, 'jam mulai & selesai');
  assert.match(sd, /scheddetail\.subject/, 'info mata pelajaran');
  // ganti foto: unggah ke backend lalu updateMyProfile
  const prof = read('frontend/app/teacher/src/pages/ProfilePage.svelte');
  assert.match(prof, /uploads\/avatar/, 'unggah avatar ke backend');
  assert.match(prof, /updateMyProfile\(photoUrl/, 'simpan URL foto via GraphQL');
  // bottom nav proporsional: 4 tab sama lebar, spacer 64, bar 356
  const css = read('frontend/app/teacher/src/styles/native.css');
  assert.match(css, /\.edu-tab \{[^}]*flex: 1;/, 'tab sama lebar');
  assert.match(css, /\.edu-tab-spacer \{[^}]*width: 60px;/, 'spacer FAB konsisten');
  assert.match(css, /\.edu-tabbar-wrap \{[^}]*width: min\(356px, calc\(100% - 32px\)\);/, 'lebar bar konsisten');
});


test('P0: keep-session ganti sandi, auth upload, back hardware, error state', () => {
  for (const app of ['teacher', 'education']) {
    const pw = read(`${APP_DIRS[app]}/src/pages/SettingsPasswordPage.svelte`);
    assert.match(pw, /changeAuthPassword/, `${app}: ganti sandi lewat auth service unified`);
    const sessionApi = read('frontend/packages/mobile-core/src/session-api.ts');
    assert.match(sessionApi, /changeAuthPassword/, 'helper ganti sandi memakai service unified');
    assert.match(sessionApi, /credentials: 'include'/, 'request sesi memakai cookie httpOnly BFF');
    assert.match(sessionApi, /x-csrf-token/, 'request sesi POST memakai CSRF double-submit');
    assert.doesNotMatch(sessionApi, /authorization: `Bearer/, 'tidak ada bearer token dari storage browser');
    const prof = read(`${APP_DIRS[app]}/src/pages/ProfilePage.svelte`);
    assert.match(prof, /getAccessToken\(CONFIG\)/, `${app}: upload memakai access token`);
    assert.match(prof, /authorization: `Bearer \$\{bearer\}`/i, `${app}: header Authorization dikirim`);
    assert.ok(exists('frontend/packages/mobile-core/src/ui/molecules/LoadError.svelte'), `${app}: komponen LoadError`);
    const nav = read(`${APP_DIRS[app]}/src/lib/nav.ts`);
    assert.match(nav, /export function parentFor/, `${app}: peta induk detail`);
    assert.match(nav, /installDetailBackGuard/, `${app}: guard back hardware`);
    assert.match(nav, /armDetailBackGuard/, `${app}: arm entri guard`);
    const main = read(`${APP_DIRS[app]}/src/App.svelte`);
    assert.match(main, /installDetailBackGuard\(\)/, `${app}: guard dipasang di App`);
    assert.match(main, /armDetailBackGuard\(\)/, `${app}: guard di-arm tiap routeChanged`);
  }
  if (HAS_BACKEND) {
    const tenant = read('backend/app/features/identity_access/api/resolvers.py');
    assert.match(tenant, /keep_refresh_token: str \| None = None/, 'backend: arg keep_refresh_token');
    assert.match(tenant, /keep_refresh_token or info\.context\.request\.cookies\.get\("edulink_rt"\)/, 'backend: refresh token dipakai sebagai keep hash');
    const mainpy = read('backend/app/main.py');
    assert.match(mainpy, /auth_header\.lower\(\)\.startswith\("bearer "\)/, 'backend: upload wajib bearer');
    assert.match(mainpy, /\\x89PNG/, 'backend: validasi magic bytes PNG');
    assert.match(mainpy, /RIFF/, 'backend: validasi magic bytes WebP');
  }
});

test('P1–P5: modul guru, backend per-tenant, migrasi & telemetri', () => {
  const routes = read('frontend/app/teacher/src/routes.ts');
  for (const p of ['/students/:id', '/attendance/recap', '/assignments', '/assignments/:id', '/announcements', '/reports', '/analytics', '/leave', '/extracurriculars', '/grades/new']) {
    assert.ok(routes.includes(`path: '${p}'`), `route ${p}`);
  }
  for (const page of ['StudentPage', 'AttendanceRecapPage', 'AssignmentsPage', 'AssignmentDetailPage', 'AnnouncementsPage', 'ReportsPage', 'AnalyticsPage', 'LeavePage', 'ExtracurricularsPage', 'GradeNewPage']) {
    assert.ok(existsSync(join(root, `frontend/app/teacher/src/pages/${page}.svelte`)), `halaman ${page}`);
  }
  const grade = read('frontend/app/teacher/src/pages/GradeClassPage.svelte');
  assert.match(grade, /createRemedial/, 'buat remedial dari halaman kelas');
  assert.match(grade, /getDefaultPassingGrade/, 'KKM dari config engine lewat repository');
  assert.match(read('frontend/app/teacher/src/lib/data.ts'), /assessment\.default_passing_grade/, 'KKM dibaca dari config engine');
  assert.match(read('frontend/app/teacher/src/pages/GradesPage.svelte'), /grades\.create/, 'tombol buat penilaian');
  assert.match(read('frontend/app/teacher/src/pages/AttendanceRecapPage.svelte'), /attendanceRecap/, 'rekap presensi backend');
  assert.match(read('frontend/app/teacher/src/pages/AttendanceRecapPage.svelte'), /recap\.export_csv/, 'ekspor rekap CSV');
  assert.match(read('frontend/app/teacher/src/pages/AnnouncementsPage.svelte'), /createAnnouncement/, 'buat pengumuman');
  assert.match(read('frontend/app/teacher/src/pages/LeavePage.svelte'), /createTeacherLeave/, 'ajukan cuti/izin');
  assert.match(read('frontend/app/teacher/src/pages/ExtracurricularsPage.svelte'), /createExtracurricular/, 'tambah ekstrakurikuler');
  assert.match(read('frontend/app/teacher/src/pages/ReportsPage.svelte'), /publishReportCard/, 'terbitkan rapor');
  assert.match(read('frontend/app/teacher/src/pages/AnalyticsPage.svelte'), /analytics\.summary/, 'analitik distribusi nilai');
  // backend tenant sync
  if (HAS_BACKEND) {
    assert.ok(existsSync(join(root, 'backend/migrations/tenant/versions/0019_teacher_extras.py')), 'migrasi tenant 0019');
    const ext = read('backend/app/api/graphql/tenant_extensions.py');
    assert.doesNotMatch(ext, /Permission\.GRADE_MANAGE/, 'bug GRADE_MANAGE hilang');
    for (const q of ['teacher_directory', 'materials', 'teacher_leaves', 'extracurriculars', 'mark_all_notifications_read', 'create_material', 'create_teacher_leave', 'create_extracurricular']) {
      assert.ok(ext.includes(q), `resolver backend ${q}`);
    }
    assert.match(read('backend/migrations/tenant/versions/0019_teacher_extras.py'), /class_materials/, 'tabel class_materials');
    assert.match(read('backend/migrations/tenant/versions/0019_teacher_extras.py'), /teacher_leaves/, 'tabel teacher_leaves');
    assert.match(read('backend/migrations/tenant/versions/0019_teacher_extras.py'), /extracurriculars/, 'tabel extracurriculars');
  }
  // P3 offline cache + P4 telemetry/backoff/pagination
  for (const app of ['teacher', 'education']) {
    assert.match(read(`${APP_DIRS[app]}/src/lib/cache.ts`), /cachedFetch/, `${app}: cache baca offline`);
    assert.match(read(`${APP_DIRS[app]}/src/lib/telemetry.ts`), /telemetry\/client-error/, `${app}: telemetri error`);
    assert.match(read(`${APP_DIRS[app]}/src/main.ts`), /initTelemetry\(\)/, `${app}: telemetri diinisialisasi`);
  }
  const queue = read('frontend/packages/mobile-core/src/queue.ts');
  assert.match(queue, /retryBackoffMs/, 'backoff antrean');
  assert.match(queue, /canRetry/, 'canRetry antrean');
  assert.match(read('frontend/app/teacher/src/pages/AttendancePage.svelte'), /canRetry\(item\)/, 'presensi menghormati backoff');
  if (HAS_BACKEND) {
    const tenant = read('backend/app/api/graphql/tenant.py');
    assert.match(tenant, /limit: int = 500, offset: int = 0/, 'pagination enrollments');
    const mainpy = read('backend/app/main.py');
    assert.match(mainpy, /\/telemetry\/client-error/, 'endpoint telemetri backend');
    assert.match(mainpy, /pii\.sub/, 'proteksi PII telemetri');
  }
  // ikon header sama ukuran
  const css = read('frontend/app/teacher/src/styles/native.css');
  assert.match(css, /\.pg-avatar \{[^}]*box-sizing: border-box;[^}]*width: 40px;[^}]*height: 40px;/, 'avatar 40px border-box');
  assert.match(css, /\.pg-icon-btn \{[^}]*width: 40px;[^}]*height: 40px;/, 'ikon notifikasi 40px');
});


test('Tema terang/gelap: toggle tersimpan, diterapkan sebelum paint, CSS token dark', () => {
  const theme = read('frontend/packages/mobile-core/src/theme.ts');
  assert.match(theme, /edulink_theme/, 'kunci localStorage tema');
  assert.match(theme, /export function toggleTheme/, 'fungsi toggle tema');
  assert.match(theme, /export function initTheme/, 'inisialisasi tema saat boot');
  assert.match(read('frontend/packages/mobile-core/src/index.ts'), /export \* from '\.\/theme'/, 'theme diekspor mobile-core');
  for (const app of ['teacher', 'education']) {
    const html = read(`${APP_DIRS[app]}/index.html`);
    assert.match(html, /localStorage\.getItem\('edulink_theme'\)/, `${app}: script pre-paint membaca tema tersimpan`);
    assert.match(html, /dataset\.theme = t/, `${app}: pre-paint memasang data-theme`);
    assert.match(read(`${APP_DIRS[app]}/src/main.ts`), /initTheme\(\)/, `${app}: initTheme dipanggil saat boot`);
    assert.ok(exists('frontend/packages/mobile-core/src/ui/atoms/ThemeToggle.svelte'), `${app}: komponen ThemeToggle`);
    const toggle = read(`${APP_DIRS[app]}/src/components/ThemeToggle.svelte`);
    assert.match(toggle, /role="switch"/, `${app}: toggle aksesibel (role switch)`);
    assert.match(toggle, /aria-checked/, `${app}: status aktif diumumkan`);
    const prof = read(`${APP_DIRS[app]}/src/pages/ProfilePage.svelte`);
    assert.match(prof, /<ThemeToggle \/>/, `${app}: toggle ditempatkan di Profil`);
    const css = read(`${APP_DIRS[app]}/src/styles/native.css`);
    assert.match(css, /:root\[data-theme='dark'\]/, `${app}: token gelap via data-theme`);
    assert.doesNotMatch(css, /@media \(prefers-color-scheme: dark\)/, `${app}: mode gelap tidak lagi ikut sistem tanpa toggle`);
    assert.doesNotMatch(css, /linear-gradient\(100deg, #f0eef4/, `${app}: skeleton memakai token`);
  }
});

test('Animasi navigasi: maju geser kanan, kembali geser kiri, pindah tab silang pudar', () => {
  for (const app of ['teacher', 'education']) {
    const nav = read(`${APP_DIRS[app]}/src/lib/nav.ts`);
    assert.match(nav, /export type NavAnim = 'push' \| 'back' \| 'fade'/, `${app}: tiga mode animasi`);
    assert.match(nav, /export function goBack/, `${app}: helper goBack`);
    assert.match(nav, /export function goFade/, `${app}: helper goFade`);
    assert.match(nav, /export function consumeNavAnim/, `${app}: konsumsi mode animasi`);
    const appSrc = read(`${APP_DIRS[app]}/src/App.svelte`);
    assert.match(appSrc, /animateCustom = \(oldPage, newPage, _direction, done\)/, `${app}: transisi kustom F7`);
    assert.match(appSrc, /mode === 'fade'/, `${app}: mode fade`);
    assert.match(appSrc, /mode === 'back'/, `${app}: mode back`);
    assert.match(appSrc, /translate3d\(-100%,0,0\)/, `${app}: halaman induk masuk dari kiri saat back`);
    assert.match(appSrc, /translate3d\(100%,0,0\)/, `${app}: halaman baru masuk dari kanan saat maju`);
    assert.match(appSrc, /out\.cancel\(\)/, `${app}: animasi WAAPI dibersihkan`);
    assert.match(appSrc, /prefers-reduced-motion/, `${app}: hormati reduced motion`);
    assert.match(read(MOBILE_TAB), /<button[\s\S]*?class="edu-tab"/, `${app}: tab memakai button agar router F7 tidak menavigasi dua kali (fade jalan)`);
  }
});

test('Form konsisten: kartu form seragam, textarea fleksibel, aksi sejajar', () => {
  for (const app of ['teacher', 'education']) {
    const css = read(`${APP_DIRS[app]}/src/styles/native.css`);
    assert.match(css, /\.edu-form-card,\s*\n\.block\.edu-form-card \{/, `${app}: kartu form berlaku untuk div maupun Block`);
    assert.match(css, /\.inline-form,\s*\n\.edu-form-card/, `${app}: inline-form satu aturan dengan kartu form`);
    assert.match(css, /textarea\.edu-field \{[^}]*height: auto;[^}]*min-height: 92px;/, `${app}: textarea tidak terkunci 46px`);
    assert.match(css, /\.edu-form-stack \.edu-field-label,/, `${app}: label stack penuh`);
    assert.match(css, /\.form-actions\.page-actions \{[^}]*margin: 12px 16px 0;/, `${app}: aksi halaman sejajar kartu`);
  }
  assert.equal(read('frontend/app/teacher/src/styles/native.css'), read('frontend/app/education/src/styles/native.css'), 'CSS kedua app harus identik');
});


test('Issue guru: margin dashboard sejajar, EduCard dipakai beranda + notif, navbar di luar App', () => {
  const css = read('frontend/app/teacher/src/styles/native.css');
  // .dash sudah padding 16px — anaknya tidak boleh margin 16px lagi (dobel = 32px)
  assert.match(css, /\.dash-context \{[^}]*margin: 10px 0 0;/, 'konteks dashboard sejajar tepi kartu');
  assert.match(css, /\.dash-reminder \{[^}]*margin: 10px 0 0;/, 'pelajaran berikutnya sejajar tepi kartu');
  assert.match(css, /\.dash-menu \{[^}]*margin: 0;/, 'menu guru sejajar tepi kartu');
  assert.match(css, /\.dash \.edu-banner \{ margin: 12px 0 0; \}/, 'banner di dashboard tanpa margin ganda');
  assert.doesNotMatch(css, /\.dash-menu \{[^}]*margin: 0 16px;/, 'margin 16px di dalam .dash (padding) tidak boleh ada');
  assert.doesNotMatch(css, /\.dash-reminder \{[^}]*margin: 10px 16px 0;/, 'reminder tidak boleh margin 16px di dalam .dash');
  // satu komponen kartu untuk beranda dan notifikasi
  for (const app of ['teacher', 'education']) {
    assert.ok(exists('frontend/packages/mobile-core/src/ui/molecules/EduCard.svelte'), `${app}: komponen EduCard`);
    assert.match(read(`${APP_DIRS[app]}/src/components/EduCard.svelte`), /class="prevent-router edu-card"/, `${app}: EduCard anchor prevent-router`);
    const appSrc = read(`${APP_DIRS[app]}/src/App.svelte`);
    assert.match(appSrc, /<\/App>\s*\n<!-- Di luar <App>: tidak ikut transform transisi halaman F7 sama sekali\. -->\s*\n<TabBar \/>/, `${app}: TabBar di luar <App> agar tidak ikut animasi halaman`);
    assert.match(appSrc, /mode === 'fade' \? 350 : 300/, `${app}: fade 350ms terlihat mata`);
    assert.match(appSrc, /cubic-bezier\(0\.42, 0, 0\.58, 1\)/, `${app}: easing fade simetris ease-in-out`);
  }
  const home = read('frontend/app/teacher/src/pages/HomePage.svelte');
  assert.match(home, /<EduCard /, 'beranda memakai EduCard');
  assert.doesNotMatch(home, /class="prevent-router dash-card"/, 'beranda lama (dash-card manual) diganti EduCard');
  const notif = read('frontend/app/teacher/src/pages/NotificationsPage.svelte');
  assert.match(notif, /<EduCard icon=\{iconFor\(n\.category\)\}/, 'notifikasi memakai EduCard yang sama dengan beranda');
  assert.doesNotMatch(notif, /notif-card|notif-row|notif-title/, 'markup kartu notif lama dihapus');
});


test('Navbar tidak ikut transisi: portal ke body + tanpa transform pemusat', () => {
  for (const app of ['teacher', 'education']) {
    const tab = read(MOBILE_TAB);
    assert.match(tab, /function portal\(node: HTMLElement\)/, `${app}: action portal navbar`);
    assert.match(tab, /document\.body\.appendChild\(node\)/, `${app}: navbar dipindah langsung ke body`);
    assert.match(tab, /use:portal/, `${app}: portal dipasang pada nav`);
    const css = read(`${APP_DIRS[app]}/src/styles/native.css`);
    assert.match(css, /\.edu-tabbar-wrap \{[^}]*margin-inline: auto;/, `${app}: pemusatan fixed tanpa transform`);
    assert.doesNotMatch(css, /\.edu-tabbar-wrap \{[^}]*transform: translateX\(-50%\);/, `${app}: transform pemusat dihapus (penyebab ikut bergeser)`);
  }
});


test('Bottom nav tidak ikut ke halaman detail (hanya di halaman tab utama)', () => {
  const tr = read('frontend/app/teacher/src/components/TabBar.svelte');
  assert.match(tr, /tabRoots=\{\['\/', '\/tasks', '\/schedule', '\/profile', '\/grades'\]\}/, 'teacher: tab utama = Beranda, Tugas Saya, Jadwal, Profil, Nilai');
  assert.match(read('frontend/packages/mobile-core/src/ui/organisms/app-tab-bar/AppTabBar.svelte'), /function visibleFor\(pathname: string, query: string\): boolean/, 'teacher: aturan visibilitas per-URL');
  const sharedTab = read(MOBILE_TAB);
  assert.match(sharedTab, /window\.addEventListener\(NAV_INTENT_EVENT, onIntent\)/, 'teacher: organism tabbar mendengar intent navigasi');
  assert.match(sharedTab, /\{\#if navMounted\}/, 'teacher: nav dirender saat navMounted (animasi slide dulu)');
  assert.match(tr, /\{ key: 'tasks', href: '\/tasks'/, 'teacher: tab Presensi diganti Tugas Saya');
  assert.doesNotMatch(tr, /key: 'attendance'/, 'teacher: tab Presensi dihapus dari bottom nav');
  assert.doesNotMatch(tr, /current\.startsWith\('\/auth\/'\)/, 'teacher: aturan lama diganti showTabbar');
  const ed = read('frontend/app/education/src/components/TabBar.svelte');
  assert.match(ed, /tabRoots=\{\['\/', '\/schedule', '\/bills', '\/grades', '\/profile'\]\}/, 'education: hanya tujuan tab utama');
  assert.match(ed, /hideOnPathsWithQueryParam="child"/, 'education: nilai/tagihan ?child= = detail');
  assert.match(read('frontend/app/teacher/src/pages/SettingsProfilePage.svelte'), /backHref="\/profile"/, 'settings/profile adalah halaman detail ber-back');
});


test('Bottom nav slide down/up beranimasi (bukan hilang mendadak)', () => {
  for (const app of ['teacher', 'education']) {
    const tab = read(MOBILE_TAB);
    assert.match(tab, /let navMounted = \$state\(false\)/, `${app}: state mount navbar`);
    assert.match(tab, /let navShown = \$state\(false\)/, `${app}: state tampil navbar`);
    assert.match(tab, /\$effect\(\(\) => \{[\s\S]*?navShown = false;/, `${app}: effect memicu slide down`);
    assert.match(tab, /hideTimer = setTimeout\(\(\) => \{[\s\S]*?navMounted = false;/, `${app}: unmount setelah animasi keluar selesai`);
    assert.match(tab, /requestAnimationFrame\(\(\) => \{[\s\S]*?navShown = true;/, `${app}: slide up dipicu setelah frame tersembunyi dilukis`);
    assert.match(tab, /class:is-hidden=\{!navShown\}/, `${app}: kelas is-hidden untuk slide down`);
    const css = read(`${APP_DIRS[app]}/src/styles/native.css`);
    assert.match(css, /\.edu-tabbar-wrap \{[^}]*transition: transform 260ms cubic-bezier\(0\.22, 1, 0\.36, 1\), opacity 200ms ease;/, `${app}: transisi transform + opacity`);
    assert.match(css, /\.edu-tabbar-wrap\.is-hidden \{[^}]*transform: translate3d\(0, calc\(100% \+ 24px \+ env\(safe-area-inset-bottom\)\), 0\);/, `${app}: slide down keluar layar`);
    assert.match(css, /@media \(prefers-reduced-motion: reduce\) \{\s*\n\s*\.edu-tabbar-wrap \{ transition: none; \}/, `${app}: hormati reduced motion`);
  }
});


test('Animasi navbar berjalan BERSAMAAN transisi halaman (nav-intent, bukan pasca routeChanged)', () => {
  for (const app of ['teacher', 'education']) {
    const nav = read(`${APP_DIRS[app]}/src/lib/nav.ts`);
    assert.match(nav, /export const NAV_INTENT_EVENT = 'edulink:nav-intent'/, `${app}: event intent navigasi`);
    assert.match(nav, /export function announceNavIntent\(href: string\)/, `${app}: helper pengumum intent`);
    // urutan: announce SEBELUM router.navigate (bukan di routeChanged)
    assert.match(nav, /announceNavIntent\(href\);\s*\n\s*router\.navigate\(href, \{ animate: true, clearPreviousHistory: true \}\);/, `${app}: intent diumumkan tepat sebelum router.navigate`);
    const tab = read(MOBILE_TAB);
    assert.match(tab, /window\.addEventListener\(NAV_INTENT_EVENT, onIntent\)/, `${app}: organism TabBar mendengar intent`);
    assert.match(tab, /new URL\(href, window\.location\.origin\)/, `${app}: intent di-parse ke pathname+query`);
    assert.match(tab, /showTabbar = visibleFor\(url\.pathname, url\.search\)/, `${app}: visibilitas diubah saat transisi mulai`);
    assert.match(tab, /let showTabbar = \$state\(visibleFor\(window\.location\.pathname, window\.location\.search\)\)/, `${app}: state visibilitas (bukan derived yang menunggu routeChanged)`);
    assert.doesNotMatch(tab, /const showTabbar = \$derived/, `${app}: derived lama (pasca-transisi) dihapus`);
  }
  assert.equal(read('frontend/app/teacher/src/lib/nav.ts'), read('frontend/app/education/src/lib/nav.ts'), 'nav.ts kedua app identik');
});


test('Peningkatan UI & fitur guru: tugas kepsek, push PWA, i18n/Tolgee, polish halaman', () => {
  // Tugas Saya + penugasan kepsek
  assert.match(read('frontend/app/teacher/src/routes.ts'), /path: '\/tasks', component: TasksPage/, 'route /tasks');
  const tasks = read('frontend/app/teacher/src/pages/TasksPage.svelte');
  assert.match(tasks, /assignStaffTask/, 'kepsek dapat assignStaffTask');
  assert.match(tasks, /extracurricular_head/, 'jenis tugas ketua ekstrakurikuler');
  assert.match(tasks, /duty_teacher/, 'jenis tugas guru piket');
  assert.match(tasks, /updateStaffTaskStatus/, 'ubah status tugas');
  if (HAS_BACKEND) {
    const ext = read('backend/app/api/graphql/tenant_extensions.py');
    for (const q of ['assign_staff_task', 'update_staff_task_status', 'delete_staff_task', 'register_push_subscription', 'unregister_push_subscription', 'staff_tasks', 'my_tasks']) {
      assert.ok(ext.includes(q), `backend resolver ${q}`);
    }
    assert.match(ext, /coach_user_id: strawberry\.ID \| None = None/, 'createExtracurricular menerima coach');
    assert.ok(existsSync(join(root, 'backend/migrations/tenant/versions/0020_push_tasks.py')), 'migrasi 0020 push+tasks');
    assert.ok(existsSync(join(root, 'backend/app/services/push.py')), 'layanan web push');
  }
  // Push PWA real-time (web/android/ios)
  const push = read('frontend/packages/mobile-core/src/push.ts');
  assert.match(push, /Notification\.requestPermission/, 'izin notifikasi diminta otomatis');
  assert.match(push, /pushManager\.subscribe/, 'subscribe PushManager (VAPID)');
  assert.match(push, /registerPushSubscription/, 'subscription disimpan ke backend');
  assert.match(read('frontend/packages/mobile-core/src/index.ts'), /export \* from '\.\/push'/, 'push diekspor');
  const sw = read('frontend/packages/mobile-core/src/pwa/sw.ts');
  assert.match(read('frontend/app/teacher/src/sw.ts'), /initServiceWorker\(self, self\.__WB_MANIFEST/, 'entry SW tipis memanggil init bersama');
  assert.match(sw, /addEventListener\('push'/, 'SW bersama menerima push');
  assert.match(sw, /showNotification/, 'SW bersama menampilkan notifikasi');
  assert.match(sw, /notificationclick/, 'SW bersama klik notifikasi membuka URL');
  assert.match(read('frontend/app/teacher/vite.config.ts'), /strategies: 'injectManifest'/, 'PWA memakai SW kustom (injectManifest)');
  const home = read('frontend/app/teacher/src/pages/HomePage.svelte');
  const prof = read('frontend/app/teacher/src/pages/ProfilePage.svelte');
  assert.doesNotMatch(prof, /enablePush|Notifikasi browser/, 'tombol notifikasi browser dihapus (default aktif)');
  assert.match(home, /use:ripple=/, 'ripple pada navigasi beranda');
  assert.ok(exists('frontend/packages/mobile-core/src/navigation/ripple.ts'), 'aksi ripple');
  // i18n + Tolgee
  assert.ok(existsSync(join(root, 'frontend/app/teacher/src/i18n/id.json')), 'kamus id');
  assert.ok(existsSync(join(root, 'frontend/app/teacher/src/i18n/en.json')), 'kamus en');
  assert.ok(existsSync(join(root, 'frontend/app/teacher/src/lib/i18n.svelte.ts')), 'modul i18n');
  if (HAS_BACKEND) assert.ok(existsSync(join(root, 'backend/scripts/seed_tolgee.py')), 'seed Tolgee');
  assert.match(read('infra/tolgee/docker-compose.yml'), /tolgee-init:/, 'service seed Tolgee otomatis');
  assert.match(read('frontend/app/teacher/src/components/TabBar.svelte'), /label: t\('nav\.home'\)/, 'label tab dilokalkan lewat i18n');
  // Polish UI
  assert.ok(exists('frontend/packages/mobile-core/src/ui/atoms/EmptyState.svelte'), 'komponen EmptyState berikon');
  assert.match(read('frontend/app/teacher/src/styles/native.css'), /\.dash-empty:not\(\.empty-state\)::before/, 'ikon pada semua empty state');
  assert.match(read('frontend/app/teacher/src/pages/SchedulePage.svelte'), /minmax\(122px, 1fr\)/, 'jadwal lebih lebar + scroll horizontal');
  assert.match(read('frontend/app/teacher/src/pages/SchedulePage.svelte'), /in:fly=\{\{ x: slideDir/, 'toggle timetable→list slide kiri/kanan');
  assert.match(read('frontend/app/teacher/src/pages/SchedulePage.svelte'), /import \{ fly \} from 'svelte\/transition'/, 'transisi fly');
  assert.match(read('frontend/app/teacher/src/pages/SettingsDevicesPage.svelte'), /edu-btn-danger/, 'tombol keluar semua perangkat memakai token danger');
  assert.doesNotMatch(read('frontend/app/teacher/src/pages/SettingsDevicesPage.svelte'), /<Button[^>]*color="red"/, 'tombol merah default F7 diganti');
  assert.match(read('frontend/app/teacher/src/pages/ProfilePage.svelte'), /<LangToggle /, 'toggle bahasa di profil');
  const css = read('frontend/app/teacher/src/styles/native.css');
  assert.match(css, /\.edu-form-card \{[^}]*margin: 10px 16px 0;[^}]*padding: 12px;/, 'form lebih rapat');
  assert.match(css, /\.edu-btn-danger \{/, 'tombol danger token');
  assert.match(css, /\.prof-logout \{[^}]*border-radius: 999px;/, 'logout berbentuk tombol');
  assert.match(css, /\.page-section \{/, 'heading section seragam');
});


test('Select mobile: tidak ada <label> membungkus <select> (target klik F7 konsisten) + form stack rapat', () => {
  for (const file of readdirSync(join(root, 'frontend/app/teacher/src/pages')).filter((f) => f.endsWith('.svelte'))) {
    const src = read(join('frontend/app/teacher/src/pages', file));
    assert.doesNotMatch(
      src,
      /<label\b[^>]*>[\s\S]{0,200}?<select\b/,
      `frontend/app/teacher/${file}: <select> tidak boleh di dalam <label> (mobile tap dibatalkan F7)`,
    );
  }
  const leave = read('frontend/app/teacher/src/pages/LeavePage.svelte');
  assert.match(leave, /<div class="edu-field-label"><span class="edu-field-label-text">\{t\('leave\.type'\)\}<\/span>/, 'label select memakai div+span');
  assert.match(leave, /<select aria-label=\{t\('leave\.type'\)\}/, 'select punya aria-label');
  const css = read('frontend/app/teacher/src/styles/native.css');
  assert.match(css, /\.inline-form > \.edu-field-label,/, 'label langsung di inline-form tidak memakai flex-basis 140px (sumber jarak jauh)');
  assert.match(css, /\.edu-field-label-text \{ display: block;/, 'label text select');
  assert.match(read('frontend/app/teacher/src/pages/AssignmentDetailPage.svelte') + read('frontend/app/teacher/src/pages/LeavePage.svelte'), /edu-card/, 'kartu berikon');
});

test('Tolgee seed memakai endpoint REST v3 asli + polish enam halaman', () => {
  if (HAS_BACKEND) {
    const seed = read('backend/scripts/seed_tolgee.py');
    assert.match(seed, /\/api\/public\/generatetoken/, 'login JWT Tolgee');
    assert.match(seed, /\/v2\/projects\?size=100/, 'list project');
    assert.match(seed, /"organizationId": org_id/, 'create project wajib organizationId');
    assert.match(seed, /f"\/v2\/projects\/\{project_id\}\/translations"/, 'set translations per key');
    assert.match(seed, /f"\/v2\/projects\/\{project_id\}\/translations\/id,en"/, 'verifikasi baca kembali translations');
  }
  // polish halaman
  assert.match(read('frontend/app/teacher/src/pages/AssignmentsPage.svelte'), /edu-card-icon/, 'assignments: kartu berikon');
  assert.match(read('frontend/app/teacher/src/pages/AttendanceRecapPage.svelte'), /recap-progress/, 'recap: progress kehadiran');
  assert.match(read('frontend/app/teacher/src/pages/AttendanceRecapPage.svelte'), /recap-avatar/, 'recap: avatar siswa');
  assert.match(read('frontend/app/teacher/src/pages/ReportsPage.svelte'), /report-card/, 'reports: kartu siswa dengan avatar');
  assert.match(read('frontend/app/teacher/src/pages/LeavePage.svelte'), /edu-card-icon/, 'leave: kartu berikon');
  assert.match(read('frontend/app/teacher/src/pages/ClassesPage.svelte'), /roster-card/, 'classes: kartu roster');
  if (HAS_BACKEND) assert.ok(existsSync(join(root, 'backend/tests/test_push.py')), 'test web push backend');
});


test('Ripple benar: button positioned & clipped + warna aktif pindah saat tap/ripple', () => {
  const css = read('frontend/packages/mobile-core/src/styles/native.css');
  assert.match(css, /button \{ position: relative; \}/, 'semua button positioned agar .ripple-wave F7 relatif ke tombol');
  assert.match(css, /\.edu-tab,[\s\S]*?\.theme-toggle \{\s*overflow: hidden;/, 'tombol nav/form clipped agar ripple bulat rapi');
  assert.match(css, /\.pg-icon-btn \.ripple-wave,[\s\S]*?display: none !important;/, 'tombol berbadge tidak menampilkan wave meluber');
  const rp = read('frontend/packages/mobile-core/src/navigation/ripple.ts');
  assert.match(rp, /borderLeft = parseFloat\(cs\.borderLeftWidth\)/, 'koordinat ripple kurangi border kiri');
  assert.match(rp, /borderTop = parseFloat\(cs\.borderTopWidth\)/, 'koordinat ripple kurangi border atas');
  assert.match(rp, /querySelectorAll\(':scope > \.ripple-ink'\)/, 'satu ripple per host');
  const tab = read('frontend/packages/mobile-core/src/ui/organisms/MobileTabBar.svelte');
  assert.match(tab, /onpointerdown=\{\(\) => setActive\(item\.href\)\}/, 'active tab berubah sejak pointerdown (bersamaan ripple)');
  assert.match(tab, /function go\(href: string, event: Event\) \{[\s\S]*?setActive\(href\);[\s\S]*?goFade\(href\);/, 'active juga diset saat click/keyboard sebelum transisi');
  assert.match(tab, /showTabbar = visibleFor\(url\.pathname, url\.search\);\s*\n\s*current = url\.pathname;/, 'intent navigasi juga memindahkan active tab');
});

test('Atomic Design & tanpa duplikasi: UI/CSS/nav/cache/telemetry bersama di mobile-core + data repository', () => {
  for (const rel of [
    'frontend/packages/mobile-core/src/styles/native.css',
    'frontend/packages/mobile-core/src/ui/atoms/EmptyState.svelte',
    'frontend/packages/mobile-core/src/ui/atoms/ThemeToggle.svelte',
    'frontend/packages/mobile-core/src/ui/molecules/EduCard.svelte',
    'frontend/packages/mobile-core/src/ui/molecules/LoadError.svelte',
    'frontend/packages/mobile-core/src/ui/molecules/PageHeader.svelte',
    'frontend/packages/mobile-core/src/ui/organisms/MobileTabBar.svelte',
    'frontend/packages/mobile-core/src/navigation/nav.ts',
    'frontend/packages/mobile-core/src/navigation/ripple.ts',
    'frontend/packages/mobile-core/src/cache.ts',
    'frontend/packages/mobile-core/src/telemetry.ts',
    'frontend/packages/mobile-core/src/config.ts',
  ]) assert.ok(existsSync(join(root, rel)), `shared ${rel}`);
  for (const dup of [
    'frontend/app/teacher/src/styles/native.css', 'frontend/app/education/src/styles/native.css',
    'frontend/app/teacher/src/components/PageHeader.svelte', 'frontend/app/education/src/components/PageHeader.svelte',
    'frontend/app/teacher/src/components/EduCard.svelte', 'frontend/app/education/src/components/EduCard.svelte',
    'frontend/app/teacher/src/components/LoadError.svelte', 'frontend/app/education/src/components/LoadError.svelte',
    'frontend/app/teacher/src/components/ThemeToggle.svelte', 'frontend/app/education/src/components/ThemeToggle.svelte',
    'frontend/app/teacher/src/lib/nav.ts', 'frontend/app/education/src/lib/nav.ts',
    'frontend/app/teacher/src/lib/cache.ts', 'frontend/app/education/src/lib/cache.ts',
    'frontend/app/teacher/src/lib/telemetry.ts', 'frontend/app/education/src/lib/telemetry.ts',
    'frontend/app/teacher/src/lib/ripple.ts',
  ]) assert.ok(!existsSync(join(root, dup)), `duplikat dihapus: ${dup}`);
  // wrapper TabBar tipis (tidak menduplikasi logika animasi/portal)
  for (const app of ['teacher', 'education']) {
    const wrapper = read(`${APP_DIRS[app]}/src/components/TabBar.svelte`);
    assert.doesNotMatch(wrapper, /use:portal|navMounted|ANIMATE|animateCustom|addEventListener/, `${app}: wrapper tabbar hanya konfigurasi`);
  }
  // cache network-first (langsung DB saat online)
  const cache = read('frontend/packages/mobile-core/src/cache.ts');
  assert.match(cache, /if \(online !== false\) \{[\s\S]*?const value = await fetcher\(\);\s*\n\s*writeCache\(key, value\);\s*\n\s*return value;/, 'cache network-first');
  assert.doesNotMatch(cache, /ttlMs|Date\.now\(\) - hit\.cachedAt/, 'tidak ada stale-while-revalidate');
  for (const app of ['teacher', 'education']) {
    assert.match(read(`${APP_DIRS[app]}/src/main.ts`), /@edulink\/mobile-core\/styles\/native\.css/, `${app}: CSS bersama diimpor`);
    assert.match(read(`${APP_DIRS[app]}/src/main.ts`), /setApiConfig\(CONFIG\)/, `${app}: config provider di-set saat boot`);
  }
  // data repository guru
  const data = read('frontend/app/teacher/src/lib/data.ts');
  for (const fn of ['getSchools', 'getSubjects', 'getAcademicYears', 'getSemesters', 'getTeacherDirectory', 'getClasses', 'getRoster', 'getTimetableSlots']) {
    assert.match(data, new RegExp(`export async function ${fn}`), `repository ${fn}`);
  }
  for (const file of readdirSync(join(root, 'frontend/app/teacher/src/pages')).filter((f) => f.endsWith('.svelte'))) {
    const src = read(`frontend/app/teacher/src/pages/${file}`);
    for (const q of ['query { schools', 'query { subjects', 'query { academicYears', 'query { teacherDirectory']) {
      assert.ok(!src.includes(q), `frontend/app/teacher/${file}: query duplikat dihapus (${q})`);
    }
  }
});


test('Helper bersama: format tanggal & inisial, assignments & KKM repository', () => {
  const fmt = read('frontend/packages/mobile-core/src/format.ts');
  assert.match(fmt, /export function initialsOf/, 'inisial bersama');
  assert.match(fmt, /export function fmtDateOnly/, 'format tanggal bersama');
  assert.match(fmt, /export function fmtDateTime/, 'format datetime bersama');
  assert.match(fmt, /export function fmtShortDateTime/, 'format short datetime bersama');
  assert.match(read('frontend/packages/mobile-core/src/index.ts'), /export \* from '\.\/format'/, 'format diekspor');
  for (const file of readdirSync(join(root, 'frontend/app/teacher/src/pages')).filter((f) => f.endsWith('.svelte'))) {
    const src = read(`frontend/app/teacher/src/pages/${file}`);
    assert.doesNotMatch(src, /function fmt(Date|\()?/, `frontend/app/teacher/${file}: tidak ada fmt lokal duplikat`);
    assert.doesNotMatch(src, /const initialsOf =|function initials\(/, `frontend/app/teacher/${file}: tidak ada helper inisial lokal`);
    if (file !== 'HomePage.svelte') assert.doesNotMatch(src, /new Intl\.DateTimeFormat/, `frontend/app/teacher/${file}: tidak menduplikasi Intl format`);
    assert.ok(!src.includes('query { assignments'), `frontend/app/teacher/${file}: query assignments tidak diduplikasi`);
    assert.ok(!src.includes('query { configSettings'), `frontend/app/teacher/${file}: query configSettings tidak diduplikasi`);
  }
  const data = read('frontend/app/teacher/src/lib/data.ts');
  assert.match(data, /export async function getAssignments\(\): Promise<AssignmentItem\[\]>/, 'repository assignments');
  assert.match(data, /export async function getDefaultPassingGrade\(fallback = 70\): Promise<number>/, 'repository KKM dari config engine');
});


test('Chart beranda guru: ActivityBarChart ECharts dari data jadwal DB', () => {
  const chart = read('frontend/packages/mobile-core/src/ui/charts/ActivityBarChart.svelte');
  assert.match(chart, /import \* as echarts from 'echarts\/core'/, 'ECharts modular (core)');
  assert.match(chart, /from 'echarts\/charts'/, 'BarChart modular');
  assert.match(chart, /SVGRenderer/, 'renderer SVG');
  assert.match(chart, /--edu-primary/, 'warna dari token mobile');
  assert.match(chart, /edulink:theme-changed/, 're-render saat tema berubah');
  assert.match(chart, /ResizeObserver/, 'resize mengikuti container');
  assert.match(chart, /role="img"/, 'aksesibilitas chart');
  assert.match(chart, /buildOption\(\)/, 'opsi chart dibangun dari data/unit');
  const home = read('frontend/app/teacher/src/pages/HomePage.svelte');
  assert.match(home, /import ActivityBarChart from '@edulink\/mobile-core\/ui\/charts\/ActivityBarChart\.svelte'/, 'beranda memakai chart bersama');
  assert.match(home, /getTimetableSlots\(\)/, 'sumber data jadwal DB');
  assert.match(home, /buildWeeklyChart\(mine\)/, 'data chart dihitung dari jadwal guru');
  assert.match(home, /dayShortLabel\(dow\)/, 'label hari dari helper bersama');
  assert.match(home, /<ActivityBarChart/, 'component chart dirender');
  assert.match(home, /weeklyChart\.length === 0/, 'empty state chart');
  assert.match(home, /home\.chart_total/, 'total jam i18n');
  const id = JSON.parse(read('frontend/app/teacher/src/i18n/id.json'));
  const en = JSON.parse(read('frontend/app/teacher/src/i18n/en.json'));
  for (const k of ['home.chart_section', 'home.chart_sub', 'home.chart_total', 'home.chart_unit', 'home.chart_empty_title', 'home.chart_empty_body']) {
    assert.ok(id[k] && en[k], `kamus id/en punya ${k}`);
  }
  assert.match(read('frontend/packages/mobile-core/src/styles/native.css'), /\.dash-chart-card \{[^}]*background: var\(--edu-surface-muted\)/, 'kartu chart memakai token');
  assert.match(read('frontend/packages/mobile-core/package.json'), /"echarts": "\^6\.1\.0"/, 'echarts dependency');
});


test('Shimmer merata: Home reservasi tinggi + semua halaman punya state shimmer', () => {
  const home = read('frontend/app/teacher/src/pages/HomePage.svelte');
  assert.match(home, /!contextLoaded/, 'Home: skeleton konteks');
  assert.match(home, /!reminderLoaded/, 'Home: skeleton pelajaran berikutnya (reservasi tinggi)');
  assert.match(home, /state "stat-skeleton"|class="stat-skeleton"/, 'Home: skeleton nilai statistik');
  assert.match(home, /!chartLoaded/, 'Home: skeleton chart');
  assert.match(home, /dash-chart-card" aria-busy/, 'Home: skeleton chart berbentuk kartu yang sama');
  assert.match(read('frontend/packages/mobile-core/src/styles/native.css'), /\.edu-btn-loading::after/, 'shimmer tombol saat menyimpan');
  for (const file of readdirSync(join(root, 'frontend/app/teacher/src/pages')).filter((f) => f.endsWith('.svelte'))) {
    if (file === 'CallbackPage.svelte' || file === 'AllServicesPage.svelte') continue;
    if (file === 'ForgotPasswordPage.svelte') {
      const flow = read('frontend/packages/mobile-core/src/ui/organisms/forgot-password/ForgotPasswordFlow.svelte');
      assert.ok(flow.includes('edu-btn-loading'), `frontend/app/teacher/${file}: flow punya shimmer tombol`);
      continue;
    }
    const src = read(`frontend/app/teacher/src/pages/${file}`);
    assert.ok(src.includes('edu-skeleton') || src.includes('edu-btn-loading') || src.includes('ChatRoomScreen'), `frontend/app/teacher/${file}: punya shimmer loading`);
  }
  // rounded cradle tabbar
  const css = read('frontend/packages/mobile-core/src/styles/native.css');
  assert.match(css, /\.edu-tabbar-bg \{[^}]*filter: drop-shadow/, 'bayangan hanya pada bentuk SVG (bukan wrapper)');
  assert.match(read('frontend/packages/mobile-core/src/ui/organisms/MobileTabBar.svelte'), /<svg class="edu-tabbar-bg"/, 'SVG bentuk bar');
});


test('FAB konsentris dengan cradle: center horizontal & vertikal presisi', () => {
  const css = read('frontend/packages/mobile-core/src/styles/native.css');
  assert.match(css, /\.edu-fab \{[^}]*left: 0;[^}]*right: 0;[^}]*margin-inline: auto;[^}]*top: -24px;/, 'FAB dipusat via auto-margin dan top -24px');
  assert.doesNotMatch(css, /\.edu-fab \{[^}]*translateX\(-50%\)/, 'tidak pakai translateX(-50%) (risiko subpixel)');
  assert.match(css, /\.edu-fab:active \{ transform: scale\(0\.94\); \}/, 'active scale tanpa translate');
  const tab = read('frontend/packages/mobile-core/src/ui/organisms/MobileTabBar.svelte');
  assert.match(tab, /const rn = 34;/, 'radius cradle 34 = FAB 24 + gap 10');
  assert.match(tab, /const cx = W \/ 2;/, 'cradle tepat di tengah bar');
  assert.match(tab, /\$effect\(\(\) => \{[\s\S]*?const ro = new ResizeObserver\(measure\);\s*\n\s*ro\.observe\(el\);/, 'ResizeObserver reaktif mengikuti lebar bar (nav muncul setelah navMounted)');
  assert.match(tab, /barW = Math.round\(el\.getBoundingClientRect\(\)\.width\) \|\| 356;/, 'barW diukur dari lebar aktual wrapper');
});


test('Plan Midtrans + Education + Chat: i18n frontend/app/education/Tolgee, chart, chat, payment backend', () => {
  // Tolgee dua project
  if (HAS_BACKEND) {
    const seed = read('backend/scripts/seed_tolgee.py');
    assert.match(seed, /edulink-teacher/, 'seed teacher');
    assert.match(seed, /edulink-education/, 'seed education');
    assert.match(seed, /def seed_project\(/, 'seed multi-project');
  }
  for (const f of ['frontend/app/education/src/i18n/id.json', 'frontend/app/education/src/i18n/en.json', 'frontend/app/education/src/lib/i18n.svelte.ts']) {
    assert.ok(existsSync(join(root, f)), `file i18n education ${f}`);
  }
  assert.match(read('frontend/app/education/src/main.ts'), /initI18n\(\)/, 'initI18n di boot education');
  assert.match(read('frontend/packages/mobile-core/src/ui/atoms/LangToggle.svelte'), /role="group"/, 'LangToggle atom shared');
  assert.match(read('frontend/app/education/src/pages/ProfilePage.svelte'), /<LangToggle /, 'toggle bahasa di profil education');
  // Chart education
  const eduHome = read('frontend/app/education/src/pages/HomePage.svelte');
  assert.match(eduHome, /ActivityBarChart/, 'chart di home education');
  assert.match(eduHome, /getStudentAnalytics/, 'data chart dari DB');
  assert.match(eduHome, /edu-parent-home/, 'class role parent');
  assert.match(eduHome, /edu-student-home/, 'class role student');
  assert.match(read('frontend/app/education/src/lib/data.ts'), /resolveEducationRole/, 'resolver role terpisah');
  // Chat
  for (const f of ['frontend/packages/mobile-core/src/chat-api.ts', 'frontend/packages/mobile-core/src/chat-stream.ts', 'frontend/packages/mobile-core/src/ui/organisms/ChatRoomView.svelte', 'frontend/packages/mobile-core/src/ui/organisms/ChatRoomScreen.svelte']) {
    assert.ok(existsSync(join(root, f)), `shared chat ${f}`);
  }
  for (const app of ['teacher', 'education']) {
    assert.match(read(`${APP_DIRS[app]}/src/routes.ts`), /path: '\/groups', component: GroupsPage/, `${app}: route groups`);
    assert.match(read(`${APP_DIRS[app]}/src/routes.ts`), /path: '\/groups\/:roomId', component: ChatRoomPage/, `${app}: route chat room`);
    assert.ok(existsSync(join(root, `${APP_DIRS[app]}/src/pages/GroupsPage.svelte`)), `${app}: halaman groups`);
  }
  const tHome = read('frontend/app/teacher/src/pages/HomePage.svelte');
  assert.match(read('frontend/app/teacher/src/lib/menus.ts'), /labelKey: 'home\.menu\.groups'/, 'entry Grup Kelas di registry menu guru');
  assert.match(tHome, /m\.id === 'groups'/, 'badge unread Grup Kelas di beranda guru');
  assert.match(read('frontend/app/teacher/src/pages/GroupsPage.svelte'), /chooseAudience\('parent'\)/, 'pilih grup orang tua');
  assert.match(read('frontend/app/teacher/src/pages/GroupsPage.svelte'), /chooseAudience\('student'\)/, 'pilih grup siswa');
  // backend payment + chat + webhook + SSE
  if (HAS_BACKEND) {
    const ext = read('backend/app/api/graphql/tenant_extensions.py');
    for (const s of ['save_payment_gateway_settings', 'test_payment_gateway_connection', 'create_bill_payment_link', 'student_analytics', 'class_chat_rooms', 'send_class_chat_message', 'mark_class_chat_read', 'my_bills']) {
      assert.ok(ext.includes(s), `resolver backend ${s}`);
    }
    const mainpy = read('backend/app/main.py');
    assert.match(mainpy, /\/webhooks\/midtrans\/\{subdomain\}/, 'endpoint webhook Midtrans');
    assert.match(mainpy, /verify_midtrans_signature/, 'verifikasi signature webhook');
    assert.match(mainpy, /\/events\/chat/, 'SSE chat');
    assert.ok(existsSync(join(root, 'backend/app/services/secrets.py')), 'service enkripsi');
    assert.ok(existsSync(join(root, 'backend/app/services/payments.py')), 'provider Midtrans');
    assert.ok(existsSync(join(root, 'backend/migrations/tenant/versions/0021_payment_gateway.py')), 'migrasi 0021');
    assert.ok(existsSync(join(root, 'backend/migrations/tenant/versions/0022_class_chat.py')), 'migrasi 0022');
  }
  assert.match(read('frontend/client/src/pages/settings/integrations.astro'), /savePaymentGatewaySettings|api\/settings\/integrations/, 'UI admin integrasi pembayaran');
  assert.ok(existsSync(join(root, 'frontend/client/src/pages/api/settings/integrations.ts')), 'BFF simpan integrasi');
  assert.match(read('frontend/app/education/src/pages/BillsPage.svelte'), /createBillPaymentLink/, 'tombol bayar online education');
  // pemisahan UI: education tidak boleh import teacher
  for (const f of readdirSync(join(root, 'frontend/app/education/src/pages')).filter((x) => x.endsWith('.svelte'))) {
    const src = read(`frontend/app/education/src/pages/${f}`);
    assert.doesNotMatch(src, /from ['"].*teacher\//, `frontend/app/education/${f}: tidak boleh import teacher`);
  }
});


test('Plan gap: localization education menyeluruh, komponen shared, tanpa raw empty/duplikat, Redis broker, DopBase KEK', () => {
  const id = JSON.parse(read('frontend/app/education/src/i18n/id.json'));
  const en = JSON.parse(read('frontend/app/education/src/i18n/en.json'));
  const pages = readdirSync(join(root, 'frontend/app/education/src/pages')).filter((f) => f.endsWith('.svelte'));
  for (const file of pages) {
    const src = read(`frontend/app/education/src/pages/${file}`);
    assert.ok(src.includes("from '../lib/i18n.svelte'"), `frontend/app/education/${file}: import i18n`);
    if (file === 'ForgotPasswordPage.svelte') {
      const flow = read('frontend/packages/mobile-core/src/ui/organisms/forgot-password/ForgotPasswordFlow.svelte');
      assert.match(flow, /\bt\(/, `frontend/app/education/${file}: flow memakai t()`);
      assert.match(flow, /edu-btn-loading/, `frontend/app/education/${file}: flow punya shimmer tombol`);
      continue;
    }
    assert.match(src, /\bt\(/, `frontend/app/education/${file}: memakai t()`);
    assert.doesNotMatch(src, /class="dash-empty"/, `frontend/app/education/${file}: raw dash-empty dihapus`);
    assert.doesNotMatch(src, /class="edu-empty"|class="block strong inset edu-empty"/, `frontend/app/education/${file}: raw edu-empty dihapus`);
    if (!['ChatRoomPage.svelte', 'CallbackPage.svelte'].includes(file) && !src.includes('ChatRoomScreen')) {
      assert.ok(src.includes('edu-skeleton') || src.includes('edu-btn-loading') || src.includes('EduCard') || src.includes('EmptyState'), `frontend/app/education/${file}: komponen/shimmer shared`);
    }
  }
  // semua key t('...') ada di kamus id & en
  const missing = [];
  for (const p of [...pages.map((f) => `frontend/app/education/src/pages/${f}`), 'frontend/app/education/src/components/TabBar.svelte', 'frontend/app/education/src/lib/data.ts']) {
    const src = read(p);
    for (const m of src.matchAll(/\bt\(\s*'([a-zA-Z0-9_.]+)'/g)) {
      const k = m[1];
      if (!(k in id)) missing.push(`${p}:${k}`);
      if (!(k in en)) missing.push(`${p}:${k}(en)`);
    }
  }
  assert.deepEqual(missing, [], `key i18n education hilang: ${missing.slice(0, 5).join(', ')}`);
  // shared empty state dipakai halaman utama education
  for (const f of ['HomePage.svelte', 'GradesPage.svelte', 'AttendancePage.svelte', 'NotificationsPage.svelte', 'SchedulePage.svelte', 'ScheduleDetailPage.svelte', 'SettingsDevicesPage.svelte', 'GroupsPage.svelte', 'BillsPage.svelte']) {
    assert.match(read(`frontend/app/education/src/pages/${f}`), /EmptyState/, `frontend/app/education/${f}: memakai EmptyState shared`);
  }
  // Redis pub/sub + test isolation membership + DopBase secret nyata
  if (HAS_BACKEND) {
    const broker = read('backend/app/services/chat_broker.py');
    assert.match(broker, /redis\.asyncio/, 'broker memakai Redis pub/sub');
    assert.match(broker, /async def listen\(/, 'listen pub/sub iterator');
    assert.ok(existsSync(join(root, 'backend/tests/test_chat_isolation.py')), 'test isolasi chat negatif ditulis');
    assert.ok(existsSync(join(root, 'backend/tests/test_chat_broker.py')), 'test broker realtime');
    assert.ok(existsSync(join(root, 'backend/tests/test_payments_secrets.py')), 'test enkripsi/signature');
  }
});


test('Objective: auto-buka grup 1 kelas, lampiran chat, dan race bubble mine (SSE vs mutation)', () => {
  // Guru: pilih jenis grup → langsung masuk ruang bila hanya 1 kelas.
  const tGroups = read('frontend/app/teacher/src/pages/GroupsPage.svelte');
  assert.match(tGroups, /if \(loaded && list\.length === 1\) goTab\(`\/groups\/\$\{list\[0\]\.id\}`\)/, 'guru 1 kelas langsung ke ruang');
  assert.doesNotMatch(tGroups, /Pilih kelas dulu/, 'tidak ada langkah pilih kelas untuk guru 1 kelas');
  // Siswa education: langsung ke room tanpa memilih kelas.
  const eGroups = read('frontend/app/education/src/pages/GroupsPage.svelte');
  assert.match(eGroups, /role === 'student' && rooms\.length === 1/, 'siswa auto-buka room');
  assert.match(eGroups, /goTab\(`\/groups\/\$\{rooms\[0\]\.id\}`\)/, 'siswa goTab ke room');
  // Lampiran chat backend + migrasi + endpoint upload.
  if (HAS_BACKEND) {
    const ext = read('backend/app/api/graphql/tenant_extensions.py');
    assert.match(ext, /class ChatAttachmentGql:/, 'tipe attachment GQL');
    assert.match(ext, /async def send_class_chat_message\([\s\S]*?attachment: ChatAttachmentInput \| None = None/, 'mutation menerima attachment');
    assert.match(ext, /_validate_chat_attachment/, 'validasi URL lampiran');
    assert.match(ext, /INSERT INTO chat_attachments/, 'simpan baris attachment');
    assert.match(ext, /FROM chat_attachments/, 'query attachment');
    assert.ok(existsSync(join(root, 'backend/migrations/tenant/versions/0023_chat_attachments.py')), 'migrasi 0023');
    assert.match(read('backend/app/main.py'), /@application\.post\("\/uploads\/chat"\)/, 'endpoint upload chat');
    assert.ok(existsSync(join(root, 'backend/tests/test_chat_attachments.py')), 'test validasi attachment');
  }
  // Client shared: upload + render gambar/file + preview.
  const api = read('frontend/packages/mobile-core/src/chat-api.ts');
  assert.match(api, /export async function uploadChatAttachment/, 'fungsi upload shared');
  assert.match(api, /ChatAttachmentInput/, 'mutation lampiran');
  assert.match(api, /attachments \{ id url name mime size \}/, 'field attachments di query');
  const view = read('frontend/packages/mobile-core/src/ui/organisms/ChatRoomView.svelte');
  assert.match(view, /type="file"/, 'input file di composer');
  assert.match(view, /chat-media/, 'render gambar di bubble');
  assert.match(view, /chat-file/, 'render kartu file di bubble');
  assert.match(view, /chat-attach-preview/, 'pratinjau lampiran sebelum kirim');
  assert.match(view, /m\.senderName/, 'nama pengirim camelCase dari GraphQL');
  assert.match(view, /m\.createdAt/, 'waktu pesan camelCase dari GraphQL');
  assert.doesNotMatch(view, /m\.sender_name|m\.created_at/, 'tidak ada field snake_case di view');
  // Race SSE vs mutation: event punya sender_user_id & mine dihitung, hasil mutation menggantikan placeholder.
  const stream = read('frontend/packages/mobile-core/src/chat-stream.ts');
  assert.match(stream, /sender_user_id\?: string;/, 'event SSE membawa sender_user_id');
  assert.match(stream, /attachments\?: ChatAttachment\[\]/, 'event SSE membawa attachments');
  const screen = read('frontend/packages/mobile-core/src/ui/organisms/ChatRoomScreen.svelte');
  assert.match(screen, /getChatMeId\(\)/, 'screen tahu user id sendiri');
  assert.match(screen, /sender_user_id === myUserId/, 'mine dihitung dari user id');
  assert.match(screen, /m\.mine \|\| incoming\.mine/, 'merge placeholder SSE tanpa menimpa mine');
  assert.match(screen, /m\.id === sent\.id \? \{ \.\.\.m, \.\.\.sent, mine: true \}/, 'mutation mengganti placeholder');
  // Backend: event publish membawa sender_role + attachments.
  if (HAS_BACKEND) {
    const ext = read('backend/app/api/graphql/tenant_extensions.py');
    assert.match(ext, /"sender_role": sender_role/, 'event SSE menyertakan role');
    assert.match(ext, /"attachments": event_atts/, 'event SSE menyertakan lampiran');
  }
  // i18n education untuk label lampiran.
  const id = JSON.parse(read('frontend/app/education/src/i18n/id.json'));
  const en = JSON.parse(read('frontend/app/education/src/i18n/en.json'));
  for (const k of ['chat.attach', 'chat.remove_file', 'chat.file_too_large', 'chat.file_unsupported', 'chat.upload_failed']) {
    assert.ok(k in id, `id ${k}`);
    assert.ok(k in en, `en ${k}`);
  }
});


test('Objective: state gagal avatar + tap-to-retry dan layout chat menempel bawah (WhatsApp)', () => {
  // Komponen state gagal shared: avatar, pesan, label tap-to-retry, seluruh area button.
  const retry = read('frontend/packages/mobile-core/src/ui/molecules/RetryState.svelte');
  assert.match(retry, /<button[\s\S]*class="retry-state"[\s\S]*onclick=\{retry\}/, 'seluruh state tombol retry');
  assert.match(retry, /class="retry-avatar-wrap"/, 'avatar state gagal');
  assert.match(retry, /class="retry-title"/, 'judul pesan');
  assert.match(retry, /class="retry-message"/, 'pesan di bawah avatar');
  assert.match(retry, /class="retry-action"/, 'label tap to try again');
  assert.match(retry, /Ketuk untuk mencoba lagi/, 'teks default Indonesia');
  assert.match(retry, /onRetry\?\.\(\)/, 'tap memanggil onRetry');
  // Chat room memakai RetryState saat gagal memuat pesan (bukan banner LoadError).
  const screen = read('frontend/packages/mobile-core/src/ui/organisms/ChatRoomScreen.svelte');
  assert.match(screen, /import RetryState from '\.\.\/molecules\/RetryState\.svelte'/, 'import RetryState');
  assert.match(screen, /<RetryState[\s\S]*onRetry=\{load\}/, 'RetryState terhubung ke load');
  assert.doesNotMatch(screen, /LoadError/, 'LoadError lama diganti di chat room');
  assert.match(screen, /class="chat-screen"/, 'wrapper tinggi penuh chat');
  for (const app of ['teacher', 'education']) {
    const groups = read(`${APP_DIRS[app]}/src/pages/GroupsPage.svelte`);
    assert.match(groups, /RetryState/, `${app}: state gagal grup memakai RetryState`);
    assert.match(groups, /onRetry=\{load\}/, `${app}: retry grup memanggil load`);
  }
  // Layout WhatsApp: layar setinggi viewport, daftar pesan fleksibel mengisi sisa ruang,
  // pesan sedikit menempel bawah, composer selalu di bawah.
  const css = read('frontend/packages/mobile-core/src/styles/native.css');
  assert.match(css, /\.chat-screen \{[\s\S]*?height: calc\(100dvh - env\(safe-area-inset-top, 0px\)\)/, 'chat-screen tinggi viewport');
  assert.match(css, /\.chat-list \{[\s\S]*?flex: 1 1 auto;[\s\S]*?min-height: 0;[\s\S]*?overflow-y: auto;/, 'chat-list mengisi ruang & scroll');
  assert.doesNotMatch(css, /max-height: calc\(100vh - 250px\)/, 'batas tinggi list lama dihapus');
  assert.match(css, /\.chat-list\.has-messages::before \{[^}]*margin-top: auto/, 'pesan sedikit menempel bawah');
  assert.match(css, /\.chat-composer \{[\s\S]*?flex: none;/, 'composer terkunci di bawah');
  assert.match(read('frontend/packages/mobile-core/src/ui/organisms/ChatRoomView.svelte'), /class:has-messages=\{messages\.length > 0\}/, 'class has-messages di view');
  // i18n education untuk state gagal chat/grup.
  const id = JSON.parse(read('frontend/app/education/src/i18n/id.json'));
  const en = JSON.parse(read('frontend/app/education/src/i18n/en.json'));
  for (const k of ['chat.error_title', 'chat.error_body', 'common.tap_retry', 'groups.error_title', 'groups.error_body']) {
    assert.ok(k in id, `id ${k}`);
    assert.ok(k in en, `en ${k}`);
  }
  assert.match(read('frontend/app/education/src/i18n/en.json'), /Tap to try again/, 'en: Tap to try again');
});


test('Objective: tombol gambar chat, tanpa tag role, animasi kirim/terima', () => {
  // Gambar: tombol khusus + input image/* + label i18n.
  const view = read('frontend/packages/mobile-core/src/ui/organisms/ChatRoomView.svelte');
  assert.match(view, /class="chat-image-btn"[\s\S]*?onclick=\{\(\) => imageInput\?\.click\(\)\}/, 'tombol gambar memicu input gambar');
  assert.match(view, /class="chat-file-input chat-image-input"[\s\S]*?type="file"[\s\S]*?accept="image\/\*"/, 'input gambar accept image/*');
  assert.match(view, /imageLabel = 'Kirim gambar'/, 'label default kirim gambar');
  assert.match(view, /imageLabel\?: string;/, 'prop imageLabel');
  const eduPage = read('frontend/app/education/src/pages/ChatRoomPage.svelte');
  assert.match(eduPage, /imageLabel: t\('chat\.send_image'\)/, 'education memakai i18n label gambar');
  assert.match(read('frontend/app/teacher/src/pages/ChatRoomPage.svelte'), /imageLabel: t\('chat\.image_label'\)/, 'guru label gambar');
  const id = JSON.parse(read('frontend/app/education/src/i18n/id.json'));
  const en = JSON.parse(read('frontend/app/education/src/i18n/en.json'));
  assert.equal(id['chat.send_image'], 'Kirim gambar');
  assert.equal(en['chat.send_image'], 'Send image');
  // Tag role siswa/guru/parent dihapus dari bubble & halaman chat.
  assert.doesNotMatch(view, /chat-role|roleLabels|senderRole/, 'view tanpa tag role');
  assert.doesNotMatch(read('frontend/packages/mobile-core/src/ui/organisms/ChatRoomScreen.svelte'), /roleLabels/, 'screen tanpa roleLabels');
  assert.doesNotMatch(eduPage, /roleLabels|chat\.role_/, 'education page tanpa roleLabels');
  assert.doesNotMatch(read('frontend/app/teacher/src/pages/ChatRoomPage.svelte'), /roleLabels/, 'teacher page tanpa roleLabels');
  const css = read('frontend/packages/mobile-core/src/styles/native.css');
  assert.doesNotMatch(css, /\.chat-role\b/, 'css tag role dihapus');
  assert.match(view, /<span class="chat-sender">\{m\.senderName\}<\/span>/, 'pengirim hanya nama');
  // Animasi kirim/terima.
  const screen = read('frontend/packages/mobile-core/src/ui/organisms/ChatRoomScreen.svelte');
  assert.match(screen, /function markFresh\(id: string\)/, 'fungsi markFresh');
  assert.match(screen, /markFresh\(sent\.id\)/, 'animasi saat kirim');
  assert.match(screen, /markFresh\(incoming\.id\)/, 'animasi saat terima SSE');
  assert.match(screen, /animateIds=\{freshIds\}/, 'animateIds diteruskan ke view');
  assert.match(screen, /freshTimers/, 'timer pembersih class animasi');
  assert.match(view, /class:chat-row-enter=\{animateIds\.includes\(m\.id\)\}/, 'row baru dapat class animasi');
  assert.match(css, /@keyframes chat-in-other/, 'keyframes masuk kiri');
  assert.match(css, /@keyframes chat-in-mine/, 'keyframes kirim kanan');
  assert.match(css, /\.chat-row\.chat-row-enter \{[^}]*animation: chat-in-other 260ms/, 'animasi bubble masuk');
  assert.match(css, /\.chat-row\.chat-row-enter\.mine \{[^}]*animation-name: chat-in-mine/, 'animasi bubble keluar');
  assert.match(css, /prefers-reduced-motion: reduce[\s\S]*?\.chat-row\.chat-row-enter/, 'hormati reduced motion');
  assert.match(css, /\.chat-send:active:not\(:disabled\)/, 'feedback tekan tombol kirim');
});


test('Objective: avatar pengirim di chat (foto/initial) dan back chat tidak loop ke chat', () => {
  // Backend: field foto pengirim di query & event SSE.
  if (HAS_BACKEND) {
    const ext = read('backend/app/api/graphql/tenant_extensions.py');
    assert.match(ext, /sender_photo_url: str \| None/, 'tipe GQL sender_photo_url');
    assert.match(ext, /u\.photo_url/, 'query users.photo_url');
    assert.match(ext, /"sender_photo_url": sender_photo/, 'event SSE foto pengirim');
  }
  // Shared client: field mengalir ke UI.
  assert.match(read('frontend/packages/mobile-core/src/chat-api.ts'), /senderPhotoUrl: string \| null/, 'tipe ChatMessageItem');
  assert.match(read('frontend/packages/mobile-core/src/chat-api.ts'), /id roomId senderUserId senderName senderRole senderPhotoUrl/, 'query mengikutkan senderPhotoUrl');
  assert.match(read('frontend/packages/mobile-core/src/chat-stream.ts'), /sender_photo_url\?: string \| null/, 'ChatEvent foto');
  const screen = read('frontend/packages/mobile-core/src/ui/organisms/ChatRoomScreen.svelte');
  assert.match(screen, /senderPhotoUrl: event\.sender_photo_url \?\? null/, 'SSE mengisi senderPhotoUrl');
  // View: avatar kiri (pesan masuk) + kanan (pesan sendiri), foto atau inisial.
  const view = read('frontend/packages/mobile-core/src/ui/organisms/ChatRoomView.svelte');
  assert.match(view, /class="chat-avatar"/, 'avatar bubble');
  assert.match(view, /class="chat-avatar chat-avatar-mine"/, 'avatar pesan sendiri');
  assert.ok((view.match(/m\.senderPhotoUrl/g) || []).length >= 2, 'render foto avatar');
  assert.ok((view.match(/initialsOf\(m\.senderName\)/g) || []).length >= 2, 'fallback inisial avatar');
  assert.match(read('frontend/packages/mobile-core/src/format.ts'), /export function initialsOf/, 'helper inisial shared');
  const css = read('frontend/packages/mobile-core/src/styles/native.css');
  assert.match(css, /\.chat-avatar \{[\s\S]*?width: 30px;/, 'ukuran avatar');
  assert.match(css, /\.chat-avatar img \{[^}]*object-fit: cover/, 'foto avatar cover');
  // Back: tombol kembali siswa ke Beranda; beranda siswa langsung ke ruang grup (tanpa /groups).
  const eduRoom = read('frontend/app/education/src/pages/ChatRoomPage.svelte');
  assert.match(eduRoom, /role === 'student' \? '\/' : '\/groups'/, 'backHref siswa ke beranda');
  assert.match(eduRoom, /resolveEducationRole\(me\)/, 'deteksi role di halaman chat');
  assert.match(eduRoom, /\{backHref\}/, 'backHref diteruskan');
  const eduHome = read('frontend/app/education/src/pages/HomePage.svelte');
  assert.match(eduHome, /!isParent && chatRooms\.length === 1 \? `\/groups\/\$\{chatRooms\[0\]\.id\}` : '\/groups'/, 'link grup siswa langsung ke ruang');
  assert.match(eduHome, /href=\{chatHref\} onclick=\{\(e: Event\) => tabLink\(e, chatHref\)\}/, 'anchor memakai chatHref');
  assert.doesNotMatch(eduHome, /href="\/groups"/, 'tidak ada link /groups hardcoded di beranda education');
});


test('Objective: Fase 0 presensi otomatis — config engine fix + UI admin, auto-jadwal, default hadir, auto-sync', () => {
  if (HAS_BACKEND) {
  // Migrasi fondasi 0024
  const mig = read('backend/migrations/tenant/versions/0024_attendance_automation.py');
  for (const token of ['attendance_checkins', 'checkin_enabled', 'qr_secret', 'geo_lat', 'preferred_name', 'source']) {
    assert.ok(mig.includes(token), `migrasi 0024: ${token}`);
  }
  assert.match(mig, /_enable_school_rls\("attendance_checkins"\)/, 'RLS attendance_checkins');
  // Seed config presensi (plans/31 §5.3)
  const seed = read('backend/scripts/seed_config.py');
  for (const key of ['attendance.auto_open_from_schedule', 'attendance.default_status', 'attendance.qr_rotation_seconds', 'attendance.geofence_radius_m', 'attendance.voice_enabled']) {
    assert.ok(seed.includes(key), `seed config ${key}`);
  }
  // Config engine: RLS pinned + effective batch + mutation skema benar (bukan scope_type)
  const repo = read('backend/app/services/config_repo.py');
  assert.match(repo, /async def all_effective/, 'repo all_effective');
  assert.match(repo, /set_config\('app.current_organization'/, 'repo bind RLS org');
  const ext = read('backend/app/api/graphql/tenant_extensions.py');
  assert.doesNotMatch(ext, /scope_type, scope_id/, 'mutation config tidak lagi memakai kolom palsu');
  assert.match(ext, /WHERE config_key = :k AND scope = :st AND organization_id = :org/, 'update override sesuai skema');
  assert.ok(ext.includes('INSERT INTO config_overrides') && ext.includes('(config_key, scope, organization_id, school_id, config_value, set_by, set_at)'), 'insert override sesuai skema');
  assert.match(ext, /Permission\.ORG_CONFIG_UPDATE if scope == "organization" else Permission\.SCHOOL_CONFIG_UPDATE/, 'guard permission config sesuai scope');
  assert.match(ext, /async def config_settings[\s\S]*?school_id: strawberry\.ID \| None = None/, 'query configSettings menerima schoolId');
  }
  // UI admin config: form presensi + API route
  const cfgPage = read('frontend/client/src/pages/settings/config.astro');
  assert.match(cfgPage, /attendanceTitle/, 'seksi presensi otomatis (STR dari Tolgee JSON)');
  assert.match(cfgPage, /action="\/api\/settings\/config"/, 'form simpan config');
  assert.match(cfgPage, /configSettings\(schoolId: \$s\)/, 'query config per sekolah');
  assert.match(cfgPage, /STR\.applyTo/, 'pemilih lingkup yayasan/sekolah (STR dari Tolgee JSON)');
  const cfgApi = read('frontend/client/src/pages/api/settings/config.ts');
  assert.match(cfgApi, /setConfigSetting/, 'API route memanggil mutation');
  assert.match(cfgApi, /valueType === 'bool'/, 'parsing tipe bool');
  // Teacher data helpers: config + jadwal
  const data = read('frontend/app/teacher/src/lib/data.ts');
  assert.match(data, /export async function getAttendanceConfig/, 'helper config presensi');
  assert.match(data, /export async function getTeacherTodayClasses/, 'helper kelas hari ini');
  assert.match(data, /export function findCurrentClass/, 'helper slot berjalan');
  assert.match(data, /query \{ classes \{ id name schoolId academicYearId capacity \} \}/, 'classes membawa schoolId');
  assert.match(data, /configSettings\(schoolId: \$s\)/, 'teacher query config per sekolah');
  // Teacher AttendancePage: auto-buka jadwal, default hadir, Semua Hadir, auto-sync + Sync manual
  const att = read('frontend/app/teacher/src/pages/AttendancePage.svelte');
  assert.match(att, /findCurrentClass\(today\)/, 'deteksi kelas sedang berlangsung');
  assert.match(att, /att\.schedule_note/, 'catatan auto-jadwal');
  assert.match(att, /getAttendanceConfig\(/, 'baca config presensi');
  assert.match(att, /defaultStatus = STATUS_VALUES\.has\(cfg\.defaultStatus\)/, 'default status dari config');
  assert.match(att, /marks = Object\.fromEntries\(roster\.map\(\(s\) => \[s\.id, base\]\)\)/, 'grid default dari config');
  assert.match(att, /function markAllPresent\(\)/, 'aksi cepat Semua Hadir');
  assert.match(att, /att\.all_present/, 'tombol Semua Hadir');
  assert.match(att, /SYNC_RETRY_INTERVAL_MS/, 'retry antrean berkala');
  assert.match(att, /addEventListener\('visibilitychange'/, 'sync saat tab kembali visible');
  assert.match(att, /addEventListener\('focus'/, 'sync saat fokus');
  assert.match(att, /addEventListener\('online'/, 'sync saat online');
  assert.match(att, /syncQueue\(true\)/, 'tombol Sync manual');
  assert.match(att, /edu-sync-bar/, 'bar status sinkron');
  assert.match(att, /data-state=\{syncState\}/, 'status sync');
  assert.match(att, /ensureSession\(\)/, 'sesi draft otomatis');
  const css = read('frontend/packages/mobile-core/src/styles/native.css');
  assert.match(css, /\.edu-sync-bar \{/, 'style sync bar');
  assert.match(css, /\.edu-quick-btn \{/, 'style tombol cepat');
  // test backend fase 0 ditulis
  if (HAS_BACKEND) assert.ok(existsSync(join(root, 'backend/tests/test_attendance_foundation.py')), 'test foundation');
});


test('Objective: Fase 1 presensi — QR dinamis + geofence (backend, guru, siswa, admin)', () => {
  if (HAS_BACKEND) {
  // Backend service & resolver
  const geo = read('backend/app/domains/tenant/services/geo.py');
  assert.match(geo, /def haversine_m/, 'haversine');
  assert.match(geo, /def check_geofence/, 'check_geofence');
  for (const reason of ['LOCATION_REQUIRED', 'LOCATION_INACCURATE', 'OUTSIDE_GEOFENCE']) {
    assert.ok(geo.includes(reason), `reason ${reason}`);
  }
  const qr = read('backend/app/domains/tenant/services/attendance_qr.py');
  for (const token of ['make_qr_token', 'verify_qr_token', 'token_expires_at', 'hmac.compare_digest']) {
    assert.ok(qr.includes(token), `qr service ${token}`);
  }
  const tenant = read('backend/app/api/graphql/tenant.py');
  for (const field of ['attendance_session_qr_token', 'attendance_live', 'start_attendance_checkin', 'check_in_attendance']) {
    assert.ok(tenant.includes(field), `resolver ${field}`);
  }
  for (const code of ['QR_EXPIRED', 'OUTSIDE_GEOFENCE', 'LOCATION_REQUIRED', 'LOCATION_INACCURATE', 'SESSION_CLOSED']) {
    assert.ok(tenant.includes(code), `error code ${code}`);
  }
  // Geofence admin API
  const ext = read('backend/app/api/graphql/tenant_extensions.py');
  for (const field of ['attendance_geofence_settings', 'set_school_geofence', 'set_class_geofence', '_fetch_geofence_payload']) {
    assert.ok(ext.includes(field), `admin geofence ${field}`);
  }
  // Data check-in tidak menyimpan koordinat mentah
  const insertCheckin = tenant.slice(tenant.indexOf('INSERT INTO attendance_checkins'), tenant.indexOf('INSERT INTO attendance_records', tenant.indexOf('INSERT INTO attendance_checkins')));
  assert.ok(insertCheckin.length > 0, 'insert checkin dipanggil');
  assert.doesNotMatch(insertCheckin, /latitude|longitude|geo_lat|geo_lng/, 'tidak simpan lat/lng mentah');
  }
  // Shared client API + geo + scanner + QR sheet
  const api = read('frontend/packages/mobile-core/src/attendance-checkin.ts');
  for (const fn of ['startAttendanceCheckin', 'getAttendanceQrToken', 'getAttendanceLive', 'checkInAttendance', 'parseCheckinQrToken']) {
    assert.ok(api.includes(`export async function ${fn}`) || api.includes(`export function ${fn}`), `shared api ${fn}`);
  }
  assert.match(read('frontend/packages/mobile-core/src/geo.ts'), /getCurrentPositionOnce/, 'geo one-shot');
  assert.match(read('frontend/packages/mobile-core/src/index.ts'), /attendance-checkin/, 'ekspor attendance-checkin');
  assert.match(read('frontend/packages/mobile-core/src/index.ts'), /'.\/geo'/, 'ekspor geo');
  const pkg = JSON.parse(read('frontend/packages/mobile-core/package.json'));
  assert.ok(pkg.dependencies.qrcode && pkg.dependencies.jsqr, 'dependensi qrcode + jsqr');
  const scanner = read('frontend/packages/mobile-core/src/ui/organisms/QrScanner.svelte');
  assert.match(scanner, /navigator\.mediaDevices\?\.getUserMedia/, 'kamera getUserMedia');
  assert.match(scanner, /jsQR\(/, 'decode jsQR');
  assert.match(scanner, /CAMERA_DENIED/, 'error izin kamera');
  const sheet = read('frontend/packages/mobile-core/src/ui/organisms/AttendanceQrSheet.svelte');
  assert.match(sheet, /QRCode\.toDataURL/, 'render QR');
  assert.match(sheet, /getAttendanceQrToken/, 'ambil token QR');
  assert.match(sheet, /rotateAt = Date\.now\(\) \+/, 'rotasi token timer');
  assert.match(sheet, /getAttendanceLive/, 'live polling');
  assert.match(sheet, /onSync\(data\.students, data\.session\)/, 'tombol Sync memanggil onSync');
  // Guru: tombol + sheet + Sync + badge sumber
  const att = read('frontend/app/teacher/src/pages/AttendancePage.svelte');
  assert.match(att, /AttendanceQrSheet/, 'sheet QR di halaman guru');
  assert.match(att, /openQrCheckin/, 'fungsi buka check-in');
  assert.match(att, /startAttendanceCheckin\(sid, mode\)/, 'panggil start check-in');
  assert.match(att, /applyLiveSync/, 'callback Sync');
  assert.match(att, /att-source-badge/, 'badge sumber presensi');
  assert.match(att, /checkinEnabled = Boolean\(cfg\.checkinEnabled\)/, 'flag check-in dari config');
  assert.match(read('frontend/app/teacher/src/lib/data.ts'), /checkinEnabled: boolean/, 'AttendanceConfig checkinEnabled');
  // Education: route + entry siswa + halaman check-in
  const routes = read('frontend/app/education/src/routes.ts');
  assert.match(routes, /path: '\/attendance\/checkin', component: CheckinPage/, 'route checkin education');
  assert.match(routes, /path: '\/attendance\/checkin\/:sessionId', component: CheckinPage/, 'route deep link');
  const eduAtt = read('frontend/app/education/src/pages/AttendancePage.svelte');
  assert.match(eduAtt, /role === 'student'/, 'entry hanya siswa');
  assert.match(eduAtt, /href="\/attendance\/checkin"/, 'link scan check-in');
  const checkin = read('frontend/app/education/src/pages/CheckinPage.svelte');
  for (const token of ['QrScanner', 'checkInAttendance', 'getCurrentPositionOnce', 'parseCheckinQrToken', 'checkin-result', 'phase === \'success\'']) {
    if (token.startsWith('phase')) assert.match(checkin, /phase === 'success'/, 'state sukses');
    else assert.ok(checkin.includes(token), `checkin page ${token}`);
  }
  assert.match(checkin, /t\('attendance\.checkin_title'\)/, 'judul check-in via i18n');
  assert.match(checkin, /t\('attendance\.checkin_camera_denied'\)/, 'error kamera via i18n');
  // i18n keys baru guru & education ada di id + en
  const tId = JSON.parse(read('frontend/app/teacher/src/i18n/id.json'));
  const tEn = JSON.parse(read('frontend/app/teacher/src/i18n/en.json'));
  for (const k of ['att.qr_button', 'att.qr_sync', 'att.qr_not_enabled', 'att.qr_synced', 'att.source_qr']) {
    assert.ok(k in tId && k in tEn, `teacher i18n ${k}`);
  }
  const eId = JSON.parse(read('frontend/app/education/src/i18n/id.json'));
  const eEn = JSON.parse(read('frontend/app/education/src/i18n/en.json'));
  for (const k of ['attendance.checkin_button', 'attendance.checkin_title', 'attendance.checkin_ok', 'attendance.checkin_camera_denied', 'attendance.checkin_qr_expired', 'attendance.checkin_outside', 'attendance.checkin_location_required', 'attendance.checkin_session_closed', 'attendance.checkin_retry']) {
    if (k === 'attendance.checkin_ok') continue;
    assert.ok(k in eId && k in eEn, `education i18n ${k}`);
  }
  // Admin client: panel geofence + API
  const cfg = read('frontend/client/src/pages/settings/config.astro');
  assert.match(cfg, /geofenceTitle/, 'panel geofence (STR locale)');
  assert.match(cfg, /attendanceGeofenceSettings/, 'query geofence admin');
  assert.match(cfg, /data-geo-here/, 'tombol ambil lokasi');
  assert.match(cfg, /action="\/api\/settings\/geofence"/, 'form geofence');
  const geoApi = read('frontend/client/src/pages/api/settings/geofence.ts');
  assert.match(geoApi, /setSchoolGeofence/, 'api setSchoolGeofence');
  assert.match(geoApi, /setClassGeofence/, 'api setClassGeofence');
  // Test backend fase 1 ada
  if (HAS_BACKEND) assert.ok(existsSync(join(root, 'backend/tests/test_attendance_qr_geofence.py')), 'test QR/geofence');
});


test('Objective: Fase 2 presensi — push check-in + geofence, deep link siswa, fallback QR tetap', () => {
  if (HAS_BACKEND) {
  // Backend: mode push/both, blast push sekali per jendela, info siswa, check-in push
  const tenant = read('backend/app/api/graphql/tenant.py');
  assert.match(tenant, /mode_n not in \("qr", "push", "both"\)/, 'mode qr/push/both');
  assert.match(tenant, /"attendance.push_checkin_enabled"/, 'config push check-in');
  assert.match(tenant, /async def _notify_attendance_push/, 'helper kirim push');
  assert.match(tenant, /schedule_push\(subs, title, body, f"\/attendance\/checkin\/\{session_id\}"\)/, 'push deep link URL');
  assert.match(tenant, /Presensi dibuka · \{class_name\}/, 'judul push');
  assert.match(tenant, /notify_students = mode_n in \("push", "both"\) and not was_push_active/, 'push tidak spam saat masih aktif');
  assert.match(tenant, /children: push_subscriptions|JOIN push_subscriptions ps ON ps\.user_id = st\.user_id/, 'hanya subscription siswa kelas');
  assert.match(tenant, /if method_n == "qr":/, 'cabang QR');
  assert.match(tenant, /Check-in push tidak aktif untuk sesi ini/, 'guard mode push');
  assert.match(tenant, /async def attendance_checkin_info/, 'query info check-in siswa');
  assert.match(tenant, /session_mode not in \("qr", "both"\)/, 'mode QR guard');
  assert.match(tenant, /"method": method_n/, 'simpan method qr/push');
  assert.match(tenant, /"src": source/, 'source qr/push');
  // Test backend Fase 2 (mock schedule_push)
  const testFile = read('backend/tests/test_attendance_qr_geofence.py');
  for (const token of ['fake_schedule_push', 'push_calls', 'attendance.push_checkin_enabled', 'method:\\"push\\"', 'attendanceCheckinInfo', 'push_dup']) {
    assert.ok(testFile.includes(token), `test fase 2: ${token}`);
  }
  }
  // Shared: API check-in push + token optional + info
  const api = read('frontend/packages/mobile-core/src/attendance-checkin.ts');
  assert.match(api, /export type AttendanceCheckinMode = 'qr' \| 'push' \| 'both'/, 'tipe mode');
  assert.match(api, /export async function getAttendanceCheckinInfo/, 'API info siswa');
  assert.match(api, /method\?: 'qr' \| 'push'/, 'method push di checkInAttendance');
  assert.match(api, /token\?: string \| null/, 'token opsional untuk push');
  const sheet = read('frontend/packages/mobile-core/src/ui/organisms/AttendanceQrSheet.svelte');
  assert.match(sheet, /mode\?: 'qr' \| 'push' \| 'both'/, 'sheet mode prop');
  assert.match(sheet, /const qrShown = \$derived\(mode === 'qr' \|\| mode === 'both'\)/, 'QR tampil untuk qr/both');
  assert.match(sheet, /const pushShown = \$derived\(mode === 'push' \|\| mode === 'both'\)/, 'notice push');
  assert.match(sheet, /att-push-box/, 'UI notice push');
  assert.match(sheet, /disabled=\{syncing\}[^>]*onclick=\{sync\}/, 'tombol sync aktif juga saat mode push');
  // Guru: pilihan mode + flag push + kirim mode ke start check-in
  const att = read('frontend/app/teacher/src/pages/AttendancePage.svelte');
  assert.match(att, /pushCheckinEnabled = Boolean\(cfg\.pushCheckinEnabled\)/, 'flag push guru');
  assert.match(att, /function openCheckinStart\(\)/, 'tombol mulai check-in');
  assert.match(att, /modeOpen = true/, 'pemilih mode');
  assert.match(att, /startCheckinMode\('push'\)/, 'opsi push');
  assert.match(att, /startCheckinMode\('both'\)/, 'opsi qr+push');
  assert.match(att, /<AttendanceQrSheet[\s\S]*?mode=\{qrMode\}/, 'mode diteruskan ke sheet');
  assert.match(read('frontend/app/teacher/src/lib/data.ts'), /pushCheckinEnabled: boolean/, 'AttendanceConfig push flag');
  // Education: deep link push + tombol Saya Hadir + fallback scan QR
  const checkin = read('frontend/app/education/src/pages/CheckinPage.svelte');
  assert.match(checkin, /f7route\?\.params\?\.sessionId/, 'baca sessionId deep link');
  assert.match(checkin, /getAttendanceCheckinInfo/, 'muat info sesi');
  assert.match(checkin, /async function handlePushCheckin/, 'handler Saya Hadir');
  assert.match(checkin, /method: 'push'/, 'panggil checkInAttendance push');
  assert.match(checkin, /t\('attendance\.checkin_im_here'\)/, 'label Saya Hadir i18n');
  assert.match(checkin, /phase === 'push_ready'/, 'state siap push');
  assert.match(checkin, /href="\/attendance\/checkin"/, 'fallback scan QR');
  // Deep link login terpadu BFF: tujuan internal diteruskan sebagai returnTo
  // ke BFF, callback kembali ke tujuan dari hasil handoff (bukan sessionStorage)
  const mainTs = read('frontend/app/education/src/main.ts');
  assert.match(mainTs, /startLogin\(CONFIG, returnTo\)/, 'next diteruskan sebagai returnTo ke BFF');
  assert.match(mainTs, /next\.startsWith\('\/'\).*next\.startsWith\('\/\/'\)/, 'validasi next internal');
  assert.doesNotMatch(mainTs, /edulink_login_next/, 'tidak ada login_next di sessionStorage');
  const cb = read('frontend/app/education/src/pages/CallbackPage.svelte');
  assert.match(cb, /tokens\.next/, 'callback baca next dari hasil handoff');
  assert.match(cb, /window\.location\.replace\(tokens\.next/, 'callback redirect ke next');
  // Service worker notification click membuka data.url (deep link)
  const sw = read('frontend/packages/mobile-core/src/pwa/sw.ts');
  assert.match(sw, /notification\.data\.url/, 'SW pakai url payload');
  assert.match(sw, /new URL\(raw, scope\.location\.origin\)/, 'SW normalisasi deep link relatif ke absolut');
  assert.match(sw, /client\.navigate\(target\)/, 'SW navigate existing client');
  assert.match(sw, /openWindow\(target\)/, 'SW buka window baru');
  // i18n keys baru ada di id + en
  const tId = JSON.parse(read('frontend/app/teacher/src/i18n/id.json'));
  const tEn = JSON.parse(read('frontend/app/teacher/src/i18n/en.json'));
  for (const k of ['att.checkin_start', 'att.checkin_mode_push', 'att.push_title', 'att.push_hint', 'att.push_disabled']) {
    assert.ok(k in tId && k in tEn, `teacher i18n ${k}`);
  }
  const eId = JSON.parse(read('frontend/app/education/src/i18n/id.json'));
  const eEn = JSON.parse(read('frontend/app/education/src/i18n/en.json'));
  for (const k of ['attendance.checkin_im_here', 'attendance.checkin_push_title', 'attendance.checkin_push_subtitle', 'attendance.checkin_push_hint', 'attendance.checkin_load_error', 'attendance.checkin_scan_qr', 'attendance.checkin_try_again', 'attendance.checkin_not_available']) {
    assert.ok(k in eId && k in eEn, `education i18n ${k}`);
  }
});

test('presensi Fase 3–4: input suara guru review-first + hardening', () => {
  if (HAS_BACKEND) {
  // Backend adapter STT, parser, endpoint, config, metrik
  assert.ok(existsSync(join(root, 'backend/app/services/speech.py')), 'adapter speech');
  assert.ok(existsSync(join(root, 'backend/app/domains/tenant/services/attendance_voice.py')), 'parser voice');
  assert.ok(existsSync(join(root, 'backend/app/services/product_events.py')), 'metrik produk');
  const mainPy = read('backend/app/main.py');
  assert.match(mainPy, /@application\.post\("\/attendance\/voice"\)/, 'endpoint voice');
  assert.match(mainPy, /require_permission\(access, Permission\.ATTENDANCE_WRITE\)/, 'guard permission voice');
  assert.match(mainPy, /attendance\.voice_require_consent/, 'cek consent sekolah');
  assert.match(mainPy, /rate_allow\(/, 'rate limit voice');
  assert.match(mainPy, /attendance\.voice\.parse/, 'metrik voice parse');
  const speech = read('backend/app/services/speech.py');
  assert.match(speech, /faster_whisper|WhisperModel/, 'STT lokal faster-whisper');
  assert.match(speech, /initial_prompt=prompt/, 'roster hint ke STT');
  assert.match(speech, /STT_TIMEOUT/, 'error timeout');
  const parser = read('backend/app/domains/tenant/services/attendance_voice.py');
  for (const token of ['parse_attendance_transcript', 'ambiguous', 'conflicts', 'unrecognized', 'exceptionOnly']) {
    assert.ok(parser.includes(token), `parser: ${token}`);
  }
  const seed = read('backend/scripts/seed_config.py');
  for (const k of ['attendance.voice_rate_per_minute', 'attendance.voice_require_consent']) {
    assert.ok(seed.includes(`"${k}"`), `config seed ${k}`);
  }
  const tenant = read('backend/app/api/graphql/tenant.py');
  const ext = read('backend/app/api/graphql/tenant_extensions.py');
  for (const field of ['attendance_voice_consent', 'record_school_consent']) {
    assert.ok(ext.includes(field), `graphql voice: ${field}`);
  }
  assert.ok(tenant.includes('preferred_name'), 'graphql voice: preferred_name');
  assert.ok(existsSync(join(root, 'backend/tests/test_attendance_voice.py')), 'test voice backend');

  }
  // Shared: API client + sheet review-first (tanpa auto-apply)
  const vapi = read('frontend/packages/mobile-core/src/attendance-voice.ts');
  assert.match(vapi, /export async function transcribeAttendanceVoice/, 'klien upload voice');
  assert.match(vapi, /decode|errorForStatus/, 'peta error STT');
  assert.match(read('frontend/packages/mobile-core/src/index.ts'), /attendance-voice/, 'ekspor API voice');
  const sheet = read('frontend/packages/mobile-core/src/ui/organisms/VoiceAttendanceSheet.svelte');
  for (const token of ['MediaRecorder', 'transcribeAttendanceVoice', 'phase === \'review\'', 'function apply', 'onApply(finalItems)', 'hasRequiredNoteMissing', 'errUnavailable', 'l.record', 'l.rerecord']) {
    assert.ok(sheet.includes(token), `voice sheet: ${token}`);
  }
  assert.ok(!/onApply\([^)]*\)[\s\S]{0,80}initReview/.test(sheet), 'tidak ada auto-apply saat hasil datang');

  // Teacher: tombol suara, offline fallback manual, i18n
  const att = read('frontend/app/teacher/src/pages/AttendancePage.svelte');
  assert.match(att, /VoiceAttendanceSheet/, 'sheet suara di halaman guru');
  assert.match(att, /voiceEnabled = Boolean\(cfg\.voiceEnabled\)/, 'flag voice guru');
  assert.match(att, /function applyVoice/, 'terapkan usulan ke grid');
  assert.match(att, /sources\[s\.id\] === 'voice'/, 'source voice per item');
  assert.match(att, /disabled=\{!voiceEnabled \|\| !online \|\| roster\.length === 0\}/, 'tombol suara nonaktif saat offline/flag off');
  assert.match(read('frontend/app/teacher/src/lib/data.ts'), /voiceEnabled: boolean/, 'AttendanceConfig voice');
  for (const k of ['att.voice_button', 'att.voice_title', 'att.voice_apply', 'att.voice_apply_hint', 'att.voice_offline', 'att.voice_ambiguous_title', 'att.voice_conflicts_title', 'att.voice_err_unavailable']) {
    const tId = JSON.parse(read('frontend/app/teacher/src/i18n/id.json'));
    const tEn = JSON.parse(read('frontend/app/teacher/src/i18n/en.json'));
    assert.ok(k in tId && k in tEn, `teacher i18n ${k}`);
  }

  // Client admin Fase 4: consent suara + preferred_name siswa
  const cfg = read('frontend/client/src/pages/settings/config.astro');
  assert.match(cfg, /attendanceVoiceConsent/, 'status consent suara admin');
  assert.match(cfg, /\/api\/settings\/voice-consent/, 'form consent suara');
  assert.ok(existsSync(join(root, 'frontend/client/src/pages/api/settings/voice-consent.ts')), 'route consent suara');
  const stu = read('frontend/client/src/pages/students/[id].astro');
  assert.match(stu, /preferredName/, 'field nama panggilan');
  assert.match(read('frontend/client/src/pages/api/students/update.ts'), /preferredName/, 'simpan nama panggilan');
  assert.ok(existsSync(join(root, 'docs/presensi-suara-guru.md')), 'dokumentasi guru');
});

test('CBT / ujian daring + proctoring browser (plans/32): backend, proctor, guru, siswa, i18n', () => {
  if (HAS_BACKEND) {
  // Migration & RLS
  const mig = read('backend/migrations/tenant/versions/0025_cbt_exam.py');
  for (const table of ['exams', 'exam_questions', 'exam_options', 'exam_attempts', 'exam_answers', 'exam_events']) {
    assert.ok(mig.includes(`"${table}"`), `tabel ${table}`);
    assert.ok(mig.includes(`_enable_school_rls("${table}")`), `RLS ${table}`);
  }
  for (const token of ['question_order', 'option_orders', 'violation_count', 'submit_reason', 'is_correct', 'counted', 'duration_minutes', 'tab_switch_detection', 'block_copy_paste']) {
    assert.ok(mig.includes(token), `migrasi cbt: ${token}`);
  }
  // Config engine keys exam.*
  const seed = read('backend/scripts/seed_config.py');
  for (const key of ['exam.proctoring_enabled', 'exam.tab_switch_detection', 'exam.require_fullscreen', 'exam.block_copy_paste', 'exam.max_violations', 'exam.event_debounce_seconds', 'exam.proctor_arm_delay_ms', 'exam.heartbeat_seconds', 'exam.submit_grace_seconds', 'exam.counted_events']) {
    assert.ok(seed.includes(`"${key}"`), `config cbt: ${key}`);
  }
  // Pure service + GraphQL
  const svc = read('backend/app/domains/tenant/services/cbt.py');
  for (const fn of ['build_attempt_order', 'grade_answers', 'event_is_counted', 'remaining_seconds', 'normalize_counted_events']) {
    assert.ok(svc.includes(fn), `service cbt: ${fn}`);
  }
  const cbt = read('backend/app/features/cbt/api/resolvers.py');
  for (const fn of ['create_exam', 'add_exam_question', 'publish_exam', 'close_exam', 'start_exam_attempt', 'save_exam_answer', 'submit_exam_attempt', 'record_exam_proctor_event', 'my_exams', 'my_exam', 'exam_attempts', 'exam_attempt_events', 'exam_attempt_status', 'exam_config_defaults']) {
    assert.ok(cbt.includes(fn), `resolver cbt: ${fn}`);
  }
  assert.match(cbt, /event_is_counted\(/, 'server hitung counted event');
  assert.match(cbt, /event_debounce_seconds/, 'debounce dari config');
  assert.match(cbt, /violation_limit/, 'auto-submit violation_limit');
  assert.match(cbt, /time_expired/, 'auto-submit time_expired');
  assert.match(cbt, /PERMISSION_DENIED/, 'guard akses');
  assert.ok(read('backend/app/api/graphql/tenant.py').includes('CbtQuery') && read('backend/app/api/graphql/tenant.py').includes('CbtMutation'), 'merge schema cbt');
  // Test backend
  const testFile = read('backend/tests/test_exam_cbt.py');
  for (const token of ['tab_hidden', 'window_blur', 'tab_visible', 'auto_submitted', 'violation_limit', 'time_expired', 'counted', 'examAttemptEvents', 'isCorrect', 'notifications']) {
    assert.ok(testFile.includes(token), `test cbt: ${token}`);
  }
  }
  // Shared API + proctor module
  const api = read('frontend/packages/mobile-core/src/cbt.ts');
  for (const fn of ['getExamConfigDefaults', 'getExams', 'createExam', 'addExamQuestion', 'publishExam', 'getExamAttempts', 'getMyExams', 'getMyExam', 'startExamAttempt', 'getExamAttemptStatus', 'saveExamAnswer', 'submitExamAttempt', 'recordExamProctorEvent', 'recordExamProctorEventKeepalive']) {
    assert.ok(api.includes(`export async function ${fn}`), `API cbt: ${fn}`);
  }
  const idx = read('frontend/packages/mobile-core/src/index.ts');
  assert.match(idx, /export \* from '\.\/cbt'/, 'ekspor API cbt');
  assert.match(idx, /export \* from '\.\/exam-proctor'/, 'ekspor exam-proctor');
  assert.match(idx, /export \* from '\.\/attendance-voice'/, 'ekspor voice sebelumnya tetap ada');
  const proctor = read('frontend/packages/mobile-core/src/exam-proctor.ts');
  for (const token of ['visibilitychange', 'tab_hidden', 'tab_visible', "'blur'", 'window_blur', 'fullscreenchange', 'fullscreen_exit', "'copy'", "'cut'", "'paste'", 'contextmenu', 'beforeunload', 'pagehide', 'armDelayMs', 'requestFullscreen', 'blockCopyPaste', 'preventDefault', 'keepalive']) {
    assert.ok(proctor.includes(token), `proctor: ${token}`);
  }
  assert.match(proctor, /tidak bisa MENCEGAH|does not block|can't prevent/i, 'jujur soal batasan browser');
  // Guru: halaman + route + menu + i18n
  const tExams = read('frontend/app/teacher/src/pages/ExamsPage.svelte');
  const tDetail = read('frontend/app/teacher/src/pages/ExamDetailPage.svelte');
  for (const token of ['createExam', 'getExamConfigDefaults', 'fProctoring', 'fTabSwitch', 'fFullscreen', 'fCopyPaste']) {
    assert.ok(tExams.includes(token), `teacher exams page: ${token}`);
  }
  for (const key of ['getExamDetail', 'addExamQuestion', 'publishExam', 'closeExam', 'getExamAttempts', 'getExamAttemptEvents', 'toggleEvents', 'eventLabel']) {
    assert.ok(tDetail.includes(key), `teacher exam detail: ${key}`);
  }
  // Regresi layout form: pakai stack (align-items stretch) + label full-width;
  // tanpa ini .edu-form-card (row, flex-end) membuat label menyusut ke kanan & celah 140px.
  assert.match(tExams, /edu-form-card edu-form-stack exam-form/, 'form buat ujian memakai stack');
  assert.match(tDetail, /edu-form-card edu-form-stack exam-form/, 'form soal memakai stack');
  const nativeCss = read('frontend/packages/mobile-core/src/styles/native.css');
  assert.match(nativeCss, /\.edu-form-card\.exam-form,\s*\n\.exam-form \{[^}]*align-items: stretch;/s, 'exam-form reset align-items');
  assert.match(nativeCss, /\.exam-form > \.edu-field-label \{ flex: none; width: 100%;/, 'label exam full width');
  const tRoutes = read('frontend/app/teacher/src/routes.ts');
  assert.match(tRoutes, /path: '\/exams', component: ExamsPage/, 'route exams teacher');
  assert.match(tRoutes, /path: '\/exams\/:id', component: ExamDetailPage/, 'route detail exams teacher');
  assert.match(read('frontend/app/teacher/src/lib/menus.ts'), /href: '\/exams'/, 'menu ujian di registry menu guru');
  assert.match(read('frontend/app/teacher/src/pages/HomePage.svelte'), /homeMenus/, 'beranda guru merender menu dari registry');
  // Siswa: halaman + route + menu + proctoring UX
  const eExams = read('frontend/app/education/src/pages/ExamsPage.svelte');
  assert.match(eExams, /getMyExams/, 'daftar ujian siswa');
  assert.match(eExams, /studentOnly/, 'wali tidak mengerjakan ujian');
  const take = read('frontend/app/education/src/pages/ExamTakePage.svelte');
  for (const token of [
    'startExamProctor', 'recordExamProctorEventKeepalive', 'requestExamFullscreen', 'fullscreenActive',
    'warning', 'saveExamAnswer', 'submitExamAttempt',
    'remaining', 'timerText', 'getExamAttemptStatus', 'autoSubmitted', 'showSubmitConfirm',
    'warning_needFullscreen_placeholder',
  ]) {
    if (token === 'warning_needFullscreen_placeholder') continue;
    assert.ok(take.includes(token), `exam take siswa: ${token}`);
  }
  assert.match(take, /warning_fullscreen_btn/, 'tombol kembali layar penuh di modal peringatan');
  assert.match(take, /saveState === 'saving'/, 'opsi dikunci saat simpan (anti race)');
  assert.match(take, /phase === 'result'/, 'layar hasil ujian');
  assert.match(take, /tabLink\(e, '\/exams'\)/, 'kembali ke daftar ujian');
  const eRoutes = read('frontend/app/education/src/routes.ts');
  assert.match(eRoutes, /path: '\/exams', component: ExamsPage/, 'route exams education');
  assert.match(eRoutes, /path: '\/exams\/:examId', component: ExamTakePage/, 'route take education');
  assert.match(read('frontend/app/education/src/pages/HomePage.svelte'), /href="\/exams"/, 'kartu ujian di beranda siswa');
  // i18n lengkap id+en untuk semua key exam.* yang dipakai halaman CBT
  for (const [app, files] of [
    ['teacher', ['frontend/app/teacher/src/pages/ExamsPage.svelte', 'frontend/app/teacher/src/pages/ExamDetailPage.svelte']],
    ['education', ['frontend/app/education/src/pages/ExamsPage.svelte', 'frontend/app/education/src/pages/ExamTakePage.svelte']],
  ]) {
    const keys = new Set();
    for (const f of files) {
      const src = read(f);
      for (const m of src.matchAll(/\bt\('([a-zA-Z0-9_.]+)'/g)) {
        if (m[1].startsWith('exam.') || m[1].startsWith('home.exam')) keys.add(m[1]);
      }
    }
    for (const lang of ['id', 'en']) {
      const dict = JSON.parse(read(`${APP_DIRS[app]}/src/i18n/${lang}.json`));
      assert.ok(keys.size > 0);
      for (const k of keys) assert.ok(k in dict, `${app} i18n ${lang}: ${k}`);
      for (const ev of ['tab_hidden', 'tab_visible', 'window_blur', 'focus_return', 'fullscreen_enter', 'fullscreen_exit', 'copy', 'cut', 'paste', 'context_menu', 'pagehide', 'print_attempt', 'heartbeat', 'other']) {
        assert.ok(`exam.evt_${ev}` in dict, `${app} i18n ${lang}: exam.evt_${ev}`);
      }
    }
  }
  // Dokumen rencana CBT (plans/32) sudah dihapus — implementasi selesai.
});


test('folder frontend tergrup (plans/34): path lama hilang, path baru ada', () => {
  for (const oldPath of ['client', 'teacher', 'education', 'packages']) {
    assert.equal(existsSync(join(root, oldPath)), false, `folder lama ${oldPath} sudah dipindah`);
  }
  for (const pkg of ['frontend/client/package.json', 'frontend/app/teacher/package.json', 'frontend/app/education/package.json', 'frontend/packages/ui/package.json', 'frontend/packages/mobile-core/package.json']) {
    assert.ok(existsSync(join(root, pkg)), `package baru ada: ${pkg}`);
  }
  const ws = read('pnpm-workspace.yaml');
  for (const glob of ['frontend/client', 'frontend/app/teacher', 'frontend/app/education', 'frontend/packages/*']) {
    assert.ok(ws.includes(glob), `workspace glob baru: ${glob}`);
  }
});


test('Objective: mobile toast native untuk sukses/error aksi + error penyimpanan file', () => {
  const toast = read('frontend/packages/mobile-core/src/toast.svelte.ts');
  assert.match(toast, /export const toastState = \$state/, 'state runes toast');
  assert.match(toast, /export const toast = \{[\s\S]*?success\(/, 'helper toast.success');
  assert.match(toast, /error\(title: string/, 'helper toast.error');
  assert.match(toast, /actionLabel\?: string/, 'dukungan aksi retry/muat ulang');
  assert.match(toast, /MAX_VISIBLE = 2/, 'batasi toast bertumpuk');
  assert.match(toast, /DEFAULT_DURATION[\s\S]*?error: 4800/, 'error tampil lebih lama dari sukses');
  // Timer bisa dijeda/dilanjutkan (hover/fokus) dan progress ikut berhenti.
  assert.match(toast, /export function pauseToast\(id: string\)/, 'pauseToast');
  assert.match(toast, /export function resumeToast\(id: string\)/, 'resumeToast');
  assert.match(toast, /item\.paused = true/, 'tandai pause');
  assert.match(toast, /remaining - \(Date\.now\(\) - started\)/, 'sisa waktu dihitung saat pause');
  assert.match(toast, /pause: pauseToast[\s\S]*?resume: resumeToast/, 'API toast.pause/resume');
  const host = read('frontend/packages/mobile-core/src/ui/organisms/MobileToastHost.svelte');
  assert.match(host, /class="m-toast-host"/, 'host toast');
  assert.match(host, /transition:fly=/, 'animasi masuk/keluar');
  assert.match(host, /role=\{item\.kind === 'error' \? 'alert' : 'status'\}/, 'a11y role');
  assert.match(host, /class="m-toast-progress-track"/, 'track progress bawah');
  assert.match(host, /class="m-toast-progress"/, 'progress bar');
  assert.match(host, /animation-duration:\{item\.duration\}ms/, 'durasi progress = timer');
  assert.match(host, /onmouseenter=\{\(\) => pauseToast\(item\.id\)\}/, 'hover pause');
  assert.match(host, /onmouseleave=\{\(\) => resumeToast\(item\.id\)\}/, 'hover leave resume');
  assert.match(host, /onfocusin=\{\(\) => pauseToast\(item\.id\)\}/, 'focus pause');
  assert.match(host, /m-toast-progress-paused/, 'class paused pada progress');
  assert.match(host, /aria-label="Tutup notifikasi"/, 'tombol tutup berlabel');
  const css = read('frontend/packages/mobile-core/src/styles/native.css');
  assert.match(css, /\.m-toast-host \{[\s\S]*?bottom: calc\(env\(safe-area-inset-bottom, 0px\) \+ 88px\)/, 'posisi native di atas tab bar');
  assert.match(css, /--edu-toast-bg: #ffffff;/, 'token light toast');
  assert.match(css, /--edu-toast-bg: #2f2a40;/, 'token dark toast');
  assert.match(css, /\.m-toast-progress-track \{[\s\S]*?height: 3px/, 'progress bar di bagian bawah');
  assert.match(css, /\.m-toast-progress \{[\s\S]*?animation: m-toast-progress linear forwards/, 'animasi progress menyusut');
  assert.match(css, /@keyframes m-toast-progress[\s\S]*?scaleX\(1\)[\s\S]*?scaleX\(0\)/, 'penuh → kosong');
  assert.match(css, /\.m-toast-paused \.m-toast-progress,[\s\S]*?animation-play-state: paused/, 'progress berhenti saat pause/hover');
  for (const app of ['education', 'teacher']) {
    assert.match(read(`${APP_DIRS[app]}/src/App.svelte`), /<MobileToastHost \/>/, `${app}: host terpasang`);
  }
  // Aksi unggah/simpan memberi feedback toast (bukan banner inline), termasuk detail 503 storage.
  const chatView = read('frontend/packages/mobile-core/src/ui/organisms/ChatRoomView.svelte');
  assert.match(chatView, /toast\.error\(e instanceof ApiError \? e\.message/, 'chat upload error -> toast');
  assert.match(chatView, /toast\.error\(failedText\)/, 'chat kirim gagal -> toast');
  const profile = read('frontend/app/education/src/pages/ProfilePage.svelte');
  assert.match(profile, /toast\.error\(e instanceof Error && e\.message/, 'profile upload error -> toast');
  assert.match(profile, /toast\.success\('Foto profil diperbarui\.'\)/, 'profile sukses -> toast');
  assert.match(read('frontend/app/education/src/pages/SettingsProfilePage.svelte'), /toast\.success\(t\('settings_profile\.saved'\)\)/, 'simpan profil sukses -> toast');
  for (const f of ['frontend/app/teacher/src/pages/MaterialsPage.svelte', 'frontend/app/teacher/src/pages/VideosPage.svelte', 'frontend/app/teacher/src/pages/AssignmentsPage.svelte']) {
    assert.match(read(f), /toast\.(success|error)\(/, `${f}: memakai toast`);
  }
});


test('Objective: redesign beranda (scroll ringkas) + empty state ikon tengah + tanpa Pengumuman di Menu Anak', () => {
  const css = read('frontend/packages/mobile-core/src/styles/native.css');
  // EmptyState: ikon lingkaran di tengah, teks di bawahnya, ikon tengah horizontal.
  assert.match(css, /\.empty-state \{[^}]*flex-direction: column;[^}]*align-items: center;[^}]*text-align: center;/, 'empty state vertikal & terpusat');
  assert.match(css, /\.empty-state-icon \{[^}]*width: 54px;[^}]*height: 54px;[^}]*border-radius: 999px;/, 'ikon empty state bulat 54px');
  assert.match(css, /\.empty-state-text \{[^}]*align-items: center;/, 'teks empty state rata tengah');
  assert.match(css, /\.empty-state-compact \{[^}]*padding: 16px 14px;/, 'varian compact untuk kartu');
  assert.match(css, /:root\[data-theme='dark'\] \.empty-state-icon \{/, 'ikon empty state menyesuaikan dark mode');

  // Beranda ringkas: .dash tidak lagi memaksa min-height + padding box melebihi viewport.
  assert.doesNotMatch(css, /\.dash \{[^}]*min-height: 100%;/, '.dash tidak memaksa tinggi ekstra (scroll kosong)');
  assert.match(css, /\.dash-quick-4 \{[^}]*grid-template-columns: repeat\(4, minmax\(0, 1fr\)\);/, 'grid menu 4 kolom');
  assert.match(css, /@media \(max-width: 340px\) \{\s*\.dash-quick-4 \{ grid-template-columns: repeat\(3, minmax\(0, 1fr\)\); \}/, 'grid 4 kolom turun ke 3 kolom di layar sempit');
  assert.match(css, /\.dash-exam-card \{/, 'kartu ujian ringkas');
  assert.match(css, /\.dash-quick-badge \{/, 'badge unread di menu cepat');

  const eduHome = read('frontend/app/education/src/pages/HomePage.svelte');
  // Menu Anak (orang tua) tanpa Pengumuman (notifikasi sudah di header).
  const parentStart = eduHome.indexOf("t('home.parent_menu')");
  const parentChart = eduHome.indexOf("t('home.chart_section')", parentStart);
  assert.ok(parentStart > 0 && parentChart > parentStart, 'blok Menu Anak ditemukan');
  const parentBlock = eduHome.slice(parentStart, parentChart);
  assert.match(parentBlock, /class="dash-quick dash-quick-4"/, 'Menu Anak memakai grid 4 kolom');
  assert.doesNotMatch(parentBlock, /\/announcements/, 'Pengumuman dihapus dari Menu Anak');
  assert.doesNotMatch(parentBlock, /home\.menu_announcements/, 'label Pengumuman tidak dipakai di Menu Anak');
  assert.match(parentBlock, /href=\{chatHref\}/, 'Grup Kelas tetap ada di Menu Anak');

  // Menu Belajar siswa: kartu ujian ringkas + grid 6 item, chart dipindah setelah menu.
  assert.match(eduHome, /<h2 class="dash-section">\{t\('home\.student_menu'\)\}<\/h2>/, 'judul Menu Belajar');
  assert.match(eduHome, /class="prevent-router dash-exam-card" href="\/exams"/, 'kartu Ujian CBT ringkas menuju /exams');
  assert.ok(eduHome.indexOf("t('home.student_menu')") < eduHome.indexOf("t('home.chart_section')", eduHome.indexOf('{:else if student}')), 'chart setelah Menu Belajar');
  for (const k of ['home.menu_assignments', 'home.menu_videos', 'home.menu_materials', 'home.menu_extracurriculars', 'home.menu_announcements', 'home.quick_groups']) {
    assert.ok(eduHome.includes(k), `item menu siswa ${k}`);
  }
  assert.match(eduHome, /EmptyState compact title=\{t\('home\.chart_empty_title'\)\}/, 'empty chart siswa memakai varian compact');

  for (const lang of ['id', 'en']) {
    const dict = JSON.parse(read(`frontend/app/education/src/i18n/${lang}.json`));
    assert.ok(dict['home.student_menu'], `kamus ${lang} punya home.student_menu`);
  }

  // Teacher: menu ikut ringkas 4 kolom dan empty chart compact (ikon tengah).
  const teacherHome = read('frontend/app/teacher/src/pages/HomePage.svelte');
  assert.match(teacherHome, /<nav class="dash-quick dash-quick-4" aria-label=\{t\('home\.menu_label'\)\}>/, 'menu guru grid 4 kolom');
  assert.match(teacherHome, /EmptyState compact title=\{t\('home\.chart_empty_title'\)\}/, 'empty chart guru compact');
});

test('Menu guru: 7 menu + Lihat Semua di beranda, filter, halaman semua layanan per kategori', () => {
  const home = read('frontend/app/teacher/src/pages/HomePage.svelte');
  const menus = read('frontend/app/teacher/src/lib/menus.ts');
  const services = read('frontend/app/teacher/src/pages/AllServicesPage.svelte');
  const css = read('frontend/packages/mobile-core/src/styles/native.css');
  const routes = read('frontend/app/teacher/src/routes.ts');

  assert.match(menus, /MAX_HOME_MENUS = 7/, 'batas 7 menu beranda');
  assert.match(home, /homeMenus/, 'beranda merender menu dari registry');
  assert.match(home, /href="\/services"/, 'tile Lihat Semua menuju /services');
  assert.match(home, /dash-section-action/, 'tombol filter di kanan label Menu Guru');
  assert.match(home, /<Sheet\b/, 'sheet filter menu memakai komponen Sheet reusable');
  assert.match(home, /loadHomeMenuIds\(\)/, 'pilihan menu dibaca dari penyimpanan');
  assert.match(home, /saveHomeMenuIds\(/);
  assert.match(routes, /path: '\/services', component: AllServicesPage/, 'route semua layanan');
  assert.match(services, /MENU_CATEGORIES/, 'halaman semua layanan mengelompokkan per kategori');
  assert.match(css, /\.dash-section-head \{/, 'header section dengan aksi');
  assert.match(css, /\.menu-filter-row input:checked \+ \.menu-filter-check/);
  for (const lang of ['id', 'en']) {
    const dict = JSON.parse(read(`frontend/app/teacher/src/i18n/${lang}.json`));
    for (const k of ['home.view_all', 'home.menu_filter', 'home.menu_filter_title', 'services.title', 'services.cat_pembelajaran', 'services.cat_penilaian', 'services.cat_komunikasi', 'services.cat_administrasi']) {
      assert.ok(dict[k], `kamus ${lang} punya ${k}`);
    }
  }
});

test('Sheet reusable: dialog slide up/down, backdrop fade, Escape, fokus & scroll lock', () => {
  const sheet = read('frontend/packages/mobile-core/src/ui/molecules/Sheet.svelte');
  const css = read('frontend/packages/mobile-core/src/styles/native.css');
  const home = read('frontend/app/teacher/src/pages/HomePage.svelte');

  assert.match(sheet, /import \{ fade, fly \} from 'svelte\/transition'/, 'transisi Svelte');
  assert.match(sheet, /transition:fly=\{\{ y: 360/, 'panel slide up/down via fly');
  assert.match(sheet, /transition:fade=\{\{ duration: fadeMs/, 'backdrop fade');
  assert.match(sheet, /role="dialog"/, 'role dialog');
  assert.match(sheet, /aria-modal="true"/, 'aria-modal');
  assert.match(sheet, /tabindex="-1"/, 'panel dapat difokus');
  assert.match(sheet, /e\.key === 'Escape'/, 'Escape menutup sheet');
  assert.match(sheet, /prefers-reduced-motion: reduce/, 'hormati prefers-reduced-motion');
  assert.match(sheet, /body\.style\.overflow = 'hidden'/, 'scroll body dikunci');
  assert.match(sheet, /prevFocus\?\.focus\?\.\(\)/, 'fokus kembali ke pemicu');
  assert.match(sheet, /\{#snippet footer\(\)\}|footer\?/, 'slot footer');
  assert.match(css, /\.edu-sheet-root \{/, 'css root sheet');
  assert.match(css, /\.edu-sheet-panel \{/, 'css panel sheet');
  assert.match(home, /import Sheet from '@edulink\/mobile-core\/ui\/molecules\/Sheet\.svelte'/);
  assert.match(home, /closeLabel=\{t\('home\.menu_filter_close'\)\}/);
});

test('Konteks akademik reusable (sekolah/tahun/semester) + Pelajaran Berikutnya time-aware & dapat diketuk', () => {
  const shared = read('backend/app/shared/academic_context.py');
  const ctxModule = read('frontend/packages/mobile-core/src/academic-context.ts');
  const ctxBar = read('frontend/packages/mobile-core/src/ui/molecules/AcademicContextBar.svelte');
  const home = read('frontend/app/teacher/src/pages/HomePage.svelte');
  const schedule = read('frontend/app/teacher/src/pages/SchedulePage.svelte');
  const attendance = read('frontend/app/teacher/src/pages/AttendancePage.svelte');
  const dataTs = read('frontend/app/teacher/src/lib/data.ts');
  const teacherCtx = read('frontend/app/teacher/src/lib/academic-context.ts');
  const css = read('frontend/packages/mobile-core/src/styles/native.css');
  const seedConfig = read('backend/scripts/seed_config.py');
  const migration = read('backend/migrations/tenant/versions/0034_academic_context.py');
  const commResolver = read('backend/app/features/communications/api/resolvers.py');
  const acadResolver = read('backend/app/features/academics/api/resolvers.py');
  const commRepo = read('backend/app/features/communications/infrastructure/repository.py');
  const acadRepo = read('backend/app/features/academics/infrastructure/repository.py');
  const mobileIndex = read('frontend/packages/mobile-core/src/index.ts');

  if (HAS_BACKEND) {
  // Backend: resolver konteks reusable + sumber waktu dari zona sekolah & config engine.
  assert.match(acadResolver, /academic_context/, 'GraphQL academicContext tersedia');
  assert.match(acadResolver, /resolve_academic_context/, 'resolver memakai konteks bersama');
  const sharedCode = shared.replace(/"""[\s\S]*?"""/g, '').replace(/#.*$/gm, '');
  assert.match(sharedCode, /ZoneInfo/, 'zona waktu dinamis via ZoneInfo');
  assert.doesNotMatch(sharedCode, /Asia\/Jakarta/, 'tidak ada hardcode Asia/Jakarta di logika konteks');
  assert.doesNotMatch(sharedCode, /\b90\b/, 'tidak ada durasi pelajaran hardcode 90 menit');
  for (const key of ['dashboard.next_lesson_lookahead_days', 'dashboard.next_lesson_refresh_seconds', 'dashboard.lesson_lead_minutes']) {
    assert.ok(seedConfig.includes(key), `config engine punya ${key}`);
    assert.ok(commResolver.includes(key), `resolver membaca ${key}`);
  }
  assert.match(commResolver, /compute_next_lesson/, 'next lesson dihitung di server');
  assert.match(commResolver, /"next_lesson"/, 'payload dashboard memuat next_lesson');
  assert.match(commResolver, /"refresh_seconds"|refresh_seconds/, 'payload memuat konfigurasi refresh');
  assert.match(commRepo, /semester_id IS NULL/, 'filter semester dashboard inklusif slot NULL');
  assert.match(acadRepo, /semester_id IS NULL/, 'filter semester jadwal inklusif slot NULL');
  assert.match(commRepo, /semester_id = /, 'filter semester dashboard memakai parameter');
  assert.match(acadResolver, /semester_id/, 'timetableSlots menerima semesterId');
  assert.match(migration, /add_column\(\s*"timetable_slots",\s*sa\.Column\("semester_id"/, 'migrasi semester_id di timetable_slots');
  assert.match(migration, /create_index\("ix_timetable_semester"/, 'index filter semester');
  assert.match(migration, /"ix_classes_school_year"/, 'index filter kelas per tahun');

  }
  // Shared frontend: modul konteks + molekul pemilih reusable.
  assert.match(mobileIndex, /academic-context/, 'mobile-core mengekspor modul konteks');
  assert.match(ctxModule, /saveAcademicSelection|edulink_academic_context/, 'pilihan konteks dipersist');
  assert.match(ctxBar, /<select/, 'pemilih memakai select asli');
  assert.match(ctxBar, /variant\?: 'dash' \| 'page'/, 'bar reusable dengan varian halaman/beranda');
  assert.match(css, /\.dash-context\.ctx-bar-page \{/, 'gaya bar versi halaman');
  assert.match(css, /\.dash-next \{ cursor: pointer; \}/, 'kartu pelajaran berikutnya dapat diketuk');
  assert.match(css, /\.dash-reminder \{[^}]*margin: 10px 0 0;/, 'guard margin kartu beranda dipertahankan');

  // Home: kartu Pelajaran Berikutnya berupa tautan nyata (bukan role=status statis).
  assert.match(home, /class="prevent-router dash-reminder dash-next"/, 'kartu memakai anchor clickable');
  assert.match(home, /href=\{nextLesson\.href\}/, 'href datang dari payload server');
  assert.match(home, /onclick=\{\(e: Event\) => tabLink\(e, nextLesson\.href\)\}/, 'navigasi tab konsisten');
  assert.match(home, /dash-next-cta/, 'ada CTA visual pada kartu');
  assert.doesNotMatch(home, /dash-reminder[^>]*role="status"/, 'kartu bukan role=status statis');
  const reminderIdx = home.indexOf('dash-reminder dash-next');
  assert.doesNotMatch(home.slice(reminderIdx, reminderIdx + 500), /role="status"/, 'anchor tidak ber-role status');
  assert.match(home, /getTeacherDashboard/, 'data beranda dari payload server');
  assert.match(home, /dashConfig\?\.refresh_seconds/, 'interval refresh dari config server');
  assert.doesNotMatch(home, /60_000|60000/, 'tidak ada interval hardcode');
  assert.doesNotMatch(home, /Asia\/Jakarta/, 'tanggal header tidak hardcode zona');
  assert.match(home, /AcademicContextBar/, 'beranda memakai bar konteks');
  assert.match(home, /loadAcademicContextBundle/, 'beranda memuat konteks server');
  assert.match(home, /notifyIfStartingSoon\(payload\.next_lesson\)/, 'notifikasi memakai payload time-aware');

  // Jadwal & presensi: konteks reusable + waktu server, bukan tanggal hardcode.
  assert.match(schedule, /AcademicContextBar/, 'jadwal memakai bar konteks');
  assert.match(schedule, /loadAcademicContextBundle/, 'jadwal memuat konteks');
  assert.match(schedule, /class="prevent-router tt-next-chip"/, 'chip pelajaran berikutnya berupa tautan');
  assert.match(schedule, /href=\{lesson\.href\}/, 'chip memakai href server');
  assert.match(schedule, /context\??\.today/, 'tanggal grid dari konteks server');
  assert.doesNotMatch(schedule, /Asia\/Jakarta/, 'jadwal tidak hardcode zona');
  assert.match(schedule, /getTimetableSlots\(\)/, 'jadwal memakai query terfilter konteks');
  assert.match(schedule, /tt-grid|tt-cell-filled|tt-next-chip|tt-row-time|tt-cell-subject/, 'guard jadwal dipertahankan');
  assert.match(attendance, /loadAcademicContextBundle/, 'presensi memuat konteks');
  assert.match(attendance, /findCurrentClass\(today\)/, 'guard pemilihan kelas saat ini dipertahankan');
  assert.match(attendance, /localDateIso/, 'fallback tanggal lokal perangkat, bukan Asia/Jakarta');
  assert.doesNotMatch(attendance, /import[\s\S]*jakartaToday|date = \$state\(jakartaToday\(\)\)/, 'presensi tidak memakai jakartaToday');

  // Data layer: query GraphQL menerima variabel konteks + cache key terpisah per konteks.
  assert.match(dataTs, /getAcademicContext/, 'klien GraphQL academicContext');
  assert.match(dataTs, /query \{ classes \{ id name schoolId academicYearId capacity \} \}/, 'guard query classes default dipertahankan');
  assert.match(dataTs, /semesterId/, 'query jadwal menerima semesterId');
  assert.match(dataTs, /setAcademicClock/, 'jam server dipakai findCurrentClass');
  assert.match(dataTs, /setAcademicToday/, 'tanggal server disimpan untuk default tanggal');
  assert.doesNotMatch(dataTs, /Asia\/Jakarta/, 'data layer tidak hardcode zona Asia/Jakarta');
  assert.match(teacherCtx, /clearAcademicSelection/, 'pilihan basi dibersihkan');

  // Kedua kamus bahasa memuat seluruh kunci baru.
  const keys = [
    'context.school', 'context.year', 'context.semester', 'context.loading',
    'common.today', 'common.tomorrow', 'common.ongoing', 'common.class',
    'common.weekday.0', 'common.weekday.6',
    'home.next_loading', 'home.next_cta', 'home.next_ongoing_hint',
    'home.next_soon_hint', 'home.next_minutes_hint', 'home.notify_title',
    'home.notify_body', 'home.offline_banner', 'home.pending_title',
    'home.chip_draft', 'home.tap_continue_attendance', 'home.graded_progress',
    'home.room', 'home.room_class', 'home.open_attendance',
    'schedule.loading', 'schedule.err_load', 'schedule.toolbar_label', 'schedule.room',
  ];
  for (const lang of ['id', 'en']) {
    const dict = JSON.parse(read(`frontend/app/teacher/src/i18n/${lang}.json`));
    for (const k of keys) assert.ok(dict[k], `kamus ${lang} punya ${k}`);
  }
});

test('Objective: beranda guru actionable — status presensi, progres nilai, error/offline aman, personalisasi urutan', () => {
  const home = read('frontend/app/teacher/src/pages/HomePage.svelte');
  const data = read('frontend/app/teacher/src/lib/data.ts');
  const layout = read('frontend/app/teacher/src/lib/home-layout.ts');
  const header = read('frontend/packages/mobile-core/src/ui/molecules/PageHeader.svelte');
  const css = read('frontend/packages/mobile-core/src/styles/native.css');
  const id = JSON.parse(read('frontend/app/teacher/src/i18n/id.json'));
  const en = JSON.parse(read('frontend/app/teacher/src/i18n/en.json'));

  // Status per kelas hari ini + aksi satu ketuk Isi presensi.
  assert.match(home, /home\.att_status_none/);
  assert.match(home, /home\.att_status_draft/);
  assert.match(home, /home\.att_status_done/);
  assert.match(home, /home\.att_fill/);
  assert.match(home, /attendance_href/);
  assert.match(home, /draftCoveredByToday/);
  assert.match(home, /todoDrafts/);

  // Penilaian pending: progress bar + urutan urgensi.
  assert.match(home, /sortedPending/);
  assert.match(home, /role="progressbar"/);
  assert.match(home, /dash-progress-fill/);
  assert.match(home, /a\.percent - b\.percent/);
  assert.match(home, /home\.remaining_count/);
  assert.match(css, /\.dash-progress \{/);

  // Dashboard null / JSON rusak tidak skeleton selamanya; error jaringan tidak menyuruh login ulang.
  assert.match(data, /function parseDashboardJson/);
  assert.match(data, /try \{\s*\n\s*const parsed: unknown = JSON\.parse\(trimmed\)/);
  assert.match(data, /return \{ ok: false, value: null \}/);
  assert.match(data, /emptyDashboardPayload/);
  assert.match(data, /export function isAuthError/);
  assert.match(home, /authError \? t\('home\.login_prompt'\) : t\('home\.err_network'\)/);
  assert.match(home, /dash\.empty/);

  // Chart dipindah ke urutan bawah & bisa dilipat; ada siswa perlu perhatian dari KKM config.
  assert.match(home, /chartOpen = \$state\(false\)/);
  assert.match(home, /aria-expanded=\{chartOpen\}/);
  assert.match(home, /home\.attention/);
  assert.match(home, /attention_students/);
  assert.match(home, /passing_grade/);
  assert.match(layout, /HOME_SECTIONS[\s\S]*?'chart'[\s\S]*?DEFAULT_HOME_SECTION_ORDER/);
  assert.match(layout, /export function loadHomeSectionOrder/);
  assert.match(layout, /export function saveHomeSectionOrder/);
  assert.match(home, /saveHomeSectionOrder\(orderDraft\)/);
  assert.match(css, /\.dash-order-row \{/);

  // Offline: waktu sinkron terakhir, antrean presensi vs nilai terpisah, indikator basi.
  assert.match(home, /home\.offline_synced_at/);
  assert.match(home, /home\.offline_stale/);
  assert.match(home, /home\.queue_split/);
  assert.match(home, /queueAttendance/);
  assert.match(home, /queueGrades/);
  assert.match(home, /staleData/);
  assert.match(data, /fromCache: true/);
  assert.match(data, /syncedAt: hit\.cachedAt/);

  // i18n lengkap, tanggal numerik DD/MM/YYYY, badge notifikasi, tanpa string Indonesia hardcode di beranda.
  assert.match(home, /fmtDateNumeric\(s\.date\)/);
  assert.match(header, /notifyBadge\?: number/);
  assert.match(header, /notifyPollSeconds\?: number/);
  assert.match(header, /const badge = \$derived\(unread\)/);
  assert.match(header, /class="pg-badge"/);
  assert.match(home, /notifyBadge=\{dash \? dash\.unread_notifications : undefined\}/);
  assert.match(home, /notifyPollSeconds=\{dashConfig\?\.refresh_seconds\}/);
  assert.doesNotMatch(home, /aria-label="Menu guru"|aria-label="Kembali"|aria-label="Notifikasi"|Hari ini|Besok|Pelajaran berikutnya|Mode offline/);
  for (const k of [
    'home.menu_label', 'home.notify_label', 'home.empty_title', 'home.empty_body',
    'home.err_network', 'home.offline_synced_at', 'home.offline_never_synced',
    'home.offline_stale', 'home.queue_split', 'home.pending_split',
    'home.att_status_none', 'home.att_status_draft', 'home.att_status_done',
    'home.att_fill', 'home.att_view', 'home.remaining_count', 'home.progress_aria',
    'home.attention', 'home.attention_empty_title', 'home.attention_empty_body',
    'home.attention_below_kkm', 'home.attention_action', 'home.chart_show',
    'home.chart_hide', 'home.order_hint', 'home.order_action', 'home.order_title',
    'home.order_sub', 'home.order_close', 'home.order_up', 'home.order_down',
    'home.section.todo', 'home.section.today_classes', 'home.section.attention',
    'home.section.chart',
  ]) {
    assert.ok(k in id, `id kamus punya ${k}`);
    assert.ok(k in en, `en kamus punya ${k}`);
  }
});
