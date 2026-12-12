<!--
  Bunk picker: the 5 most recently used bunks as pills, "All bunks" opens a searchable
  list with quick add (name + brand). Value is a station id or null.
-->
<script lang="ts">
  import Dialog from './Dialog.svelte';
  import Plus from '@lucide/svelte/icons/plus';
  import Search from '@lucide/svelte/icons/search';
  import Check from '@lucide/svelte/icons/check';
  import { api, ApiError } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { BRANDS, brandShort, type Brand, type Station } from '../lib/types';
  import { toasts } from './toast.svelte';

  interface Props {
    value: string | null;
    onchange: (id: string | null) => void;
    suggestBrand?: Brand | null;
    suggestName?: string | null;
    pending?: boolean;
  }
  let { value, onchange, suggestBrand = null, suggestName = null, pending = false }: Props = $props();

  let open = $state(false);
  let q = $state('');
  let adding = $state(false);
  let newName = $state('');
  let newBrand = $state<Brand>('OTHER');
  let newArea = $state('');
  let saving = $state(false);
  let err = $state('');

  const recent = $derived.by(() => {
    const top = app.stations.slice(0, 5);
    const sel = app.stations.find((s) => s.id === value);
    return sel && !top.includes(sel) ? [sel, ...top.slice(0, 4)] : top;
  });
  const filtered = $derived(
    app.stations.filter((s) => (s.name + ' ' + s.area + ' ' + brandShort(s.brand)).toLowerCase().includes(q.trim().toLowerCase())),
  );

  function startAdd() {
    adding = true;
    newName = q.trim() || suggestName || '';
    newBrand = suggestBrand ?? 'OTHER';
    newArea = '';
    err = '';
  }

  async function addStation(e: Event) {
    e.preventDefault();
    saving = true;
    err = '';
    try {
      const st = await api.post<Station>('/stations', { name: newName, brand: newBrand, area: newArea });
      await app.loadStations();
      onchange(st.id);
      toasts.show('Bunk added');
      open = false;
      adding = false;
    } catch (e2) {
      err = e2 instanceof ApiError ? e2.message : 'Couldn’t add the bunk.';
    } finally {
      saving = false;
    }
  }
</script>

<div class="opts" role="radiogroup" aria-label="Bunk">
  {#each recent as s (s.id)}
    <button type="button" role="radio" aria-checked={value === s.id} class="opt" class:on={value === s.id} class:pending={pending && value === s.id} onclick={() => onchange(value === s.id ? null : s.id)}>
      {#if brandShort(s.brand)}<span class="brand">{brandShort(s.brand)}</span>{/if}{s.name}
    </button>
  {/each}
  <button type="button" class="opt more" onclick={() => ((open = true), (q = ''), (adding = app.stations.length === 0), adding && startAdd())}>
    {#if app.stations.length}<Search size={15} /> All bunks{:else}<Plus size={15} /> Add a bunk{/if}
  </button>
</div>

{#if open}
  <Dialog title={adding ? 'New bunk' : 'Bunks'} onclose={() => ((open = false), (adding = false))} width={460}>
    {#if adding}
      <form id="bunk-form" class="addform" onsubmit={addStation}>
        <div class="field">
          <label class="lbl" for="b-name">Name</label>
          <input id="b-name" class="input" bind:value={newName} placeholder="e.g. IOCL Hebbal" maxlength="80" required />
        </div>
        <div class="field">
          <span class="lbl">Brand</span>
          <div class="opts" role="radiogroup" aria-label="Brand">
            {#each BRANDS as b (b.value)}
              <button type="button" role="radio" aria-checked={newBrand === b.value} class="opt" class:on={newBrand === b.value} onclick={() => (newBrand = b.value)}>{b.label}</button>
            {/each}
          </div>
        </div>
        <div class="field">
          <label class="lbl" for="b-area">Area</label>
          <input id="b-area" class="input" bind:value={newArea} placeholder="Optional" maxlength="80" />
        </div>
        {#if err}<span class="err">{err}</span>{/if}
      </form>
    {:else}
      <div class="search">
        <Search size={16} />
        <input class="input" bind:value={q} placeholder="Search bunks" aria-label="Search bunks" />
      </div>
      <ul class="list">
        {#each filtered as s (s.id)}
          <li>
            <button type="button" class="row" onclick={() => (onchange(s.id), (open = false))}>
              <span class="r-main">
                <span class="r-name">{s.name}</span>
                <span class="r-meta">{[brandShort(s.brand), s.area, s.uses ? `${s.uses} fill-up${s.uses === 1 ? '' : 's'}` : 'not used yet'].filter(Boolean).join(' · ')}</span>
              </span>
              {#if value === s.id}<Check size={18} />{/if}
            </button>
          </li>
        {:else}
          <li class="none">No bunk matches “{q}”.</li>
        {/each}
      </ul>
    {/if}
    {#snippet footer()}
      {#if adding}
        <button class="btn ghost" type="button" onclick={() => (app.stations.length ? (adding = false) : (open = false))}>{app.stations.length ? 'Back' : 'Cancel'}</button>
        <span style="flex:1"></span>
        <button class="btn primary" type="submit" form="bunk-form" disabled={saving || !newName.trim()}>{saving ? 'Adding…' : 'Add bunk'}</button>
      {:else}
        {#if value}<button class="btn ghost" type="button" onclick={() => (onchange(null), (open = false))}>No bunk</button>{/if}
        <span style="flex:1"></span>
        <button class="btn" type="button" onclick={startAdd}><Plus size={16} /> New bunk</button>
      {/if}
    {/snippet}
  </Dialog>
{/if}

<style>
  .opts {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .opt {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-height: 38px;
    max-width: 100%;
    padding: 0 14px;
    border-radius: var(--r-full);
    background: var(--surface-2);
    border: 1px solid var(--border);
    font-size: 13.5px;
    font-weight: 550;
    color: var(--text-2);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    transition: background-color var(--t-fast), border-color var(--t-fast), color var(--t-fast);
  }
  .opt:hover {
    border-color: var(--border-strong);
    color: var(--text);
  }
  .opt.on {
    background: var(--accent-soft);
    border-color: var(--accent-line);
    color: var(--text);
  }
  .opt.pending {
    border-style: dashed;
  }
  .opt .brand {
    font-size: 11px;
    font-weight: 650;
    letter-spacing: 0.02em;
    color: var(--text-3);
  }
  .opt.on .brand {
    color: var(--accent);
  }
  .opt.more {
    color: var(--text-3);
  }
  .search {
    position: relative;
    display: flex;
    align-items: center;
    margin-bottom: 10px;
  }
  .search :global(svg) {
    position: absolute;
    left: 14px;
    color: var(--text-3);
  }
  .search .input {
    width: 100%;
    padding-left: 40px;
  }
  .list {
    list-style: none;
    display: flex;
    flex-direction: column;
    gap: 2px;
    max-height: 50dvh;
    overflow: auto;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 12px;
    width: 100%;
    min-height: 56px;
    padding: 8px 12px;
    border-radius: var(--r-md);
    text-align: left;
  }
  .row:hover {
    background: var(--surface-2);
  }
  .row :global(svg) {
    color: var(--accent);
    flex: none;
  }
  .r-main {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-width: 0;
  }
  .r-name {
    font-weight: 550;
  }
  .r-meta {
    font-size: 12.5px;
    color: var(--text-3);
  }
  .none {
    padding: 20px 12px;
    color: var(--text-3);
    text-align: center;
  }
  .addform {
    display: flex;
    flex-direction: column;
    gap: 16px;
  }
  .err {
    color: var(--danger);
    font-size: 13px;
  }
</style>
