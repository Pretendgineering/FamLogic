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
  import { clockStyles, leftWedge, playCues, readGuidedPrefs, saveGuidedPrefs, softBeep, type ClockStyle } from './cues';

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
  const timeUp = $derived(allowed > 0 && elapsed >= allowed);

  // How the clock looks and how time being up is told: this device's choice, kept here.
  let prefs = $state(readGuidedPrefs(typeof localStorage === 'undefined' ? undefined : localStorage));
  const choose = (patch: Partial<typeof prefs>) => {
    prefs = { ...prefs, ...patch };
    saveGuidedPrefs(typeof localStorage === 'undefined' ? undefined : localStorage, prefs);
  };
  // The cues play once each time a step's clock runs out; asking for more time arms them again. They only tell.
  let wasUp = false;
  $effect(() => {
    if (timeUp && !wasUp) playCues(prefs, { vibrate: (pat) => navigator.vibrate?.(pat) ?? false, beep: softBeep });
    wasUp = timeUp;
  });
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
            {#if prefs.clock === 'face'}
              <circle cx="60" cy="60" r="56" fill="var(--c-surface)" stroke="var(--c-text)" stroke-width="3" />
              {#if allowed > 0}<path d={leftWedge(used, 60, 60, 52)} fill="var(--c-text)" fill-opacity="0.35" stroke="var(--c-text)" stroke-width="2" />{/if}
            {:else if prefs.clock === 'bar'}
              <rect x="4" y="94" width="112" height="20" rx="10" fill="none" stroke="var(--c-line)" stroke-width="3" />
              {#if allowed > 0}<rect x="4" y="94" width={112 * (1 - used)} height="20" rx="10" fill="var(--c-text)" fill-opacity="0.35" stroke="var(--c-text)" stroke-width="3" />{/if}
            {:else}
              <circle cx="60" cy="60" r={R} fill="none" stroke="var(--c-line)" stroke-width="10" />
              {#if allowed > 0}
                <circle cx="60" cy="60" r={R} fill="none" stroke="var(--c-text)" stroke-width="10" stroke-dasharray={C} stroke-dashoffset={C * used} transform="rotate(-90 60 60)" />
              {/if}
            {/if}
          </svg>
          <span class={prefs.clock === 'bar' ? 'pic low' : 'pic'}>{step.picture || '•'}</span>
        </div>
        <div class="words">
          <div class="text">{step.text}</div>
          {#if words}<div class="clock" role="status">{words}</div>{/if}
          {#if timeUp && prefs.visual}<div class="up" role="status">Time is up for this step. Nothing is marked; finish it, ask for more time or ask for help.</div>{/if}
          <div class="quiet">Step {p.done + 1} of {p.total}{estimateLeft(run) ? `. ${estimateLeft(run)}` : ''}</div>
        </div>
      </div>
    {:else}
      <p class="text">Every step is done.</p>
    {/if}
    <details class="cues">
      <summary>Clock and cues on this device</summary>
      <fieldset>
        <legend>Clock</legend>
        {#each clockStyles as c (c.id)}
          <label class="check"><input type="radio" name="clock-style" checked={prefs.clock === c.id} onchange={() => choose({ clock: c.id as ClockStyle })} /> {c.label}</label>
        {/each}
      </fieldset>
      <fieldset>
        <legend>When the time is up</legend>
        <label class="check"><input type="checkbox" checked={prefs.visual} onchange={(e) => choose({ visual: e.currentTarget.checked })} /> Show a note</label>
        <label class="check"><input type="checkbox" checked={prefs.sound} onchange={(e) => choose({ sound: e.currentTarget.checked })} /> Play a soft tone</label>
        <label class="check"><input type="checkbox" checked={prefs.touch} onchange={(e) => choose({ touch: e.currentTarget.checked })} /> Vibrate, if this device can</label>
      </fieldset>
    </details>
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
  .up { font-size: 1.1rem; border: 2px solid var(--c-text); border-radius: var(--r-field); padding: var(--s2); }
  .low { inset: 0 0 30px 0; font-size: 2.6rem; }
  .cues fieldset { border: 0; padding: 0; margin: var(--s2) 0; display: grid; gap: var(--s1); }
  .cues summary { cursor: pointer; min-height: var(--control-min); display: flex; align-items: center; }
  .check { display: flex; gap: var(--s2); align-items: center; min-height: var(--control-min); }
  .quiet { color: var(--c-muted); font-size: var(--font-hint); }
</style>
