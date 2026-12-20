<!--
  COMPONENT · ThemeToggle (sakelar mode terang / gelap)
  Perubahan langsung diterapkan ke <html data-theme> dan disimpan di
  localStorage, sehingga semua halaman memakai token warna yang sama.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { getTheme, onThemeChange, setTheme, type ThemeMode } from '@edulink/mobile-core';

  let theme = $state<ThemeMode>('light');
  const isDark = $derived(theme === 'dark');

  onMount(() => {
    theme = getTheme();
    return onThemeChange((mode) => {
      theme = mode;
    });
  });

  function toggle(): void {
    const next: ThemeMode = theme === 'dark' ? 'light' : 'dark';
    setTheme(next);
    theme = next;
  }
</script>

<button
  type="button"
  class="theme-toggle"
  role="switch"
  aria-checked={isDark}
  onclick={toggle}
>
  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    {#if isDark}
      <path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z" />
    {:else}
      <circle cx="12" cy="12" r="4" />
      <path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" />
    {/if}
  </svg>
  <span class="theme-toggle-label">Mode gelap {isDark ? '· aktif' : ''}</span>
  <span class="theme-switch" aria-hidden="true"><span class="theme-switch-knob"></span></span>
</button>
