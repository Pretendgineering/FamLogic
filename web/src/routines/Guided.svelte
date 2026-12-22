<script lang="ts">
  // Guided mode for one run: a single step at a time, large, with a picture countdown. It is only
  // ever shown on request; the ordinary checklist stays as it is. The clock is a help, not a judge:
  // when the time is up nothing is finished, skipped or marked down. The person can finish the step,
  // ask for more time or ask for help.
  import { onDestroy } from 'svelte';
  import type { RoutineRun } from '../api/client';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import { allowedSecs, clockWords, currentStep, estimateLeft, progress, usedFraction } from './labels';

  let { run, busy, asked, ondone, onask, onclose }: {
    run: RoutineRun;
    busy: boolean;
    asked: (position: number, kind: string) => boolean;
    ondone: (position: number) => void;
    onask: (position: number, kind: 'more_time' | 'help') => void;
    onclose: () => void;
  } = $props();

  const step = $derived(currentStep(run));
  const allowed = $derived(step ? allowedSecs(step) : 0);
  let elapsed = $state(0);
  let paused = $state(false);
  let at = $state(-1);

  // A new step starts its clock again; extra time simply moves the limit.
  $effect(() => {
    const p = step?.position ?? -1;
    if (p !== at) {
      at = p;
      elapsed = 0;
      paused = false;
    }
  });
  const tickTimer = setInterval(() => {
    if (!paused && step && allowed > 0) elapsed += 1;
  }, 1000);
  onDestroy(() => clearInterval(tickTimer));

  const used = $derived(usedFraction(allowed, elapsed));
  const R = 54;
  const C = 2 * Math.PI * R;
  const words = $derived(clockWords(allowed, elapsed));
  const p = $derived(progress(run));
</script>

<Dialog open={true} title={run.title} {onclose}>
  <div class="guided">
    {#if step}
      <div class="now">
        <div class="ring" aria-hidden="true">
          <svg viewBox="0 0 120 120" width="120" height="120">
            <circle cx="60" cy="60" r={R} fill="none" stroke="var(--c-line)" stroke-width="10" />
            {#if allowed > 0}
              <circle cx="60" cy="60" r={R} fill="none" stroke="var(--c-text)" stroke-width="10" stroke-dasharray={C} stroke-dashoffset={C * used} transform="rotate(-90 60 60)" />
            {/if}
          </svg>
          <span class="pic">{step.picture || '•'}</span>
        </div>
        <div class="words">
          <div class="text">{step.text}</div>
          {#if words}<div class="clock" role="status">{words}</div>{/if}
          <div class="quiet">Step {p.done + 1} of {p.total}{estimateLeft(run) ? `. ${estimateLeft(run)}` : ''}</div>
        </div>
      </div>
    {:else}
      <p class="text">Every step is done.</p>
    {/if}
  </div>
  {#snippet actions()}
    {#if step}
      <Button {busy} onclick={() => ondone(step.position)}>Done: {step.text}</Button>
      {#if allowed > 0}<Button variant="secondary" onclick={() => (paused = !paused)}>{paused ? 'Carry on' : 'Pause'}</Button>{/if}
      <Button variant="secondary" disabled={asked(step.position, 'more_time')} onclick={() => onask(step.position, 'more_time')}>{asked(step.position, 'more_time') ? 'More time asked for' : 'Ask for more time'}</Button>
      <Button variant="secondary" disabled={asked(step.position, 'help')} onclick={() => onask(step.position, 'help')}>{asked(step.position, 'help') ? 'Help asked for' : 'Ask for help'}</Button>
    {/if}
    <Button variant="secondary" onclick={onclose}>Close</Button>
  {/snippet}
</Dialog>

<style>
  .guided { display: grid; gap: var(--s3); min-width: 0; }
  .now { display: flex; flex-wrap: wrap; gap: var(--s4); align-items: center; }
  .ring { position: relative; width: 120px; height: 120px; flex: none; }
  .pic { position: absolute; inset: 0; display: grid; place-items: center; font-size: 3rem; }
  .words { flex: 1 1 12rem; min-width: 0; display: grid; gap: var(--s2); overflow-wrap: anywhere; }
  .text { font-size: 1.6rem; font-weight: 600; }
  .clock { font-size: 1.1rem; }
  .quiet { color: var(--c-muted); font-size: var(--font-hint); }
</style>
