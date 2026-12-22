<!--
  ORGANISM · WelcomeCard
  Kartu sambutan: nama pengguna + jam + konteks (tanggal, periode).

  Untuk dashboard: greeting personal + info penting (periode aktif, update
  terakhir). Angka penting boleh ditampilkan sebagai chip di kanan.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import Card from '../../molecules/card/Card.svelte';
  import Avatar from '../../atoms/avatar/Avatar.svelte';

  interface Props {
    userName: string;
    /** Subtitle, mis. "Selamat datang kembali" */
    greeting?: string;
    /** Chips info di kanan (periode, update terakhir) */
    meta?: Snippet | undefined;
    userAvatar?: string | undefined;
    class?: ClassValue;
  }

  let {
    userName,
    greeting = 'Selamat datang kembali',
    meta,
    userAvatar,
    class: className = '',
  }: Props = $props();

  /** Sapaan sesuai waktu lokal tenant (WIB/WITA/WIT dari `ui.timezone`). */
  const timeGreeting = $derived.by(() => {
    const h = new Date().getHours();
    if (h < 11) return 'Selamat pagi';
    if (h < 15) return 'Selamat siang';
    if (h < 18) return 'Selamat sore';
    return 'Selamat malam';
  });
</script>

<Card tone="dark" padding={5} class={['relative overflow-hidden', className].join(' ')}>
  <!-- Dekorasi: lingkaran samar di kanan -->
  <div
    class="pointer-events-none absolute -top-12 -right-8 size-48 rounded-full bg-white/5"
    aria-hidden="true"
  ></div>
  <div
    class="pointer-events-none absolute -right-16 -bottom-20 size-56 rounded-full bg-white/5"
    aria-hidden="true"
  ></div>

  <div class="relative flex items-center justify-between gap-4">
    <div class="flex min-w-0 items-center gap-3">
      {#if userAvatar}
        <Avatar name={userName} src={userAvatar} size="lg" />
      {/if}
      <div class="min-w-0">
        <p class="text-neutral-0 truncate text-lg font-bold">
          {timeGreeting}, {userName}
        </p>
        <p class="text-neutral-400 truncate text-xs">{greeting}</p>
      </div>
    </div>

    {#if meta}
      <div class="relative hidden shrink-0 md:block">{@render meta()}</div>
    {/if}
  </div>

  {#if meta}
    <div class="relative mt-3 md:hidden">{@render meta()}</div>
  {/if}
</Card>