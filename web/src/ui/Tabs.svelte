<script lang="ts">
  import { onMount } from 'svelte';
  let { tabs, selected = $bindable(''), onselect }: {
    tabs: { id: string; label: string; icon?: string }[];
    selected?: string;
    onselect?: (id: string) => void;
  } = $props();
  // A still cue, never an animation: when the strip runs past the screen, its far
  // edge fades so the person can tell there is more to scroll to.
  let strip: HTMLDivElement | undefined = $state();
  let moreRight = $state(false);
  function measure() {
    if (!strip) return;
    moreRight = strip.scrollWidth - strip.clientWidth - strip.scrollLeft > 2;
  }
  onMount(() => {
    measure();
    const ro = new ResizeObserver(measure);
    if (strip) ro.observe(strip);
    return () => ro.disconnect();
  });
  function key(e: KeyboardEvent, i: number) {
    const d = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0;
    if (!d) return;
    e.preventDefault();
    const next = tabs[(i + d + tabs.length) % tabs.length];
    selected = next.id;
    onselect?.(next.id);
    (e.currentTarget as HTMLElement).parentElement?.querySelector<HTMLElement>(`[data-id="${next.id}"]`)?.focus();
  }
</script>

<div role="tablist" class={['tabs', moreRight && 'fade']} bind:this={strip} onscroll={measure}>
  {#each tabs as t, i (t.id)}
    <button
      role="tab"
      data-id={t.id}
      aria-selected={selected === t.id}
      tabindex={selected === t.id ? 0 : -1}
      onclick={() => { selected = t.id; onselect?.(t.id); }}
      onkeydown={(e) => key(e, i)}>
      {#if t.icon}<svg viewBox="0 0 24 24" aria-hidden="true"><path d={t.icon} /></svg>{/if}
      {t.label}
    </button>
  {/each}
</div>

<style>
  .tabs {
    display: flex;
    gap: var(--s2);
    overflow-x: auto;
  }
  .fade {
    mask-image: linear-gradient(to right, #000 calc(100% - 2.5rem), transparent);
  }
  button {
    flex: 1 0 auto;
    font: inherit;
    min-height: var(--control-min);
    padding: 0 var(--s3);
    border: 0;
    border-bottom: 4px solid transparent;
    background: transparent;
    color: var(--c-muted);
    cursor: pointer;
  }
  svg {
    width: 1.25em;
    height: 1.25em;
    vertical-align: -0.2em;
    margin-right: var(--s1);
    fill: none;
    stroke: currentColor;
    stroke-width: 2.4;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  button[aria-selected='true'] {
    color: var(--c-text);
    font-weight: 700;
    border-bottom-color: var(--c-accent);
  }
</style>
