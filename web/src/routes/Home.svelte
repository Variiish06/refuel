<script lang="ts">
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
  import Droplet from '@lucide/svelte/icons/droplet';
  import Wrench from '@lucide/svelte/icons/wrench';
  import ChevronRight from '@lucide/svelte/icons/chevron-right';
  import EmptyState from '../components/EmptyState.svelte';
  import VehicleDialog from '../components/VehicleDialog.svelte';
  import Segmented from '../components/Segmented.svelte';
  import LineChart from '../components/LineChart.svelte';
  import BarChart from '../components/BarChart.svelte';
  import { api } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { router } from '../lib/router.svelte';
  import { dayShort, inr, km, monthLabel, num, pct } from '../lib/format';
  import { brandShort, type Vehicle } from '../lib/types';

  interface Summary {
    fill_count: number;
    last_kmpl: number | null;
    last_delta_pct: number | null;
    last_drop_alert: boolean;
    last_fill_id?: string;
    last_tank_day?: string;
    avg5_kmpl: number | null;
    avg5_count: number;
    baseline_kmpl: number | null;
    month_spend: number;
    month_litres: number;
    month_fills: number;
    prev_month_spend: number;
    cost_per_km: number | null;
    total_km: number;
    last_odometer_km: number | null;
    last_price_per_l: number | null;
  }
  interface Alert {
    kind: 'drop' | 'density';
    fill_id: string;
    day: string;
    message: string;
    station?: string;
  }
  interface Series {
    kmpl: { day: string; fill_id: string; kmpl: number; baseline: number | null; drop: boolean; mode: string }[];
    months: { month: string; fuel: number; expenses: number; litres: number }[];
    rate: { day: string; price: number; grade: string }[];
  }
  interface Bunk {
    station_id: string;
    name: string;
    brand: string;
    area: string;
    fills: number;
    litres: number;
    spend: number;
    avg_price: number | null;
    tanks: number;
    kmpl: number | null;
    delta_pct: number | null;
    drops: number;
  }
  interface Reminder {
    expense_id: string;
    category: string;
    title: string;
    due_date: string | null;
    due_km: number | null;
    days_left: number | null;
    km_left: number | null;
    overdue: boolean;
  }

  let data = $state<{ vehicle: Vehicle | null; summary?: Summary; alerts?: Alert[] } | null>(null);
  let series = $state<Series | null>(null);
  let bunks = $state<Bunk[] | null>(null);
  let reminders = $state<Reminder[]>([]);
  let error = $state('');
  let chart = $state<'kmpl' | 'spend' | 'rate'>('kmpl');
  let addVehicle = $state(false);

  async function load() {
    error = '';
    try {
      if (!app.loaded) await app.loadVehicles();
      const q = app.vehicle ? `?vehicle_id=${app.vehicle.id}` : '';
      const [d, s, b] = await Promise.all([
        api.get<typeof data>(`/stats/summary${q}`),
        api.get<Series>(`/stats/series${q}${q ? '&' : '?'}months=12`),
        api.get<{ bunks: Bunk[] }>(`/stats/bunks${q}`),
      ]);
      data = d;
      series = s;
      bunks = b.bunks ?? [];
      api.get<Reminder[]>(`/reminders${q}`).then((r) => (reminders = r)).catch(() => (reminders = []));
    } catch (e) {
      error = e instanceof Error ? e.message : 'Couldn’t load.';
    }
  }
  load();

  const s = $derived(data?.summary);
  const monthName = $derived(new Date().toLocaleDateString('en-IN', { month: 'long', timeZone: 'Asia/Kolkata' }));
  // Gauge: −20% … +20% around the baseline.
  const gauge = $derived.by(() => {
    const d = s?.last_delta_pct;
    if (d == null) return null;
    const clamped = Math.max(-20, Math.min(20, d));
    return (clamped + 20) / 40; // 0..1
  });
  const arc = (t: number) => {
    const a = Math.PI * (1 - t);
    return { x: 60 + 48 * Math.cos(a), y: 58 - 48 * Math.sin(a) };
  };
  const kmplPoints = $derived(
    (series?.kmpl ?? []).map((p) => ({ label: dayShort(p.day), title: `${dayShort(p.day)} · ${p.mode}`, y: p.kmpl, ref: p.baseline, flag: p.drop })),
  );
  const spendBars = $derived(
    (series?.months ?? []).map((m) => ({ label: monthLabel(m.month).slice(0, 3), title: monthLabel(m.month), a: m.fuel, b: m.expenses })),
  );
  const ratePoints = $derived((series?.rate ?? []).map((p) => ({ label: dayShort(p.day), title: `${dayShort(p.day)}${p.grade ? ' · ' + p.grade : ''}`, y: p.price })));
  const prevMonthName = $derived(
    new Date(new Date().getFullYear(), new Date().getMonth() - 1, 15).toLocaleDateString('en-IN', { month: 'short' }),
  );
  const spendDelta = $derived(s && s.prev_month_spend > 0 ? ((s.month_spend - s.prev_month_spend) / s.prev_month_spend) * 100 : null);
</script>

<div class="page">
  <header class="page-head">
    <div>
      <div class="eyebrow">{data?.vehicle ? [data.vehicle.make, data.vehicle.model].filter(Boolean).join(' ') || 'Your vehicle' : 'Refuel'}</div>
      <h1>{data?.vehicle?.name ?? 'Refuel'}</h1>
    </div>
    {#if app.vehicles.length > 1}
      <select class="input vsel" aria-label="Vehicle" value={app.vehicle?.id} onchange={(e) => (app.selectVehicle(e.currentTarget.value), load())}>
        {#each app.vehicles as v (v.id)}<option value={v.id}>{v.name}</option>{/each}
      </select>
    {/if}
  </header>

  {#if error}
    <EmptyState title="Couldn’t load" body={error}><button class="btn" onclick={load}>Try again</button></EmptyState>
  {:else if !data}
    <div class="skel" style="height:168px"></div>
    <div class="tiles">{#each [1, 2, 3, 4] as i (i)}<div class="skel" style="height:84px"></div>{/each}</div>
    <div class="skel" style="height:220px"></div>
  {:else if !data.vehicle}
    <EmptyState art="ring" title="Welcome to Refuel" body="Add your vehicle, then log fill-ups. km/L shows from your second full tank.">
      <button class="btn primary" onclick={() => (addVehicle = true)}>Add vehicle</button>
    </EmptyState>
  {:else if s && s.fill_count === 0}
    <EmptyState art="chart" title="No fill-ups yet" body="Fill the tank to full and log it. Your km/L appears after the next full tank.">
      <button class="btn primary" onclick={() => router.go('/add')}>Add fill-up</button>
    </EmptyState>
  {:else if s}
    <!-- Hero -->
    <section class="card hero">
      <div class="h-main">
        <div class="lbl">Last tank</div>
        {#if s.last_kmpl != null}
          <div class="h-num tnum">{num(s.last_kmpl, 1)}<small>km/L</small></div>
          <div class="h-sub tnum">
            {#if s.last_delta_pct != null}
              <span class="delta" class:down={s.last_delta_pct < 0} class:drop={s.last_drop_alert}>{pct(s.last_delta_pct)}</span>
              vs usual {num(s.baseline_kmpl, 1)}
            {:else}
              Baseline after 3 full tanks
            {/if}
            {#if s.last_tank_day}<span class="when">{dayShort(s.last_tank_day)} · {km(s.last_odometer_km)} km</span>{/if}
          </div>
        {:else}
          <div class="h-num tnum dim">—</div>
          <div class="h-sub">Log your next full tank to see km/L.</div>
        {/if}
      </div>
      {#if gauge != null}
        {@const tip = arc(gauge)}
        <svg class="gauge" viewBox="0 0 120 76" role="img" aria-label="Last tank vs usual: {pct(s.last_delta_pct)}">
          <defs>
            <linearGradient id="gg" x1="0" x2="1">
              <stop offset="0" stop-color="var(--accent-2)" />
              <stop offset="1" stop-color="var(--accent)" />
            </linearGradient>
          </defs>
          <path d="M12,58 A48,48 0 0 1 108,58" class="g-track" />
          <path d="M12,58 A48,48 0 0 1 {tip.x},{tip.y}" class="g-fill" stroke="url(#gg)" />
          <line x1="60" y1="6" x2="60" y2="14" class="g-mid" />
          <circle cx={tip.x} cy={tip.y} r="4.5" class="g-tip" />
          <text x="12" y="75" class="g-l" text-anchor="middle">−20%</text>
          <text x="108" y="75" class="g-l" text-anchor="middle">+20%</text>
        </svg>
      {/if}
    </section>

    <div class="tiles">
      <div class="card stat tile">
        <div class="k">Avg · last {s.avg5_count || 5}</div>
        <div class="v">{num(s.avg5_kmpl, 1)}<small>km/L</small></div>
        <div class="s">{km(s.total_km)} km tracked</div>
      </div>
      <div class="card stat tile">
        <div class="k">{monthName}</div>
        <div class="v">{inr(s.month_spend)}</div>
        <div class="s">{s.month_fills} fill{s.month_fills === 1 ? '' : 's'}{spendDelta != null ? ` · ${pct(spendDelta)} vs ${prevMonthName}` : ''}</div>
      </div>
      <div class="card stat tile">
        <div class="k">Litres</div>
        <div class="v">{num(s.month_litres, 1)}<small>L</small></div>
        <div class="s">{s.last_price_per_l ? `last ${inr(s.last_price_per_l, true)}/L` : 'this month'}</div>
      </div>
      <div class="card stat tile">
        <div class="k">Cost / km</div>
        <div class="v">{s.cost_per_km != null ? inr(s.cost_per_km, true) : '—'}</div>
        <div class="s">last {s.avg5_count || 5} tanks</div>
      </div>
    </div>

    {#if (data.alerts?.length ?? 0) > 0 || reminders.length > 0}
      <section class="stack">
        {#each data.alerts ?? [] as a (a.kind + a.fill_id)}
          <button class="card notice" onclick={() => router.go(`/history?open=${a.fill_id}`)}>
            <span class="n-ico">{#if a.kind === 'drop'}<TriangleAlert size={18} />{:else}<Droplet size={18} />{/if}</span>
            <span class="n-text">
              <span class="n-title">{a.kind === 'drop' ? a.message : 'Density out of range'}</span>
              <span class="n-sub">{a.kind === 'drop' ? `Tank from ${a.station || 'the previous bunk'} · ${dayShort(a.day)}` : `${a.message} ${a.station ? '· ' + a.station : ''}`}</span>
            </span>
            <ChevronRight size={18} class="n-go" />
          </button>
        {/each}
        {#each reminders as r (r.expense_id)}
          <button class="card notice rem" onclick={() => router.go('/garage')}>
            <span class="n-ico"><Wrench size={18} /></span>
            <span class="n-text">
              <span class="n-title">{r.title}</span>
              <span class="n-sub tnum">
                {#if r.overdue}Overdue{:else}Due{/if}
                {#if r.days_left != null}{r.overdue && r.days_left < 0 ? ` by ${-r.days_left} day${r.days_left === -1 ? '' : 's'}` : r.days_left === 0 ? ' today' : ` in ${r.days_left} day${r.days_left === 1 ? '' : 's'}`}{/if}
                {#if r.km_left != null}{r.days_left != null ? ' · ' : ' '}{r.km_left < 0 ? `${km(-r.km_left)} km over` : `in ${km(r.km_left)} km`}{/if}
              </span>
            </span>
            <ChevronRight size={18} class="n-go" />
          </button>
        {/each}
      </section>
    {/if}

    <section class="card charts">
      <div class="c-head">
        <h2>{chart === 'kmpl' ? 'Mileage' : chart === 'spend' ? 'Monthly spend' : 'Price per litre'}</h2>
        <Segmented label="Chart" value={chart} onchange={(c) => (chart = c)} options={[{ value: 'kmpl' as const, label: 'km/L' }, { value: 'spend' as const, label: '₹' }, { value: 'rate' as const, label: '₹/L' }]} />
      </div>
      {#if chart === 'kmpl'}
        <LineChart points={kmplPoints} unit="km/L" ariaLabel="km/L per tank with your usual as a dashed line" />
        <p class="c-foot"><span class="key line"></span>Each full tank <span class="key dash"></span>Your usual{#if kmplPoints.some((p) => p.flag)} <span class="key flag"></span>Drop{/if}</p>
      {:else if chart === 'spend'}
        <BarChart bars={spendBars} ariaLabel="Spend per month, last 12 months" />
      {:else}
        <LineChart points={ratePoints} unit="₹/L" digits={2} step format={(v) => v.toFixed(v >= 100 ? 0 : 1)} ariaLabel="Price per litre over time" />
      {/if}
    </section>

    {#if bunks && bunks.length}
      <section class="bunks">
        <div class="section-title"><h2>My bunks</h2><span class="meta">by km/L of the tank after</span></div>
        <ol class="b-list">
          {#each bunks as b, i (b.station_id)}
            <li class="card b-row">
              <span class="rank tnum" class:top={i === 0 && b.kmpl != null}>{b.kmpl != null ? i + 1 : '·'}</span>
              <span class="b-main">
                <span class="b-name">{b.name}{#if brandShort(b.brand)}<span class="b-brand">{brandShort(b.brand)}</span>{/if}</span>
                <span class="b-meta tnum">{b.fills} fill{b.fills === 1 ? '' : 's'} · {num(b.litres, 0)} L{b.avg_price ? ` · ${inr(b.avg_price, true)}/L` : ''}</span>
              </span>
              <span class="b-right">
                {#if b.kmpl != null}
                  <span class="b-kmpl tnum">{num(b.kmpl, 1)}<small> km/L</small></span>
                  <span class="b-delta tnum" class:down={(b.delta_pct ?? 0) < 0}>{pct(b.delta_pct)}{b.tanks > 1 ? ` · ${b.tanks} tanks` : ' · 1 tank'}</span>
                {:else}
                  <span class="b-none">needs a full-to-full tank</span>
                {/if}
              </span>
            </li>
          {/each}
        </ol>
      </section>
    {/if}
  {/if}
</div>

{#if addVehicle}<VehicleDialog onclose={() => (addVehicle = false)} onsaved={() => load()} />{/if}

<style>
  .vsel {
    width: auto;
    min-height: 40px;
    max-width: 46%;
  }
  .hero {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 20px;
    background:
      radial-gradient(120% 140% at 100% 0%, color-mix(in srgb, var(--accent) 12%, transparent), transparent 60%),
      var(--surface);
  }
  .h-main {
    display: flex;
    flex-direction: column;
    gap: 4px;
    min-width: 0;
  }
  .h-num {
    font-size: 52px;
    font-weight: 700;
    letter-spacing: -0.04em;
    line-height: 1;
  }
  .h-num small {
    font-size: 16px;
    font-weight: 600;
    letter-spacing: 0;
    color: var(--text-3);
    margin-left: 6px;
  }
  .h-num.dim {
    color: var(--text-3);
  }
  .h-sub {
    font-size: 13.5px;
    color: var(--text-2);
  }
  .when {
    display: block;
    color: var(--text-3);
    font-size: 12.5px;
    margin-top: 2px;
  }
  .delta {
    font-weight: 650;
    color: var(--accent);
  }
  .delta.down {
    color: var(--text);
  }
  .delta.drop {
    color: var(--accent-2);
  }
  .gauge {
    width: 128px;
    flex: none;
    overflow: visible;
  }
  .g-track {
    fill: none;
    stroke: var(--surface-3);
    stroke-width: 8;
    stroke-linecap: round;
  }
  .g-fill {
    fill: none;
    stroke-width: 8;
    stroke-linecap: round;
  }
  .g-mid {
    stroke: var(--text-3);
    stroke-width: 1.5;
  }
  .g-tip {
    fill: var(--text);
    stroke: var(--surface);
    stroke-width: 2;
  }
  .g-l {
    fill: var(--text-3);
    font-size: 8.5px;
  }
  .tiles {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 10px;
  }
  .tile {
    padding: 14px;
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  .tile .k {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .stack {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .notice {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px 12px 12px 14px;
    text-align: left;
    width: 100%;
    border-color: color-mix(in srgb, var(--accent-2) 35%, var(--border));
  }
  .notice.rem {
    border-color: var(--accent-line);
  }
  .n-ico {
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border-radius: 10px;
    background: color-mix(in srgb, var(--accent-2) 14%, transparent);
    color: var(--accent-2);
    flex: none;
  }
  .rem .n-ico {
    background: var(--accent-soft);
    color: var(--accent);
  }
  .n-text {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-width: 0;
  }
  .n-title {
    font-weight: 600;
    font-size: 14.5px;
  }
  .n-sub {
    font-size: 13px;
    color: var(--text-3);
  }
  .notice :global(.n-go) {
    color: var(--text-3);
    flex: none;
  }
  .charts {
    padding: 16px;
    display: flex;
    flex-direction: column;
    gap: 16px;
  }
  .c-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
  }
  .c-head h2 {
    font-size: 15px;
    font-weight: 600;
  }
  .c-head :global(.seg button) {
    min-height: 32px;
    padding: 0 10px;
  }
  .c-foot {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 6px 8px;
    font-size: 12px;
    color: var(--text-3);
  }
  .key {
    display: inline-block;
    width: 14px;
    height: 0;
    border-top: 2px solid var(--accent);
    margin-left: 4px;
  }
  .key:first-child {
    margin-left: 0;
  }
  .key.dash {
    border-top: 1.5px dashed var(--text-3);
  }
  .key.flag {
    width: 8px;
    height: 8px;
    border: none;
    border-radius: 50%;
    background: var(--accent-2);
  }
  .bunks {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .b-list {
    list-style: none;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .b-row {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 10px 14px 10px 10px;
    min-height: 64px;
  }
  .rank {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--surface-2);
    font-weight: 700;
    font-size: 14px;
    color: var(--text-2);
    flex: none;
  }
  .rank.top {
    background: linear-gradient(135deg, var(--accent), var(--accent-2));
    color: var(--on-accent);
  }
  .b-main {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-width: 0;
  }
  .b-name {
    display: flex;
    align-items: baseline;
    gap: 6px;
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .b-brand {
    font-size: 11px;
    font-weight: 650;
    color: var(--text-3);
  }
  .b-meta {
    font-size: 12.5px;
    color: var(--text-3);
  }
  .b-right {
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    flex: none;
  }
  .b-kmpl {
    font-weight: 700;
  }
  .b-kmpl small {
    font-size: 11.5px;
    font-weight: 550;
    color: var(--text-3);
  }
  .b-delta {
    font-size: 12px;
    color: var(--accent);
    font-weight: 550;
  }
  .b-delta.down {
    color: var(--text-3);
  }
  .b-none {
    font-size: 12px;
    color: var(--text-3);
    max-width: 110px;
    text-align: right;
  }
</style>
