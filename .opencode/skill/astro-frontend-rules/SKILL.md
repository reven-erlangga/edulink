---
name: astro-frontend-rules
description: Use when creating, editing, or reviewing any frontend code in EduLink — .astro pages/layouts, Svelte components (.svelte), design tokens or atoms in packages/ui (shared design system) plus feature components in frontend/client/src/components and portal/src/components, Tailwind v4 styling, islands, middleware, or GraphQL client calls in frontend/client/ and portal/. Enforces official Astro rules (islands architecture, zero client JS by default, SSR-only token handling) and Atomic Design layers (atoms → molecules → organisms → templates → pages) with Svelte 5 runes as the first-priority choice for interactive UI. Includes the hard toolchain limit that .astro files may NOT use {#if}/{#each}/{#snippet} directives. Trigger keywords - Astro, astro, Svelte, svelte, island, islands, .astro, .svelte, component, frontend, UI, Tailwind, tailwind, atomic design, atom, molecule, organism, template, design system, design token, hydration, client:load, packages/ui.
---

# Astro + Svelte Frontend Rules (EduLink)

Authoritative frontend conventions for this repo. When these rules and a general
habit conflict, **these win**.

Reference docs live in `plans/` (`03` arsitektur, `07` aturan bisnis, `12` offline,
`17` config). Read the relevant `plans/` file when a rule depends on product behavior.

Repo layout: `frontend/client/` (school app), `portal/` (platform super-admin app),
`backend/` (FastAPI, not built yet), `plans/` (product docs).

---

## 1. Non-negotiable stack

| Concern | Choice | Never |
|---|---|---|
| Meta framework | Astro 7, `output: 'server'` | Never switch to SPA, never `output: 'static'` |
| Interactive UI | **Svelte 5** (runes mode) | Never React/Vue, never vanilla JS islands |
| Server island (pure markup) | `.astro` in a template | Never a Svelte component with zero interactivity |
| Styling | Tailwind v4 + token from `@edulink/ui/styles` | Never hex literals, never raw `.css` files |
| Token source | `frontend/packages/ui/src/styles/index.css` (shared) | Never redefine a token locally |

**Svelte-first rule.** If something is interactive → Svelte island. If it is pure
markup that renders identically on server and client → `.astro` component.
Never write a Svelte component that has no state and no event handler; that is a
`.astro` component.

---

## 2. Astro rules (official)

### 2.1 Islands architecture
- Ship **zero JavaScript by default**. Add hydration only when needed.
- Choose the cheapest directive that works:

| Directive | Use for |
|---|---|
| *(none / server)* | Pure markup, no interactivity. **Preferred.** |
| `client:visible` | Below-the-fold interactive (charts, accordions) |
| `client:idle` | Non-critical UI on visible screen |
| `client:load` | Needed immediately (search box, offline-sync banner) |
| `client:media` | Only at a specific breakpoint |
| `client:only="svelte"` | Browser-only API — and ONLY then |

```astro
<!-- ✅ Correct -->
<Button client:visible>Hapus</Button>          <!-- below the fold -->

<!-- ❌ Wrong: wasteful hydration of static markup -->
<Card client:load>...</Card>
```

- One island per interaction region. Do not wrap an entire page in a Svelte component.
- Island props must be **JSON-serializable**. Passing a class instance, function, or
  Date across the boundary is a runtime error.

### 2.2 SSR and secrets
- `output: 'server'` is mandatory (plans/03 §3.1).
- **Never** expose the access token to the browser. Tokens live in the Astro server
  runtime and are attached to server-to-server GraphQL calls only.
- Never read secrets from `PUBLIC_*` env vars. `PUBLIC_*` means public, by definition.
- Fetch data in `.astro` frontmatter on the server, pass plain data to islands.

### 2.3 Middleware
- Tenant resolution happens in `src/middleware.ts` and is derived **server-side**
  (plans/03 §3.6). Never trust `X-Tenant` or any client-supplied header.
- Middleware may set security headers, but must not contain business logic.

### 2.4 Rendering rules
- Prefer `Astro.locals` over prop drilling for cross-cutting context.
- Do not `await` inside component frontmatter when the data is not needed for the
  first paint — use streaming or move it to a lazily loaded island.
- Use `<slot />` for children. Named slots only for genuinely distinct regions.

### 2.5 `.astro` directives are DISABLED in this repo (toolchain limit)

`@astrojs/compiler-rs` (the compiler Astro 7 uses) **rejects every Astro directive**
in this environment:

```
{#if x}…{/if}          →  CompilerError: Expected `in` but found `Identifier`
{#each xs as x}…{/each} →  CompilerError: Expected `in` but found `Identifier`
{#snippet name()}…{/snippet} → CompilerError: Expected `in` but found `Identifier`
```

This is a compiler limitation, not a style preference. `astro check` passes (it does
not run the codegen path), `astro build` fails. **Never** write a directive in `.astro`
in this repo — not in a page, not in a template, not in a comment example that gets
copied.

What DOES compile, and what to write instead:

| Need | ❌ Directive | ✅ Use |
|---|---|---|
| Conditional | `{#if user}…{/if}` | `{user && (<…>)}` or `{cond ? (<a/>) : (<b/>)}` |
| Negative branch | `{:else}` | `?` ternary |
| Loop | `{#each rows as r}…{/each}` | `{rows.map((r) => (<Row key={r.id} … />))}`` |
| Named slot to a Svelte component | `{#snippet actions()}…{/snippet}` | `<Fragment slot="actions">…</Fragment>` |
| Everything else | — | `{expr}`, `??`, `&&`, `.map()`, `.filter()` are fine |

Rules that follow from it:

- Push real branching into Svelte components (`frontend/packages/ui/src/**`). A Svelte component
  may use `{#if}` / `{#each}` freely — that path works.
- Templates stay declarative: they take props and render slots. No branching logic.
- Maps of class names / tones belong in `.astro` frontmatter as `const`, then referenced
  with `{MAP[key]}` — a `.astro` expression, not a directive.

### 2.6 Naming & files
- Pages: `src/pages/**.astro`. Dynamic: `[id].astro`.
- Templates live in `frontend/packages/ui/src/templates/` and are shared by `frontend/client/` and
  `portal/`. Never duplicate the same shell per app.
- Route files never contain business logic. They compose templates + organisms.

---

## 3. Svelte 5 rules

### 3.1 Runes — mandatory
`svelte.config.js` sets `compilerOptions.runes = true`. Use runes everywhere.

```svelte
<script lang="ts">
  interface Props { rows: Row[]; onSelect?: (id: string) => void }
  let { rows, onSelect }: Props = $props();

  let query = $state('');
  let filtered = $derived(rows.filter((r) => r.name.includes(query)));
</script>
```

- `$props()` for props, `$state()` for reactive state, `$derived()` / `$derived.by()`
  for computed, `$effect()` as a last resort.
- **Never** use legacy `export let`, `$:` reactive statements, or store-based
  `$count` for local state.
- Type props with an explicit `interface Props` + `$props()`. No untyped props.

### 3.2 Effects
- `$effect()` must be side-effect-only (DOM, subscriptions, analytics).
- Never derive state inside `$effect()`. That is `$derived()`'s job.
- Clean up every subscription/timer inside `$effect()` — return a teardown function.
- `$effect()` does **not** run during SSR. If server behavior is needed, do it in the
  parent `.astro` frontmatter.

### 3.3 Events
- Use callback props (`onSelect`) or `createEventDispatcher` for cross-island events.
- For browser events between islands, use a small store in `src/lib/state/`, not globals.

### 3.4 Accessibility in Svelte
- Interactive elements need real `<button>` / `<a>`; never `<div onclick>`.
- Every icon-only control needs `aria-label`.
- Loading state must be announced: `aria-busy` plus a visually hidden label.
- Keyboard path must work for every interaction (drag-drop needs a form fallback —
  plans/09 §9.9).

---

## 4. Atomic Design layers

Directory structure is enforced. Each layer may only import from the layer above
it in the list (atoms may import nothing from the design system).

```
frontend/client/src/pages/            → PAGES     (routes; composition only)
frontend/packages/ui/src/templates/   → TEMPLATES (app shell, layout)   .astro
frontend/packages/ui/src/organisms/   → ORGANISMS (sidebar, dashboard card, form)
frontend/packages/ui/src/molecules/   → MOLECULES (search field, stat card)
frontend/packages/ui/src/atoms/       → ATOMS     (button, badge, input)
frontend/packages/ui/src/layout/      → LAYOUT    (Stack, Grid, Split — space only)
frontend/packages/ui/src/charts/      → CHARTS    (via library ECharts; chart adalah island
                                     `client:visible` karena mengukur container saat mount.
                                     ECharts init saat hidrasi (SSR menaruh wadah kosong
                                     setinggi `height` — tanpa layout shift). Warna via
                                     `resolveToken()` agar ikut dark mode; refresh warna
                                     saat tema berubah lewat event `edulink:theme-changed`.)
frontend/packages/ui/src/icons/       → ICONS     (registry path, tanpa library ikon)

Feature-specific UI milik SATU app saja tetap boleh di `frontend/client/src/components/`.
Naik ke `frontend/packages/ui/` begitu dipakai 2+ feature atau 2+ app.
```

Import per layer (supaya batas layer kelihatan, dan tree-shaking optimal):

```astro
import DashboardShell from '@edulink/ui/templates/DashboardShell.astro';
import Sidebar       from '@edulink/ui/organisms/Sidebar.svelte';
import StatCard      from '@edulink/ui/molecules/StatCard.svelte';
import Button        from '@edulink/ui/atoms/Button.svelte';
import Icon          from '@edulink/ui/icons/Icon.svelte';
import '@edulink/ui/styles';            /* token, WAJIB sekali per app */
```

Type-only module tetap pakai subpath eksplisit:
`@edulink/ui/organisms/nav.types`, `@edulink/ui/icons/paths`,
`@edulink/ui/charts/chart.types`.

### 4.0 Per-folder component structure (Mandatory)

Setiap komponen di `atoms/`, `molecules/`, dan `organisms/` WAJIB diletakkan di dalam folder masing-masing (co-location per folder):
```
frontend/packages/ui/src/atoms/button/
├── Button.svelte          # Svelte 5 component
├── button.types.ts        # TypeScript props & interfaces
├── button.styles.css      # Scoped styling/tokens (jika diperlukan)
└── index.ts               # Re-export component & types
```
Layer index (`frontend/packages/ui/src/atoms/index.ts`, `molecules/index.ts`, `organisms/index.ts`) mere-ekspor semua folder komponen sehingga konsumen bisa mengimpor baik via subpath maupun layer namespace.

### 4.1 ATOM
- One responsibility. One visual thing.
- No data fetching, no store, no routing, no business rule.
- Fully controlled via props.
- Reusable across **every** feature and both apps.
- Lives in `frontend/packages/ui/src/atoms/<component-name>/`.
- Types extracted to co-located `<name>.types.ts` and exported via `index.ts`.

```svelte
<!-- ✅ Atom: Button.svelte -->
<script lang="ts">
  interface Props { variant?: Variant; loading?: boolean; children: Snippet }
  let { variant = 'primary', loading = false, children }: Props = $props();
</script>
<button class={VARIANTS[variant]} disabled={loading || undefined}>
  {#if loading}<span class="sr-only">Memuat…</span>{/if}
  {@render children()}
</button>
```

### 4.2 MOLECULE
- Composes 2–5 atoms.
- Owns a small amount of **local** UI state.
- Still no data fetching.
- Lives in `frontend/packages/ui/src/molecules/` (shared default), atau `frontend/client/src/components/`
  kalau hanya dipakai satu feature.

### 4.3 ORGANISM
- Composes molecules and atoms into a meaningful feature region.
- **May** fetch data and own server state.
- Owns feature-specific business rule *presentation* (never re-implements a rule —
  resolve it from the API/config, plans/17).
- Lives in `frontend/packages/ui/src/organisms/` (shared) atau `frontend/client/src/components/` (feature-specific).

### 4.4 TEMPLATE
- Page-level chrome: shell, nav, skip link, document head.
- Lives in `frontend/packages/ui/src/templates/`.
- No data fetching, no conditional page routing.

### 4.5 PAGE
- Thin composition: import organisms, pass data, done.
- Lives in `frontend/client/src/pages/`.
- **Target: under ~60 lines of frontmatter + composition.** If a page exceeds that,
  something belongs in an organism.

### 4.6 Layer rules (review checklist)
- [ ] Atoms import nothing from the design system.
- [ ] No lower layer imports a higher layer.
- [ ] No circular imports between organisms.
- [ ] No `.astro` component inside a Svelte component.
- [ ] A component used by 2+ features (atau 2+ app) belongs in `frontend/packages/ui/`.

---

## 5. Styling rules (Tailwind v4)

- Tokens live in `frontend/packages/ui/src/styles/index.css` via `@theme`. Never hardcode a color,
  radius, shadow, or spacing value in a component.
- Tenant branding uses the runtime variables `--tenant-brand`, `--tenant-accent`.
- Use the utility form: `bg-brand-600`, `text-danger-500`, `rounded-md`.
- Composition goes in the `class` array (Svelte) or `class:list` (Astro) so callers can
  pass overrides.
- Di `.astro`, `class={[...]}` **tidak** boleh — `class` di sana hanya menerima
  string. Pakai template literal: `` class={`a ${cond ? 'b' : 'c'}`} ``.
- `frontend/packages/ui/src/styles/index.css` wajib punya `@source '..';` tepat setelah
  `@import 'tailwindcss'`. Tanpa itu Tailwind v4 tidak memindai `.svelte` di dalam
  package yang di-symlink via `node_modules` (kasus monorepo pnpm) — gejalanya halaman
  tampil "telanjang"/jelek: hanya class dari file `.astro` yang ke-generate. Jangan hapus.
- No `<style>` blocks with hardcoded values. Scoped styles only for complex
  pseudo-element/third-party cases, and never for layout that utilities already solve.
- Mobile-first. Design for 360px width first, then scale up. Many teachers use cheap
  Android phones (plans/12).
- Never remove focus rings. `:focus-visible` styling is defined globally.
- Respect `prefers-reduced-motion` (already handled globally — do not fight it).
- Area scroll custom pakai `ScrollArea` (`@edulink/ui/molecules/ScrollArea.svelte`,
  berbasis library `overlayscrollbars`). Jangan hand-roll scrollbar styling dan
  jangan pakai wrapper `overlayscrollbars-svelte` — wrapper itu merusak render
  SSR di toolchain ini; `ScrollArea` memakai core `overlayscrollbars` + `onMount`
  sehingga aman SSR.

---

## 6. Data & state rules

- **Server-first.** Fetch in `.astro` frontmatter, pass plain data down. Islands
  hydrate after render.
- GraphQL calls go through a typed client in `frontend/client/src/lib/gql/`. Never raw `fetch`
  with a hand-written query string in a component.
- Types come from codegen output. Never hand-write response types that duplicate the
  schema.
- Never pass the full `me` object down through multiple layers. Select what each
  organism needs.
- Offline queue logic (IndexedDB, idempotency keys, sync status) belongs in
  `frontend/client/src/lib/offline/`, consumed by organisms. Never inline in a component.
- Mutations must show: pending state, success state, and a **specific** Indonesian
  error message naming the field that failed (plans/09 §9.9).

---

## 7. Indonesian-first (plans/01 §1.5)

- All user-facing strings in Bahasa Indonesia. No hardcoded English in UI copy.
- Dates: `DD/MM/YYYY`. Numbers: dot thousands, comma decimal. Currency: `Rp` + digits.
- Timezone: tenant-local (`ui.timezone` config), never assume the browser's.
- Error messages must say **what** failed and **what to do**, not just "Terjadi kesalahan".

---

## 8. Definition of Done (per component)

Run before claiming a frontend task is complete:

```bash
pnpm check                              # astro check (client + portal), 0 errors
pnpm --filter @edulink/ui check         # svelte-check design system, 0 errors
pnpm build                              # HARUS sukses untuk kedua app
pnpm format                             # prettier

# per-app
pnpm --filter @edulink/client dev    # http://localhost:4321
pnpm --filter @edulink/portal dev    # http://localhost:4322
```

`pnpm build` adalah satu-satunya gerbang yang menangkap masalah compiler §2.5.
`astro check` lolos untuk directive yang gagal di-build — jadi `build` wajib jalan,
bukan opsional.

Plus, by hand:
- [ ] Zero unnecessary `client:*` directives — is this island even needed?
- [ ] Every interactive element is keyboard-reachable and labelled.
- [ ] No hardcoded colors/values — tokens only.
- [ ] Correct atomic layer; imports point one direction.
- [ ] Tidak ada `{#if}` / `{#each}` / `{#snippet}` di file `.astro` (§2.5).
- [ ] Loading / empty / error states all handled. Never a blank screen.
- [ ] Indonesian copy, correct date & number formats.

---

## 9. Common mistakes to reject in review

| Seen | Why it's wrong | Do instead |
|---|---|---|
| `<div client:load>` wrapper around a page | Hydrates the whole page | Compose `.astro` + small islands |
| `export let count` in Svelte 5 | Legacy API, runes mode rejects | `let { count }: Props = $props()` |
| `$:` reactive statement | Legacy | `$derived()` / `$derived.by()` |
| `bg-[#3b82f6]` | Bypasses token system | `bg-brand-500` |
| Atom that calls `fetch` | Violates layer contract | Move to organism |
| Business rule in a template (e.g. `score >= 70`) | Duplicates server rule, drifts | Read resolved value from API/config |
| `console.log` left in | Noise | Remove or use structured logger |
| Hardcoded `"7 days"` / `90` in component | Not configurable | Resolve via config key |
| Svelte component with no interactivity | Wasted JS | Make it `.astro` |
| `{#if}` / `{#each}` / `{#snippet}` in `.astro` | Compiler 7 gagal di-build (§2.5) | `{cond && …}` / `{rows.map(…)}` / `<Fragment slot>` |
| `class={['a', cond && 'b']}` in `.astro` | `class` di Astro hanya string | `` class={`a ${cond ? 'b' : ''}`} `` |
| `client:load` on every dashboard card | Membayar JS untuk markup statis | Tanpa directive; island hanya yang interaktif |
| Mock/fake number hardcoded in a component | Angka bisnis bukan milik UI | Kirim dari server / config (plans/07, plans/17) |