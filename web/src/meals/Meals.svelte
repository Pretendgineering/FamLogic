<script lang="ts">
  // The meal plan: a week of slots. A meal moves by pressing, holding and
  // dragging it to another day or slot, or with Alt and the arrow keys.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type Meal, type MealPreviewLine, type MealSuggestion, type MealUseSoon, type Member, type Recipe, type Task } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Card from '../ui/Card.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import { amount } from '../recipes/words';
  import Polls from '../polls/Polls.svelte';
  import Dietary from './Dietary.svelte';
  import { recipeChanges } from './compare';
  import { addDays, dayLabel, iso, nudge, weekDays, weekStart } from './weeks';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();
  let members = $state<Member[]>([]);

  let start = $state(weekStart(new Date()));
  let slots = $state<string[]>(['Breakfast', 'Lunch', 'Dinner']);
  let list = $state<Meal[]>([]);
  let preview = $state<MealPreviewLine[]>([]);
  let recipes = $state<Recipe[]>([]);
  let checklists = $state<Task[]>([]);
  let sendTo = $state('');
  let onlyShort = $state(true);
  let sent = $state('');
  let chores = $state<Task[]>([]);
  let cookChore = $state('');
  let cooksSaid = $state('');
  let error = $state('');
  let busy = $state('');
  const days = $derived(weekDays(start));

  // planning and details
  let planning = $state<{ day: string; slot: string } | null>(null);
  let recipeId = $state('');
  let text = $state('');
  let servings = $state('4');
  let detail = $state<Meal | null>(null);
  let detailServings = $state('');
  let detailCook = $state('');
  let changes = $state<string[] | null>(null);
  let leftDay = $state('');
  let leftSlot = $state('');

  async function load() {
    try {
      const [m, s, p] = await Promise.all([api.meals(group.groupId, days[0], 7), api.mealSlots(group.groupId), api.mealShopping(group.groupId, days[0], 7)]);
      list = m.meals;
      slots = s.slots;
      preview = p.lines;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the meal plan.';
    }
  }
  onMount(() => {
    void load();
    api.members(group.groupId).then((r) => (members = r.members)).catch(() => {});
    api.recipes(group.groupId).then((r) => (recipes = r.recipes)).catch(() => {});
    api.tasks(group.groupId, 'checklists').then((r) => (checklists = r.tasks)).catch(() => {});
    api.tasks(group.groupId, 'chores').then((r) => (chores = r.tasks)).catch(() => {});
    api.mealCookChore(group.groupId).then((r) => (cookChore = r.choreId)).catch(() => {});
  });

  async function linkCooks() {
    cooksSaid = '';
    await act('cooklink', () => api.setMealCookChore(group.groupId, cookChore));
  }
  async function fillCooks() {
    cooksSaid = '';
    await act('cookfill', async () => {
      const r = await api.fillMealCooks(group.groupId, days[0], 7);
      cooksSaid = r.set === 0 ? 'Every meal this week already has a cook.' : `Chose a cook for ${r.set} ${r.set === 1 ? 'meal' : 'meals'}.`;
    });
  }

  async function send() {
    sent = '';
    await act('send', async () => {
      const r = await api.sendMealsToChecklist(group.groupId, { taskId: sendTo, from: days[0], days: 7, onlyShort });
      sent = r.added === 0 ? 'Everything was already on that checklist.' : `Added ${r.added} to the checklist${r.skipped ? `, ${r.skipped} were already there` : ''}.`;
    });
  }
  $effect(() => {
    void refresh;
    void days;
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

  const mealsIn = (day: string, slot: string) => list.filter((m) => m.day === day && m.slot === slot);

  let ideas = $state<MealSuggestion[]>([]);
  let useSoon = $state<MealUseSoon[]>([]);
  function startPlan(day: string, slot: string) {
    planning = { day, slot };
    recipeId = '';
    text = '';
    servings = '4';
    ideas = [];
    useSoon = [];
    api.mealsUsingFoodDueSoon(group.groupId).then((r) => { if (planning?.day === day) useSoon = r.recipes; }).catch(() => {});
    // Ideas from past weeks are a convenience: a failure just leaves the list empty.
    api.mealSuggestions(group.groupId, day).then((r) => { if (planning?.day === day) ideas = r.suggestions; }).catch(() => {});
  }
  function useIdea(i: MealSuggestion) {
    recipeId = i.recipeId ?? '';
    text = i.recipeId ? '' : i.title;
  }
  async function savePlan() {
    const p = planning;
    planning = null;
    if (!p) return;
    const body: { day: string; slot: string; title?: string; recipeId?: string; servings?: number } = { day: p.day, slot: p.slot };
    if (recipeId) body.recipeId = recipeId;
    else body.title = text.trim();
    if (Number(servings) >= 1) body.servings = Number(servings);
    await act('plan', () => api.planMeal(group.groupId, body));
  }

  async function useSwap(insteadOf: string, use: string) {
    const m = detail;
    if (!m) return;
    busy = 'swap';
    try {
      detail = await api.setMealSwap(group.groupId, m.id, insteadOf, use);
      error = '';
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not record the swap.';
    } finally {
      busy = '';
    }
  }
  async function clearSwap(insteadOf: string) {
    const m = detail;
    if (!m) return;
    busy = 'swap';
    try {
      detail = await api.clearMealSwap(group.groupId, m.id, insteadOf);
      error = '';
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not take the swap off.';
    } finally {
      busy = '';
    }
  }

  function open(m: Meal) {
    detail = m;
    detailServings = String(m.servings);
    detailCook = m.cookId ?? '';
    changes = null;
    leftDay = addDays(m.day, 1);
    leftSlot = slots.includes('Lunch') ? 'Lunch' : (slots[0] ?? '');
  }
  async function compareRecipe() {
    const m = detail;
    if (!m?.recipeId || !m.recipeRev) return;
    try {
      const [was, now] = await Promise.all([api.recipe(group.groupId, m.recipeId, m.recipeRev), api.recipe(group.groupId, m.recipeId)]);
      changes = recipeChanges(was, now);
    } catch {
      changes = null;
      error = 'Could not compare the recipe versions.';
    }
  }
  // Leftovers are their own meal on a later day. They add no ingredients and say nothing about who ate the first dinner.
  async function planLeftovers() {
    const m = detail;
    detail = null;
    if (!m || !leftDay || !leftSlot) return;
    await act('leftovers', () => api.planMeal(group.groupId, { day: leftDay, slot: leftSlot, title: `Leftover ${m.title}`, servings: m.servings, leftoverOf: m.id }));
  }
  async function saveDetail() {
    const m = detail;
    detail = null;
    if (!m) return;
    const body: { servings?: number; cookId?: string } = {};
    if (Number(detailServings) >= 1 && Number(detailServings) !== m.servings) body.servings = Number(detailServings);
    if (detailCook !== (m.cookId ?? '')) body.cookId = detailCook;
    if (Object.keys(body).length) await act('detail', () => api.changeMeal(group.groupId, m.id, body));
  }

  // Press, hold and drag. A mouse starts after a few pixels; a finger after a short hold, so a quick swipe still scrolls.
  let dragging = $state<string>('');
  let over = $state('');
  let timer: ReturnType<typeof setTimeout> | undefined;
  let origin: { id: string; x: number; y: number; touch: boolean; el: HTMLElement; pid: number } | null = null;
  let moved = false;

  function cellAt(x: number, y: number): HTMLElement | null {
    return (document.elementFromPoint(x, y) as HTMLElement | null)?.closest('[data-cell]') ?? null;
  }
  function begin(el: HTMLElement) {
    if (!origin) return;
    dragging = origin.id;
    el.setPointerCapture(origin.pid);
  }
  function down(e: PointerEvent, m: Meal) {
    if (e.button > 0) return;
    const el = e.currentTarget as HTMLElement;
    origin = { id: m.id, x: e.clientX, y: e.clientY, touch: e.pointerType !== 'mouse', el, pid: e.pointerId };
    moved = false;
    if (origin.touch) timer = setTimeout(() => begin(el), 280);
  }
  function move(e: PointerEvent) {
    if (!origin) return;
    if (!dragging) {
      const far = Math.hypot(e.clientX - origin.x, e.clientY - origin.y) > 6;
      if (origin.touch && far) {
        clearTimeout(timer);
        origin = null;
        return;
      }
      if (!origin.touch && far) begin(origin.el);
      return;
    }
    moved = true;
    e.preventDefault();
    const c = cellAt(e.clientX, e.clientY);
    over = c ? `${c.dataset.day}|${c.dataset.slot}` : '';
  }
  async function up(e: PointerEvent) {
    clearTimeout(timer);
    const id = dragging;
    const target = over;
    dragging = '';
    over = '';
    origin = null;
    if (!id || !target) return;
    const [day, slot] = target.split('|');
    const m = list.find((x) => x.id === id);
    if (m && (m.day !== day || m.slot !== slot)) await act('move', () => api.changeMeal(group.groupId, id, { day, slot }));
    e.stopPropagation();
  }
  function keys(e: KeyboardEvent, m: Meal) {
    if (e.altKey && e.key.startsWith('Arrow')) {
      e.preventDefault();
      const to = nudge(days, slots, m.day, m.slot, e.key);
      if (to) void act('move', () => api.changeMeal(group.groupId, m.id, to));
    }
  }
  function click(m: Meal) {
    if (moved) {
      moved = false;
      return;
    }
    open(m);
  }
  const shift = (n: number) => (start = new Date(start.getFullYear(), start.getMonth(), start.getDate() + n));
</script>

<Card title="Meal plan">
  <section class="meals" aria-label="Meal plan">
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    <div class="nav">
      <Button variant="secondary" onclick={() => shift(-7)}>Earlier week</Button>
      <strong>{dayLabel(days[0])} to {dayLabel(days[6])}</strong>
      <Button variant="secondary" onclick={() => shift(7)}>Later week</Button>
    </div>
    <div class="week" style="--rows: {slots.length + 1}">
    {#each days as day (day)}
      <div class="day">
        <h3 class="dayname section-label">{dayLabel(day)}</h3>
        {#each slots as slot (slot)}
          <div class={over === `${day}|${slot}` ? 'cell hot' : 'cell'} data-cell data-day={day} data-slot={slot}>
            <span class="slot">{slot}</span>
            <div class="chips">
              {#each mealsIn(day, slot) as m (m.id)}
                <button
                  class={dragging === m.id ? 'chip lifted' : 'chip'}
                  onpointerdown={(e) => down(e, m)}
                  onpointermove={move}
                  onpointerup={(e) => void up(e)}
                  onpointercancel={() => { clearTimeout(timer); dragging = ''; over = ''; origin = null; }}
                  onclick={() => click(m)}
                  onkeydown={(e) => keys(e, m)}
                >{m.title}{m.leftoverOf ? ' (leftovers)' : ''}</button>
              {/each}
              <button type="button" class="add" onclick={() => startPlan(day, slot)}><span class="sr">Plan {slot} on {dayLabel(day)}</span><span aria-hidden="true">+ Add</span></button>
            </div>
          </div>
        {/each}
      </div>
    {/each}
    </div>
    {#if chores.length > 0}
      <div class="cooks">
        <h3 class="dayname section-label">Cooks</h3>
        <label class="f">Take turns using the rotation of
          <select bind:value={cookChore} onchange={() => void linkCooks()}>
            <option value="">No rotation, choose cooks by hand</option>
            {#each chores as c (c.id)}<option value={c.id}>{c.title}</option>{/each}
          </select>
        </label>
        {#if cookChore}
          <Button variant="secondary" disabled={busy === 'cookfill'} onclick={() => void fillCooks()}>Choose cooks for this week</Button>
          <p class="quiet">Meals that already have a cook keep it.</p>
        {/if}
        {#if cooksSaid}<p class="quiet" role="status">{cooksSaid}</p>{/if}
      </div>
    {/if}
    <h3 class="dayname section-label">Shopping preview for the week</h3>
    {#if preview.length === 0}
      <p class="quiet">Nothing to buy yet. Plan a meal with a recipe to see what it needs.</p>
    {:else}
      <ul class="plain">
        {#each preview as l, i (i)}
          <li>{l.toTaste ? `${l.name}, to taste` : [l.quantity !== undefined ? amount(l.quantity) : '', l.unit ?? '', l.name].filter(Boolean).join(' ')}<span class="quiet"> for {l.meals.join(', ')}{l.swappedFor ? `, instead of ${l.swappedFor}` : ''}</span></li>
        {/each}
      </ul>
      {#if checklists.length > 0}
        <div class="send">
          <label class="f">Send to a checklist
            <select bind:value={sendTo}>
              <option value="">Choose a checklist</option>
              {#each checklists as c (c.id)}<option value={c.id}>{c.title}</option>{/each}
            </select>
          </label>
          <label class="check"><input type="checkbox" bind:checked={onlyShort} /> Only what the pantry does not cover</label>
          <Button variant="secondary" disabled={!sendTo || busy === 'send'} onclick={() => void send()}>Send the week to the checklist</Button>
          {#if sent}<p class="quiet" role="status">{sent}</p>{/if}
        </div>
      {/if}
    {/if}
  </section>
</Card>

{#if planning}
  <Dialog open={true} title="Plan {planning.slot} on {dayLabel(planning.day)}" onclose={() => (planning = null)}>
    {#if useSoon.length}
      <div class="chips" role="group" aria-label="Meals that use food due soon">
        <span class="quiet">Uses food due soon</span>
        {#each useSoon as u (u.recipeId)}
          <button type="button" class="idea" onclick={() => (recipeId = u.recipeId)}>{u.title} (uses {u.uses.join(', ')})</button>
        {/each}
      </div>
    {/if}
    {#if ideas.length}
      <div class="chips" role="group" aria-label="Meals you have had before">
        <span class="quiet">Had before</span>
        {#each ideas as i (i.title + (i.recipeId ?? ''))}
          <button type="button" class="idea" onclick={() => useIdea(i)}>{i.title}{i.times > 1 ? ` (${i.times})` : ''}</button>
        {/each}
      </div>
    {/if}
    <label class="f">Recipe
      <select bind:value={recipeId}>
        <option value="">No recipe, just a description</option>
        {#each recipes as r (r.id)}<option value={r.id}>{r.title}</option>{/each}
      </select>
    </label>
    {#if !recipeId}
      <label class="f">What is it
        <input bind:value={text} maxlength="160" />
      </label>
    {/if}
    <label class="f">Servings
      <input type="number" min="1" max="200" bind:value={servings} />
    </label>
    {#snippet actions()}
      <Button disabled={!recipeId && !text.trim()} onclick={() => void savePlan()}>Plan it</Button>
      <Button variant="secondary" onclick={() => (planning = null)}>Cancel</Button>
    {/snippet}
  </Dialog>
{/if}

{#if detail}
  <Dialog open={true} title={detail.title} onclose={() => (detail = null)}>
    <p class="quiet">{detail.slot} on {dayLabel(detail.day)}{detail.recipeRev ? `, recipe version ${detail.recipeRev}` : ''}</p>
    {#if detail.newerRev}<p>The recipe has a newer version ({detail.newerRev}). This meal keeps version {detail.recipeRev} until you update it.</p>
      <Button variant="secondary" onclick={() => void compareRecipe()}>See what changed</Button>
      {#if changes}
        {#if changes.length === 0}<p class="quiet">Nothing a cook would notice has changed.</p>
        {:else}<ul class="changes">{#each changes as c (c)}<li>{c}</li>{/each}</ul>{/if}
      {/if}
    {/if}
    <label class="f">Servings
      <input type="number" min="1" max="200" bind:value={detailServings} />
    </label>
    <label class="f">Cook
      <select bind:value={detailCook}>
        <option value="">Nobody yet</option>
        {#each members.filter((m) => !m.suspended) as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}
      </select>
    </label>
    {#if !detail.leftoverOf}
      <fieldset class="left">
        <legend>Plan the leftovers</legend>
        <label class="f">Day
          <input type="date" bind:value={leftDay} min={detail.day} />
        </label>
        <label class="f">Meal
          <select bind:value={leftSlot}>{#each slots as sl (sl)}<option value={sl}>{sl}</option>{/each}</select>
        </label>
        <Button variant="secondary" disabled={!leftDay || !leftSlot} onclick={() => void planLeftovers()}>Plan leftovers</Button>
        <p class="quiet">Leftovers add nothing to the shopping list.</p>
      </fieldset>
    {/if}
    {#if detail?.swaps?.length}
      <section class="swapped" aria-label="Swaps on this meal">
        <h4 class="section-label">Swapped for this meal only</h4>
        <ul class="plain">
          {#each detail.swaps as v (v.insteadOf)}
            <li>{v.use} instead of {v.insteadOf}. <Button variant="secondary" onclick={() => void clearSwap(v.insteadOf)}>Use {v.insteadOf} again</Button></li>
          {/each}
        </ul>
        <p class="quiet">The recipe is unchanged, and the food tag check above still looks at the recipe's own ingredients. A swap does not make a meal safe: check the labels.</p>
      </section>
    {/if}
    {#if detail}<Dietary {api} {group} onuse={(from, to) => void useSwap(from, to)} ingredients={(recipes.find((r) => r.id === detail?.recipeId)?.ingredients ?? []).map((g) => g.name)} />{/if}
    {#if detail}<Polls {api} {group} hostId={detail.id} hostKind="meal" {members} />{/if}
    {#snippet actions()}
      <Button onclick={() => void saveDetail()}>Save</Button>
      {#if detail?.newerRev}
        <Button variant="secondary" onclick={() => { const m = detail; detail = null; if (m) void act('latest', () => api.changeMeal(group.groupId, m.id, { useLatestRecipe: true })); }}>Use the newest recipe version</Button>
      {/if}
      <Button variant="secondary" onclick={() => { const m = detail; detail = null; if (m) void act('rm', () => api.removeMeal(group.groupId, m.id)); }}>Take it off the plan</Button>
      <Button variant="secondary" onclick={() => (detail = null)}>Close</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .changes { margin: 0; padding-left: var(--s4, 1.25rem); }
  .left { display: grid; gap: var(--s2); border: 1px solid var(--c-line); box-shadow: var(--shadow); background: var(--c-surface); border-radius: var(--r-field); padding: var(--s2); margin: 0; }
  .left legend { padding: 0 var(--s1); }
  .meals { display: grid; gap: var(--s3); min-width: 0; }
  .nav { display: flex; flex-wrap: wrap; gap: var(--s2); align-items: center; justify-content: space-between; }
  .week { display: grid; gap: var(--s3); min-width: 0; }
  .day { display: grid; gap: var(--s1); min-width: 0; }
  .add { font: inherit; min-height: var(--control-min); padding: 0 var(--s3); border: 0; border-radius: var(--r-button); background: transparent; color: var(--c-text); cursor: pointer; }
  .add:hover { background: var(--c-accent-soft); }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }
  .dayname { margin: 0; }
  .cell { display: grid; gap: var(--s1); border: 1px solid var(--c-line); box-shadow: var(--shadow); background: var(--c-surface); border-radius: var(--r-field); padding: var(--s2); min-width: 0; }
  .cell.hot { border-color: var(--c-text); border-width: 3px; }
  .slot { color: var(--c-muted); font-size: var(--font-hint); }
  .chips { display: flex; flex-wrap: wrap; gap: var(--s2); align-items: center; min-width: 0; }
  .chip { font: inherit; min-height: var(--control-min); padding: 0 var(--s3); border: 2px solid var(--c-text); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); touch-action: pan-y; user-select: none; cursor: grab; max-width: 100%; overflow-wrap: anywhere; }
  .idea { font: inherit; min-height: var(--control-min); padding: 0 var(--s3); border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); cursor: pointer; max-width: 100%; overflow-wrap: anywhere; }
  .chip.lifted { opacity: 0.7; cursor: grabbing; }
  .plain { margin: 0; padding-left: var(--s4); overflow-wrap: anywhere; }
  .send, .cooks { display: grid; gap: var(--s2); min-width: 0; }
  .check input { width: var(--control-min); height: var(--control-min); margin: 0; flex: none; }
  .check { display: inline-flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; }
  input, select { font: inherit; width: 100%; box-sizing: border-box; }
  /* From 960px: a column for each day and a row for each meal, the rows lining up across the week. */
  @media (min-width: 60rem) {
    .week { grid-template-columns: repeat(7, minmax(0, 1fr)); gap: var(--s2); }
    .day { grid-row: span var(--rows); grid-template-rows: subgrid; gap: var(--s2); }
    .cell { background: var(--c-surface-2); box-shadow: none; border-color: transparent; align-content: start; }
    .chip { width: 100%; text-align: left; overflow-wrap: anywhere; padding: var(--s1) var(--s2); border-width: 1px; }
  }
</style>
