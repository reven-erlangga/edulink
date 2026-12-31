<!--
  MOLECULE · Timeline — presentational chronological list (dots + rail).
  Reusable across features: pass `items`; no data fetching or business rules.
-->
<script lang="ts">
  import type { TimelineProps } from './timeline.types';

  let { items, ariaLabel = 'Timeline', class: className = '' }: TimelineProps = $props();
</script>

{#if items.length > 0}
  <ol class="edu-timeline {className}" aria-label={ariaLabel}>
    {#each items as item (item.id)}
      <li class="edu-timeline-item" data-tone={item.tone ?? 'neutral'}>
        <span class="edu-timeline-marker" aria-hidden="true"></span>
        <div class="edu-timeline-body">
          {#if item.timestamp}
            <time class="edu-timeline-time" datetime={item.dateTime ?? undefined}>{item.timestamp}</time>
          {/if}
          <p class="edu-timeline-title">{item.title}</p>
          {#if item.description}
            <p class="edu-timeline-desc">{item.description}</p>
          {/if}
        </div>
      </li>
    {/each}
  </ol>
{/if}

<style>
  .edu-timeline {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
  }

  .edu-timeline-item {
    position: relative;
    display: grid;
    grid-template-columns: 14px minmax(0, 1fr);
    gap: 12px;
    padding-bottom: 18px;
  }

  .edu-timeline-item:last-child {
    padding-bottom: 0;
  }

  .edu-timeline-item:not(:last-child)::before {
    content: '';
    position: absolute;
    left: 6px;
    top: 18px;
    bottom: 0;
    width: 2px;
    border-radius: 999px;
    background: var(--edu-line, #e8e6ee);
  }

  .edu-timeline-marker {
    width: 14px;
    height: 14px;
    margin-top: 3px;
    border-radius: 999px;
    border: 2px solid var(--edu-timeline-tone, var(--edu-primary, #6d28d9));
    background: var(--edu-card-strong, #fff);
    box-sizing: border-box;
  }

  .edu-timeline-item[data-tone='neutral'] {
    --edu-timeline-tone: var(--edu-muted, #6e6b7b);
  }
  .edu-timeline-item[data-tone='info'] {
    --edu-timeline-tone: var(--edu-primary, #6d28d9);
  }
  .edu-timeline-item[data-tone='success'] {
    --edu-timeline-tone: var(--edu-success, #0c7a43);
  }
  .edu-timeline-item[data-tone='warning'] {
    --edu-timeline-tone: var(--edu-warn, #b45309);
  }
  .edu-timeline-item[data-tone='danger'] {
    --edu-timeline-tone: var(--edu-danger, #dc2626);
  }

  .edu-timeline-body {
    min-width: 0;
  }

  .edu-timeline-time {
    display: block;
    margin-bottom: 2px;
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.02em;
    color: var(--edu-muted, #6e6b7b);
  }

  .edu-timeline-title {
    margin: 0;
    font-size: 13px;
    line-height: 1.45;
    color: var(--edu-ink, #16131f);
    overflow-wrap: anywhere;
  }

  .edu-timeline-desc {
    margin: 3px 0 0;
    font-size: 12px;
    line-height: 1.45;
    color: var(--edu-muted, #6e6b7b);
    overflow-wrap: anywhere;
  }
</style>
