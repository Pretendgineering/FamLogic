<script lang="ts">
  import type { Snippet } from 'svelte';
  let {
    variant = 'primary',
    busy = false,
    disabled = false,
    type = 'button',
    onclick,
    children,
  }: {
    variant?: 'primary' | 'secondary' | 'tonal' | 'link' | 'danger';
    busy?: boolean;
    disabled?: boolean;
    type?: 'button' | 'submit';
    onclick?: (e: MouseEvent) => void;
    children: Snippet;
  } = $props();
  // A write in progress never submits twice.
  const off = $derived(disabled || busy);
</script>

<button class={variant} {type} disabled={off} aria-busy={busy} {onclick}>
  {#if variant === 'danger'}
    <svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3 2 21h20L12 3Zm0 6v5m0 3v1" /></svg>
  {/if}
  {@render children()}
  {#if busy}<span class="sr">Working</span>{/if}
</button>

<style>
  button {
    font: inherit;
    font-weight: 600;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: var(--s2);
    min-height: var(--control-min);
    min-width: var(--control-min);
    padding: 0 var(--s5);
    border-radius: var(--r-button);
    border: 2px solid transparent;
    cursor: pointer;
    transition: background var(--feedback-ms), box-shadow var(--feedback-ms);
  }
  /* Main: filled with the action colour. One per area. */
  .primary {
    background: var(--c-accent);
    color: var(--c-on-accent);
  }
  .primary:hover:not(:disabled) {
    box-shadow: 0 2px 8px rgb(0 0 0 / 0.22);
  }
  /* Outlined: a quiet outline, the text colour. */
  .secondary {
    background: transparent;
    color: var(--c-text);
    border-color: var(--c-line);
  }
  .secondary:hover:not(:disabled) {
    background: var(--c-surface-2);
  }
  /* Tonal: softly filled. */
  .tonal {
    background: var(--c-accent-soft);
    color: var(--c-text);
  }
  .tonal:hover:not(:disabled) {
    background: var(--c-surface-2);
  }
  /* Link: quiet text. */
  .link {
    background: none;
    color: var(--c-accent);
    padding: 0 var(--s3);
    font-weight: 500;
    text-decoration: underline;
  }
  .danger {
    background: var(--c-danger);
    color: var(--c-on-danger);
  }
  button:disabled {
    opacity: 0.55;
    cursor: default;
    border-style: dashed;
    border-color: currentColor;
  }
  .icon {
    width: 1.1em;
    height: 1.1em;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .sr {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip: rect(0 0 0 0);
  }
</style>
