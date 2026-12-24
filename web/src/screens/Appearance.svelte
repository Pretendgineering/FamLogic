<script lang="ts">
  import { applyPrefs, readPrefs, savePrefs, themeIds, type Prefs } from '../ui/mode';
  import { themeLabels, themeNotes, themeSwatches } from '../ui/themes.gen';
  let prefs = $state<Prefs>(readPrefs(localStorage));
  const dark = window.matchMedia('(prefers-color-scheme: dark)');
  const apply = () => applyPrefs(document.documentElement, prefs, dark.matches);
  function change() {
    savePrefs(localStorage, prefs);
    apply();
    window.dispatchEvent(new Event('famlogic:prefs'));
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

<style>
  .section-label { margin: var(--s4) 0 var(--s2); }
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
