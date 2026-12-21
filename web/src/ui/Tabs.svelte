<script lang="ts">
  let { tabs, selected = $bindable(''), onselect }: {
    tabs: { id: string; label: string }[];
    selected?: string;
    onselect?: (id: string) => void;
  } = $props();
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
      onkeydown={(e) => key(e, i)}>{t.label}</button>
  {/each}
</div>

<style>
  .tabs {
    display: flex;
    gap: var(--s2);
    overflow-x: auto;
  }
  button {
    font: inherit;
    min-height: var(--control-min);
    padding: 0 var(--s4);
    border: 0;
    border-bottom: 4px solid transparent;
    background: transparent;
    color: var(--c-muted);
    cursor: pointer;
  }
  button[aria-selected='true'] {
    color: var(--c-text);
    font-weight: 700;
    border-bottom-color: var(--c-accent);
  }
</style>
