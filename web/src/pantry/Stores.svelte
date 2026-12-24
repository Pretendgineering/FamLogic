<script lang="ts">
  // Stores and their aisle order. A store keeps its aisles in walking order and remembers which aisle
  // an item name belongs to. A shopping checklist that names a store is then shown by those aisles.
  // This only changes how a list is shown: nothing on the list itself is edited.
  // Aisles move by pressing, holding and dragging, or with Alt and the arrow keys.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type ShopStore } from '../api/client';
  import { moveAisle, newAisle, nudgeAisle } from '../lib/aisles';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';

  let { api, group, onclose }: { api: Api; group: GroupMembership; onclose: () => void } = $props();

  let stores = $state<ShopStore[]>([]);
  let openId = $state('');
  let error = $state('');
  let busy = $state(false);
  let storeName = $state('');
  let aisleName = $state('');
  let itemName = $state('');
  let itemAisle = $state('');
  const store = $derived(stores.find((s) => s.id === openId) ?? null);

  const said = (e: unknown, fallback: string) => (e instanceof ApiError ? (e.status === 403 ? 'You may not change stores here.' : e.message) : fallback);

  async function load() {
    try {
      stores = (await api.shopStores(group.groupId)).stores;
      if (!openId && stores.length) openId = stores[0].id;
      error = '';
    } catch (e) {
      error = said(e, 'Could not load the stores.');
    }
  }
  onMount(() => void load());

  async function run(fn: () => Promise<ShopStore | void>) {
    busy = true;
    try {
      const r = await fn();
      if (r) stores = stores.map((s) => (s.id === r.id ? r : s));
      error = '';
    } catch (e) {
      error = said(e, 'That did not work.');
    } finally {
      busy = false;
    }
  }
  async function addStore() {
    const n = storeName.trim();
    if (!n) return;
    busy = true;
    try {
      const s = await api.addShopStore(group.groupId, n);
      stores = [...stores, s].sort((a, b) => a.name.localeCompare(b.name));
      openId = s.id;
      storeName = '';
      error = '';
    } catch (e) {
      error = e instanceof ApiError && e.status === 400 ? 'A store with that name is already here.' : said(e, 'Could not add the store.');
    } finally {
      busy = false;
    }
  }
  const saveAisles = (list: string[]) => run(() => api.updateShopStore(group.groupId, store!.id, store!.name, list));
  async function addAisle() {
    if (!store) return;
    const a = newAisle(store.aisles, aisleName);
    if (!a) {
      error = 'Give an aisle name that is not already in the list. "Other" is kept for items with no aisle.';
      return;
    }
    aisleName = '';
    await saveAisles([...store.aisles, a]);
  }
  const dropAisle = (i: number) => saveAisles(store!.aisles.filter((_, j) => j !== i));
  async function removeStore() {
    if (!store) return;
    const id = store.id;
    await run(() => api.deleteShopStore(group.groupId, id));
    stores = stores.filter((s) => s.id !== id);
    openId = stores[0]?.id ?? '';
  }
  async function remember() {
    if (!store || !itemName.trim() || !itemAisle) return;
    const n = itemName.trim();
    itemName = '';
    await run(() => api.setShopStoreItem(group.groupId, store!.id, n, itemAisle));
  }
  const forget = (name: string) => run(() => api.setShopStoreItem(group.groupId, store!.id, name, ''));

  // Grab and drag, with a short hold on touch so a quick swipe still scrolls.
  let dragging = $state(-1);
  let over = $state(-2);
  let timer: ReturnType<typeof setTimeout> | undefined;
  let origin: { i: number; x: number; y: number; touch: boolean; el: HTMLElement; pid: number } | null = null;
  function begin() {
    if (!origin) return;
    dragging = origin.i;
    origin.el.setPointerCapture(origin.pid);
  }
  function down(e: PointerEvent, i: number) {
    if (e.button > 0) return;
    const el = e.currentTarget as HTMLElement;
    origin = { i, x: e.clientX, y: e.clientY, touch: e.pointerType !== 'mouse', el, pid: e.pointerId };
    if (origin.touch) timer = setTimeout(begin, 280);
  }
  function at(x: number, y: number): number {
    const el = (document.elementFromPoint(x, y) as HTMLElement | null)?.closest('[data-aisle]') as HTMLElement | null;
    return el ? Number(el.dataset.aisle) : -2;
  }
  function move(e: PointerEvent) {
    if (!origin) return;
    if (dragging < 0) {
      const far = Math.hypot(e.clientX - origin.x, e.clientY - origin.y) > 6;
      if (origin.touch && far) {
        clearTimeout(timer);
        origin = null;
      } else if (!origin.touch && far) begin();
      return;
    }
    e.preventDefault();
    over = at(e.clientX, e.clientY);
  }
  async function up() {
    clearTimeout(timer);
    const from = dragging;
    const to = over;
    dragging = -1;
    over = -2;
    origin = null;
    if (from < 0 || to < 0 || from === to || !store) return;
    const next = moveAisle(store.aisles, from, to);
    if (next !== store.aisles) await saveAisles(next);
  }
  function keys(e: KeyboardEvent, i: number) {
    if (e.altKey && (e.key === 'ArrowUp' || e.key === 'ArrowDown')) {
      e.preventDefault();
      const next = nudgeAisle(store!.aisles, i, e.key === 'ArrowUp' ? 'up' : 'down');
      if (next) void saveAisles(next);
    }
  }
</script>

<Dialog open={true} title="Stores and aisles" {onclose}>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  <p class="quiet">Set the aisles of a store in the order you walk them. A shopping list that names the store is then shown by aisle, with anything unknown last under Other. The list itself is never changed.</p>
  <div class="add">
    <label class="f">New store <input bind:value={storeName} /></label>
    <Button variant="secondary" disabled={!storeName.trim() || busy} onclick={() => void addStore()}>Add the store</Button>
  </div>
  {#if stores.length > 0}
    <label class="f">Store
      <select bind:value={openId}>
        {#each stores as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
      </select>
    </label>
  {/if}
  {#if store}
    <h4 class="section-label">Aisles in walking order</h4>
    {#if store.aisles.length === 0}
      <p class="quiet">No aisles yet. Add the first one below.</p>
    {:else}
      <ol class="aisles" data-testid="aisles">
        {#each store.aisles as a, i (a)}
          <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
          <li
            data-aisle={i}
            class={dragging === i ? 'aisle lifted' : over === i ? 'aisle over' : 'aisle'}
            tabindex="0"
            aria-label="{a}, aisle {i + 1} of {store.aisles.length}. Hold and drag, or press Alt and an arrow key, to move it."
            onpointerdown={(e) => down(e, i)}
            onpointermove={move}
            onpointerup={() => void up()}
            onpointercancel={() => { clearTimeout(timer); dragging = -1; over = -2; origin = null; }}
            onkeydown={(e) => keys(e, i)}
          >
            <span>{a}</span>
            <Button variant="secondary" disabled={busy} onclick={() => void dropAisle(i)}>Remove<span class="sr"> the {a} aisle</span></Button>
          </li>
        {/each}
      </ol>
    {/if}
    <div class="add">
      <label class="f">New aisle <input bind:value={aisleName} onkeydown={(e) => { if (e.key === 'Enter') void addAisle(); }} /></label>
      <Button variant="secondary" disabled={!aisleName.trim() || busy} onclick={() => void addAisle()}>Add the aisle</Button>
    </div>

    <h4 class="section-label">Where things are</h4>
    {#if store.items.length === 0}
      <p class="quiet">Nothing remembered yet. Tell it where an item is and any list line containing that name goes in that aisle.</p>
    {:else}
      <ul class="plain">
        {#each store.items as k (k.name)}
          <li class="row"><span>{k.name}: {k.aisle}</span><Button variant="secondary" disabled={busy} onclick={() => void forget(k.name)}>Forget<span class="sr"> {k.name}</span></Button></li>
        {/each}
      </ul>
    {/if}
    {#if store.aisles.length > 0}
      <div class="add">
        <label class="f">Item <input bind:value={itemName} /></label>
        <label class="f">Aisle
          <select bind:value={itemAisle}>
            <option value="">Choose an aisle</option>
            {#each store.aisles as a (a)}<option value={a}>{a}</option>{/each}
          </select>
        </label>
        <Button variant="secondary" disabled={!itemName.trim() || !itemAisle || busy} onclick={() => void remember()}>Remember it</Button>
      </div>
    {/if}
  {/if}
  {#snippet actions()}
    {#if store}<Button variant="secondary" disabled={busy} onclick={() => void removeStore()}>Remove this store</Button>{/if}
    <Button onclick={onclose}>Close</Button>
  {/snippet}
</Dialog>

<style>
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .f { display: grid; gap: var(--s1); }
  .add { display: flex; flex-wrap: wrap; gap: var(--s2); align-items: end; margin: var(--s2) 0; }
  .aisles { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s1); }
  .aisle { display: flex; align-items: center; justify-content: space-between; gap: var(--s2); padding: var(--s2) var(--s3); border: 1px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); cursor: grab; touch-action: pan-y; user-select: none; }
  .aisle.lifted { opacity: 0.6; }
  .aisle.over { outline: 2px solid var(--c-accent); }
  .plain { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s1); }
  .row { display: flex; align-items: center; justify-content: space-between; gap: var(--s2); }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
</style>
