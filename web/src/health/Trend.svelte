<script lang="ts">
  // One chart: a line for measurements, bars for a day's water or a night's sleep. Drawn from exactly what was
  // typed. Every mark can be reached by keyboard, and a table lists the same figures.
  import type { Chart, Pt } from './trends';

  let { chart }: { chart: Chart } = $props();

  const W = 320;
  const H = 150;
  const L = 8;
  const R = 8;
  const T = 14;
  const B = 24;
  const all = $derived(chart.series.flatMap((s) => s.points));
  const t0 = $derived(chart.kind === 'bar' ? Math.min(...all.map((p) => p.t)) - 0 : Math.min(...all.map((p) => p.t)));
  const t1 = $derived(Math.max(...all.map((p) => p.t)));
  const bars = $derived(chart.kind === 'bar');
  const lo = $derived(bars ? 0 : Math.min(...all.map((p) => p.v)));
  const hi = $derived(Math.max(...all.map((p) => p.v)));
  const pad = $derived(bars ? 0 : hi === lo ? 1 : (hi - lo) * 0.12);
  const yMin = $derived(lo - pad);
  const yMax = $derived(hi + (bars ? hi * 0.08 : pad));
  const x = (t: number) => (t1 === t0 ? (W + L - R) / 2 : L + ((t - t0) / (t1 - t0)) * (W - L - R));
  const y = (v: number) => T + (1 - (v - yMin) / (yMax - yMin || 1)) * (H - T - B);
  const path = (pts: Pt[]) => pts.map((p, i) => `${i ? 'L' : 'M'}${x(p.t).toFixed(1)} ${y(p.v).toFixed(1)}`).join(' ');
  const slot = $derived(bars ? (W - L - R) / Math.max(chart.days ?? 14, 2) : 0);
  const top = $derived(all.find((p) => p.v === hi));
  const bottom = $derived(all.find((p) => p.v === lo));

  let chosen = $state<{ name: string; p: Pt } | null>(null);
  const readout = $derived(chosen ?? { name: chart.series[0].name, p: chart.series[0].points[chart.series[0].points.length - 1] });
  const say = (name: string, p: Pt) => `${chart.series.length > 1 ? `${name}, ` : ''}${p.shown}${chart.unit && chart.unit !== 'hours' && !p.shown.includes(chart.unit) ? ` ${chart.unit}` : ''}, ${p.when}`;
</script>

<figure class="trend">
  <figcaption>{chart.title}{chart.unit ? `, in ${chart.unit}` : ''}</figcaption>
  <svg viewBox={`0 0 ${W} ${H}`} role="group" aria-label={`${chart.title}. ${chart.series[0].points.length} points. The same figures are in the table below.`}>
    <line class="grid" x1={L} x2={W - R} y1={y(hi)} y2={y(hi)} />
    <line class="grid" x1={L} x2={W - R} y1={y(lo)} y2={y(lo)} />
    {#if top}<text class="axis" x={L} y={y(hi) - 4}>{bars ? top.shown : chart.series.length > 1 ? `${chart.series[0].points.find((p) => p.v === hi)?.shown ?? top.shown}` : top.shown}</text>{/if}
    {#if bottom && !bars}<text class="axis" x={L} y={y(lo) + 12}>{chart.series.length > 1 ? (chart.series.find((s) => s.points.some((p) => p.v === lo))?.points.find((p) => p.v === lo)?.shown ?? bottom.shown) : bottom.shown}</text>{/if}
    <text class="axis" x={L} y={H - 6}>{all.reduce((a, p) => (p.t < a.t ? p : a), all[0]).when}</text>
    <text class="axis" x={W - R} y={H - 6} text-anchor="end">{all.reduce((a, p) => (p.t > a.t ? p : a), all[0]).when}</text>
    {#if bars}
      {#each chart.series[0].points as p (p.t)}
        <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
        <rect class="bar" x={x(p.t) - slot * 0.3} width={slot * 0.6} y={y(p.v)} height={Math.max(y(0) - y(p.v), 1)} rx="3"
          tabindex="0" role="img" aria-label={say(chart.series[0].name, p)}
          onpointerenter={() => (chosen = { name: chart.series[0].name, p })} onfocus={() => (chosen = { name: chart.series[0].name, p })}
          onpointerleave={() => (chosen = null)} onblur={() => (chosen = null)}><title>{say(chart.series[0].name, p)}</title></rect>
      {/each}
    {:else}
      {#each chart.series as s, i (s.name)}
        <path class={['line', { second: i === 1 }]} d={path(s.points)} />
        {#each s.points as p (p.t)}
          <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
          <circle class={['dot', { second: i === 1 }]} cx={x(p.t)} cy={y(p.v)} r="4" tabindex="0" role="img" aria-label={say(s.name, p)}
            onpointerenter={() => (chosen = { name: s.name, p })} onfocus={() => (chosen = { name: s.name, p })}
            onpointerleave={() => (chosen = null)} onblur={() => (chosen = null)}><title>{say(s.name, p)}</title></circle>
        {/each}
      {/each}
    {/if}
  </svg>
  {#if chart.series.length > 1}
    <p class="legend">
      <span><svg width="22" height="8" aria-hidden="true"><line x1="0" x2="22" y1="4" y2="4" class="line" /></svg> {chart.series[0].name}</span>
      <span><svg width="22" height="8" aria-hidden="true"><line x1="0" x2="22" y1="4" y2="4" class="line second" /></svg> {chart.series[1].name}</span>
    </p>
  {/if}
  <p class="readout" aria-live="polite">{say(readout.name, readout.p)}</p>
  <details>
    <summary>Show as a table</summary>
    <table>
      <thead><tr><th scope="col">Day</th>{#each chart.series as s (s.name)}<th scope="col">{s.name}</th>{/each}</tr></thead>
      <tbody>
        {#each chart.series[0].points as p, i (p.t)}
          <tr><th scope="row">{p.when}</th>{#each chart.series as s (s.name)}<td>{s.points[i]?.shown ?? ''}</td>{/each}</tr>
        {/each}
      </tbody>
    </table>
  </details>
</figure>

<style>
  .trend { margin: 0; display: grid; gap: var(--s2); min-width: 0; }
  figcaption { font-weight: 600; }
  svg { width: 100%; height: auto; display: block; overflow: visible; }
  .grid { stroke: var(--c-line); stroke-width: 1; }
  .axis { fill: var(--c-muted); font-size: 11px; }
  .line { stroke: var(--c-accent); stroke-width: 2; fill: none; stroke-linejoin: round; stroke-linecap: round; }
  .line.second { stroke: var(--c-text); stroke-dasharray: 5 4; }
  .dot { fill: var(--c-accent); stroke: var(--c-surface); stroke-width: 2; }
  .dot.second { fill: var(--c-text); }
  .bar { fill: var(--c-accent); stroke: var(--c-surface); stroke-width: 2; }
  .dot:focus-visible, .bar:focus-visible { outline: 2px solid var(--c-text); outline-offset: 2px; }
  .legend { display: flex; flex-wrap: wrap; gap: var(--s3); margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .legend span { display: inline-flex; gap: var(--s2); align-items: center; }
  .legend svg { width: 22px; flex: none; }
  .readout { margin: 0; color: var(--c-muted); font-size: var(--font-hint); min-height: 1.4em; }
  summary { min-height: var(--control-min); display: flex; align-items: center; cursor: pointer; }
  table { border-collapse: collapse; width: 100%; font-size: var(--font-hint); }
  th, td { text-align: left; padding: var(--s1) var(--s2); border-bottom: 1px solid var(--c-line); }
</style>
