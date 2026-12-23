<script lang="ts">
  // A yearly range, such as 1 October to 30 November, for work that belongs to part
  // of the year. Both ends or neither; it may run over the new year. Seasonal
  // chores and seasonal maintenance jobs share this.
  let { from = $bindable(''), to = $bindable('') }: { from?: string; to?: string } = $props();

  const months = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
  const pad = (n: number) => String(n).padStart(2, '0');
  const days = (m: number) => [31, 29, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31][m - 1] ?? 31;
  const part = (v: string) => (v ? { m: parseInt(v.slice(0, 2), 10), d: parseInt(v.slice(3, 5), 10) } : { m: 0, d: 0 });

  const ends = $derived([
    { which: 'from' as const, label: 'From', ...part(from) },
    { which: 'to' as const, label: 'Until', ...part(to) },
  ]);

  function set(which: 'from' | 'to', m: number, d: number) {
    const v = m ? `${pad(m)}-${pad(Math.min(d || 1, days(m)))}` : '';
    if (which === 'from') from = v;
    else to = v;
  }
</script>

<fieldset class="season">
  <legend>Only in this part of the year (optional)</legend>
  {#each ends as e (e.which)}
    <div class="end">
      <label>
        {e.label} month
        <select value={e.m} onchange={(ev) => set(e.which, parseInt(ev.currentTarget.value, 10), e.d)}>
          <option value={0}>All year</option>
          {#each months as name, i (name)}<option value={i + 1}>{name}</option>{/each}
        </select>
      </label>
      {#if e.m}
        <label>
          {e.label} day
          <select value={e.d} onchange={(ev) => set(e.which, e.m, parseInt(ev.currentTarget.value, 10))}>
            {#each Array.from({ length: days(e.m) }, (_, i) => i + 1) as n (n)}<option value={n}>{n}</option>{/each}
          </select>
        </label>
      {/if}
    </div>
  {/each}
  <p class="hint">Out of season the job stays quiet. A job that falls due out of season is due on the first day of the next season.</p>
</fieldset>

<style>
  .season { border: 0; padding: 0; margin: var(--s2) 0; display: grid; gap: var(--s2); }
  legend { padding: 0; color: var(--c-muted); }
  .end { display: flex; flex-wrap: wrap; gap: var(--s2); }
  label { display: grid; gap: var(--s1); }
  select { min-height: var(--control-min); font: inherit; }
  .hint { color: var(--c-muted); font-size: var(--font-hint); margin: 0; }
</style>
