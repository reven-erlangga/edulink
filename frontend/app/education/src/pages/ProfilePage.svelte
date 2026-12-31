<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import { getAccessToken, gql, logout, toast } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import PeriodChip from '../components/PeriodChip.svelte';
  import ThemeToggle from '@edulink/mobile-core/ui/atoms/ThemeToggle.svelte';
  import LangToggle from '@edulink/mobile-core/ui/atoms/LangToggle.svelte';
  import { tabLink } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { getMe, roleLabel, type MeInfo } from '../lib/data';
  import { getLang, setLang, t } from '../lib/i18n.svelte';

  let me = $state<MeInfo | null>(null);
  let loadFailed = $state(false);
  let uploading = $state(false);
  let fileInput: HTMLInputElement | undefined = $state(undefined);

  const initials = $derived(
    (me?.fullName ?? '')
      .trim()
      .split(/\s+/)
      .filter((w) => /^[A-Za-z]/.test(w))
      .slice(0, 2)
      .map((w) => w[0]?.toUpperCase() ?? '')
      .join(''),
  );
  const roleText = $derived((me?.roles ?? []).map((r) => roleLabel(r.role)).join(' · '));

  const CHEVRON = 'M10 6L8.59 7.41 13.17 12l-4.58 4.59L10 18l6-6z';

  const API_BASE = CONFIG.apiUrl.replace(/\/graphql$/, '');

  onMount(async () => {
    me = await getMe().catch(() => null);
    loadFailed = !me;
  });

  function pickPhoto(): void {
    fileInput?.click();
  }

  /** Kompres gambar di canvas (maks 256px, JPEG) lalu unggah ke backend. */
  async function compressToDataUrl(file: File): Promise<string> {
    let bitmap: ImageBitmap;
    try {
      bitmap = await createImageBitmap(file);
    } catch {
      throw new Error('Gambar tidak dapat dibaca. Pilih gambar lain.');
    }
    const scale = Math.min(1, 256 / Math.max(bitmap.width, bitmap.height));
    const w = Math.max(1, Math.round(bitmap.width * scale));
    const h = Math.max(1, Math.round(bitmap.height * scale));
    const canvas = document.createElement('canvas');
    canvas.width = w;
    canvas.height = h;
    const ctx = canvas.getContext('2d');
    if (!ctx) throw new Error('canvas tidak tersedia');
    ctx.drawImage(bitmap, 0, 0, w, h);
    bitmap.close?.();
    return canvas.toDataURL('image/jpeg', 0.85);
  }

  async function onFileChange(e: Event): Promise<void> {
    const input = e.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) return;
    if (!file.type.startsWith('image/')) {
      toast.error('File harus berupa gambar (JPG/PNG/WebP).');
      input.value = '';
      return;
    }
    uploading = true;
    try {
      const dataUrl = await compressToDataUrl(file);
      const bearer = await getAccessToken(CONFIG);
      const up = await fetch(`${API_BASE}/uploads/avatar`, {
        method: 'POST',
        headers: {
          'content-type': 'application/json',
          ...(bearer ? { authorization: `Bearer ${bearer}` } : {}),
        },
        body: JSON.stringify({ dataUrl }),
      });
      if (!up.ok) {
        let detail = '';
        try {
          const err = (await up.json()) as { detail?: string };
          detail = err?.detail ?? '';
        } catch {
          /* pakai pesan bawaan */
        }
        throw new Error(detail || `Gagal mengunggah foto (HTTP ${up.status}).`);
      }
      const { url } = (await up.json()) as { url: string };
      const res = await gql<{
        updateMyProfile: { userId: string; fullName: string; email: string; phone: string | null; photoUrl: string | null; roles: Array<{ role: string; schoolId: string | null }>; permissions: string[] } | null;
      }>(
        CONFIG as never,
        `mutation($p: String) { updateMyProfile(photoUrl: $p) { userId fullName email phone photoUrl roles { role schoolId } permissions } }`,
        { p: url },
      );
      if (!res.updateMyProfile) throw new Error('Gagal menyimpan foto profil.');
      me = { ...res.updateMyProfile };
      toast.success('Foto profil diperbarui.');
    } catch (e) {
      toast.error(e instanceof Error && e.message ? e.message : 'Gagal mengganti foto. Periksa koneksi lalu coba lagi.');
    }
    uploading = false;
    input.value = '';
  }
</script>

<Page class="edu-profile-page">
  <PageHeader title={t('profile.title')} subtitle={t('profile.subtitle')} notifyHref="/notifications" />
  <PeriodChip />

  <div class="prof">
    {#if me}
      <section class="prof-head" aria-label={t('profile.title')}>
        <span class="prof-avatar-ring">
          {#if me.photoUrl}
            <img src={me.photoUrl} alt="Foto profil" class="prof-avatar" />
          {:else}
            <span class="prof-avatar" aria-hidden="true">{initials || '?'}</span>
          {/if}
          <button
            type="button"
            class="prof-avatar-edit"
            onclick={pickPhoto}
            disabled={uploading}
            aria-label={t('profile.change_photo')}
            title={t('profile.change_photo')}
          >
            {#if uploading}
              <span class="prof-avatar-spin" aria-hidden="true"></span>
            {:else}
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                <path d="M23 19a2 2 0 0 1-2 2H3a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h4l2-3h6l2 3h4a2 2 0 0 1 2 2z" />
                <circle cx="12" cy="13" r="4" />
              </svg>
            {/if}
          </button>
          <input
            bind:this={fileInput}
            type="file"
            accept="image/png,image/jpeg,image/webp"
            onchange={onFileChange}
            aria-label={t('profile.choose_photo')}
            style="position:absolute;width:1px;height:1px;opacity:0;pointer-events:none"
          />
        </span>
        <h1 class="prof-name">{me.fullName}</h1>
        <p class="prof-sub">{roleText || 'Pengguna EduLink'}</p>
      </section>

      <div class="prof-info">
        <div class="prof-row">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M6.6 10.8c1.4 2.8 3.8 5.1 6.6 6.6l2.2-2.2c.3-.3.7-.4 1-.2 1.1.4 2.3.6 3.6.6.6 0 1 .4 1 1V20c0 .6-.4 1-1 1-9.4 0-17-7.6-17-17 0-.6.4-1 1-1h3.5c.6 0 1 .4 1 1 0 1.3.2 2.5.6 3.6.1.4 0 .8-.2 1l-2.3 2.2z"/></svg>
          <span>{me.phone ?? 'Nomor HP belum diisi'}</span>
        </div>
        <div class="prof-row">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><rect x="3" y="5" width="18" height="14" rx="2"/><path d="M3 7l9 6 9-6"/></svg>
          <span>{me.email}</span>
        </div>
        <div class="prof-row">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><circle cx="12" cy="8" r="4"/><path d="M4 20c0-3.3 3.6-6 8-6s8 2.7 8 6"/></svg>
          <span>{roleText || 'Pengguna'}</span>
        </div>
      </div>

      <h2 class="prof-heading">{t('profile.appearance')}</h2>
      <div class="prof-group">
        <ThemeToggle />
        <div class="prof-lang-row">
          <span class="prof-lang-label">{t('profile.language')}</span>
          <LangToggle lang={getLang()} onSelect={setLang} />
        </div>
      </div>

      <h2 class="prof-heading">{t('profile.account')}</h2>
      <div class="prof-group">
        <a class="prevent-router" href="/settings/profile" onclick={(e: Event) => tabLink(e, '/settings/profile')}>
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4L16.5 3.5z"/></svg>
          <span>{t('profile.full')}</span>
          <svg class="chev" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d={CHEVRON}/></svg>
        </a>
        <a class="prevent-router" href="/settings/devices" onclick={(e: Event) => tabLink(e, '/settings/devices')}>
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><rect x="6" y="2" width="12" height="20" rx="2"/><path d="M11 18h2"/></svg>
          <span>{t('profile.devices')}</span>
          <svg class="chev" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d={CHEVRON}/></svg>
        </a>
        <a class="prevent-router" href="/settings/password" onclick={(e: Event) => tabLink(e, '/settings/password')}>
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><rect x="4" y="10" width="16" height="11" rx="2"/><path d="M8 10V7a4 4 0 0 1 8 0v3"/></svg>
          <span>{t('profile.password')}</span>
          <svg class="chev" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d={CHEVRON}/></svg>
        </a>
        <a class="prevent-router" href="/notifications" onclick={(e: Event) => tabLink(e, '/notifications')}>
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M18 8a6 6 0 1 0-12 0c0 7-3 8-3 8h18s-3-1-3-8"/><path d="M13.7 21a2 2 0 0 1-3.4 0"/></svg>
          <span>{t('profile.notifications')}</span>
          <svg class="chev" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d={CHEVRON}/></svg>
        </a>
      </div>

      <button type="button" class="prof-logout" onclick={() => void logout(CONFIG)}>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M15 4h3a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-3"/><path d="M10 8l-4 4 4 4M6 12h10"/></svg>
        <span>{t('profile.logout')}</span>
      </button>
    {:else if loadFailed}
      <div class="prof-fallback" role="alert">
        <strong>{t('profile.load_failed_title')}</strong>
        <span>{t('profile.load_failed_body')}</span>
      </div>
    {:else}
      <div aria-busy="true" aria-label={t('profile.loading')}>
        <div class="prof-head">
          <div class="edu-skeleton" style="width:92px;height:92px;border-radius:999px"></div>
          <div class="edu-skeleton" style="width:160px;height:20px;margin-top:14px"></div>
          <div class="edu-skeleton" style="width:220px;height:14px;margin-top:10px"></div>
        </div>
        <div class="list-gap"><div class="edu-skeleton" style="height:84px"></div><div class="edu-skeleton" style="height:140px"></div></div>
      </div>
    {/if}
  </div>
</Page>
