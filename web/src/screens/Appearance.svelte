<script lang="ts">
  import { applyPrefs, readPrefs, savePrefs, type Prefs } from '../ui/mode';
  let prefs = $state<Prefs>(readPrefs(localStorage));
  function change() {
    savePrefs(localStorage, prefs);
    applyPrefs(document.documentElement, prefs);
  }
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
      <option value="light">Light</option>
      <option value="dark">Dark</option>
      <option value="harbor">Harbor</option>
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
