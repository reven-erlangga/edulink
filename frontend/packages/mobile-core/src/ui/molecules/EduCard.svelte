<!--
  COMPONENT · EduCard (kartu daftar seragam untuk semua halaman)
  Satu bentuk kartu dipakai Beranda ("Perlu Dikerjakan", "Kelas Hari Ini")
  dan Notifikasi: padding, radius, aksen kiri, dan tipografi yang sama.
  Isi fleksibel lewat snippet; ikon kiri dan titik "belum dibaca" opsional.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';

  interface Props {
    href?: string;
    onclick?: (e: Event) => void;
    icon?: string;
    unread?: boolean;
    children: Snippet;
  }
  let { href = undefined, onclick = undefined, icon = undefined, unread = false, children }: Props = $props();
</script>

{#snippet row()}
  <span class="edu-card-row">
    {#if icon}
      <span class="edu-card-icon" aria-hidden="true">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d={icon} /></svg>
      </span>
    {/if}
    <span class="edu-card-body">{@render children()}</span>
    {#if unread}<span class="edu-card-dot" aria-hidden="true"></span>{/if}
  </span>
{/snippet}

{#if href}
  <a class="prevent-router edu-card" {href} {onclick}>{@render row()}</a>
{:else}
  <button type="button" class="edu-card" {onclick}>{@render row()}</button>
{/if}
