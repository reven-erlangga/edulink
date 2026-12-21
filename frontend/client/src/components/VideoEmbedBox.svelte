<script lang="ts">  import { pageStrings } from '@/lib/i18n';

  interface Props {
    embedUrl: string;
    embedCode: string;
    watchUrl: string;
    /** Bahasa UI komponen ('id' default — seluruh label dari kamus ini). */
    locale?: 'id' | 'en';
  }
  let { embedUrl, embedCode, watchUrl, locale = 'id' }: Props = $props();

  const STR = $derived(pageStrings(locale, 'comp-video-embed-box'));
  let copied = $state(false);

  async function copy() {
    try {
      await navigator.clipboard.writeText(embedCode);
      copied = true;
      setTimeout(() => (copied = false), 2000);
    } catch {
      copied = false;
    }
  }
</script>

<div class="space-y-3 rounded-xl border border-neutral-200 bg-neutral-0 p-4">
  <div>
    <h2 class="text-sm font-bold text-neutral-900">{STR.title}</h2>
    <p class="mt-0.5 text-xs text-neutral-500">{STR.hint}</p>
  </div>
  <pre class="overflow-x-auto rounded-lg bg-neutral-900 p-3 text-[11px] leading-relaxed text-neutral-100"><code>{embedCode}</code></pre>
  <div class="flex flex-wrap items-center gap-2">
    <button
      type="button"
      onclick={copy}
      class="inline-flex h-9 items-center rounded-lg bg-brand-600 px-3 text-xs font-semibold text-white hover:bg-brand-700"
    >
      {copied ? STR.copied : STR.copy}
    </button>
    <a
      href={embedUrl}
      target="_blank"
      rel="noopener noreferrer"
      class="inline-flex h-9 items-center rounded-lg border border-neutral-200 px-3 text-xs font-medium text-neutral-700 hover:bg-neutral-50"
    >
      {STR.openEmbed}
    </a>
    <a
      href={watchUrl}
      class="inline-flex h-9 items-center rounded-lg border border-neutral-200 px-3 text-xs font-medium text-neutral-700 hover:bg-neutral-50"
    >
      {STR.watchLink}
    </a>
  </div>
</div>
