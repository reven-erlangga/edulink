<!-- Sakelar bahasa ID / EN generik (dipakai app guru & belajar). -->
<script lang="ts">
  interface Props {
    lang: 'id' | 'en';
    onSelect: (lang: 'id' | 'en') => void;
    label?: string;
  }
  let { lang, onSelect, label = 'Bahasa / Language' }: Props = $props();
  const LANGS: Array<{ code: 'id' | 'en'; label: string }> = [
    { code: 'id', label: 'Indonesia' },
    { code: 'en', label: 'English' },
  ];
</script>

<div class="lang-toggle" role="group" aria-label={label}>
  {#each LANGS as l (l.code)}
    <button
      type="button"
      class="lang-pill"
      class:active={lang === l.code}
      aria-pressed={lang === l.code}
      onclick={() => onSelect(l.code)}
    >
      {l.code.toUpperCase()}
      <span>{l.label}</span>
    </button>
  {/each}
</div>
