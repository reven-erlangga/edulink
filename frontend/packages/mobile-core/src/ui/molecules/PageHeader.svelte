<!--
  COMPONENT · PageHeader (reusable header untuk semua halaman)
  Menggantikan navbar F7 yang dihapus. Satu sumber tampilan judul + subjudul.
  - `backHref` diisi → tombol kembali bulat di kiri (untuk halaman detail).
  - `notifyHref` → tombol lonceng notifikasi + badge unread dari backend
    (polling ringan + push lokal browser saat notifikasi baru masuk).
  - `rightHref` + `rightLabel` → avatar bulat di kanan (ukurannya sama 40px
    dengan tombol lonceng). Avatar adalah jalan pintas ke tab Profil, jadi
    navigasinya memakai animasi tab (`fade`, sama seperti menekan Profil di
    bottom navigation) — bukan push halaman detail.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { gql } from '../../api';
  import { getApiConfig } from '../../config';
  import { goBack, goTab, tabLink } from '../../navigation/nav';

  interface Props {
    title: string;
    subtitle?: string;
    /** Halaman detail: tampilkan tombol kembali menuju path ini */
    backHref?: string;
    backLabel?: string;
    /** Tombol notifikasi → halaman notifikasi */
    notifyHref?: string;
    notifyBadge?: number | undefined;
    notifyLabel?: string;
    /** Interval polling unread (detik) dari config server; 0 = tanpa polling. */
    notifyPollSeconds?: number | undefined;
    /** Avatar kanan opsional */
    rightHref?: string;
    rightLabel?: string;
    rightAria?: string;
  }

  let {
    title,
    subtitle = undefined,
    backHref = undefined,
    backLabel = 'Kembali',
    notifyHref = undefined,
    notifyBadge = undefined,
    notifyLabel = 'Notifikasi',
    notifyPollSeconds = undefined,
    rightHref = undefined,
    rightLabel = undefined,
    rightAria = 'Buka profil',
  }: Props = $props();

  let unread = $state(0);
  const badge = $derived(unread);

  $effect(() => {
    if (typeof notifyBadge === 'number' && Number.isFinite(notifyBadge)) {
      unread = Math.max(0, Math.round(notifyBadge));
    }
  });

  async function refreshUnread(): Promise<void> {
    if (!notifyHref) return;
    try {
      const res = await gql<{ notifications: Array<{ id: string; title: string; body: string }> }>(
        getApiConfig(),
        `query { notifications(unreadOnly: true) { id title body } }`,
      );
      const list = res.notifications ?? [];
      unread = list.length;
      // Push lokal browser untuk notifikasi baru yang belum pernah dilihat.
      try {
        const seenKey = 'edulink_seen_notifs';
        const seen = new Set<string>(JSON.parse(localStorage.getItem(seenKey) || '[]') as string[]);
        const fresh = list.filter((n) => !seen.has(n.id));
        if (fresh.length > 0 && typeof Notification !== 'undefined' && Notification.permission === 'granted') {
          for (const n of fresh.slice(0, 3)) {
            new Notification(n.title, { body: n.body, tag: n.id });
          }
        }
        const nextSeen = [...seen, ...list.map((n) => n.id)].slice(-100);
        localStorage.setItem(seenKey, JSON.stringify(nextSeen));
      } catch {
        /* storage/notification bisa diblokir */
      }
    } catch {
      /* diamkan — badge bukan hal kritis */
    }
  }

  onMount(() => {
    if (!notifyHref) return;
    void refreshUnread();
    const onChanged = () => void refreshUnread();
    window.addEventListener('edulink:notifications-changed', onChanged);
    window.addEventListener('focus', onChanged);
    return () => {
      window.removeEventListener('edulink:notifications-changed', onChanged);
      window.removeEventListener('focus', onChanged);
    };
  });

  $effect(() => {
    if (!notifyHref) return;
    const seconds = Number(notifyPollSeconds ?? 0);
    if (!Number.isFinite(seconds) || seconds < 1) return;
    const timer = window.setInterval(() => void refreshUnread(), seconds * 1000);
    return () => window.clearInterval(timer);
  });
</script>

<header class="pg-head" class:pg-head-back={Boolean(backHref)}>
  {#if backHref}
    <button type="button" class="pg-back" aria-label={backLabel} onclick={() => goBack(backHref)}>
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M15 18l-6-6 6-6" />
      </svg>
    </button>
  {/if}
  <div class="pg-head-text">
    <h1 class="pg-title">{title}</h1>
    {#if subtitle}<p class="pg-sub">{subtitle}</p>{/if}
  </div>
  {#if notifyHref || rightHref}
    <div class="pg-actions">
      {#if notifyHref}
        <button type="button" class="pg-icon-btn" aria-label={notifyLabel} onclick={() => goTab(notifyHref)}>
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M18 8a6 6 0 1 0-12 0c0 7-3 8-3 8h18s-3-1-3-8" />
            <path d="M13.7 21a2 2 0 0 1-3.4 0" />
          </svg>
          {#if badge > 0}
            <span class="pg-badge" aria-hidden="true">{badge > 9 ? '9+' : badge}</span>
          {/if}
        </button>
      {/if}
      {#if rightHref}
        <a class="prevent-router pg-avatar" href={rightHref} onclick={(e: Event) => tabLink(e, rightHref, 'fade')} aria-label={rightAria}>
          {rightLabel}
        </a>
      {/if}
    </div>
  {/if}
</header>
