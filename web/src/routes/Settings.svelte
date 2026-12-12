<script lang="ts">
  import Upload from '@lucide/svelte/icons/upload';
  import Download from '@lucide/svelte/icons/download';
  import FileJson from '@lucide/svelte/icons/file-json';
  import RotateCcw from '@lucide/svelte/icons/rotate-ccw';
  import Trash2 from '@lucide/svelte/icons/trash-2';
  import Segmented from '../components/Segmented.svelte';
  import Dialog from '../components/Dialog.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import { toasts } from '../components/toast.svelte';
  import { app, applyTheme, type Theme } from '../lib/app.svelte';
  import { api, ApiError } from '../lib/api';
  import { inr, dayShort, num } from '../lib/format';
  import type { TrashItem } from '../lib/types';

  function setTheme(t: Theme) {
    app.theme = t;
    applyTheme(t);
    api.put('/settings', { theme: t }).catch(() => {});
  }

  // ---- Fuelio import ----
  interface Preview {
    vehicle_name: string;
    vehicle_id: string;
    created_vehicle: boolean;
    rows: number;
    imported: number;
    duplicates: number;
    skipped: number;
    price_guessed: number;
    first_date?: string;
    last_date?: string;
  }
  let fileInput = $state<HTMLInputElement>();
  let csv = '';
  let fileName = $state('');
  let preview = $state<Preview | null>(null);
  let importing = $state(false);
  let into = $state('');

  async function runPreview() {
    try {
      preview = await api.post<Preview>('/import/fuelio', { csv, vehicle_id: into, dry_run: true });
    } catch (err) {
      preview = null;
      toasts.error(err instanceof ApiError ? err.message : 'Couldn’t read that file.');
    }
  }

  async function pick(e: Event) {
    const f = (e.target as HTMLInputElement).files?.[0];
    (e.target as HTMLInputElement).value = '';
    if (!f) return;
    if (f.size > 3_500_000) return toasts.error('That file is too big for a Fuelio CSV.');
    csv = await f.text();
    fileName = f.name;
    // First pass finds the CSV's vehicle name; pick a vehicle with that name, else the current one.
    into = app.vehicle?.id ?? '';
    await runPreview();
    if (!preview) return;
    const n = preview.vehicle_name.trim().toLowerCase();
    const match = n ? app.vehicles.find((v) => v.name.trim().toLowerCase() === n || `${v.make} ${v.model}`.trim().toLowerCase() === n) : undefined;
    if (match && match.id !== into) {
      into = match.id;
      await runPreview();
    } else if (!match && n && app.vehicles.length > 0) {
      into = 'new';
      await runPreview();
    }
  }

  async function doImport() {
    importing = true;
    try {
      const r = await api.post<Preview>('/import/fuelio', { csv, vehicle_id: into });
      await app.loadVehicles();
      if (r.created_vehicle) app.selectVehicle(r.vehicle_id);
      toasts.show(`Imported ${r.imported} fill-up${r.imported === 1 ? '' : 's'}`);
      preview = null;
    } catch (err) {
      toasts.error(err instanceof Error ? err.message : 'Import failed.');
    } finally {
      importing = false;
    }
  }

  // ---- Trash ----
  let trash = $state<TrashItem[] | null>(null);
  async function loadTrash() {
    try {
      trash = (await api.get<{ items: TrashItem[] }>('/trash')).items;
    } catch {
      trash = [];
    }
  }
  loadTrash();

  const typeLabel = { vehicles: 'Vehicle', fillups: 'Fill-up', expenses: 'Expense', stations: 'Bunk' };
  const prettyDetail = (d: string) => d.trim().replace(/\d{4}-\d{2}-\d{2}/g, (m) => dayShort(m)).replace(/ km/, '\u00a0km');
  const prettyTitle = (t: string) => t.replace(/^Fastag\b/, 'FASTag').replace(/^Puc\b/, 'PUC');
  function daysLeft(deletedAt: string) {
    const d = 30 - Math.floor((Date.now() - Date.parse(deletedAt)) / 86_400_000);
    return Math.max(0, d);
  }
  async function restore(t: TrashItem) {
    try {
      await api.post(`/trash/${t.type}/${t.id}/restore`);
      toasts.show(`${typeLabel[t.type]} restored`);
      if (t.type === 'vehicles') await app.loadVehicles();
      if (t.type === 'stations') await app.loadStations();
      loadTrash();
    } catch (err) {
      toasts.error(err instanceof Error ? err.message : 'Couldn’t restore.');
    }
  }
</script>

<div class="page">
  <header class="page-head"><div><div class="eyebrow">Refuel</div><h1>Settings</h1></div></header>

  <section class="card sec">
    <div class="section-title"><h2>Appearance</h2></div>
    <Segmented full label="Theme" value={app.theme} onchange={setTheme} options={[{ value: 'dark', label: 'Dark' }, { value: 'light', label: 'Light' }, { value: 'system', label: 'System' }]} />
    <p class="hint">On the Home Screen app, the status bar colour follows on next launch.</p>
  </section>

  <section class="card sec">
    <div class="section-title"><h2>Your data</h2></div>
    <div class="rows">
      <button class="row" onclick={() => fileInput?.click()}>
        <span class="r-ico"><Upload size={18} /></span>
        <span class="r-text"><span class="r-title">Import from Fuelio</span><span class="r-sub">CSV backup. You’ll see a preview first; duplicates are skipped.</span></span>
      </button>
      <a class="row" href={`/api/export/fuelio${app.vehicle ? `?vehicle_id=${app.vehicle.id}` : ''}`} download>
        <span class="r-ico"><Download size={18} /></span>
        <span class="r-text"><span class="r-title">Export Fuelio CSV</span><span class="r-sub">{app.vehicle ? app.vehicle.name : 'Current vehicle'}, opens in Fuelio or a spreadsheet</span></span>
      </a>
      <a class="row" href="/api/export/json" download>
        <span class="r-ico"><FileJson size={18} /></span>
        <span class="r-text"><span class="r-title">Export everything (JSON)</span><span class="r-sub">Vehicles, fill-ups with km/L, bunks, expenses, settings</span></span>
      </a>
    </div>
    <input bind:this={fileInput} type="file" accept=".csv,text/csv,text/plain" hidden onchange={pick} />
  </section>

  <section class="card sec">
    <div class="section-title"><h2>Trash</h2><span class="faint small">Kept 30 days</span></div>
    {#if trash === null}
      <div class="skel" style="height:56px"></div>
    {:else if trash.length === 0}
      <EmptyState compact title="Nothing in the trash" body="Deleted fill-ups, expenses, bunks and vehicles wait here for 30 days." />
    {:else}
      <ul class="rows">
        {#each trash as t (t.type + t.id)}
          <li class="row static">
            <span class="r-ico muted"><Trash2 size={17} /></span>
            <span class="r-text">
              <span class="r-title">{prettyTitle(t.title)}</span>
              <span class="r-sub tnum">{typeLabel[t.type]}{t.detail?.trim() ? ` · ${prettyDetail(t.detail)}` : ''}{t.amount ? ` · ${inr(t.amount)}` : ''} · {daysLeft(t.deleted_at)} d left</span>
            </span>
            <button class="btn sm" onclick={() => restore(t)}><RotateCcw size={14} /> Restore</button>
          </li>
        {/each}
      </ul>
    {/if}
  </section>

  <p class="faint small about">Refuel · signed in through Portal · data in the refuel-data volume, backed up nightly.</p>
  <p class="faint small about">Inspired by <a href="https://github.com/OnlyNandan/TrueTank" target="_blank" rel="noopener">TrueTank</a> by Nandan Reddy S. Mileage, receipt and Fuelio logic ported from it.</p>
</div>

{#if preview}
  <Dialog title="Import from Fuelio" onclose={() => (preview = null)} width={460}>
    <div class="pv">
      <p class="pv-file">{fileName}</p>
      <dl class="pv-grid tnum">
        <dt>Fill-ups found</dt><dd>{num(preview.rows, 0)}</dd>
        <dt>New</dt><dd><b>{num(preview.imported, 0)}</b></dd>
        {#if preview.duplicates}<dt>Already in Refuel</dt><dd>{num(preview.duplicates, 0)}</dd>{/if}
        {#if preview.skipped}<dt>Unreadable rows</dt><dd>{num(preview.skipped, 0)}</dd>{/if}
        {#if preview.first_date}<dt>Dates</dt><dd>{dayShort(preview.first_date)} – {dayShort(preview.last_date ?? preview.first_date)}</dd>{/if}
      </dl>
      {#if app.vehicles.length > 0}
        <div class="field">
          <label class="lbl" for="imp-into">Add to</label>
          <select id="imp-into" class="input" bind:value={into} onchange={runPreview}>
            {#each app.vehicles as v (v.id)}<option value={v.id}>{v.name}</option>{/each}
            <option value="new">New vehicle “{preview.vehicle_name || 'My vehicle'}”</option>
          </select>
        </div>
      {:else}
        <p class="hint">Creates the vehicle “{preview.vehicle_name || 'My vehicle'}”.</p>
      {/if}
      {#if preview.price_guessed}<p class="hint warn">{preview.price_guessed} row{preview.price_guessed === 1 ? ' has' : 's have'} no price; ₹102/L is assumed. You can edit them in History.</p>{/if}
    </div>
    {#snippet footer()}
      <span style="flex:1"></span>
      <button class="btn ghost" onclick={() => (preview = null)}>Cancel</button>
      <button class="btn primary" onclick={doImport} disabled={importing || preview!.imported === 0}>{importing ? 'Importing…' : preview!.imported === 0 ? 'Nothing new' : `Import ${preview!.imported}`}</button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .sec {
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding: 16px;
  }
  .section-title {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
  }
  .rows {
    list-style: none;
    display: flex;
    flex-direction: column;
    margin: 0 -8px;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: 60px;
    padding: 8px;
    border-radius: var(--r-md);
    text-align: left;
    color: inherit;
    text-decoration: none;
  }
  .rows > * + * {
    border-top: 1px solid var(--border);
  }
  @media (hover: hover) {
    .row:not(.static):hover {
      background: var(--surface-2);
    }
  }
  .r-ico {
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border-radius: 10px;
    background: var(--accent-soft);
    color: var(--accent);
    flex: none;
  }
  .r-ico.muted {
    background: var(--surface-2);
    color: var(--text-3);
  }
  .r-text {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-width: 0;
  }
  .r-title {
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .r-sub {
    font-size: 13px;
    color: var(--text-3);
  }
  .small {
    font-size: 13px;
  }
  .about a {
    color: var(--text-2);
    text-decoration: underline;
    text-underline-offset: 2px;
  }
  .about {
    text-align: center;
    padding: 8px 0 4px;
  }
  .pv {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .pv-file {
    font-size: 13px;
    color: var(--text-3);
    word-break: break-all;
  }
  .pv-grid {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 8px 16px;
    font-size: 14.5px;
  }
  .pv-grid dt {
    color: var(--text-3);
  }
  .pv-grid dd {
    text-align: right;
  }
  .warn {
    color: var(--accent);
  }
</style>
