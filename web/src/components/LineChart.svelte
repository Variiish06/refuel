<!--
  Hand-drawn SVG line chart (ritual-ui: recessive grid, accent line over a soft area,
  tabular labels, crosshair + tooltip on hover/touch). Optional dashed reference series
  (baseline) and flagged points (drops) drawn in accent-2. Optional step mode (rate/L).
-->
<script lang="ts">
  interface Point {
    label: string; // x label (short)
    title: string; // tooltip heading
    y: number;
    ref?: number | null;
    flag?: boolean;
  }
  interface Props {
    points: Point[];
    unit: string;
    digits?: number;
    height?: number;
    step?: boolean;
    refLabel?: string;
    format?: (v: number) => string;
    ariaLabel: string;
  }
  let { points, unit, digits = 1, height = 168, step = false, refLabel = 'usual', format, ariaLabel }: Props = $props();

  let width = $state(320);
  let hover = $state<number | null>(null);
  const pad = { l: 34, r: 10, t: 12, b: 22 };
  const fmt = (v: number) => (format ? format(v) : v.toFixed(digits));

  const geo = $derived.by(() => {
    const ys = points.flatMap((p) => [p.y, ...(p.ref != null ? [p.ref] : [])]);
    let lo = Math.min(...ys);
    let hi = Math.max(...ys);
    if (!isFinite(lo)) (lo = 0), (hi = 1);
    const span = hi - lo || Math.max(1, hi * 0.1);
    lo -= span * 0.18;
    hi += span * 0.18;
    const iw = Math.max(10, width - pad.l - pad.r);
    const ih = height - pad.t - pad.b;
    const n = points.length;
    const x = (i: number) => pad.l + (n <= 1 ? iw / 2 : (i * iw) / (n - 1));
    const y = (v: number) => pad.t + ih - ((v - lo) / (hi - lo)) * ih;
    // 3 nice ticks
    const ticks = [0, 0.5, 1].map((k) => lo + (hi - lo) * (0.12 + k * 0.76));
    return { x, y, ticks, ih, lo, hi };
  });

  const path = $derived.by(() => {
    if (!points.length) return '';
    const { x, y } = geo;
    return points
      .map((p, i) => {
        if (i === 0) return `M${x(0)},${y(p.y)}`;
        return step ? `H${x(i)}V${y(p.y)}` : `L${x(i)},${y(p.y)}`;
      })
      .join('');
  });
  const area = $derived(points.length > 1 ? `${path}V${height - pad.b}H${geo.x(0)}Z` : '');
  const refPath = $derived.by(() => {
    const { x, y } = geo;
    let d = '';
    let open = false;
    points.forEach((p, i) => {
      if (p.ref == null) {
        open = false;
        return;
      }
      d += `${open ? 'L' : 'M'}${x(i)},${y(p.ref)}`;
      open = true;
    });
    return d;
  });
  const labelEvery = $derived(Math.max(1, Math.ceil(points.length / Math.max(2, Math.floor(width / 64)))));

  function onmove(e: PointerEvent) {
    const svg = e.currentTarget as SVGSVGElement;
    const rect = svg.getBoundingClientRect();
    const px = ((e.clientX - rect.left) / rect.width) * width;
    let best = 0;
    let bd = Infinity;
    points.forEach((_, i) => {
      const d = Math.abs(geo.x(i) - px);
      if (d < bd) (bd = d), (best = i);
    });
    hover = best;
  }
  const gid = `lc-${Math.random().toString(36).slice(2, 8)}`;
  const hp = $derived(hover != null ? points[hover] : null);
</script>

<div class="chart" bind:clientWidth={width}>
  {#if points.length === 0}
    <div class="none" style="height:{height}px">Not enough data yet</div>
  {:else}
    <svg {width} {height} viewBox="0 0 {width} {height}" role="img" aria-label={ariaLabel} onpointermove={onmove} onpointerdown={onmove} onpointerleave={() => (hover = null)}>
      <defs>
        <linearGradient id={gid} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stop-color="var(--accent)" stop-opacity="0.22" />
          <stop offset="100%" stop-color="var(--accent)" stop-opacity="0" />
        </linearGradient>
      </defs>
      {#each geo.ticks as tv (tv)}
        <line x1={pad.l} x2={width - pad.r} y1={geo.y(tv)} y2={geo.y(tv)} class="grid" />
        <text x={pad.l - 6} y={geo.y(tv) + 3.5} class="tick" text-anchor="end">{fmt(tv)}</text>
      {/each}
      {#if area}<path d={area} fill="url(#{gid})" />{/if}
      {#if refPath}<path d={refPath} class="ref" />{/if}
      <path d={path} class="line" />
      {#each points as p, i (i)}
        {#if p.flag || points.length <= 24 || i === points.length - 1}
          <circle cx={geo.x(i)} cy={geo.y(p.y)} r={p.flag ? 4 : i === points.length - 1 ? 3.5 : 2.5} class="dot" class:flag={p.flag} class:last={i === points.length - 1} />
        {/if}
        {#if i % labelEvery === 0 || i === points.length - 1}
          <text x={geo.x(i)} y={height - 6} class="tick" text-anchor={i === 0 && points.length > 1 ? 'start' : i === points.length - 1 && points.length > 1 ? 'end' : 'middle'}>{p.label}</text>
        {/if}
      {/each}
      {#if hover != null && hp}
        <line x1={geo.x(hover)} x2={geo.x(hover)} y1={pad.t} y2={height - pad.b} class="cross" />
        <circle cx={geo.x(hover)} cy={geo.y(hp.y)} r="5" class="hdot" />
      {/if}
    </svg>
    {#if hp && hover != null}
      <div class="tip" style="left:{Math.min(Math.max(geo.x(hover), 70), width - 70)}px">
        <div class="t-h">{hp.title}</div>
        <div class="t-v tnum">{fmt(hp.y)} <small>{unit}</small></div>
        {#if hp.ref != null}<div class="t-s tnum">{refLabel} {fmt(hp.ref)}</div>{/if}
      </div>
    {/if}
  {/if}
</div>

<style>
  .chart {
    position: relative;
    width: 100%;
    user-select: none;
    -webkit-user-select: none;
    touch-action: pan-y;
  }
  svg {
    display: block;
    overflow: visible;
  }
  .grid {
    stroke: var(--border);
    stroke-width: 1;
  }
  .tick {
    fill: var(--text-3);
    font-size: 10.5px;
    font-variant-numeric: tabular-nums;
  }
  .line {
    fill: none;
    stroke: var(--accent);
    stroke-width: 2.2;
    stroke-linejoin: round;
    stroke-linecap: round;
  }
  .ref {
    fill: none;
    stroke: var(--text-3);
    stroke-width: 1.4;
    stroke-dasharray: 4 4;
  }
  .dot {
    fill: var(--surface);
    stroke: var(--accent);
    stroke-width: 1.8;
  }
  .dot.last {
    fill: var(--accent);
  }
  .dot.flag {
    stroke: var(--accent-2);
    fill: var(--accent-2);
  }
  .cross {
    stroke: var(--border-strong);
    stroke-width: 1;
  }
  .hdot {
    fill: var(--accent);
    stroke: var(--surface);
    stroke-width: 2;
  }
  .tip {
    position: absolute;
    top: -6px;
    transform: translate(-50%, -100%);
    padding: 8px 10px;
    border-radius: var(--r-md);
    background: var(--surface-3);
    border: 1px solid var(--border-strong);
    box-shadow: var(--shadow-lg);
    pointer-events: none;
    white-space: nowrap;
    z-index: 2;
  }
  .t-h {
    font-size: 11.5px;
    color: var(--text-3);
    font-weight: 550;
  }
  .t-v {
    font-size: 15px;
    font-weight: 700;
  }
  .t-v small {
    font-size: 11.5px;
    color: var(--text-3);
    font-weight: 550;
  }
  .t-s {
    font-size: 11.5px;
    color: var(--text-2);
  }
  .none {
    display: grid;
    place-items: center;
    color: var(--text-3);
    font-size: 13.5px;
    border: 1px dashed var(--border-strong);
    border-radius: var(--r-md);
  }
</style>
