<script lang="ts">
  import { destinations, type Section } from './sections';
  let { current, onselect, badges = {} }: { current: Section; onselect: (s: Section) => void; badges?: Partial<Record<Section, number>> } = $props();
</script>

<!-- A bar of destinations: along the bottom on a phone, under the title on a wide screen. -->
<nav class="bar" aria-label="Main">
  {#each destinations as d (d.id)}
    <a
      href={'#/' + d.id}
      class={current === d.id ? 'on' : ''}
      aria-current={current === d.id ? 'page' : undefined}
      onclick={(e) => {
        e.preventDefault();
        onselect(d.id);
      }}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d={d.icon} /></svg>
      <span>{d.label}</span>
      {#if badges[d.id]}<b class="badge" aria-label="{badges[d.id]} waiting">{badges[d.id]}</b>{/if}
    </a>
  {/each}
</nav>

<style>
  .bar {
    display: flex;
    gap: var(--s2);
    margin-bottom: var(--s4);
    border-bottom: 2px solid var(--c-line);
  }
  a {
    position: relative;
    flex: 1 1 0;
    min-height: var(--control-min);
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: var(--s1);
    padding: var(--s2) var(--s2);
    color: var(--c-muted);
    text-decoration: none;
    border-bottom: 4px solid transparent;
    margin-bottom: -2px;
  }
  a.on {
    color: var(--c-text);
    font-weight: 700;
    border-bottom-color: var(--c-accent);
  }
  svg {
    width: 1.5rem;
    height: 1.5rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2.2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .badge {
    position: absolute;
    top: var(--s1);
    right: 25%;
    min-width: 1.25rem;
    text-align: center;
    background: var(--c-accent);
    color: var(--c-on-accent);
    border-radius: var(--r-button);
    font-size: var(--font-hint);
    padding: 0 var(--s1);
  }
  @media (max-width: 720px) {
    .bar {
      position: fixed;
      z-index: 20;
      left: 0;
      right: 0;
      bottom: 0;
      margin: 0;
      gap: 0;
      background: var(--c-surface);
      border-top: 2px solid var(--c-line);
      border-bottom: 0;
      padding-bottom: env(safe-area-inset-bottom);
    }
    a {
      margin-bottom: 0;
      border-bottom: 0;
      border-top: 4px solid transparent;
    }
    a.on {
      border-top-color: var(--c-accent);
    }
  }
</style>
