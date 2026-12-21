<script lang="ts">
  // A tile with nothing to show says what belongs there, in the catalog's words.
  let { text }: { text: string } = $props();
</script>

<p class="empty">{text}</p>

<style>
  .empty {
    margin: 0;
    display: grid;
    align-content: center;
    height: 100%;
    color: var(--c-muted);
    font-size: var(--font-hint);
  }
</style>
