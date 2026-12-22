<script lang="ts">
  // What a caregiver sees. The recipient page and the manager's preview both use this,
  // so the preview is the same thing, not a lookalike.
  import type { CareCardView } from '../api/client';
  import { sectionTitle } from './kinds';
  let { view }: { view: CareCardView } = $props();
  const until = $derived(new Date(view.expiresAt).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' }));
</script>

<div class={view.allowPrint ? 'care' : 'care noprint'}>
  <h2>{view.name}</h2>
  <p class="hint">Care information for {view.recipient}. Works until {until}.</p>
  {#each view.sections as s, i (i)}
    <section>
      <h3>{sectionTitle(s)}</h3>
      <dl>
        {#each s.fields as f, j (j)}
          <dt>{f.label}</dt>
          <dd>{f.value || '—'}</dd>
        {/each}
      </dl>
    </section>
  {:else}
    <p class="hint">Nothing is shared on this card right now.</p>
  {/each}
  {#if !view.allowPrint}<p class="hint print-note">Printing is turned off for this card.</p>{/if}
</div>

<style>
  h2 { margin: 0; font-size: var(--font-card); }
  h3 { margin: var(--s3) 0 var(--s1); font-size: var(--font-body); }
  .hint { margin: var(--s1) 0 0; color: var(--c-muted); font-size: var(--font-hint); }
  dl { margin: 0; display: grid; grid-template-columns: minmax(6rem, max-content) 1fr; gap: var(--s1) var(--s3); }
  dt { color: var(--c-muted); }
  dd { margin: 0; overflow-wrap: anywhere; white-space: pre-line; }
  .print-note { display: none; }
  @media print {
    .noprint > *:not(.print-note) { display: none; }
    .noprint .print-note { display: block; }
  }
</style>
