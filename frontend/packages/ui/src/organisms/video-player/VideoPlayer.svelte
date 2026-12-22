<!--
  COMPONENT · VideoPlayer (Svelte 5 Runes)
  Memutar video pembelajaran HLS (segmen .m3u8) dengan hls.js; fallback native HLS (Safari).
-->
<script lang="ts">
  import type { VideoPlayerStrings } from './video-player.types';
  import type HlsType from 'hls.js';

  interface Props {
    src: string | null;
    poster?: string | null;
    title?: string;
    autoplay?: boolean;
    /** Bahasa UI komponen ('id' default — seluruh label dari kamus ini). */
    /** Label UI dari pemanggil (kamus i18n app). */
    strings: VideoPlayerStrings;
  }

  let { src, poster = null, title, autoplay = false, strings: STR }: Props = $props();
  let displayTitle = $derived(title ?? STR.defaultTitle);

  let videoEl = $state<HTMLVideoElement | null>(null);
  let error = $state<string | null>(null);
  let loading = $state(false);
  let downloadOpen = $state(false);

  $effect(() => {
    const el = videoEl;
    const url = src;
    if (!el || !url) return;
    let hls: HlsType | null = null;
    let cancelled = false;
    error = null;
    loading = true;

    (async () => {
      if (url.endsWith('.m3u8')) {
        try {
          const mod = await import('hls.js');
          const Hls = mod.default;
          if (cancelled) return;
          if (Hls.isSupported()) {
            hls = new Hls({
              maxBufferLength: 30,
              capLevelToPlayerSize: true,
              enableWorker: true,
            });
            hls.loadSource(url);
            hls.attachMedia(el);
            hls.on(Hls.Events.MANIFEST_PARSED, () => {
              loading = false;
              if (autoplay) el.play().catch(() => {});
            });
            hls.on(Hls.Events.ERROR, (_event, data) => {
              if (data.fatal && !cancelled) {
                loading = false;
                error = STR.errLoadFailed;
              }
            });
          } else if (el.canPlayType('application/vnd.apple.mpegurl')) {
            el.src = url;
            el.addEventListener(
              'loadedmetadata',
              () => {
                loading = false;
                if (autoplay) el.play().catch(() => {});
              },
              { once: true },
            );
          } else {
            loading = false;
            error = STR.errHlsUnsupported;
          }
        } catch {
          loading = false;
          error = STR.errPlayerLoad;
        }
      } else {
        el.src = url;
        loading = false;
      }
    })();

    return () => {
      cancelled = true;
      hls?.destroy();
      try {
        el.removeAttribute('src');
        el.load();
      } catch {
        /* noop */
      }
    };
  });
</script>

<div class="overflow-hidden rounded-xl border border-neutral-200 bg-neutral-900 shadow-sm">
  {#if src}
    <div class="relative aspect-video w-full bg-black">
      <video
        bind:this={videoEl}
        class="size-full"
        controls
        playsinline
        preload="metadata"
        poster={poster ?? undefined}
        aria-label={displayTitle}
      >
        <track kind="captions" label={STR.noCaptionsLabel} />
      </video>

      {#if loading}
        <div
          class="pointer-events-none absolute inset-0 flex items-center justify-center bg-black/40"
          role="status"
          aria-live="polite"
        >
          <span class="inline-flex items-center gap-2 rounded-full bg-black/70 px-3 py-1.5 text-xs font-medium text-white">
            <span class="size-3 animate-spin rounded-full border-2 border-white/30 border-t-white"></span>
            {STR.loading}
          </span>
        </div>
      {/if}

      {#if error}
        <div
          class="absolute inset-0 flex flex-col items-center justify-center gap-2 bg-black/80 p-4 text-center"
          role="alert"
        >
          <p class="text-sm font-semibold text-white">{error}</p>
          <button
            type="button"
            class="rounded-md bg-white px-3 py-1.5 text-xs font-semibold text-neutral-900 hover:bg-neutral-100"
            onclick={() => {
              error = null;
              const el = videoEl;
              if (el && src) {
                el.load();
                if (src.endsWith('.m3u8')) {
                  el.src = src;
                }
              }
            }}
          >
            {STR.retry}
          </button>
        </div>
      {/if}
    </div>
  {:else}
    <div class="flex aspect-video w-full flex-col items-center justify-center gap-2 bg-neutral-900 p-6 text-center">
      <span class="text-sm font-semibold text-white">{STR.notReadyTitle}</span>
      <span class="text-xs text-neutral-300">{STR.notReadyBody}</span>
    </div>
  {/if}

  <div class="flex flex-wrap items-center justify-between gap-2 bg-neutral-900 px-3 py-2 text-xs text-neutral-200">
    <span class="truncate font-medium">{displayTitle}</span>
    {#if src}
      <div class="flex items-center gap-1.5">
        <button
          type="button"
          class="rounded bg-white/10 px-2 py-1 text-[11px] font-semibold text-white hover:bg-white/20"
          onclick={() => (downloadOpen = !downloadOpen)}
          aria-expanded={downloadOpen}
        >
          {STR.qualityInfo}
        </button>
        {#if downloadOpen}
          <span class="rounded bg-black/40 px-2 py-1 text-[11px] text-neutral-200">
            {STR.hlsInfo}
          </span>
        {/if}
      </div>
    {/if}
  </div>
</div>
