<script lang="ts">
  import type { Place } from './places';
  import { pictures } from './pictures';
  let { places, current, badges = {} }: { places: Place[]; current: string; badges?: Record<string, number> } = $props();
  const main = $derived(places.filter((p) => !p.foot));
  const foot = $derived(places.filter((p) => p.foot));
</script>

{#snippet item(p: Place)}
  <a
    href={p.href}
    class="place"
    class:on={current === p.id}
    class:off-bar={p.bar === undefined}
    style="--rail:{p.rail};--bar:{p.bar ?? 0}"
    aria-current={current === p.id ? 'page' : undefined}>
    <span class="pill">
      <svg class="line" viewBox="0 0 24 24" aria-hidden="true"><path d={p.icon} /></svg>
      {#if pictures[p.id]}<svg class="picture" viewBox="0 0 24 24" aria-hidden="true">{#each pictures[p.id] as sh}<path d={sh.d} fill={sh.fill} />{/each}</svg>{/if}
      {#if badges[p.id]}<b class="badge" aria-label="{badges[p.id]} waiting">{badges[p.id]}</b>{/if}
    </span>
    <span class="name">{p.label}</span>
  </a>
{/snippet}

<!-- One list of places, drawn two ways: a rail beside the page from tablet width up
     (the last few set apart at its foot, always in view), and a bar along the bottom
     of a phone, which keeps the five that have a bar position. -->
<nav class="nav" aria-label="Main">
  <a class="brand" href="#/home" aria-label="FamLogic home"><img src="/favicon.svg" alt="" width="40" height="40" /></a>
  <div class="main">{#each main as p (p.id)}{@render item(p)}{/each}</div>
  <div class="foot">{#each foot as p (p.id)}{@render item(p)}{/each}</div>
</nav>

<style>
  /* Phone: the bar. The two groups melt into one row ordered by --bar. */
  .nav {
    position: fixed;
    z-index: 20;
    left: 0;
    right: 0;
    bottom: 0;
    display: flex;
    background: var(--c-surface);
    border-top: 1px solid var(--c-line);
    box-shadow: 0 -4px 14px rgb(35 20 80 / 0.08);
    padding-bottom: env(safe-area-inset-bottom);
  }
  .main,
  .foot {
    display: contents;
  }
  .brand {
    display: none;
  }
  .place {
    order: var(--bar);
    flex: 1 1 0;
    min-width: 0;
    min-height: calc(var(--control-min) + var(--s4));
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 2px;
    padding: var(--s2) 0;
    color: var(--c-muted);
    text-decoration: none;
    font-size: 0.78rem;
    font-weight: 600;
  }
  .off-bar {
    display: none;
  }
  .pill {
    position: relative;
    display: grid;
    place-items: center;
    width: 52px;
    height: 30px;
    border-radius: var(--r-button);
    transition: background var(--feedback-ms);
  }
  svg {
    width: 1.4rem;
    height: 1.4rem;
    fill: none;
    stroke: var(--c-secondary);
    stroke-width: 1.8;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  /* Easy Viewing shows the picture icon, larger, in place of the line icon. */
  .picture {
    display: none;
    stroke: none;
  }
  :global([data-mode='easy']) .line {
    display: none;
  }
  :global([data-mode='easy']) .picture {
    display: block;
    width: 2rem;
    height: 2rem;
  }
  :global([data-mode='easy']) .pill {
    height: 40px;
  }
  .place:hover .pill {
    background: var(--c-surface-2);
  }
  .on {
    color: var(--c-text);
  }
  .on .pill {
    background: var(--c-accent-soft);
  }
  .on svg {
    stroke: var(--c-text);
  }
  .name {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    text-align: center;
  }
  .badge {
    position: absolute;
    top: -4px;
    right: 2px;
    min-width: 1.1rem;
    text-align: center;
    background: var(--c-accent);
    color: var(--c-on-accent);
    border-radius: var(--r-button);
    font-size: var(--font-hint);
    line-height: 1.3;
    padding: 0 var(--s1);
  }

  /* Tablet and desktop: the rail. */
  @media (min-width: 600px) {
    .nav {
      position: sticky;
      top: 0;
      flex: none;
      width: 92px;
      height: 100vh;
      height: 100dvh;
      flex-direction: column;
      padding: var(--s4) var(--s1) var(--s2);
      background: transparent;
      border: 0;
      box-shadow: none;
      box-sizing: border-box;
    }
    .main {
      display: flex;
      flex-direction: column;
      gap: 2px;
      flex: 1 1 auto;
      min-height: 0;
      overflow-y: auto;
      scrollbar-width: none;
      /* A still shadow at an edge says there is more to scroll to (no animation). */
      background:
        linear-gradient(var(--c-bg) 30%, transparent) top / 100% 28px no-repeat local,
        linear-gradient(transparent, var(--c-bg) 70%) bottom / 100% 28px no-repeat local,
        radial-gradient(farthest-side at 50% 0, rgb(0 0 0 / 0.22), transparent) top / 100% 10px no-repeat scroll,
        radial-gradient(farthest-side at 50% 100%, rgb(0 0 0 / 0.22), transparent) bottom / 100% 10px no-repeat scroll;
    }
    .main::-webkit-scrollbar {
      display: none;
    }
    .foot {
      display: flex;
      flex-direction: column;
      gap: 2px;
      flex: none;
      margin-top: var(--s2);
      padding-top: var(--s2);
      border-top: 1px solid var(--c-line);
    }
    .brand {
      display: grid;
      place-items: center;
      min-height: var(--control-min);
      padding: 0 0 var(--s2);
    }
    .brand img {
      border-radius: 50%;
    }
    .place {
      order: var(--rail);
      flex: none;
      min-height: 0;
      padding: 4px 0 5px;
      border-radius: 16px;
      font-size: 0.72rem;
    }
    .off-bar {
      display: flex;
    }
    .place:hover {
      color: var(--c-text);
    }
  }
</style>
