<script lang="ts">
  // Crop a chosen picture to a square for a profile photo: drag to move it, a
  // slider or the plus and minus keys to zoom, buttons to turn it. What shows in
  // the circle is exactly what is kept, so every client shows the same photo.
  import { onMount } from 'svelte';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';

  let { file, onuse, oncancel }: { file: File; onuse: (photo: Blob) => void; oncancel: () => void } = $props();

  const VIEW = 288; // the preview, in css pixels
  const OUT = 512; // the kept picture, in pixels
  let canvas: HTMLCanvasElement | undefined = $state();
  let img: ImageBitmap | null = null;
  let error = $state('');
  let ready = $state(false);
  let zoom = $state(1);
  let turn = $state(0); // quarter turns, 0 to 3
  let panX = 0;
  let panY = 0;

  // The part of the picture's size that covers the square, after turning.
  function metrics(size: number) {
    const w = turn % 2 === 0 ? img!.width : img!.height;
    const h = turn % 2 === 0 ? img!.height : img!.width;
    const k = (size / Math.min(w, h)) * zoom;
    return { k, maxX: Math.max(0, (w * k - size) / 2), maxY: Math.max(0, (h * k - size) / 2) };
  }
  function clamp() {
    const { maxX, maxY } = metrics(VIEW);
    panX = Math.max(-maxX, Math.min(maxX, panX));
    panY = Math.max(-maxY, Math.min(maxY, panY));
  }
  function paint(ctx: CanvasRenderingContext2D, size: number, scale: number) {
    const { k } = metrics(size);
    ctx.save();
    ctx.translate(size / 2 + panX * scale, size / 2 + panY * scale);
    ctx.rotate((turn * Math.PI) / 2);
    ctx.scale(k, k);
    ctx.drawImage(img!, -img!.width / 2, -img!.height / 2);
    ctx.restore();
  }
  function draw() {
    if (!canvas || !img) return;
    clamp();
    const dpr = window.devicePixelRatio || 1;
    canvas.width = VIEW * dpr;
    canvas.height = VIEW * dpr;
    const ctx = canvas.getContext('2d')!;
    ctx.scale(dpr, dpr);
    ctx.fillStyle = '#ffffff';
    ctx.fillRect(0, 0, VIEW, VIEW);
    paint(ctx, VIEW, 1);
    // Dim what falls outside the circle that will be shown.
    ctx.fillStyle = 'rgba(0,0,0,0.45)';
    ctx.beginPath();
    ctx.rect(0, 0, VIEW, VIEW);
    ctx.arc(VIEW / 2, VIEW / 2, VIEW / 2 - 2, 0, Math.PI * 2, true);
    ctx.fill('evenodd');
    ctx.strokeStyle = '#ffffff';
    ctx.lineWidth = 2;
    ctx.beginPath();
    ctx.arc(VIEW / 2, VIEW / 2, VIEW / 2 - 2, 0, Math.PI * 2);
    ctx.stroke();
  }

  onMount(() => {
    createImageBitmap(file)
      .then((b) => {
        img = b;
        ready = true;
        draw();
      })
      .catch(() => (error = 'That file is not a picture this device can open.'));
    return () => img?.close();
  });
  $effect(() => {
    zoom;
    turn;
    if (ready) draw();
  });

  let drag: { x: number; y: number } | null = null;
  function down(e: PointerEvent) {
    drag = { x: e.clientX, y: e.clientY };
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
  }
  function move(e: PointerEvent) {
    if (!drag) return;
    panX += e.clientX - drag.x;
    panY += e.clientY - drag.y;
    drag = { x: e.clientX, y: e.clientY };
    draw();
  }
  function up() {
    drag = null;
  }
  function key(e: KeyboardEvent) {
    const step = 12;
    const moves: Record<string, [number, number]> = { ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step] };
    if (moves[e.key]) {
      panX += moves[e.key][0];
      panY += moves[e.key][1];
      draw();
    } else if (e.key === '+' || e.key === '=') zoom = Math.min(4, +(zoom + 0.1).toFixed(2));
    else if (e.key === '-') zoom = Math.max(1, +(zoom - 0.1).toFixed(2));
    else return;
    e.preventDefault();
  }
  function use() {
    if (!img) return;
    const out = document.createElement('canvas');
    out.width = OUT;
    out.height = OUT;
    const ctx = out.getContext('2d')!;
    ctx.fillStyle = '#ffffff';
    ctx.fillRect(0, 0, OUT, OUT);
    paint(ctx, OUT, OUT / VIEW);
    out.toBlob((b) => (b ? onuse(b) : (error = 'Could not make the photo.')), 'image/jpeg', 0.85);
  }
</script>

<div class="crop">
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  <canvas
    bind:this={canvas}
    style:width="{VIEW}px"
    style:height="{VIEW}px"
    tabindex="0"
    aria-label="Photo preview. Drag to move it, or use the arrow keys. Plus and minus change the zoom."
    onpointerdown={down}
    onpointermove={move}
    onpointerup={up}
    onpointercancel={up}
    onkeydown={key}
  ></canvas>
  <label class="zoom">Zoom
    <input type="range" min="1" max="4" step="0.05" bind:value={zoom} />
  </label>
  <div class="row">
    <Button variant="secondary" onclick={() => (turn = (turn + 3) % 4)}>Turn left</Button>
    <Button variant="secondary" onclick={() => (turn = (turn + 1) % 4)}>Turn right</Button>
  </div>
  <div class="row">
    <Button disabled={!ready} onclick={use}>Use this photo</Button>
    <Button variant="secondary" onclick={oncancel}>Cancel</Button>
  </div>
</div>

<style>
  .crop { display: grid; gap: var(--s3); justify-items: center; }
  canvas { touch-action: none; border-radius: var(--r-tile); max-width: 100%; cursor: grab; background: var(--c-surface); }
  .zoom { display: grid; gap: var(--s1); width: min(100%, 18rem); }
  .row { display: flex; flex-wrap: wrap; gap: var(--s2); justify-content: center; }
</style>
