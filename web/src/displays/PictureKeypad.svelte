<script lang="ts">
  // Eight big pictures to press in order, for people who cannot read numbers yet. It only reports which
  // picture was pressed; the PIN itself is the digits the pictures stand for.
  import { PICTURES } from './pictures';

  let { onpress, size = 56 }: { onpress: (digit: string) => void; size?: number } = $props();
</script>

<div class="pictures" role="group" aria-label="Pictures">
  {#each PICTURES as p (p.digit)}
    <button type="button" aria-label={p.name} onclick={() => onpress(p.digit)} style:--picture={`${size}px`}>
      <svg viewBox="0 0 24 24" width={size * 0.6} height={size * 0.6} fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        {#each p.shapes as d, i (i)}<path {d} />{/each}
      </svg>
    </button>
  {/each}
</div>

<style>
  .pictures { --picture: 56px; display: grid; grid-template-columns: repeat(4, 1fr); gap: var(--s2); }
  button { display: grid; place-items: center; min-width: var(--picture); min-height: var(--picture); padding: var(--s1); border-radius: var(--r-field); border: 2px solid var(--c-line); background: var(--c-surface-2); color: var(--c-text); font: inherit; }
</style>
