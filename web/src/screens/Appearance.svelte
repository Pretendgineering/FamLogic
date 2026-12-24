<script lang="ts">
  import { applyPrefs, readPrefs, savePrefs, themeIds, type Prefs } from '../ui/mode';
  import { themeLabels, themeNotes, themeSwatches } from '../ui/themes.gen';
  import { places } from '../shell/places';
  import { RAIL_EVENT, moveTo, orderIds, readRail, saveRail } from '../shell/railOrder';
  let prefs = $state<Prefs>(readPrefs(localStorage));
  const dark = window.matchMedia('(prefers-color-scheme: dark)');
  const apply = () => applyPrefs(document.documentElement, prefs, dark.matches);
  function change() {
    savePrefs(localStorage, prefs);
    apply();
    window.dispatchEvent(new Event('famlogic:prefs'));
  }

  // ---- the bar on the left: press, hold and drag, or Alt with an arrow key ----
  const movable = places.filter((p) => !p.foot);
  const byId = (id: string) => movable.find((p) => p.id === id)!;
  let order = $state(orderIds(movable, readRail(localStorage)));
  let said = $state('');
  let held = $state<string | null>(null);
  let listEl: HTMLUListElement | undefined = $state();
  let press: { id: string; pointerId: number; x: number; y: number; touch: boolean; active: boolean; timer?: ReturnType<typeof setTimeout> } | null = null;
  const stopScroll = (e: TouchEvent) => e.preventDefault();
  function keep() {
    saveRail(localStorage, order);
    window.dispatchEvent(new Event(RAIL_EVENT));
  }
  function railDown(e: PointerEvent, id: string) {
    if (e.button !== 0) return;
    const el = e.currentTarget as HTMLElement;
    press = { id, pointerId: e.pointerId, x: e.clientX, y: e.clientY, touch: e.pointerType === 'touch', active: false };
    // On touch a short hold starts the drag, so a quick swipe still scrolls.
    if (press.touch) press.timer = setTimeout(() => railStart(el), 350);
  }
  function railStart(el: HTMLElement) {
    if (!press || press.active) return;
    press.active = true;
    held = press.id;
    try { el.setPointerCapture(press.pointerId); } catch { /* the pointer already ended */ }
    window.addEventListener('touchmove', stopScroll, { passive: false });
  }
  function railMove(e: PointerEvent) {
    if (!press || e.pointerId !== press.pointerId) return;
    if (!press.active) {
      if (Math.hypot(e.clientX - press.x, e.clientY - press.y) <= (press.touch ? 10 : 4)) return;
      if (press.touch) return railEnd(); // it was a scroll
      railStart(e.currentTarget as HTMLElement);
    }
    if (!listEl || !press?.active) return;
    const rows = [...listEl.querySelectorAll<HTMLElement>('li')];
    let to = rows.findIndex((r) => e.clientY < r.getBoundingClientRect().top + r.getBoundingClientRect().height / 2);
    if (to < 0) to = rows.length - 1;
    if (order.indexOf(press.id) !== to) order = moveTo(order, press.id, to);
  }
  function railEnd(e?: PointerEvent) {
    if (e && press && e.pointerId !== press.pointerId) return;
    const was = press?.active ? press.id : null;
    if (press?.timer) clearTimeout(press.timer);
    window.removeEventListener('touchmove', stopScroll);
    press = null;
    held = null;
    if (was) {
      keep();
      said = `${byId(was).label} is now number ${order.indexOf(was) + 1} of ${order.length}.`;
    }
  }
  function railKey(e: KeyboardEvent, id: string) {
    if (!e.altKey || (e.key !== 'ArrowUp' && e.key !== 'ArrowDown')) return;
    e.preventDefault();
    const at = order.indexOf(id);
    const to = e.key === 'ArrowUp' ? at - 1 : at + 1;
    if (to < 0 || to >= order.length) return;
    order = moveTo(order, id, to);
    keep();
    said = `${byId(id).label} is now number ${to + 1} of ${order.length}.`;
    queueMicrotask(() => listEl?.querySelector<HTMLElement>(`[data-id="${id}"]`)?.focus());
  }
  function railReset() {
    order = orderIds(movable, []);
    saveRail(localStorage, null);
    window.dispatchEvent(new Event(RAIL_EVENT));
    said = 'The bar is back in its usual order.';
  }

  dark.addEventListener('change', () => prefs.scheme === 'system' && apply());
</script>

<div class="appearance">
  <label>
    View
    <select bind:value={prefs.mode} onchange={change}>
      <option value="standard">Standard</option>
      <option value="easy">Easy Viewing</option>
    </select>
  </label>
  <label>
    Colors
    <select bind:value={prefs.scheme} onchange={change}>
      <option value="system">Match device</option>
      <option value="light">Light</option>
      <option value="dark">Dark</option>
    </select>
  </label>
</div>

<p class="section-label">Colors</p>
<div class="themes" role="group" aria-label="Theme">
  {#each themeIds as id (id)}
    <button type="button" class={['theme', prefs.theme === id && 'on']} aria-pressed={prefs.theme === id} onclick={() => { prefs.theme = id; change(); }}>
      <span class="swatch" aria-hidden="true">
        <span style:background={themeSwatches[id]?.[0]}></span><span style:background={themeSwatches[id]?.[1]}></span><span style:background={themeSwatches[id]?.[2]}></span>
      </span>
      <span class="words"><strong>{themeLabels[id]}</strong><span class="note">{themeNotes[id]}</span></span>
    </button>
  {/each}
</div>

<p class="section-label bar-title">The bar on the left</p>
<p class="hint">Press, hold and drag a place to put the bar in your order, or focus one and hold Alt with the up and down arrows. This browser only.</p>
<ul class="railist" bind:this={listEl} aria-label="Places in the bar on the left, in order">
  {#each order as id (id)}
    <li class={['railrow', held === id && 'held']}>
      <div class="railhandle" role="button" tabindex="0" data-id={id} aria-roledescription="reorderable" aria-label={`${byId(id).label}, number ${order.indexOf(id) + 1} of ${order.length}. Hold Alt and press an arrow key to move it.`} onpointerdown={(e) => railDown(e, id)} onpointermove={railMove} onpointerup={railEnd} onpointercancel={railEnd} onkeydown={(e) => railKey(e, id)}>
        <span class="grip" aria-hidden="true">
          <svg viewBox="0 0 24 24"><path d="M5 8h14M5 12h14M5 16h14" /></svg>
        </span>
        <svg class="rico" viewBox="0 0 24 24" aria-hidden="true"><path d={byId(id).icon} /></svg>
        <span class="rname">{byId(id).label}</span>
      </div>
    </li>
  {/each}
</ul>
<div><button type="button" class="reset" onclick={railReset}>Back to the usual order</button></div>
<p class="sr" role="status">{said}</p>

<style>
  .section-label { margin: var(--s4) 0 var(--s2); }
  .bar-title { margin-top: var(--s5); }
  .hint { margin: 0 0 var(--s2); color: var(--c-muted); font-size: var(--font-hint); }
  .railist { list-style: none; margin: 0 0 var(--s2); padding: 0; display: grid; gap: var(--s1); max-width: 28rem; }
  .railrow.held { opacity: 0.7; }
  .railhandle { display: flex; align-items: center; gap: var(--s3); min-height: var(--control-min); padding: 0 var(--s3); background: var(--c-surface-2); border-radius: var(--r-field); cursor: grab; touch-action: pan-y; user-select: none; }
  .railhandle:focus-visible { outline: 3px solid var(--c-accent); outline-offset: 2px; }
  .railhandle svg { width: 1.4rem; height: 1.4rem; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; flex: none; }
  .grip { color: var(--c-muted); display: inline-flex; }
  .rico { color: var(--c-secondary); }
  .rname { font-weight: 600; }
  .reset { font: inherit; font-weight: 600; min-height: var(--control-min); padding: 0 var(--s3); border: 2px solid var(--c-line); border-radius: 999px; background: none; color: var(--c-text); cursor: pointer; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }
  .themes { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(17rem, 100%), 1fr)); gap: var(--s2); }
  .theme { font: inherit; color: inherit; text-align: left; position: relative; display: flex; align-items: center; gap: var(--s3); min-height: var(--control-min); padding: var(--s2) var(--s3); border-radius: var(--r-field); background: var(--c-surface-2); border: 2px solid transparent; cursor: pointer; }
  .theme.on { border-color: var(--c-accent); background: var(--c-accent-soft); }
  .theme:focus-visible { outline: 3px solid var(--c-accent); outline-offset: 2px; }
  .swatch { display: flex; flex: none; border-radius: 999px; overflow: hidden; border: 1px solid var(--c-line); width: 3.25rem; height: 2rem; }
  .swatch span { flex: 1; }
  .words { display: grid; gap: 2px; min-width: 0; }
  .note { color: var(--c-muted); font-size: var(--font-hint); }
  .appearance {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s3);
    font-size: var(--font-hint);
  }
  label {
    display: grid;
    gap: var(--s1);
  }
  select {
    font: inherit;
    min-height: var(--control-min);
    border: 2px solid transparent;
    border-radius: var(--r-field);
    background: var(--c-surface-2);
    color: var(--c-text);
    padding: 0 var(--s2);
  }
</style>
