<script lang="ts">
  // Recipes: a kitchen reference and an ingredient source. Scaling is a preview
  // from the server; it never changes the saved recipe.
  import { onMount } from 'svelte';
  import { wantedRecord } from '../search/plan';
  import { Api, ApiError, type GroupMembership, type Recipe, type RecipeIngredient } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Card from '../ui/Card.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import TwoPane from '../ui/TwoPane.svelte';
  import Cooking from './Cooking.svelte';
  import { line, parseQuantity, stepsFrom } from './words';


  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  type Row = { qty: string; unit: string; name: string; toTaste: boolean };
  let list = $state<Recipe[]>([]);
  let error = $state('');
  let busy = $state('');
  let openId = $state('');
  let cooking = $state<Recipe | null>(null);
  const current = $derived(list.find((x) => x.id === openId) ?? null);
  let servingsFor = $state<Record<string, number>>({});
  let scaled = $state<Record<string, RecipeIngredient[]>>({});
  let making = $state(false);
  let editing = $state<Recipe | null>(null);
  let title = $state('');
  let servings = $state('4');
  let shared = $state(false);
  let rows = $state<Row[]>([]);
  let stepsText = $state('');

  async function load() {
    try {
      list = (await api.recipes(group.groupId)).recipes;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load recipes.';
    }
  }
  onMount(() => {
    void load().then(() => {
      // A search result opens its recipe straight away (#/groups/recipes?recipe=...), once.
      const want = wantedRecord(location.hash, 'recipe');
      if (!want) return;
      history.replaceState(null, '', '#/groups/recipes');
      if (list.some((r) => r.id === want)) openId = want;
    });
  });
  $effect(() => {
    void refresh;
    void load();
  });

  async function act(key: string, fn: () => Promise<unknown>) {
    busy = key;
    try {
      await fn();
      error = '';
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'That did not work.';
    } finally {
      busy = '';
    }
  }

  async function show(r: Recipe, n: number) {
    servingsFor[r.id] = n;
    try {
      scaled[r.id] = n === r.servings ? r.ingredients : (await api.scaleRecipe(group.groupId, r.id, n)).ingredients;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not scale that.';
    }
  }
  function toggle(r: Recipe) {
    if (openId === r.id) {
      openId = '';
      return;
    }
    openId = r.id;
    void show(r, r.servings);
  }

  function startNew() {
    editing = null;
    title = '';
    servings = '4';
    shared = false;
    rows = [{ qty: '', unit: '', name: '', toTaste: false }];
    stepsText = '';
    making = true;
  }
  function startEdit(r: Recipe) {
    editing = r;
    title = r.title;
    servings = String(r.servings);
    shared = r.audience === 'group';
    rows = r.ingredients.map((g) => ({ qty: g.quantity === undefined ? '' : String(g.quantity), unit: g.unit ?? '', name: g.name, toTaste: !!g.toTaste }));
    stepsText = r.steps.join('\n');
    making = true;
  }
  const parsed = $derived(rows.map((r) => ({ ...r, q: parseQuantity(r.qty) })));
  const valid = $derived(title.trim() !== '' && Number(servings) >= 1 && parsed.every((r) => r.name.trim() !== '' && r.q !== -1));

  async function save() {
    const ingredients: RecipeIngredient[] = parsed.map((r) => {
      const g: RecipeIngredient = { name: r.name.trim() };
      if (!r.toTaste && typeof r.q === 'number' && r.q >= 0) g.quantity = r.q;
      if (r.unit.trim()) g.unit = r.unit.trim();
      if (r.toTaste) g.toTaste = true;
      return g;
    });
    const r = editing;
    making = false;
    await act('save', () => api.saveRecipe(group.groupId, r?.id ?? null, { title: title.trim(), servings: Number(servings), shared, ingredients, steps: stepsFrom(stepsText) }));
    if (r) openId = '';
  }
</script>

<Card title="Recipes">
  <section class="recipes" aria-label="Recipes">
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    <div><Button onclick={startNew}>New recipe</Button></div>
    {#if list.length === 0}
      <EmptyState what="No recipes yet. Save the ones the family cooks again and again." />
    {:else}
      <TwoPane showDetail={!!current} empty="Pick a recipe on the left." list={rows} detail={pane} />
        {#snippet rows()}
          <ul class="list">
            {#each list as r (r.id)}
              <li class="card">
                <button type="button" class={["head", { selected: openId === r.id }]} aria-label={`Open ${r.title}`} onclick={() => toggle(r)}>
                  <span class="title">{r.title}</span>
                  <span class="meta"><span>Serves {r.servings}</span><span>{r.audience === 'group' ? 'Shown to the group' : 'Private'}</span></span>
                </button>
              </li>
            {/each}
          </ul>
        {/snippet}
        {#snippet pane()}
          {#each current ? [current] : [] as r (r.id)}
            <div class="body">
              <h3 class="rtitle">{r.title}</h3>
              <p class="quiet">Version {r.rev}</p>
              <label class="f">Servings
                <input type="number" min="1" max="200" value={servingsFor[r.id] ?? r.servings} onchange={(e) => void show(r, Math.max(1, Math.round(Number((e.currentTarget as HTMLInputElement).value))))} />
              </label>
              <h3 class="sub section-label">Ingredients</h3>
              <ul class="plain">{#each scaled[r.id] ?? r.ingredients as g, i (i)}<li>{line(g)}</li>{/each}</ul>
              {#if (servingsFor[r.id] ?? r.servings) !== r.servings}<p class="quiet">This is a preview. The saved recipe still serves {r.servings}.</p>{/if}
              <h3 class="sub section-label">Steps</h3>
              <ol class="plain">{#each r.steps as st, i (i)}<li>{st}</li>{/each}</ol>
              <div class="acts">
                <Button onclick={() => (cooking = r)}>Cook {r.title}</Button>
                <Button variant="secondary" onclick={() => window.print()}>Print {r.title}</Button>
                <span class="back"><Button variant="secondary" onclick={() => (openId = '')}>All recipes</Button></span>
              </div>
              {#if r.canEdit}
                <div class="acts">
                  <Button variant="secondary" onclick={() => startEdit(r)}>Edit {r.title}</Button>
                  <Button variant="secondary" busy={busy === 'r' + r.id} onclick={() => act('r' + r.id, () => api.retireRecipe(group.groupId, r.id))}>Retire {r.title}</Button>
                </div>
              {/if}
            </div>
          {/each}
        {/snippet}
    {/if}
  </section>
</Card>

{#each list.filter((x) => x.id === openId) as r (r.id)}
  <!-- The paper page: the title, servings, ingredients as shown and the steps. No navigation, no buttons and no notes of anyone's own. -->
  <section class="sheet" aria-label="Recipe page" data-testid="recipe-sheet">
    <h1>{r.title}</h1>
    <p>Serves {servingsFor[r.id] ?? r.servings}</p>
    <h2>Ingredients</h2>
    <ul>{#each scaled[r.id] ?? r.ingredients as g, i (i)}<li>{line(g)}</li>{/each}</ul>
    <h2>Steps</h2>
    <ol>{#each r.steps as st, i (i)}<li>{st}</li>{/each}</ol>
  </section>
{/each}

{#if cooking}
  <Cooking {api} {group} recipeId={cooking.id} title={cooking.title} steps={cooking.steps} ingredients={scaled[cooking.id] ?? cooking.ingredients} onclose={() => (cooking = null)} />
{/if}

{#if making}
  <Dialog open={true} title={editing ? `Edit ${editing.title}` : 'New recipe'} onclose={() => (making = false)}>
    <label class="f">Title
      <input bind:value={title} maxlength="120" />
    </label>
    <label class="f">Servings
      <input type="number" min="1" max="200" bind:value={servings} />
    </label>
    <label class="check"><input type="checkbox" bind:checked={shared} /> Show it to everyone in the group</label>
    {#each rows as r, i (i)}
      <fieldset class="row">
        <legend>Ingredient {i + 1}</legend>
        <label class="f">Name
          <input bind:value={r.name} maxlength="160" />
        </label>
        <label class="f">Amount (blank for none)
          <input bind:value={r.qty} inputmode="decimal" />
        </label>
        <label class="f">Unit
          <input bind:value={r.unit} maxlength="24" />
        </label>
        <label class="check"><input type="checkbox" bind:checked={r.toTaste} /> To taste, never scaled</label>
        <Button variant="secondary" onclick={() => (rows = rows.filter((_, k) => k !== i))}>Remove ingredient {i + 1}</Button>
      </fieldset>
    {/each}
    <Button variant="secondary" onclick={() => (rows = [...rows, { qty: '', unit: '', name: '', toTaste: false }])}>Add an ingredient</Button>
    <label class="f">Steps, one on each line
      <textarea bind:value={stepsText} rows="6"></textarea>
    </label>
    {#snippet actions()}
      <Button disabled={!valid} onclick={() => void save()}>Save recipe</Button>
      <Button variant="secondary" onclick={() => (making = false)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .sheet { display: none; }
  @media print {
    :global(body *) { visibility: hidden; }
    .sheet, .sheet :global(*) { visibility: visible; }
    .sheet { display: block; position: absolute; left: 0; top: 0; width: 100%; color: #000; background: #fff; padding: 1cm; }
    .sheet h1 { font-size: 22pt; margin: 0 0 0.3cm; }
    .sheet h2 { font-size: 14pt; margin: 0.6cm 0 0.2cm; }
    .sheet ul, .sheet ol { padding-left: 1.2em; margin: 0; }
    .sheet li { margin: 0 0 0.15cm; break-inside: avoid; }
  }
  .recipes { display: grid; gap: var(--s3); min-width: 0; }
  .list { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); min-width: 0; }
  .list > li { min-width: 0; }
  .card { min-width: 0; }
  .head {
    font: inherit; width: 100%; display: grid; gap: var(--s1); text-align: left; cursor: pointer;
    min-height: var(--control-min); padding: var(--s2) var(--s3); color: var(--c-text);
    background: var(--c-surface); border: 1px solid var(--c-line); box-shadow: var(--shadow); border-radius: var(--r-field);
  }
  .head.selected { background: var(--c-accent-soft); }
  .rtitle { margin: 0; font-size: var(--font-card); }
  .title { font-weight: 600; }
  .meta { display: flex; flex-wrap: wrap; gap: var(--s1) var(--s3); color: var(--c-muted); font-size: var(--font-hint); }
  .body { display: grid; gap: var(--s2); min-width: 0; }
  .sub { margin: 0; }
  .plain { margin: 0; padding-left: var(--s4); overflow-wrap: anywhere; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .acts { display: flex; gap: var(--s2); flex-wrap: wrap; min-width: 0; }
  .acts :global(button) { max-width: 100%; white-space: normal; overflow-wrap: anywhere; }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; }
  .check { display: flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
  .check input { width: var(--control-min); height: var(--control-min); margin: 0; flex: none; }
  .row { border: 1px solid var(--c-line); box-shadow: var(--shadow); background: var(--c-surface); border-radius: var(--r-field); margin: 0 0 var(--s3); padding: var(--s2); min-width: 0; }
  input:not([type='checkbox']), textarea { font: inherit; width: 100%; box-sizing: border-box; }
</style>
