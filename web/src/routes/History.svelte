<script lang="ts">
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
  import Receipt from '@lucide/svelte/icons/receipt';
  import Pencil from '@lucide/svelte/icons/pencil';
  import Trash2 from '@lucide/svelte/icons/trash-2';
  import Dialog from '../components/Dialog.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import { toasts } from '../components/toast.svelte';
  import { api } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { router } from '../lib/router.svelte';
  import { dayLong, dayShort, inr, km, monthKey, monthLabel, num, pct, timeShort } from '../lib/format';
  import { brandShort, type Fillup, type FillupList } from '../lib/types';

  let list = $state<Fillup[] | null>(null);
  let error = $state('');
  let openId = $state<string | null>(router.param('open'));
  let fullImage = $state(false);

  async function load() {
    error = '';
    try {
      if (!app.loaded) await app.loadVehicles();
      const vid = app.vehicle?.id;
      const l = await api.get<FillupList>(`/fillups${vid ? `?vehicle_id=${vid}` : ''}`);
      list = l.fillups;
    } catch (e) {
      error = e instanceof Error ? e.message : 'Couldn’t load.';
    }
  }
  load();

  // newest first by date (the list is by odometer; for reading, date order is nicer)
  const months = $derived.by(() => {
    if (!list) return [];
    const sorted = [...list].sort((a, b) => b.filled_at.localeCompare(a.filled_at) || b.odometer_km - a.odometer_km);
    const groups: { key: string; items: Fillup[]; spend: number; litres: number }[] = [];
    for (const f of sorted) {
      const k = monthKey(f.filled_at);
      let g = groups[groups.length - 1];
      if (!g || g.key !== k) groups.push((g = { key: k, items: [], spend: 0, litres: 0 }));
      g.items.push(f);
      g.spend += f.total_cost;
      g.litres += f.volume_l;
    }
    return groups;
  });

  const current = $derived(list?.find((f) => f.id === openId) ?? null);

  function open(id: string) {
    openId = id;
    history.replaceState(null, '', `/history?open=${id}`);
  }
  function close() {
    openId = null;
    fullImage = false;
    history.replaceState(null, '', '/history');
  }

  async function remove(f: Fillup) {
    close();
    const before = list;
    list = list?.filter((x) => x.id !== f.id) ?? null;
    try {
      await api.del(`/fillups/${f.id}`);
      toasts.show('Fill-up deleted', {
        duration: 8000,
        action: {
          label: 'Undo',
          run: async () => {
            try {
              await api.post(`/trash/fillups/${f.id}/restore`);
              load();
            } catch {
              toasts.error('Couldn’t restore. It’s in Settings → Trash.');
            }
          },
        },
      });
      load(); // km/L of the next tank changes
    } catch (e) {
      list = before;
      toasts.error(e instanceof Error ? e.message : 'Couldn’t delete.');
    }
  }
</script>

<div class="page">
  <header class="page-head">
    <div>
      <div class="eyebrow">{app.vehicle?.name ?? ''}{list ? ` · ${list.length} fill-up${list.length === 1 ? '' : 's'}` : ''}</div>
      <h1>History</h1>
    </div>
  </header>

  {#if error}
    <EmptyState title="Couldn’t load your fill-ups" body={error}><button class="btn" onclick={load}>Try again</button></EmptyState>
  {:else if !list}
    {#each [90, 81, 72, 86, 77] as w (w)}<div class="skel" style="height:64px;width:{w}%"></div>{/each}
  {:else if list.length === 0}
    <EmptyState art="tasks" title="No fill-ups yet" body="Your first full tank starts the clock. km/L shows from the second.">
      <a class="btn primary" href="/add" onclick={(e) => (e.preventDefault(), router.go('/add'))}>Add fill-up</a>
    </EmptyState>
  {:else}
    {#each months as m (m.key)}
      <section class="month">
        <div class="section-title">
          <h2>{monthLabel(m.key)}</h2>
          <span class="meta tnum">{inr(m.spend)} · {num(m.litres, 1)} L</span>
        </div>
        <ul class="rows">
          {#each m.items as f (f.id)}
            <li>
              <button class="row" onclick={() => open(f.id)}>
                <span class="date"><span class="d">{dayShort(f.filled_at).split(' ')[0]}</span><span class="mo">{dayShort(f.filled_at).split(' ')[1]}</span></span>
                <span class="main">
                  <span class="title">
                    {f.station_name ?? 'Unknown bunk'}
                    {#if f.receipt_id}<Receipt size={13} class="ico" aria-label="Has receipt" />{/if}
                  </span>
                  <span class="meta tnum">{num(f.volume_l, 2)} L · {km(f.odometer_km)} km{f.fill_type === 'partial' ? ' · partial' : ''}</span>
                </span>
                <span class="right">
                  <span class="amt tnum">{inr(f.total_cost)}</span>
                  {#if f.kmpl != null}
                    <span class="kmpl tnum" class:drop={f.drop_alert}>{#if f.drop_alert}<TriangleAlert size={12} />{/if}{num(f.kmpl, 1)} km/L</span>
                  {:else if f.fill_type === 'partial'}
                    <span class="kmpl faint">added to next</span>
                  {:else if f.chain_start}
                    <span class="kmpl faint">{f.missed_previous ? 'restart' : 'start'}</span>
                  {/if}
                </span>
              </button>
            </li>
          {/each}
        </ul>
      </section>
    {/each}
  {/if}
</div>

{#if current}
  {@const f = current}
  <Dialog title={dayLong(f.filled_at)} onclose={close} width={520}>
    <div class="detail">
      {#if f.receipt_id}
        <button class="thumb" onclick={() => (fullImage = !fullImage)} aria-label={fullImage ? 'Show smaller' : 'Show full receipt'}>
          <img src={`/api/receipts/${f.receipt_id}/${fullImage ? 'image' : 'thumb'}`} alt="Receipt" class:full={fullImage} />
        </button>
      {/if}
      {#if f.kmpl != null}
        <div class="hero">
          <div class="big tnum">{num(f.kmpl, 1)}<small>km/L</small></div>
          <div class="sub tnum">
            {km(f.distance_km)} km on {num(f.tank_litres, 2)} L · {inr(f.cost_per_km, true)}/km
            {#if f.baseline_delta_pct != null}<br />{pct(f.baseline_delta_pct)} vs your usual {num(f.baseline_kmpl, 1)}{/if}
          </div>
        </div>
        {#if f.drop_alert}
          <p class="alert"><TriangleAlert size={16} /> {num(Math.abs(f.baseline_delta_pct ?? 0), 0)}% below usual. This tank came from {f.credit_station_name || 'the previous bunk'}. If the next tank from there is low too, it may be the fuel; if not, check tyre pressure and load.</p>
        {:else if f.credit_station_name && !f.credited}
          <p class="faint small">Not counted for {f.credit_station_name}: a partial fill from another bunk went into this tank.</p>
        {/if}
      {:else if f.fill_type === 'partial'}
        <p class="muted">Partial fill. Its litres count toward the next full tank's km/L.</p>
      {:else if f.chain_start}
        <p class="muted">{f.missed_previous ? 'A fill-up was missed before this, so km/L restarts here.' : 'First full tank of a chain. km/L shows from the next full tank.'}</p>
      {/if}
      {#if f.density_alert}<p class="alert"><TriangleAlert size={16} /> {f.density_alert}</p>{/if}

      <dl class="facts tnum">
        <div><dt>Litres</dt><dd>{num(f.volume_l, 2)}</dd></div>
        <div><dt>Rate</dt><dd>{inr(f.price_per_l, true)}</dd></div>
        <div><dt>Total</dt><dd>{inr(f.total_cost, true)}</dd></div>
        <div><dt>Odometer</dt><dd>{km(f.odometer_km)} km</dd></div>
        <div><dt>Bunk</dt><dd>{f.station_name ?? '—'}{f.station_brand && brandShort(f.station_brand) && !(f.station_name ?? '').toUpperCase().includes(brandShort(f.station_brand).toUpperCase()) ? ` · ${brandShort(f.station_brand)}` : ''}</dd></div>
        <div><dt>Time</dt><dd>{timeShort(f.filled_at)}</dd></div>
        <div><dt>Fill</dt><dd>{f.fill_type === 'full' ? 'Full tank' : 'Partial'}{f.missed_previous ? ' · after a missed fill' : ''}</dd></div>
        <div><dt>Driving</dt><dd style="text-transform:capitalize">{f.driving_mode}</dd></div>
        {#if f.fuel_grade}<div><dt>Fuel</dt><dd>{f.fuel_grade}</dd></div>{/if}
        {#if f.density}<div><dt>Density</dt><dd>{num(f.density, 1)} kg/m³</dd></div>{/if}
      </dl>
      {#if f.notes}<p class="notes">{f.notes}</p>{/if}
    </div>
    {#snippet footer()}
      <button class="btn ghost danger" onclick={() => remove(f)}><Trash2 size={16} /> Delete</button>
      <span style="flex:1"></span>
      <button class="btn primary" onclick={() => router.go(`/add?id=${f.id}`)}><Pencil size={16} /> Edit</button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .month {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .rows {
    list-style: none;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 14px;
    width: 100%;
    min-height: 64px;
    padding: 10px 14px 10px 10px;
    border-radius: var(--r-lg);
    background: var(--surface);
    border: 1px solid var(--border);
    box-shadow: var(--shadow-sm);
    text-align: left;
    transition: background-color var(--t-fast), border-color var(--t-fast), transform var(--t-fast) var(--ease-out);
  }
  .row:hover {
    background: var(--surface-2);
    border-color: var(--border-strong);
  }
  .row:active {
    transform: scale(0.985);
  }
  .date {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    width: 44px;
    height: 44px;
    border-radius: 12px;
    background: var(--surface-2);
    flex: none;
    line-height: 1.05;
  }
  .date .d {
    font-size: 17px;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
  }
  .date .mo {
    font-size: 10.5px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.05em;
    color: var(--text-3);
  }
  .main {
    display: flex;
    flex-direction: column;
    gap: 2px;
    flex: 1;
    min-width: 0;
  }
  .title {
    display: flex;
    align-items: center;
    gap: 6px;
    font-weight: 550;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .title :global(.ico) {
    color: var(--text-3);
    flex: none;
  }
  .meta {
    font-size: 13px;
    color: var(--text-3);
  }
  .right {
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    gap: 2px;
    flex: none;
  }
  .amt {
    font-weight: 600;
  }
  .kmpl {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    font-size: 12.5px;
    font-weight: 600;
    color: var(--accent);
  }
  .kmpl.faint {
    color: var(--text-3);
    font-weight: 500;
  }
  .kmpl.drop {
    color: var(--accent-2);
  }
  .detail {
    display: flex;
    flex-direction: column;
    gap: 16px;
  }
  .thumb {
    border-radius: var(--r-md);
    overflow: hidden;
    background: var(--surface-2);
    display: grid;
    place-items: center;
  }
  .thumb img {
    max-height: 200px;
    width: 100%;
    object-fit: contain;
  }
  .thumb img.full {
    max-height: none;
  }
  .hero .big {
    font-size: 40px;
    font-weight: 700;
    letter-spacing: -0.03em;
    line-height: 1;
  }
  .hero .big small {
    font-size: 15px;
    font-weight: 600;
    color: var(--text-3);
    margin-left: 6px;
    letter-spacing: 0;
  }
  .hero .sub {
    margin-top: 6px;
    font-size: 13.5px;
    color: var(--text-2);
  }
  .alert {
    display: flex;
    gap: 8px;
    padding: 12px;
    border-radius: var(--r-md);
    background: color-mix(in srgb, var(--accent-2) 12%, transparent);
    font-size: 13.5px;
    line-height: 1.45;
  }
  .alert :global(svg) {
    flex: none;
    margin-top: 2px;
    color: var(--accent-2);
  }
  .small {
    font-size: 13px;
  }
  .facts {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px 16px;
  }
  .facts dt {
    font-size: 12px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.06em;
    color: var(--text-3);
  }
  .facts dd {
    font-weight: 500;
  }
  .notes {
    padding: 12px;
    border-radius: var(--r-md);
    background: var(--surface-2);
    white-space: pre-wrap;
  }
</style>
