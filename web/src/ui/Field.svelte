<script lang="ts">
  let {
    label,
    value = $bindable(''),
    type = 'text',
    autocomplete,
    required = false,
    error = '',
  }: {
    label: string;
    value?: string;
    type?: string;
    autocomplete?: AutoFill;
    required?: boolean;
    error?: string;
  } = $props();
  const id = `f${Math.random().toString(36).slice(2, 9)}`;
</script>

<div class="field">
  <label for={id}>{label}</label>
  <input {id} {type} {autocomplete} {required} bind:value aria-invalid={error ? 'true' : undefined} aria-describedby={error ? `${id}e` : undefined} />
  {#if error}<p id="{id}e" class="err" role="alert">{error}</p>{/if}
</div>

<style>
  .field {
    display: grid;
    min-width: 0;
    gap: var(--s1);
  }
  label {
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  input {
    font: inherit;
    width: 100%;
    min-width: 0;
    box-sizing: border-box;
    min-height: var(--control-min);
    padding: 0 var(--s3);
    border: 2px solid transparent;
    border-radius: var(--r-field);
    background: var(--c-surface-2);
    color: var(--c-text);
  }
  input:focus-visible {
    outline: none;
    border-color: var(--c-accent);
  }
  input[aria-invalid='true'] {
    border-color: var(--c-danger);
    border-style: dashed;
  }
  .err {
    margin: 0;
    color: var(--c-danger);
    font-size: var(--font-hint);
    font-weight: 600;
  }
</style>
