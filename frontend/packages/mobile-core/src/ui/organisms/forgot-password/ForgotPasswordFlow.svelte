<!--
  ORGANISM · ForgotPasswordFlow — dua state untuk app mobile (guru / siswa / orang tua):
    1. request : minta tautan reset berdasarkan identifier (respons generik)
    2. reset   : isi kata sandi baru saat halaman dibuka dengan ?token=...
  Form memanggil BFF client (`/api/auth/forgot-password`, `/api/auth/reset-password`,
  `/api/auth/password-policy`) yang meneruskan ke apps/auth REST.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { Block, Button, Page } from 'framework7-svelte';
  import PageHeader from '../../molecules/PageHeader.svelte';

  interface Props {
    t: (key: string, vars?: Record<string, string | number>) => string;
    clientUrl: string;
    tenant: string;
  }

  interface Policy {
    min_length: number;
    max_length: number;
    require_uppercase: boolean;
    require_lowercase: boolean;
    require_digit: boolean;
    require_symbol: boolean;
  }

  let { t, clientUrl, tenant }: Props = $props();

  type Mode = 'request' | 'sent' | 'reset' | 'done';
  let mode = $state<Mode>('request');
  let identifier = $state('');
  let token = $state('');
  let password = $state('');
  let confirm = $state('');
  let busy = $state(false);
  let error = $state('');
  let policy = $state<Policy | null>(null);

  const base = $derived(clientUrl.replace(/\/$/, ''));

  const hints = $derived.by(() => {
    if (!policy) return [] as string[];
    const out = [t('forgot.policyMin', { min: policy.min_length })];
    if (policy.max_length > 0) out.push(t('forgot.policyMax', { max: policy.max_length }));
    if (policy.require_uppercase) out.push(t('forgot.policyUpper'));
    if (policy.require_lowercase) out.push(t('forgot.policyLower'));
    if (policy.require_digit) out.push(t('forgot.policyDigit'));
    if (policy.require_symbol) out.push(t('forgot.policySymbol'));
    return out;
  });

  function errorText(reason: string | undefined): string {
    const key = `forgot.errors.${reason ?? 'FAILED'}`;
    const text = t(key);
    return text === key ? t('forgot.errors.FAILED') : text;
  }

  async function loadPolicy(): Promise<void> {
    try {
      const res = await fetch(`${base}/api/auth/password-policy`);
      if (res.ok) policy = (await res.json()) as Policy;
    } catch {
      /* policy hints opsional; server tetap menegakkan kebijakan */
    }
  }

  async function postJson(path: string, body: Record<string, unknown>): Promise<{ ok: boolean; reason?: string }> {
    try {
      const res = await fetch(`${base}${path}`, {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify(body),
      });
      const data = (await res.json().catch(() => ({}))) as { ok?: boolean; reason?: string };
      return { ok: res.ok && data.ok !== false, reason: data.reason };
    } catch {
      return { ok: false, reason: 'SERVICE_UNAVAILABLE' };
    }
  }

  async function submitRequest(): Promise<void> {
    error = '';
    if (!identifier.trim()) {
      error = errorText('EMPTY_IDENTIFIER');
      return;
    }
    busy = true;
    const res = await postJson('/api/auth/forgot-password', { identifier: identifier.trim(), tenant });
    busy = false;
    if (!res.ok) {
      error = errorText(res.reason);
      return;
    }
    mode = 'sent';
  }

  async function submitReset(): Promise<void> {
    error = '';
    if (!password) {
      error = errorText('EMPTY_FIELDS');
      return;
    }
    if (password !== confirm) {
      error = errorText('PASSWORD_MISMATCH');
      return;
    }
    busy = true;
    const res = await postJson('/api/auth/reset-password', {
      token,
      password,
      confirmPassword: confirm,
      tenant,
    });
    busy = false;
    if (!res.ok) {
      error = errorText(res.reason);
      if (res.reason === 'RESET_TOKEN_INVALID') {
        token = '';
        mode = 'request';
      }
      return;
    }
    mode = 'done';
  }

  onMount(() => {
    const params = new URLSearchParams(window.location.search);
    const tk = (params.get('token') ?? '').trim();
    if (tk) {
      token = tk;
      mode = 'reset';
      void loadPolicy();
    }
  });
</script>

<Page>
  <PageHeader
    title={mode === 'reset' ? t('forgot.resetTitle') : mode === 'sent' ? t('forgot.sentTitle') : t('forgot.title')}
    subtitle={mode === 'reset'
      ? t('forgot.resetIntro')
      : mode === 'sent'
        ? t('forgot.sentMessage')
        : t('forgot.intro')}
  />

  <div style="padding-bottom:132px">
    {#if error}
      <div class="edu-banner edu-banner-error" role="alert">
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{error}</span>
      </div>
    {/if}

    {#if mode === 'sent'}
      <Block strong inset>
        <p class="edu-hero-name" style="font-size:17px">{t('forgot.sentTitle')}</p>
        <p class="edu-hero-sub">{t('forgot.sentMessage')}</p>
        <div style="margin-top:16px">
          <Button fill large href={base}>{t('forgot.backToLogin')}</Button>
        </div>
      </Block>
    {/if}

    {#if mode === 'done'}
      <Block strong inset>
        <p class="edu-hero-name" style="font-size:17px">{t('forgot.changedPrefix')}</p>
        <div style="margin-top:16px">
          <Button fill large href={base}>{t('forgot.signInLink')}</Button>
        </div>
      </Block>
    {/if}

    {#if mode === 'request'}
      <Block strong inset class="edu-form-card edu-form-stack">
        <form onsubmit={(e) => { e.preventDefault(); void submitRequest(); }}>
          <label class="edu-field-label">{t('forgot.identifierLabel')}
            <input
              class="edu-field"
              name="identifier"
              type="text"
              bind:value={identifier}
              placeholder={t('forgot.identifierPlaceholder')}
              autocomplete="username"
              required
            />
          </label>
          <div style="margin-top:16px">
            <Button class={busy ? 'edu-btn-loading' : undefined} type="submit" fill large disabled={busy}>{t('forgot.requestButton')}</Button>
          </div>
        </form>
      </Block>
    {/if}

    {#if mode === 'reset'}
      <Block strong inset class="edu-form-card edu-form-stack">
        <form onsubmit={(e) => { e.preventDefault(); void submitReset(); }}>
          <label class="edu-field-label">{t('forgot.passwordLabel')}
            <input
              class="edu-field"
              name="password"
              type="password"
              bind:value={password}
              minlength={policy?.min_length}
              placeholder="••••••••"
              autocomplete="new-password"
              required
            />
          </label>
          <label class="edu-field-label">{t('forgot.confirmPasswordLabel')}
            <input
              class="edu-field"
              name="confirmPassword"
              type="password"
              bind:value={confirm}
              minlength={policy?.min_length}
              placeholder="••••••••"
              autocomplete="new-password"
              required
            />
          </label>
          {#if hints.length > 0}
            <ul style="margin:4px 0 0;padding-left:18px;font-size:12px;opacity:.75">
              {#each hints as hint}<li>{hint}</li>{/each}
            </ul>
          {/if}
          <div style="margin-top:16px">
            <Button class={busy ? 'edu-btn-loading' : undefined} type="submit" fill large disabled={busy}>{t('forgot.changeButton')}</Button>
          </div>
        </form>
      </Block>
    {/if}
  </div>
</Page>
