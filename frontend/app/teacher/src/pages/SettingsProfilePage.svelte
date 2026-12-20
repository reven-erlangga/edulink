<script lang="ts">
  import { onMount } from 'svelte';
  import { Block, Button, Page } from 'framework7-svelte';
  import { gql } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import { CONFIG } from '../lib/config';
  import { getMe, type MeInfo } from '../lib/data';

  let fullName = $state('');
  let phone = $state('');
  let email = $state('');
  let loaded = $state(false);
  let saving = $state(false);
  let msg = $state('');
  let msgKind = $state<'ok' | 'err'>('ok');

  onMount(async () => {
    const me: MeInfo | null = await getMe().catch(() => null);
    fullName = me?.fullName ?? '';
    phone = me?.phone ?? '';
    email = me?.email ?? '';
    loaded = true;
  });

  async function save(): Promise<void> {
    msg = '';
    if (!fullName.trim()) {
      msg = 'Nama lengkap wajib diisi.';
      msgKind = 'err';
      return;
    }
    if (phone.trim().length > 30) {
      msg = 'Nomor HP maksimal 30 karakter.';
      msgKind = 'err';
      return;
    }
    saving = true;
    try {
      const res = await gql<{ updateMyProfile: { fullName: string; phone: string | null } | null }>(
        CONFIG as never,
        `mutation($n: String, $p: String) { updateMyProfile(fullName: $n, phone: $p) { userId fullName email phone photoUrl roles { role schoolId } permissions } }`,
        { n: fullName.trim(), p: phone.trim() },
      );
      if (!res.updateMyProfile) {
        msg = 'Gagal menyimpan profil. Coba lagi.';
        msgKind = 'err';
      } else {
        fullName = res.updateMyProfile.fullName;
        phone = res.updateMyProfile.phone ?? '';
        msg = 'Profil berhasil disimpan.';
        msgKind = 'ok';
      }
    } catch (e) {
      msg = e instanceof Error ? e.message : 'Gagal menyimpan profil. Periksa koneksi lalu coba lagi.';
      msgKind = 'err';
    }
    saving = false;
  }
</script>

<Page>
  <PageHeader title="Profil Lengkap" subtitle="Ubah nama dan nomor HP" backHref="/profile" />

  <div style="padding-bottom:132px">
    {#if msg}
      <div class="edu-banner {msgKind === 'err' ? 'edu-banner-error' : 'edu-banner-ok'}" role={msgKind === 'err' ? 'alert' : 'status'}>
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
      </div>
    {/if}

    {#if !loaded}
      <div class="edu-form-card edu-form-stack" aria-busy="true" aria-label="Memuat profil">
        {#each Array(3) as _, i}
          <div class="edu-skeleton" style="width:34%;height:13px;border-radius:999px"></div>
          <div class="edu-skeleton" style="height:46px;border-radius:12px"></div>
        {/each}
        <div class="edu-skeleton" style="width:82%;height:13px;border-radius:999px"></div>
        <div class="edu-skeleton" style="height:46px;border-radius:999px"></div>
      </div>
    {:else}
    <Block strong inset class="edu-form-card edu-form-stack">
      <label class="edu-field-label">Nama lengkap
        <input class="edu-field" type="text" bind:value={fullName} placeholder="Nama lengkap" autocomplete="name" />
      </label>
      <label class="edu-field-label">Nomor HP
        <input class="edu-field" type="tel" bind:value={phone} placeholder="08xxxxxxxxxx" autocomplete="tel" />
      </label>
      <label class="edu-field-label">Email
        <input class="edu-field" type="email" value={email} readonly disabled aria-readonly="true" />
      </label>
      <p class="edu-form-hint">Email tidak dapat diubah dari sini. Hubungi admin sekolah bila perlu berubah.</p>
      <Button fill large class={saving ? 'edu-btn-loading' : undefined} disabled={saving || !loaded} onclick={save}>{saving ? 'Menyimpan…' : 'Simpan perubahan'}</Button>
    </Block>
    {/if}
  </div>
</Page>
