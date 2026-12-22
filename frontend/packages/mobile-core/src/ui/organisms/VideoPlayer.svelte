<!--
  COMPONENT · VideoPlayer (mobile-core, Svelte 5 Runes)
  Pemutar video pembelajaran in-app untuk aplikasi mobile (teacher/education):
  thumbnail + tombol putar → embed HLS diputar di dalam aplikasi (bukan tab baru).
  Label UI diteruskan pemanggil lewat props `labels` (i18n milik app).
-->
<script lang="ts">
  interface Labels {
    play: string;
    close: string;
    openExternal: string;
  }
  interface Props {
    /** URL embed HLS backend (`embedUrl`) — diputar lewat iframe in-app. */
    src: string;
    title?: string;
    poster?: string | null;
    labels: Labels;
  }

  let { src, title = '', poster = null, labels }: Props = $props();

  let playing = $state(false);
  let stopped = $state(false);

  function stop(): void {
    playing = false;
    stopped = true;
  }
</script>

<div class="vp-box">
  {#if playing}
    <iframe
      class="vp-frame"
      {src}
      title={title || labels.play}
      allowfullscreen
      allow="accelerometer; autoplay; encrypted-media; picture-in-picture; fullscreen"
    ></iframe>
    <div class="vp-bar">
      <span class="vp-title">{title}</span>
      <button type="button" class="vp-btn" onclick={stop}>{labels.close}</button>
      <a class="vp-btn" href={src} target="_blank" rel="noopener noreferrer">{labels.openExternal}</a>
    </div>
  {:else}
    <button type="button" class="vp-poster" onclick={() => (playing = true)} aria-label={`${labels.play}: ${title}`}>
      {#if poster}
        <img class="vp-thumb" src={poster} alt="" loading="lazy" />
      {/if}
      <span class="vp-play" aria-hidden="true">
        <svg viewBox="0 0 24 24" width="30" height="30" fill="currentColor"><path d="M8 5v14l11-7z" /></svg>
      </span>
      <span class="vp-label">{stopped ? labels.close : labels.play}{title ? ` · ${title}` : ''}</span>
    </button>
  {/if}
</div>

<style>
  .vp-box {
    border-radius: 12px;
    overflow: hidden;
    background: #000;
  }
  .vp-poster {
    position: relative;
    display: block;
    width: 100%;
    aspect-ratio: 16 / 9;
    border: 0;
    padding: 0;
    cursor: pointer;
    background: #111;
    color: #fff;
  }
  .vp-thumb {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
  .vp-play {
    position: absolute;
    inset: 0;
    display: flex;
    align-items: center;
    justify-content: center;
  }
  .vp-play svg {
    background: rgba(0, 0, 0, 0.55);
    border-radius: 999px;
    padding: 14px;
    box-sizing: content-box;
  }
  .vp-label {
    position: absolute;
    left: 10px;
    right: 10px;
    bottom: 8px;
    font-size: 12px;
    font-weight: 600;
    text-align: left;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    text-shadow: 0 1px 4px rgba(0, 0, 0, 0.8);
  }
  .vp-frame {
    display: block;
    width: 100%;
    aspect-ratio: 16 / 9;
    border: 0;
  }
  .vp-bar {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 10px;
    background: #111;
    color: #fff;
  }
  .vp-title {
    flex: 1;
    min-width: 0;
    font-size: 12px;
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .vp-btn {
    font-size: 12px;
    font-weight: 600;
    color: #fff;
    background: rgba(255, 255, 255, 0.14);
    border: 0;
    border-radius: 8px;
    padding: 6px 10px;
    text-decoration: none;
    cursor: pointer;
  }
</style>
