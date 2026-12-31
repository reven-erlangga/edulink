<script lang="ts">
  import { Page } from 'framework7-svelte';
  import { tabLink } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import { t } from '../lib/i18n.svelte';
  import { MENU_CATEGORIES, MENUS } from '../lib/menus';
</script>

<Page>
  <PageHeader title={t('services.title')} subtitle={t('services.subtitle')} backHref="/" />

  <div class="dash services-page">
    {#each MENU_CATEGORIES as cat (cat.id)}
      {@const items = MENUS.filter((m) => m.category === cat.id)}
      {#if items.length > 0}
        <h2 class="dash-section">{t(cat.labelKey)}</h2>
        <nav class="dash-quick dash-quick-4" aria-label={t(cat.labelKey)}>
          {#each items as m (m.id)}
            <a class="prevent-router dash-quick-card" href={m.href} onclick={(e: Event) => tabLink(e, m.href)}>
              <span class="dash-quick-icon" aria-hidden="true">{@html m.icon}</span>
              {t(m.labelKey)}
            </a>
          {/each}
        </nav>
      {/if}
    {/each}
  </div>
</Page>
