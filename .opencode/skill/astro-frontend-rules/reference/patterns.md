# Reference · Pola Astro + Svelte di EduLink

Contoh konkret yang sudah terverifikasi jalan di repo ini. Salin polanya,
jangan tulis ulang dari ingatan.

---

## 1. Halaman (PAGE) — komposisi tipis

Data diambil di server. Token tidak pernah menyentuh browser. Tidak ada directive
Astro di file ini — semua percabangan via expression.

```astro
---
// frontend/client/src/pages/kelas/[id].astro
import DashboardShell from '@edulink/ui/templates/DashboardShell.astro';
import DashboardGrid from '@edulink/ui/organisms/DashboardGrid.svelte';
import ClassHeader from '@/components/organisms/ClassHeader.svelte';
import StudentTable from '@/components/organisms/StudentTable.svelte';
import { getClass } from '@/lib/gql/queries';
import { navForRole } from '@/lib/nav';

const { id } = Astro.params;
const tenant = Astro.locals.tenant;

if (!id) return Astro.redirect('/kelas');
const data = await getClass(id);

// Data navigasi serializable: icon sebagai NAMA, bukan komponen.
const nav = navForRole(data.role);
const rows = data.students;
---

<DashboardShell
  title="Detail Kelas"
  tenantName={tenant?.name ?? 'EduLink'}
  tenant={tenant}
  activePath={Astro.url.pathname}
  navSections={nav.sections}
  mobileNav={nav.mobile}
  user={{ name: data.userName, role: data.roleLabel }}
>
  <div class="mx-auto w-full max-w-7xl px-4 py-4 md:px-6 md:py-6">
    <ClassHeader name={data.name} totalStudents={data.totalStudents} />

    <DashboardGrid class="mt-4">
      <div class="col-span-12">
        {/* client:visible: tabel panjang, tidak perlu interaktif sebelum terlihat */}
        <StudentTable client:visible rows={rows} />
      </div>
    </DashboardGrid>
  </div>
</DashboardShell>
```

Perhatikan: `DashboardGrid` memakai `col-span-12` langsung sebagai utility class.
Tidak ada komponen `<Span size={8} />` — prop seperti itu menyembunyikan class aslinya
dan hampir selalu butuh penyesuaian per layar.

---

## 2. Organism dengan data + state

```svelte
<!-- frontend/client/src/components/organisms/AttendanceGrid.svelte -->
<script lang="ts">
  // Komponen Svelte BOLEH memakai {#each} — hanya .astro yang tidak.
  import Badge from '@edulink/ui/atoms/Badge.svelte';
  import type { StudentRow, AttendanceStatus } from '@/lib/types';

  interface Props {
    rows: StudentRow[];
    /** Nilai default dari config tenant, BUKAN angka hardcode */
    presentLabel: string;
  }

  let { rows, presentLabel }: Props = $props();

  // State lokal: picked = siswa yang statusnya diubah guru
  let picked = $state<Record<string, AttendanceStatus>>({});

  let changedCount = $derived(Object.keys(picked).length);

  function setStatus(id: string, status: AttendanceStatus) {
    picked[id] = status;
  }

  async function submit() {
    // Todo(Fase 3): offline queue + idempotency key (plans/12 §12.2)
    await fetch('/api/attendance', {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ records: picked }),
    });
  }
</script>

<section class="space-y-4">
  <header class="flex items-center justify-between">
    <p class="text-sm">{changedCount} diubah</p>
    <button
      onclick={submit}
      disabled={changedCount === 0}
      class="rounded-md bg-brand-600 px-4 py-2 text-sm text-white
             hover:bg-brand-700 disabled:opacity-50"
    >
      Simpan
    </button>
  </header>

  <ul class="divide-neutral-200 divide-y">
    {#each rows as row (row.id)}
      <li class="flex items-center justify-between py-3">
        <span>{row.fullName}</span>
        <Badge tone={picked[row.id] === 'alpa' ? 'danger' : 'neutral'} dot>
          {picked[row.id] ?? presentLabel}
        </Badge>
      </li>
    {/each}
  </ul>
</section>
```

---

## 3. Molecule — atom + state lokal kecil

```svelte
<!--(client pakai SearchField bersama dari @edulink/ui; ini contoh molecule lokal)-->
<script lang="ts">
  import Button from '@edulink/ui/atoms/Button.svelte';

  interface Props {
    placeholder?: string;
    onSearch: (term: string) => void;
  }

  let { placeholder = 'Cari siswa…', onSearch }: Props = $props();

  let term = $state('');

  function submit(event: SubmitEvent) {
    event.preventDefault();
    onSearch(term.trim());
  }
</script>

<form {submit} class="flex gap-2" role="search">
  <input
    bind:value={term}
    type="search"
    {placeholder}
    aria-label={placeholder}
    class="h-10 flex-1 rounded-md border border-neutral-300 px-3 text-sm"
  />
  <Button type="submit" size="md">Cari</Button>
</form>
```

---

## 4. Template Astro — app shell

Sudah ada di `frontend/packages/ui/src/templates/` — `TenantShell.astro`, `PortalShell.astro`,
`DashboardShell.astro` — dipakai bersama oleh `frontend/client/` dan `portal/`.
Pola penting:

```astro
---
export interface Props {
  title: string;
  tenantName: string;
  brandColor?: string;
}
const { title, tenantName, brandColor } = Astro.props;
---

<!doctype html>
<html lang="id-ID">
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>{title} · {tenantName}</title>
  </head>
  <body class="min-h-dvh">
    <a href="#main" class="skip-link">Lompat ke konten utama</a>
    <main id="main"><slot /></main>
  </body>
</html>
```

---

## 5. Import komponen bersama

Tidak ada barrel untuk production code — import per file dengan subpath per layer.
Ini membuat batas layer langsung terlihat dan menghindari import cycle:

```astro
import DashboardShell from '@edulink/ui/templates/DashboardShell.astro';  /* template */
import Sidebar       from '@edulink/ui/organisms/Sidebar.svelte';       /* organism */
import StatCard      from '@edulink/ui/molecules/StatCard.svelte';      /* molecule */
import Button        from '@edulink/ui/atoms/Button.svelte';             /* atom */
import BarChart      from '@edulink/ui/charts/BarChart.svelte';         /* chart */
import Icon          from '@edulink/ui/icons/Icon.svelte';              /* icon */
import Grid          from '@edulink/ui/layout/Grid.svelte';             /* layout */
import '@edulink/ui/styles';                                            /* token, 1x per app */
```

Tipe pun pakai subpath eksplisit:

```ts
import type { NavSection } from '@edulink/ui/organisms/nav.types';
import type { IconName } from '@edulink/ui/icons/paths';
import type { BarDatum } from '@edulink/ui/charts/chart.types';
```

`@edulink/ui` (root barrel) hanya untuk eksplorasi, bukan production.

Ikon dari data server ditulis sebagai **`iconName`** (string), bukan `icon` (Snippet) —
Snippet tidak bisa di-serialize melewati batas island. Pola yang sama berlaku untuk
`StatCard`, `ActionTile`/`QuickLinks`, dan `ListRow` (`leadingIcon`).

Kalau sebuah komponen dipakai lintas fitur **atau** lintas app, naikkan ke
`frontend/packages/ui/src/<layer>/`.

---

## 6. Tailwind v4 tanpa config file

Token didefinisikan sekali di `frontend/packages/ui/src/styles/index.css`, di-import satu kali
per app lewat `@edulink/ui/styles`:

```css
@import 'tailwindcss';

@theme {
  --color-brand-600: oklch(0.55 0.19 260);
  --radius-md: 0.5rem;
  --ease-out-soft: cubic-bezier(0.16, 1, 0.3, 1);
  --duration-fast: 120ms;
}
```

Jadi `bg-brand-600`, `rounded-md`, `ease-(--ease-out-soft)` langsung tersedia.
Tidak ada `tailwind.config.js` — jangan membuatnya.

Catatan: token arbitrary value (`duration-(--duration-fast)`) dipakai untuk token
non-standar Tailwind.

---

## 7. Middleware — tenant dari hostname

`frontend/client/src/middleware.ts`. Inti aturan:

```ts
const slug = extractSlug(context.url.hostname);   // server-side
if (!slug) return new Response('Tenant tidak ditemukan', { status: 404 });

const tenant = await resolveTenantFromHost(slug);
if (!tenant) return new Response('Tenant tidak ditemukan', { status: 404 });

context.locals.tenant = tenant;   // untuk render, bukan otorisasi
```

- Otorisasi tetap di API (RLS + permission). Middleware hanya untuk rendering.
- Header dari browser tidak pernah dipakai untuk menentukan tenant.

---

## 8. Format & commands

| Command | Fungsi |
|---|---|
| `pnpm check` | `astro check` untuk client + portal, harus 0 error |
| `pnpm --filter @edulink/ui check` | `svelte-check` design system, harus 0 error |
| `pnpm build` | Build SSR kedua app — **wajib**, satu-satunya gerbang yang menangkap directive `.astro` yang rusak |
| `pnpm format` | Prettier (Astro, Svelte, Tailwind plugin) |
| `pnpm dev` | Client (school app) di :4321 |
| `pnpm dev:portal` | Portal (super admin) di :4322 |

---

## 9. Referensi dokumentasi resminya

Kalau butuh jawaban otoritatif (bukan cara kita), ambil dari sini:

- Astro docs: https://docs.astro.build
- Islands & directives: https://docs.astro.build/en/concepts/islands/
- Astro + Svelte: https://docs.astro.build/en/guides/framework-components/
- Astro middleware: https://docs.astro.build/en/guides/middleware/
- Svelte 5 runes: https://svelte.dev/docs/svelte/runes
- Tailwind v4 theme: https://tailwindcss.com/docs/theme