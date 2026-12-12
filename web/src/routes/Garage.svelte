<script lang="ts">
  import Plus from '@lucide/svelte/icons/plus';
  import Car from '@lucide/svelte/icons/car';
  import Bike from '@lucide/svelte/icons/bike';
  import Pencil from '@lucide/svelte/icons/pencil';
  import Trash2 from '@lucide/svelte/icons/trash-2';
  import EmptyState from '../components/EmptyState.svelte';
  import VehicleDialog from '../components/VehicleDialog.svelte';
  import { toasts } from '../components/toast.svelte';
  import { api } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import type { Vehicle } from '../lib/types';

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
  <!-- expenses + reminders: Phase 6 -->
</div>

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
</style>
