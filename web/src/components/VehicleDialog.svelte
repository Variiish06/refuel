<script lang="ts">
  import Dialog from './Dialog.svelte';
  import Segmented from './Segmented.svelte';
  import { api, ApiError } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { parseNum } from '../lib/format';
  import { toasts } from './toast.svelte';
  import type { Vehicle } from '../lib/types';

  interface Props {
    vehicle?: Vehicle | null;
    onclose: () => void;
    onsaved?: (v: Vehicle) => void;
  }
  let { vehicle = null, onclose, onsaved }: Props = $props();

  // svelte-ignore state_referenced_locally
  const v = vehicle;
  let name = $state(v?.name ?? '');
  let type = $state<Vehicle['type']>(v?.type ?? 'car');
  let make = $state(v?.make ?? '');
  let model = $state(v?.model ?? '');
  let year = $state(v?.year?.toString() ?? '');
  let fuel = $state<Vehicle['fuel_type']>(v?.fuel_type ?? 'petrol');
  let tank = $state(v?.tank_capacity_l?.toString() ?? '');
  let city = $state(v?.baseline_kmpl_city?.toString() ?? '');
  let hwy = $state(v?.baseline_kmpl_highway?.toString() ?? '');
  let mixed = $state(v?.baseline_kmpl_mixed?.toString() ?? '');
  let primary = $state(v?.is_primary ?? app.vehicles.length === 0);
  let saving = $state(false);
  let errField = $state('');
  let errMsg = $state('');

  async function save(e: Event) {
    e.preventDefault();
    saving = true;
    errField = errMsg = '';
    const body = {
      name,
      type,
      make,
      model,
      year: parseNum(year),
      fuel_type: fuel,
      tank_capacity_l: parseNum(tank),
      baseline_kmpl_city: parseNum(city),
      baseline_kmpl_highway: parseNum(hwy),
      baseline_kmpl_mixed: parseNum(mixed),
      is_primary: primary,
    };
    try {
      const saved = v ? await api.put<Vehicle>(`/vehicles/${v.id}`, body) : await api.post<Vehicle>('/vehicles', body);
      await app.loadVehicles();
      if (!v) app.selectVehicle(saved.id);
      toasts.show(v ? 'Vehicle saved' : `${saved.name} added`);
      onsaved?.(saved);
      onclose();
    } catch (err) {
      if (err instanceof ApiError && err.field) {
        errField = err.field;
        errMsg = err.message;
      } else toasts.error(err instanceof Error ? err.message : 'Couldn’t save.');
    } finally {
      saving = false;
    }
  }
</script>

<Dialog title={v ? 'Edit vehicle' : 'Add a vehicle'} {onclose} width={520}>
  <form id="vehicle-form" class="form" onsubmit={save}>
    <div class="field">
      <label class="lbl" for="v-name">Name</label>
      <input id="v-name" class="input" bind:value={name} placeholder="e.g. Baleno" maxlength="60" required />
      {#if errField === 'name'}<span class="err">{errMsg}</span>{/if}
    </div>
    <div class="field">
      <span class="lbl">Type</span>
      <Segmented full value={type} onchange={(x) => (type = x)} options={[{ value: 'car' as const, label: 'Car' }, { value: 'bike' as const, label: 'Bike' }, { value: 'scooter' as const, label: 'Scooter' }]} />
    </div>
    <div class="field">
      <span class="lbl">Fuel</span>
      <Segmented full value={fuel} onchange={(x) => (fuel = x)} options={[{ value: 'petrol' as const, label: 'Petrol' }, { value: 'diesel' as const, label: 'Diesel' }, { value: 'cng' as const, label: 'CNG' }]} />
    </div>
    <div class="grid2">
      <div class="field"><label class="lbl" for="v-make">Make</label><input id="v-make" class="input" bind:value={make} placeholder="Maruti" /></div>
      <div class="field"><label class="lbl" for="v-model">Model</label><input id="v-model" class="input" bind:value={model} placeholder="Baleno" /></div>
    </div>
    <div class="grid2">
      <div class="field">
        <label class="lbl" for="v-year">Year</label><input id="v-year" class="input" inputmode="numeric" bind:value={year} placeholder="2023" />
        {#if errField === 'year'}<span class="err">{errMsg}</span>{/if}
      </div>
      <div class="field">
        <label class="lbl" for="v-tank">Tank</label>
        <div class="input-wrap"><input id="v-tank" class="input has-unit" inputmode="decimal" bind:value={tank} placeholder="37" /><span class="unit">L</span></div>
      </div>
    </div>
    <div class="field">
      <span class="lbl">Expected km/L</span>
      <div class="grid3">
        <div class="input-wrap"><input aria-label="City km/L" class="input has-unit" inputmode="decimal" bind:value={city} placeholder="16" /><span class="unit">city</span></div>
        <div class="input-wrap"><input aria-label="Mixed km/L" class="input has-unit" inputmode="decimal" bind:value={mixed} placeholder="18" /><span class="unit">mix</span></div>
        <div class="input-wrap"><input aria-label="Highway km/L" class="input has-unit" inputmode="decimal" bind:value={hwy} placeholder="20" /><span class="unit">hwy</span></div>
      </div>
      <span class="hint">Used as your baseline until 3 full tanks are logged. Optional.</span>
      {#if errField.startsWith('baseline') || errField === 'tank_capacity_l'}<span class="err">{errMsg}</span>{/if}
    </div>
    {#if app.vehicles.length > (v ? 1 : 0)}
      <label class="check"><input type="checkbox" bind:checked={primary} /> Primary vehicle (shown first)</label>
    {/if}
  </form>
  {#snippet footer()}
    <button class="btn ghost" type="button" onclick={onclose}>Cancel</button>
    <span style="flex:1"></span>
    <button class="btn primary" type="submit" form="vehicle-form" disabled={saving}>{saving ? 'Saving…' : v ? 'Save' : 'Add vehicle'}</button>
  {/snippet}
</Dialog>

<style>
  .form {
    display: flex;
    flex-direction: column;
    gap: 16px;
  }
  .check {
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 44px;
    font-size: 14.5px;
  }
  .check input {
    width: 20px;
    height: 20px;
    accent-color: var(--accent);
  }
</style>
