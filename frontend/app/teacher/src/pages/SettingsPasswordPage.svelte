<script lang="ts">
  import { Block, Button, Page } from 'framework7-svelte';
  import { getTokens, gql } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';

  let oldPassword = $state('');
  let newPassword = $state('');
  let confirmPassword = $state('');
  let saving = $state(false);
  let msg = $state('');
  let msgKind = $state<'ok' | 'err'>('ok');

  const ERROR_MAP: Record<string, string> = {
    INVALID_CREDENTIALS: 'Kata sandi lama salah.',
    BAD_CREDENTIALS: 'Kata sandi lama salah.',
    WEAK_PASSWORD: 'Kata sandi baru minimal 8 karakter.',
    VALIDATION_FAILED: 'Kata sandi baru minimal 8 karakter.',
    PASSWORD_MISMATCH: 'Kata sandi lama salah.',
  };

  async function save(): Promise<void> {
    msg = '';
    if (!oldPassword || !newPassword || !confirmPassword) {
      msg = 'Semua kolom wajib diisi.';
      msgKind = 'err';
      return;
    }
    if (newPassword.length < 8) {
      msg = 'Kata sandi baru minimal 8 karakter.';
      msgKind = 'err';
      return;
    }
    if (newPassword !== confirmPassword) {
      msg = 'Konfirmasi kata sandi tidak cocok.';
      msgKind = 'err';
      return;
    }
    saving = true;
    try {
      await gql(
        CONFIG as never,
        `mutation($o: String!, $n: String!, $k: String) { changePassword(oldPassword: $o, newPassword: $n, keepRefreshToken: $k) }`,
        { o: oldPassword, n: newPassword, k: getTokens()?.refreshToken ?? null },
      );
      msg = 'Kata sandi berhasil diganti. Gunakan kata sandi baru saat masuk berikutnya.';
      msgKind = 'ok';
      oldPassword = '';
      newPassword = '';
      confirmPassword = '';
    } catch (e) {
      const err = e as { code?: string; message?: string };
      msg = ERROR_MAP[err.code ?? ''] ?? err.message ?? 'Gagal mengganti kata sandi.';
      msgKind = 'err';
    }
    saving = false;
  }
</script>

<Page>
  <PageHeader title="Ganti Kata Sandi" subtitle="Buat kata sandi baru yang kuat" backHref="/profile" />

  <div style="padding-bottom:132px">
    {#if msg}
      <div class="edu-banner {msgKind === 'err' ? 'edu-banner-error' : 'edu-banner-ok'}" role={msgKind === 'err' ? 'alert' : 'status'}>
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
      </div>
    {/if}

    <Block strong inset class="edu-form-card edu-form-stack">
      <label class="edu-field-label">Kata sandi lama
        <input class="edu-field" type="password" bind:value={oldPassword} placeholder="Masukkan kata sandi lama" autocomplete="current-password" />
      </label>
      <label class="edu-field-label">Kata sandi baru
        <input class="edu-field" type="password" bind:value={newPassword} placeholder="Minimal 8 karakter" autocomplete="new-password" />
      </label>
      <label class="edu-field-label">Ulangi kata sandi baru
        <input class="edu-field" type="password" bind:value={confirmPassword} placeholder="Ketik ulang kata sandi baru" autocomplete="new-password" />
      </label>
      <Button fill large class={saving ? 'edu-btn-loading' : undefined} disabled={saving} onclick={save}>{saving ? 'Menyimpan…' : 'Simpan kata sandi'}</Button>
    </Block>
  </div>
</Page>
