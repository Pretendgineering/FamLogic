<script lang="ts">
    let { tabs, selected = $bindable(''), onselect }: {
    tabs: { id: string; label: string; icon?: string }[];
    selected?: string;
    onselect?: (id: string) => void;
  } = $props();
  // Tabs wrap onto a second row on a narrow screen, as on Android, so none is hidden
  // off the edge and nothing needs a cue to say there is more.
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

<div role="tablist" class="tabs">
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
  /* A pill track; the chosen tab is raised on the surface. */
  .tabs {
    display: flex;
    gap: var(--s1);
    flex-wrap: wrap;
    background: var(--c-surface-2);
    border-radius: calc(var(--control-min) / 2 + var(--s1));
    padding: var(--s1);
  }
  button {
    flex: 1 0 auto;
    font: inherit;
    min-height: var(--control-min);
    padding: 0 var(--s3);
    border: 0;
    border-radius: var(--r-button);
    background: transparent;
    color: var(--c-muted);
    cursor: pointer;
  }
  button:hover:not([aria-selected='true']) {
    color: var(--c-text);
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
    background: var(--c-surface);
    box-shadow: 0 1px 3px rgb(0 0 0 / 0.15);
  }
</style>
