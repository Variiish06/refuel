<script lang="ts">
  import Plus from '@lucide/svelte/icons/plus';
  import Car from '@lucide/svelte/icons/car';
  import Bike from '@lucide/svelte/icons/bike';
  import Pencil from '@lucide/svelte/icons/pencil';
  import Trash2 from '@lucide/svelte/icons/trash-2';
  import EmptyState from '../components/EmptyState.svelte';
  import VehicleDialog from '../components/VehicleDialog.svelte';
  import ExpenseDialog from '../components/ExpenseDialog.svelte';
  import Wrench from '@lucide/svelte/icons/wrench';
  import Shield from '@lucide/svelte/icons/shield';
  import CircleDot from '@lucide/svelte/icons/circle-dot';
  import Wind from '@lucide/svelte/icons/wind';
  import Tag from '@lucide/svelte/icons/tag';
  import Hammer from '@lucide/svelte/icons/hammer';
  import Receipt from '@lucide/svelte/icons/receipt';
  import BellRing from '@lucide/svelte/icons/bell-ring';
  import { inr, km, dayShort } from '../lib/format';
  import { expenseCats, type Expense, type Reminder } from '../lib/types';
  import { toasts } from '../components/toast.svelte';
  import { api } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import type { Vehicle } from '../lib/types';

  const catIcon = { service: Wrench, tyres: CircleDot, insurance: Shield, puc: Wind, fastag: Tag, repairs: Hammer, other: Receipt };
  const catLabel = Object.fromEntries(expenseCats.map((c) => [c.value, c.label])) as Record<string, string>;

  let expenses = $state<Expense[] | null>(null);
  let reminders = $state<Reminder[]>([]);
  let lastOdo = $state<number | null>(null);
  let expEditing = $state<Expense | null | undefined>(undefined);

  async function loadExpenses() {
    const vid = app.vehicle?.id;
    if (!vid) {
      expenses = [];
      reminders = [];
      return;
    }
    try {
      const [e, r, f] = await Promise.all([
        api.get<Expense[]>(`/expenses?vehicle_id=${vid}`),
        api.get<Reminder[]>(`/reminders?vehicle_id=${vid}`),
        api.get<{ last_odometer_km: number | null }>(`/fillups?vehicle_id=${vid}&from=9999-01-01`),
      ]);
      expenses = e;
      reminders = r;
      lastOdo = f.last_odometer_km;
    } catch (err) {
      expenses = [];
      toasts.error(err instanceof Error ? err.message : 'Couldn’t load expenses.');
    }
  }
  $effect(() => {
    void app.vehicle?.id;
    loadExpenses();
  });

  const yearKey = (e: Expense) => e.spent_on.slice(0, 4);
  const thisYear = $derived((expenses ?? []).filter((e) => yearKey(e) === new Date().getFullYear().toString()).reduce((a, e) => a + e.cost, 0));
  const totalAll = $derived((expenses ?? []).reduce((a, e) => a + e.cost, 0));

  async function removeExpense(e: Expense) {
    try {
      await api.del(`/expenses/${e.id}`);
      await loadExpenses();
      toasts.show(`${catLabel[e.category]} expense deleted`, {
        duration: 8000,
        action: { label: 'Undo', run: async () => (await api.post(`/trash/expenses/${e.id}/restore`), loadExpenses()) },
      });
    } catch (err) {
      toasts.error(err instanceof Error ? err.message : 'Couldn’t delete.');
    }
  }

  function dueText(r: { days_left: number | null; km_left: number | null; overdue: boolean }) {
    const parts: string[] = [];
    if (r.days_left != null) parts.push(r.days_left < 0 ? `${-r.days_left} d overdue` : r.days_left === 0 ? 'today' : `in ${r.days_left} d`);
    if (r.km_left != null) parts.push(r.km_left < 0 ? `${km(-r.km_left)} km over` : `in ${km(r.km_left)} km`);
    return parts.join(' · ');
  }

  let editing = $state<Vehicle | null | undefined>(undefined); // undefined = closed, null = new
  let loadErr = $state('');

  async function load() {
    loadErr = '';
    try {
      await app.loadVehicles();
    } catch (e) {
      loadErr = e instanceof Error ? e.message : 'Couldn’t load.';
    }
  }
  load();

  async function remove(v: Vehicle) {
    try {
      await api.del(`/vehicles/${v.id}`);
      await app.loadVehicles();
      toasts.show(`${v.name} removed`, {
        duration: 8000,
        action: { label: 'Undo', run: async () => (await api.post(`/trash/vehicles/${v.id}/restore`), app.loadVehicles()) },
      });
    } catch (e) {
      toasts.error(e instanceof Error ? e.message : 'Couldn’t remove.');
    }
  }
</script>

<div class="page">
  <header class="page-head">
    <div><div class="eyebrow">{app.vehicles.length} vehicle{app.vehicles.length === 1 ? '' : 's'}</div><h1>Garage</h1></div>
    <button class="btn" onclick={() => (editing = null)}><Plus size={16} /> Vehicle</button>
  </header>

  {#if loadErr}
    <EmptyState title="Couldn’t load" body={loadErr}><button class="btn" onclick={load}>Try again</button></EmptyState>
  {:else if !app.loaded}
    <div class="skel" style="height:84px"></div>
  {:else if app.vehicles.length === 0}
    <EmptyState art="ring" title="No vehicles yet" body="Add the car, bike or scooter you fill up.">
      <button class="btn primary" onclick={() => (editing = null)}>Add vehicle</button>
    </EmptyState>
  {:else}
    <ul class="vehicles">
      {#each app.vehicles as v (v.id)}
        <li class="card vcard" class:sel={app.vehicle?.id === v.id}>
          <button class="vmain" onclick={() => app.selectVehicle(v.id)} aria-pressed={app.vehicle?.id === v.id}>
            <span class="tile">{#if v.type === 'car'}<Car size={22} />{:else}<Bike size={22} />{/if}</span>
            <span class="vtext">
              <span class="vname">{v.name}{#if v.is_primary}<span class="chip accent">Primary</span>{/if}</span>
              <span class="vmeta">{[v.make, v.model, v.year].filter(Boolean).join(' ') || v.type} · <span style="text-transform:capitalize">{v.fuel_type}</span>{v.tank_capacity_l ? ` · ${v.tank_capacity_l} L tank` : ''}</span>
            </span>
          </button>
          <button class="icon-btn" aria-label="Edit {v.name}" onclick={() => (editing = v)}><Pencil size={17} /></button>
          <button class="icon-btn" aria-label="Remove {v.name}" onclick={() => remove(v)}><Trash2 size={17} /></button>
        </li>
      {/each}
    </ul>
    {#if app.vehicles.length > 1}<p class="faint small">Tap a vehicle to show it on Home and History.</p>{/if}
  {/if}

  {#if app.vehicle}
    {#if reminders.length > 0}
      <section class="stack">
        <div class="section-title"><h2>Coming up</h2></div>
        {#each reminders as r (r.expense_id)}
          {@const e = expenses?.find((x) => x.id === r.expense_id)}
          <button class="card rem" class:over={r.overdue} onclick={() => e && (expEditing = e)}>
            <span class="r-ico"><BellRing size={18} /></span>
            <span class="r-text">
              <span class="r-title">{r.title}</span>
              <span class="r-sub tnum">{r.due_date ? dayShort(r.due_date) : ''}{r.due_date && r.due_km ? ' · ' : ''}{r.due_km ? `${km(r.due_km)} km` : ''}</span>
            </span>
            <span class="r-when tnum">{r.overdue ? 'Overdue' : 'Due ' + dueText(r)}{#if r.overdue}<span class="r-by">{dueText(r)}</span>{/if}</span>
          </button>
        {/each}
      </section>
    {/if}

    <section class="stack">
      <div class="section-title row">
        <h2>Expenses <span class="faint small tnum">{app.vehicle.name}</span></h2>
        <button class="btn sm" onclick={() => (expEditing = null)}><Plus size={15} /> Expense</button>
      </div>
      {#if expenses === null}
        <div class="skel" style="height:64px"></div>
      {:else if expenses.length === 0}
        <EmptyState compact title="No expenses yet" body="Log services, insurance, PUC and tyres. Add a due date or km and Refuel reminds you." />
      {:else}
        <div class="totals tnum"><span>This year <b>{inr(thisYear)}</b></span><span>All time <b>{inr(totalAll)}</b></span></div>
        <ul class="card exps">
          {#each expenses as e (e.id)}
            {@const Icon = catIcon[e.category]}
            <li>
              <button class="exp" onclick={() => (expEditing = e)}>
                <span class="e-ico"><Icon size={17} /></span>
                <span class="e-text">
                  <span class="e-title">{catLabel[e.category]}{#if e.notes}<span class="e-notes">{' · ' + e.notes}</span>{/if}</span>
                  <span class="e-sub tnum">{dayShort(e.spent_on)}{e.odometer_km ? ` · ${km(e.odometer_km)} km` : ''}{#if e.next_due_date || e.next_due_km}{' · next '}{e.next_due_date ? dayShort(e.next_due_date) : ''}{e.next_due_date && e.next_due_km ? ' / ' : ''}{e.next_due_km ? `${km(e.next_due_km)} km` : ''}{/if}</span>
                </span>
                <span class="e-cost tnum">{inr(e.cost)}</span>
              </button>
            </li>
          {/each}
        </ul>
      {/if}
    </section>
  {/if}
</div>

{#if expEditing !== undefined && app.vehicle}
  <ExpenseDialog expense={expEditing} vehicleId={app.vehicle.id} {lastOdo} onclose={() => (expEditing = undefined)} onsaved={loadExpenses} ondelete={removeExpense} />
{/if}

{#if editing !== undefined}
  <VehicleDialog vehicle={editing} onclose={() => (editing = undefined)} />
{/if}

<style>
  .vehicles {
    list-style: none;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .vcard {
    display: flex;
    align-items: center;
    gap: 4px;
    padding: 10px 8px 10px 10px;
  }
  .vcard.sel {
    border-color: var(--accent-line);
  }
  .vmain {
    display: flex;
    align-items: center;
    gap: 14px;
    flex: 1;
    min-width: 0;
    text-align: left;
    min-height: 48px;
  }
  .tile {
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    border-radius: 12px;
    background: var(--accent-soft);
    color: var(--accent);
    flex: none;
  }
  .vtext {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .vname {
    display: flex;
    align-items: center;
    gap: 8px;
    font-weight: 600;
  }
  .vmeta {
    font-size: 13px;
    color: var(--text-3);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .small {
    font-size: 13px;
  }
  .stack {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .section-title.row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }
  .section-title h2 {
    display: flex;
    align-items: baseline;
    gap: 8px;
  }
  .rem {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px 14px;
    text-align: left;
    border-color: var(--accent-line);
  }
  .rem.over {
    background: color-mix(in srgb, var(--accent) 7%, var(--surface));
  }
  .r-ico,
  .e-ico {
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border-radius: 10px;
    background: var(--accent-soft);
    color: var(--accent);
    flex: none;
  }
  .e-ico {
    background: var(--surface-2);
    color: var(--text-2);
  }
  .r-text,
  .e-text {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-width: 0;
  }
  .r-title,
  .e-title {
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .e-notes {
    font-weight: 400;
    color: var(--text-2);
  }
  .r-sub,
  .e-sub {
    font-size: 13px;
    color: var(--text-3);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .r-when {
    font-size: 13px;
    font-weight: 600;
    color: var(--accent);
    text-align: right;
    flex: none;
    max-width: 42%;
  }
  .r-by {
    display: block;
    font-weight: 500;
    color: var(--text-3);
  }
  .totals {
    display: flex;
    gap: 16px;
    font-size: 13px;
    color: var(--text-3);
    padding: 0 2px;
  }
  .totals b {
    color: var(--text);
    font-weight: 600;
  }
  .exps {
    list-style: none;
    padding: 4px;
  }
  .exps li + li {
    border-top: 1px solid var(--border);
  }
  .exp {
    display: flex;
    align-items: center;
    gap: 12px;
    width: 100%;
    min-height: 60px;
    padding: 8px 10px;
    text-align: left;
    border-radius: var(--r-md);
  }
  @media (hover: hover) {
    .exp:hover {
      background: var(--surface-2);
    }
  }
  .e-cost {
    font-weight: 600;
    flex: none;
  }
</style>
