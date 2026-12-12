<!--
  Monthly spend bars: fuel (accent) with other expenses stacked on top (muted).
  Tap/hover a bar for its tooltip.
-->
<script lang="ts">
  import { inr } from '../lib/format';

  interface Bar {
    label: string;
    title: string;
    a: number; // fuel
    b: number; // expenses
  }
  let { bars, height = 150, ariaLabel }: { bars: Bar[]; height?: number; ariaLabel: string } = $props();

  let width = $state(320);
  let hover = $state<number | null>(null);
  const pad = { l: 4, r: 4, t: 10, b: 22 };
  const max = $derived(Math.max(1, ...bars.map((x) => x.a + x.b)));
  const slot = $derived((width - pad.l - pad.r) / Math.max(1, bars.length));
  const bw = $derived(Math.min(26, slot * 0.62));
  const ih = $derived(height - pad.t - pad.b);
  const h = (v: number) => (v / max) * ih;
  const hb = $derived(hover != null ? bars[hover] : null);
  const hasExp = $derived(bars.some((x) => x.b > 0));
</script>

<div class="chart" bind:clientWidth={width}>
  <svg {width} {height} viewBox="0 0 {width} {height}" role="img" aria-label={ariaLabel} onpointerleave={() => (hover = null)}>
    <line x1={pad.l} x2={width - pad.r} y1={height - pad.b} y2={height - pad.b} class="base" />
    {#each bars as bar, i (bar.label + i)}
      {@const cx = pad.l + slot * i + slot / 2}
      {@const ha = h(bar.a)}
      {@const hbv = h(bar.b)}
      <g role="presentation" onpointerenter={() => (hover = i)} onpointerdown={() => (hover = i)}>
        <rect x={cx - slot / 2} y={pad.t} width={slot} height={ih} fill="transparent" />
        {#if bar.a + bar.b === 0}
          <rect x={cx - bw / 2} y={height - pad.b - 2} width={bw} height="2" rx="1" class="empty" />
        {/if}
        {#if ha > 0}<rect x={cx - bw / 2} y={height - pad.b - ha} width={bw} height={ha} rx={Math.min(3, bw / 4)} class="fuel" class:on={hover === i} />{/if}
        {#if hbv > 0}<rect x={cx - bw / 2} y={height - pad.b - ha - hbv - (ha > 0 ? 1.5 : 0)} width={bw} height={hbv} rx={Math.min(3, bw / 4)} class="exp" />{/if}
      </g>
      {#if bars.length <= 8 || i % 2 === (bars.length - 1) % 2}
        <text x={cx} y={height - 6} class="tick" text-anchor="middle">{bar.label}</text>
      {/if}
    {/each}
  </svg>
  {#if hb && hover != null}
    <div class="tip" style="left:{Math.min(Math.max(pad.l + slot * hover + slot / 2, 70), width - 70)}px">
      <div class="t-h">{hb.title}</div>
      <div class="t-v tnum">{inr(hb.a + hb.b)}</div>
      {#if hb.b > 0}<div class="t-s tnum">Fuel {inr(hb.a)} · Other {inr(hb.b)}</div>{/if}
    </div>
  {/if}
  {#if hasExp}
    <div class="legend"><span><i class="k fuel"></i>Fuel</span><span><i class="k exp"></i>Service &amp; other</span></div>
  {/if}
</div>

<style>
  .chart {
    position: relative;
    width: 100%;
    user-select: none;
    -webkit-user-select: none;
  }
  svg {
    display: block;
    overflow: visible;
  }
  .base {
    stroke: var(--border);
  }
  .fuel {
    fill: color-mix(in srgb, var(--accent) 78%, transparent);
    transition: fill var(--t-fast);
  }
  .fuel.on {
    fill: var(--accent);
  }
  .exp {
    fill: var(--text-3);
    opacity: 0.55;
  }
  .empty {
    fill: var(--surface-3);
  }
  .tick {
    fill: var(--text-3);
    font-size: 10.5px;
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
  .t-s {
    font-size: 11.5px;
    color: var(--text-2);
  }
  .legend {
    display: flex;
    gap: 14px;
    margin-top: 8px;
    font-size: 12px;
    color: var(--text-3);
  }
  .legend span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .k {
    width: 10px;
    height: 10px;
    border-radius: 3px;
    display: inline-block;
  }
  .k.fuel {
    background: var(--accent);
  }
  .k.exp {
    background: var(--text-3);
    opacity: 0.55;
  }
</style>
