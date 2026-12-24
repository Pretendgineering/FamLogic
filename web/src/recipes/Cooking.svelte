<script lang="ts">
  // Cooking Mode: one step at a time in large type, the ingredients as a checklist, a timer for any
  // time a step mentions, and the screen kept awake. Where you were is kept on this device.
  import { onDestroy, onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type RecipeIngredient } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import { durationsIn, line, spokenDuration } from './words';

  let { api, group, recipeId, title, steps, ingredients, onclose }: { api: Api; group: GroupMembership; recipeId: string; title: string; steps: string[]; ingredients: RecipeIngredient[]; onclose: () => void } = $props();

  const key = $derived(`famlogic.cook.${recipeId}`);
  let step = $state(0);
  let done = $state<number[]>([]);
  let started = $state<string[]>([]);
  let error = $state('');
  let lock: { release: () => Promise<void> } | null = null;

  onMount(() => {
    try {
      const saved = JSON.parse(localStorage.getItem(key) ?? 'null');
      if (saved && typeof saved.step === 'number') {
        step = Math.min(Math.max(0, saved.step), Math.max(0, steps.length - 1));
        done = Array.isArray(saved.done) ? saved.done.filter((n: unknown) => typeof n === 'number') : [];
      }
    } catch {
      /* start from the first step */
    }
    const wl = (navigator as unknown as { wakeLock?: { request: (t: 'screen') => Promise<{ release: () => Promise<void> }> } }).wakeLock;
    wl?.request('screen').then((l) => (lock = l)).catch(() => {});
  });
  onDestroy(() => void lock?.release().catch(() => {}));

  function save() {
    try {
      localStorage.setItem(key, JSON.stringify({ step, done }));
    } catch {
      /* the place is not kept; cooking goes on */
    }
  }
  function go(n: number) {
    step = Math.min(Math.max(0, n), steps.length - 1);
    save();
  }
  function tick(i: number) {
    done = done.includes(i) ? done.filter((x) => x !== i) : [...done, i];
    save();
  }
  function finish() {
    try {
      localStorage.removeItem(key);
    } catch {
      /* nothing to clear */
    }
    onclose();
  }
  async function timer(secs: number) {
    error = '';
    try {
      const t = await api.createTimer(group.groupId, { name: `${title}, step ${step + 1}`, kind: 'timer', durationSecs: secs });
      await api.actOnTimer(group.groupId, t.id, 'start');
      started = [...started, `${spokenDuration(secs)} for step ${step + 1}`];
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not start that timer.';
    }
  }
  function keys(e: KeyboardEvent) {
    if (e.target instanceof HTMLInputElement) return;
    if (e.key === 'ArrowRight') go(step + 1);
    else if (e.key === 'ArrowLeft') go(step - 1);
  }
  const times = $derived(durationsIn(steps[step] ?? ''));
</script>

<svelte:window onkeydown={keys} />

<Dialog open={true} title="Cooking {title}" onclose={onclose}>
  <div class="cook">
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if steps.length === 0}
      <p class="step">This recipe has no steps yet.</p>
    {:else}
      <p class="count" aria-live="polite">Step {step + 1} of {steps.length}</p>
      <p class="step">{steps[step]}</p>
      {#each times as secs (secs)}
        <Button variant="secondary" onclick={() => void timer(secs)}>Start a {spokenDuration(secs)} timer</Button>
      {/each}
      {#if started.length > 0}<p class="quiet" role="status">Started {started[started.length - 1]}.</p>{/if}
    {/if}
    <details class="ing" open>
      <summary>Ingredients, {done.length} of {ingredients.length} ready</summary>
      <ul class="plain">
        {#each ingredients as g, i (i)}
          <li><label class="check"><input class="tick" type="checkbox" checked={done.includes(i)} onchange={() => tick(i)} /> <span class={done.includes(i) ? 'got' : ''}>{line(g)}</span></label></li>
        {/each}
      </ul>
    </details>
  </div>
  {#snippet actions()}
    <Button variant="secondary" disabled={step === 0} onclick={() => go(step - 1)}>Previous step</Button>
    {#if step < steps.length - 1}
      <Button onclick={() => go(step + 1)}>Next step</Button>
    {:else}
      <Button onclick={finish}>Finished cooking</Button>
    {/if}
    <Button variant="secondary" onclick={onclose}>Close</Button>
  {/snippet}
</Dialog>

<style>
  .cook { display: grid; gap: var(--s3); min-width: 0; }
  .count { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .step { margin: 0; font-size: 1.6em; line-height: 1.4; overflow-wrap: anywhere; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .plain { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s1); }
  .check { display: flex; align-items: center; gap: var(--s2); min-height: var(--control-min); overflow-wrap: anywhere; }
  .check input { width: var(--control-min); height: var(--control-min); margin: 0; flex: none; }
  .got { text-decoration: line-through; color: var(--c-muted); }
  summary { min-height: var(--control-min); display: flex; align-items: center; cursor: pointer; }
</style>
