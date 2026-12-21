<script lang="ts">
  import { applyPrefs, readPrefs, savePrefs, themeIds, type Prefs } from '../ui/mode';
  import { themeLabels } from '../ui/themes.gen';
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
    Theme
    <select bind:value={prefs.theme} onchange={change}>
      {#each themeIds as id (id)}<option value={id}>{themeLabels[id]}</option>{/each}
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

<style>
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
    border: 2px solid var(--c-line);
    border-radius: var(--r-field);
    background: var(--c-surface);
    color: var(--c-text);
    padding: 0 var(--s2);
  }
</style>
