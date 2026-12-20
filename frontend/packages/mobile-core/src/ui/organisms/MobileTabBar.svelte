<!--
  ORGANISM · MobileTabBar (bottom navigation floating + FAB tengah)
  Satu implementasi untuk app guru & belajar: portal ke <body>, animasi
  slide down/up serentak transisi halaman, dan status aktif berpindah
  segera saat tap (bersamaan ripple) lewat nav-intent.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { f7ready } from 'framework7-svelte';
  import { NAV_INTENT_EVENT, goFade } from '../../navigation/nav';

  export interface MobileTabItem {
    key: string;
    href: string;
    label: string;
    icon: string;
  }

  interface Props {
    items: MobileTabItem[];
    fab: { href: string; label: string; icon: string };
    ariaLabel: string;
    visibleFor: (pathname: string, query: string) => boolean;
  }

  let { items, fab, ariaLabel, visibleFor }: Props = $props();

  let wrapEl: HTMLElement | undefined = $state();
  let barW = $state(356);

  let current = $state(window.location.pathname);
  let search = $state(window.location.search);
  let showTabbar = $state(visibleFor(window.location.pathname, window.location.search));

  // Animasi slide: sembunyi = slide down dulu (260ms) baru unmount; muncul = slide up.
  let navMounted = $state(false);
  let navShown = $state(false);
  let hideTimer: ReturnType<typeof setTimeout> | undefined;
  let rafA = 0;
  let rafB = 0;

  $effect(() => {
    const want = showTabbar;
    if (hideTimer) clearTimeout(hideTimer);
    if (rafA) cancelAnimationFrame(rafA);
    if (rafB) cancelAnimationFrame(rafB);
    if (want) {
      navMounted = true;
      rafA = requestAnimationFrame(() => {
        rafB = requestAnimationFrame(() => {
          navShown = true;
        });
      });
    } else {
      navShown = false;
      hideTimer = setTimeout(() => {
        navMounted = false;
      }, 280);
    }
    return () => {
      if (hideTimer) clearTimeout(hideTimer);
      if (rafA) cancelAnimationFrame(rafA);
      if (rafB) cancelAnimationFrame(rafB);
    };
  });

  // Bentuk bar: pill penuh + cradle FAB dengan sudut/lips membulat (bukan mask
  // radial yang menyisakan ujung runcing + bayangan kotak). Lebar mengikuti bar.
  const barPath = $derived.by(() => {
    const W = Math.max(240, barW);
    const H = 68;
    const corner = 34;
    const cx = W / 2;
    // Cradle konsentris dengan FAB: radius = FAB 48/2 + gap 10 = 34; pusat y=0 (tepi atas bar).
    const rn = 34;
    const f = 13;
    const fx = Math.sqrt(rn * rn - f * f);
    return [
      `M ${corner} 0`,
      `H ${cx - rn - f}`,
      `C ${cx - rn - f * 0.35} 0, ${cx - rn - 1} ${f * 0.45}, ${cx - fx} ${f}`,
      `A ${rn} ${rn} 0 0 0 ${cx + fx} ${f}`,
      `C ${cx + rn + 1} ${f * 0.45}, ${cx + rn + f * 0.35} 0, ${cx + rn + f} 0`,
      `H ${W - corner}`,
      `A ${corner} ${corner} 0 0 1 ${W} ${corner}`,
      `V ${H - corner}`,
      `A ${corner} ${corner} 0 0 1 ${W - corner} ${H}`,
      `H ${corner}`,
      `A ${corner} ${corner} 0 0 1 0 ${H - corner}`,
      `V ${corner}`,
      `A ${corner} ${corner} 0 0 1 ${corner} 0`,
      'Z',
    ].join(' ');
  });

  const activeHref = $derived.by(() => {
    let best: string | null = null;
    for (const item of items) {
      const href = item.href;
      const matches = href === '/' ? current === '/' : current === href || current.startsWith(href + '/');
      if (matches && (best === null || href.length > best.length)) best = href;
    }
    return best;
  });
  const fabActive = $derived(current === fab.href || current.startsWith(fab.href + '/'));

  function setActive(href: string) {
    try {
      current = new URL(href, window.location.origin).pathname;
    } catch {
      /* href relatif tidak valid */
    }
  }

  function go(href: string, event: Event) {
    event.preventDefault();
    event.stopPropagation();
    // Warna aktif berpindah seketika saat tombol disentuh (bersamaan ripple),
    // tidak menunggu routeChanged setelah transisi halaman selesai.
    setActive(href);
    goFade(href);
  }

  // Portal ke <body>: di luar root F7 agar tidak ikut transform transisi halaman.
  function portal(node: HTMLElement) {
    if (node.parentElement !== document.body) document.body.appendChild(node);
    return {
      destroy() {
        node.remove();
      },
    };
  }

  // Nav baru ada setelah navMounted → pasang ResizeObserver lewat $effect agar
  // viewBox path selalu sama dengan lebar bar (cradle tetap lingkaran sempurna
  // & FAB tetap center di layar sempit 320-387px maupun tablet >=720px).
  $effect(() => {
    const el = wrapEl;
    if (!el) return;
    const measure = () => {
      barW = Math.round(el.getBoundingClientRect().width) || 356;
    };
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  });

  onMount(() => {
    const sync = () => {
      current = window.location.pathname;
      search = window.location.search;
      showTabbar = visibleFor(current, search);
    };
    const onIntent = (event: Event) => {
      const href = (event as CustomEvent<string>).detail;
      try {
        const url = new URL(href, window.location.origin);
        showTabbar = visibleFor(url.pathname, url.search);
        current = url.pathname;
        search = url.search;
      } catch {
        /* biarkan sync yang menentukan */
      }
    };
    window.addEventListener(NAV_INTENT_EVENT, onIntent);
    sync();
    f7ready((f7) => {
      f7.views.main?.on('routeChanged', sync);
    });
    window.addEventListener('popstate', sync);
    return () => {
      window.removeEventListener(NAV_INTENT_EVENT, onIntent);
      window.removeEventListener('popstate', sync);
    };
  });
</script>

{#if navMounted}
  <nav bind:this={wrapEl} class="edu-tabbar-wrap" class:is-hidden={!navShown} aria-hidden={!navShown} use:portal aria-label={ariaLabel}>
    <div class="edu-tabbar">
      <svg class="edu-tabbar-bg" viewBox={`0 0 ${Math.max(240, barW)} 68`} preserveAspectRatio="none" aria-hidden="true">
        <path d={barPath} />
      </svg>
      {#each items.slice(0, 2) as item (item.key)}
        <button
          type="button"
          class="edu-tab"
          onpointerdown={() => setActive(item.href)}
          onclick={(e: Event) => go(item.href, e)}
          aria-label={item.label}
          title={item.label}
          aria-current={activeHref === item.href ? 'page' : undefined}
        >
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d={item.icon} /></svg>
          <span class="edu-tab-label">{item.label}</span>
        </button>
      {/each}
      <span class="edu-tab-spacer" aria-hidden="true"></span>
      {#each items.slice(2) as item (item.key)}
        <button
          type="button"
          class="edu-tab"
          onpointerdown={() => setActive(item.href)}
          onclick={(e: Event) => go(item.href, e)}
          aria-label={item.label}
          title={item.label}
          aria-current={activeHref === item.href ? 'page' : undefined}
        >
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d={item.icon} /></svg>
          <span class="edu-tab-label">{item.label}</span>
        </button>
      {/each}
    </div>
    <button
      type="button"
      class="edu-fab"
      class:active={fabActive}
      onpointerdown={() => setActive(fab.href)}
      onclick={(e: Event) => go(fab.href, e)}
      aria-label={fab.label}
      aria-current={fabActive ? 'page' : undefined}
    >
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d={fab.icon} />
      </svg>
    </button>
  </nav>
{/if}
