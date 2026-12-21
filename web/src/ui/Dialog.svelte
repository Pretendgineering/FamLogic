<script lang="ts">
  import type { Snippet } from 'svelte';
  import { rememberFocus } from './focus';
  // A sheet that scrolls as a whole, so the keyboard never covers the action row.
  let { open, title, onclose, children, actions }: {
    open: boolean;
    title: string;
    onclose: () => void;
    children: Snippet;
    actions: Snippet;
  } = $props();
  let el: HTMLDialogElement | undefined = $state();
  let restore: (() => void) | undefined;

  $effect(() => {
    if (!el) return;
    if (open && !el.open) {
      restore = rememberFocus(document);
      el.showModal();
    } else if (!open && el.open) {
      el.close();
    }
  });
  function closed() {
    restore?.();
    onclose();
  }
</script>

<dialog bind:this={el} onclose={closed} aria-labelledby="dlg-title">
  <h2 id="dlg-title">{title}</h2>
  <div class="body">{@render children()}</div>
  <div class="actions">{@render actions()}</div>
</dialog>

<style>
  dialog {
    max-width: min(32rem, 94vw);
    max-height: 90dvh;
    overflow: auto;
    border: 1px solid var(--c-line);
    border-radius: var(--r-card);
    background: var(--c-surface);
    color: var(--c-text);
    padding: var(--s5);
  }
  dialog::backdrop {
    background: rgb(0 0 0 / 0.45);
  }
  h2 {
    margin: 0 0 var(--s3);
    font-size: var(--font-card);
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s3);
    justify-content: flex-end;
    margin-top: var(--s5);
  }
</style>
