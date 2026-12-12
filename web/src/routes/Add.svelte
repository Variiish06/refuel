<!--
  Add / edit a fill-up (/add, /add?id=…). Photo or pasted text pre-fills the form;
  every OCR-filled field must be confirmed (tap ✓ or edit it) before Save.
  Values survive a failed save (and a reload, via sessionStorage) and Save can be retried.
-->
<script lang="ts">
  import Camera from '@lucide/svelte/icons/camera';
  import ImageIcon from '@lucide/svelte/icons/image';
  import ClipboardType from '@lucide/svelte/icons/clipboard-type';
  import Check from '@lucide/svelte/icons/check';
  import CircleCheck from '@lucide/svelte/icons/circle-check';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
  import X from '@lucide/svelte/icons/x';
  import ChevronDown from '@lucide/svelte/icons/chevron-down';
  import Segmented from '../components/Segmented.svelte';
  import BunkPicker from '../components/BunkPicker.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import VehicleDialog from '../components/VehicleDialog.svelte';
  import { toasts } from '../components/toast.svelte';
  import { api, ApiError } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { router } from '../lib/router.svelte';
  import { resizeImage } from '../lib/image';
  import { inr, istParts, km, num, parseNum } from '../lib/format';
  import type { Brand, Fillup, FillupList, FillType, Mode, ParsedReceipt, ReceiptUpload } from '../lib/types';

  const editId = router.param('id');
  const DRAFT = 'refuel-draft';

  // ---- form state (strings, so half-typed numbers survive) ----
  let volume = $state('');
  let price = $state('');
  let total = $state('');
  let odo = $state('');
  let fillType = $state<FillType>('full');
  let missed = $state(false);
  let stationId = $state<string | null>(null);
  let mode = $state<Mode>('mixed');
  let grade = $state('');
  let density = $state('');
  let when = $state(istParts(new Date()));
  let notes = $state('');
  let receiptId = $state<string | null>(null);
  let vehicleId = $state('');

  let more = $state(false);
  let saving = $state(false);
  let loading = $state(!!editId);
  let errField = $state('');
  let errMsg = $state('');
  let showVehicle = $state(false);

  // ---- receipt state ----
  type Key = 'volume' | 'price' | 'total' | 'density' | 'when' | 'grade' | 'station';
  let pending = $state<Partial<Record<Key, 'high' | 'medium' | 'low'>>>({});
  let notesFor = $state<Partial<Record<Key, string>>>({});
  let preview = $state<string | null>(null);
  let reading = $state(false);
  let readError = $state('');
  let parsed = $state<ParsedReceipt | null>(null);
  let pasteOpen = $state(false);
  let pasteText = $state('');
  let suggestBrand = $state<Brand | null>(null);
  let suggestName = $state<string | null>(null);
  let cameraInput: HTMLInputElement | undefined = $state();
  let fileInput: HTMLInputElement | undefined = $state();

  // ---- vehicle context ----
  let fills = $state<Fillup[]>([]);
  const lastOdo = $derived.by(() => {
    const others = fills.filter((f) => f.id !== editId);
    return others.length ? Math.max(...others.map((f) => f.odometer_km)) : null;
  });

  const v = $derived(parseNum(volume));
  const r = $derived(parseNum(price));
  const t = $derived(parseNum(total));
  const o = $derived(parseNum(odo));
  // 2-of-3: show the missing one as a computed placeholder.
  const derivedTotal = $derived(v && r && !t ? Math.round(v * r * 100) / 100 : null);
  const derivedPrice = $derived(v && t && !r ? Math.round((t / v) * 100) / 100 : null);
  const derivedVolume = $derived(r && t && !v ? Math.round((t / r) * 100) / 100 : null);
  const mismatch = $derived(v && r && t ? Math.abs(v * r - t) : null);

  const odoWarn = $derived.by(() => {
    if (o == null || lastOdo == null) return '';
    if (o < lastOdo) return `Lower than your last reading (${km(lastOdo)} km). Check the number; if it's right, km/L restarts from this fill.`;
    if (o === lastOdo) return `Same as your last reading (${km(lastOdo)} km).`;
    if (o - lastOdo > 2000) return `That's ${km(o - lastOdo)} km since the last fill-up. Double-check the odometer.`;
    return '';
  });
  const sinceLast = $derived(o != null && lastOdo != null && o > lastOdo && o - lastOdo <= 2000 ? o - lastOdo : null);

  const pendingCount = $derived(Object.keys(pending).length);
  const canSave = $derived(!saving && pendingCount === 0 && (v ?? derivedVolume) != null && o != null && (t ?? derivedTotal) != null);

  const grades = $derived(
    app.vehicle?.fuel_type === 'diesel'
      ? ['DIESEL', 'XTRAGREEN', 'TURBOJET']
      : app.vehicle?.fuel_type === 'cng'
        ? ['CNG']
        : ['PETROL', 'XP95', 'XP100', 'POWER', 'SPEED', 'V-POWER'],
  );

  // ---- load ----
  async function load() {
    try {
      if (!app.loaded) await app.loadVehicles();
      await app.loadStations();
      if (editId) {
        const f = await api.get<Fillup>(`/fillups/${editId}`);
        vehicleId = f.vehicle_id;
        volume = String(f.volume_l);
        price = String(f.price_per_l);
        total = String(f.total_cost);
        odo = String(f.odometer_km);
        fillType = f.fill_type;
        missed = f.missed_previous;
        stationId = f.station_id;
        mode = f.driving_mode;
        grade = f.fuel_grade;
        density = f.density?.toString() ?? '';
        when = istParts(f.filled_at);
        notes = f.notes;
        receiptId = f.receipt_id;
        if (receiptId) preview = `/api/receipts/${receiptId}/thumb`;
        more = !!(f.density || f.notes || f.missed_previous || f.driving_mode !== 'mixed');
      } else {
        vehicleId = app.vehicle?.id ?? '';
        restoreDraft();
      }
      if (vehicleId) await loadContext();
    } catch (e) {
      toasts.error(e instanceof Error ? e.message : 'Couldn’t load.');
    } finally {
      loading = false;
    }
  }
  async function loadContext() {
    const l = await api.get<FillupList>(`/fillups?vehicle_id=${vehicleId}`);
    fills = l.fillups;
    if (!editId && !stationId && !grade && l.fillups[0]) {
      // Sensible defaults from the last fill-up.
      grade = l.fillups[0].fuel_grade;
      mode = l.fillups[0].driving_mode;
    }
  }
  load();

  // ---- draft (new fill-ups only) ----
  function draft() {
    return { volume, price, total, odo, fillType, missed, stationId, mode, grade, density, when, notes, receiptId, vehicleId, pending, notesFor };
  }
  function restoreDraft() {
    try {
      const d = JSON.parse(sessionStorage.getItem(DRAFT) || 'null');
      if (!d || d.vehicleId !== vehicleId) return;
      ({ volume, price, total, odo, fillType, missed, stationId, mode, grade, density, when, notes, receiptId } = d);
      pending = d.pending ?? {};
      notesFor = d.notesFor ?? {};
      if (receiptId) preview = `/api/receipts/${receiptId}/thumb`;
    } catch {
      /* ignore a broken draft */
    }
  }
  $effect(() => {
    const d = draft();
    if (!editId && !loading) sessionStorage.setItem(DRAFT, JSON.stringify(d));
  });

  function edited(k: Key) {
    if (pending[k]) {
      const { [k]: _, ...rest } = pending;
      pending = rest;
    }
    if (errField) errField = '';
  }
  function confirmAll() {
    pending = {};
  }

  // ---- receipt ----
  async function onPhoto(e: Event) {
    const input = e.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (!file) return;
    readError = '';
    reading = true;
    try {
      const blob = await resizeImage(file);
      if (preview?.startsWith('blob:')) URL.revokeObjectURL(preview);
      preview = URL.createObjectURL(blob);
      const fd = new FormData();
      fd.append('image', blob, 'receipt.jpg');
      const res = await api.upload<ReceiptUpload>('/receipts', fd);
      receiptId = res.id;
      apply(res.parsed);
    } catch (err) {
      readError = err instanceof Error ? err.message : 'Couldn’t read the receipt.';
    } finally {
      reading = false;
    }
  }

  async function onPaste() {
    if (!pasteText.trim()) return;
    reading = true;
    readError = '';
    try {
      const res = await api.post<{ parsed: ParsedReceipt }>('/receipts/parse-text', { text: pasteText });
      apply(res.parsed);
      pasteOpen = false;
    } catch (err) {
      readError = err instanceof Error ? err.message : 'Couldn’t read that text.';
    } finally {
      reading = false;
    }
  }

  function apply(p: ParsedReceipt) {
    parsed = p;
    const pend: typeof pending = {};
    const nf: typeof notesFor = {};
    const set = (k: Key, field: { value: unknown; confidence: 'high' | 'medium' | 'low'; note?: string }, assign: (val: string) => void) => {
      if (field.value == null || field.value === '') return;
      assign(String(field.value));
      pend[k] = field.confidence;
      if (field.note) nf[k] = field.note;
    };
    set('volume', p.volume_l, (x) => (volume = x));
    set('price', p.price_per_l, (x) => (price = x));
    set('total', p.total_cost, (x) => (total = x));
    set('density', p.density, (x) => ((density = x), (more = true)));
    set('when', p.filled_at, (x) => (when = x));
    set('grade', p.fuel_grade, (x) => (grade = x));
    suggestBrand = p.brand.value;
    suggestName = p.station_name.value;
    if (p.brand.value && !stationId) {
      const match = app.stations.find((s) => s.brand === p.brand.value);
      if (match) {
        stationId = match.id;
        pend.station = 'medium';
        nf.station = `Receipt says ${match.brand === 'OTHER' ? 'this bunk' : p.station_name.value || match.name}. Is it ${match.name}?`;
      }
    }
    pending = pend;
    notesFor = nf;
    const found = Object.keys(pend).length;
    if (!found) readError = 'Couldn’t find any numbers. Type them in, or try a sharper photo.';
    else if (p.confidence === 'high') toasts.show(`Read ${found} field${found === 1 ? '' : 's'} · the numbers add up`);
    else toasts.show(`Read ${found} field${found === 1 ? '' : 's'} · check the highlighted ones`);
  }

  function clearReceipt() {
    if (preview?.startsWith('blob:')) URL.revokeObjectURL(preview);
    preview = null;
    receiptId = null;
    parsed = null;
    pending = {};
    notesFor = {};
    readError = '';
  }

  // ---- save ----
  async function save() {
    if (!canSave) return;
    saving = true;
    errField = errMsg = '';
    const body = {
      vehicle_id: vehicleId,
      filled_at: when,
      odometer_km: o,
      volume_l: v ?? derivedVolume,
      price_per_l: r ?? derivedPrice ?? 0,
      total_cost: t ?? derivedTotal ?? 0,
      fill_type: fillType,
      missed_previous: missed,
      fuel_grade: grade,
      station_id: stationId,
      driving_mode: mode,
      density: parseNum(density),
      receipt_id: receiptId,
      notes,
    };
    try {
      const saved = editId ? await api.put<Fillup>(`/fillups/${editId}`, body) : await api.post<Fillup>('/fillups', body);
      sessionStorage.removeItem(DRAFT);
      const msg = saved.kmpl != null ? `Saved · ${num(saved.kmpl, 1)} km/L` : editId ? 'Fill-up updated' : 'Fill-up saved';
      toasts.show(msg);
      if (saved.drop_alert) toasts.show(`Mileage ${num(Math.abs(saved.baseline_delta_pct ?? 0), 0)}% below your usual. Worth keeping an eye on.`, { duration: 6000 });
      router.go(editId ? `/history?open=${saved.id}` : '/');
    } catch (err) {
      if (err instanceof ApiError && err.field) {
        errField = err.field;
        errMsg = err.message;
        if (['density', 'notes', 'driving_mode', 'filled_at'].includes(err.field)) more = true;
      } else {
        const m = err instanceof Error ? err.message : 'Couldn’t save.';
        toasts.show(m, { tone: 'error', action: { label: 'Retry', run: save }, duration: 10000 });
      }
    } finally {
      saving = false;
    }
  }

  const fieldErr = (f: string) => (errField === f ? errMsg : '');
</script>

{#snippet flag(k: Key, compact = false)}
  {#if pending[k]}
    <button type="button" class="confirm" class:weak={pending[k] !== 'high'} class:compact onclick={() => edited(k)} aria-label="Looks right">
      <Check size={14} strokeWidth={2.6} />{compact ? '' : pending[k] === 'high' ? 'OK' : 'Check'}
    </button>
  {/if}
{/snippet}

<div class="page">
  <header class="page-head">
    <div>
      <div class="eyebrow">{app.vehicles.find((x) => x.id === vehicleId)?.name ?? 'Refuel'}</div>
      <h1>{editId ? 'Edit fill-up' : 'New fill-up'}</h1>
    </div>
    {#if editId}
      <button class="btn ghost" onclick={() => history.back()}>Cancel</button>
    {:else if app.vehicles.length > 1}
      <select class="input vsel" aria-label="Vehicle" value={vehicleId} onchange={(e) => ((vehicleId = e.currentTarget.value), app.selectVehicle(vehicleId), loadContext())}>
        {#each app.vehicles as x (x.id)}<option value={x.id}>{x.name}</option>{/each}
      </select>
    {/if}
  </header>

  {#if loading}
    <div class="skel" style="height:120px"></div>
    <div class="skel" style="height:240px"></div>
  {:else if !vehicleId}
    <EmptyState art="ring" title="Add your vehicle first" body="Refuel tracks mileage per vehicle. It takes ten seconds.">
      <button class="btn primary" onclick={() => (showVehicle = true)}>Add vehicle</button>
    </EmptyState>
  {:else}
    <!-- Receipt -->
    <section class="card receipt" aria-label="Receipt">
      {#if preview}
        <div class="shot">
          <img src={preview} alt="Receipt" />
          {#if reading}<div class="scan" aria-hidden="true"></div>{/if}
          <button type="button" class="icon-btn shot-x" aria-label="Remove photo" onclick={clearReceipt}><X size={18} /></button>
        </div>
      {/if}
      <div class="r-body">
        {#if reading}
          <p class="r-status"><span class="dot"></span>Reading the receipt…</p>
        {:else if parsed && pendingCount}
          <p class="r-status">
            {#if parsed.confidence === 'high'}<CircleCheck size={16} class="ok" /> Litres × rate = total. Confirm {pendingCount} field{pendingCount === 1 ? '' : 's'} below.
            {:else}<TriangleAlert size={16} class="warn" /> Check the highlighted fields.{/if}
            <button type="button" class="linkish" onclick={confirmAll}>All correct</button>
          </p>
        {:else if !preview}
          <p class="r-status muted">Snap the bill and Refuel fills in the numbers.</p>
        {/if}
        {#if readError}<p class="r-err">{readError}</p>{/if}
        <div class="r-actions">
          <button type="button" class="btn act" onclick={() => cameraInput?.click()} disabled={reading}><Camera size={20} /><span>Take photo</span></button>
          <button type="button" class="btn act" onclick={() => fileInput?.click()} disabled={reading}><ImageIcon size={20} /><span>Choose photo</span></button>
          <button type="button" class="btn act" class:on={pasteOpen} onclick={() => (pasteOpen = !pasteOpen)} aria-expanded={pasteOpen} disabled={reading}><ClipboardType size={20} /><span>Paste text</span></button>
        </div>
        <input bind:this={cameraInput} type="file" accept="image/*" capture="environment" hidden onchange={onPhoto} />
        <input bind:this={fileInput} type="file" accept="image/*" hidden onchange={onPhoto} />
        {#if pasteOpen}
          <div class="paste">
            <textarea class="input" bind:value={pasteText} placeholder="On iPhone: open the photo, long-press the text (Live Text), Copy, then paste here." rows="5"></textarea>
            <button type="button" class="btn primary" onclick={onPaste} disabled={!pasteText.trim() || reading}>Read text</button>
          </div>
        {/if}
      </div>
    </section>

    <!-- Money -->
    <section class="card block">
      <div class="grid3 money">
        <div class="field" class:pend={pending.volume} class:weak={pending.volume && pending.volume !== 'high'}>
          <div class="lrow"><label class="lbl" for="f-vol">Litres</label>{@render flag('volume', true)}</div>
          <input id="f-vol" class="input big" inputmode="decimal" enterkeyhint="next" bind:value={volume} oninput={() => edited('volume')} placeholder={derivedVolume?.toString() ?? '0.00'} />
        </div>
        <div class="field" class:pend={pending.price} class:weak={pending.price && pending.price !== 'high'}>
          <div class="lrow"><label class="lbl" for="f-rate">₹ / L</label>{@render flag('price', true)}</div>
          <input id="f-rate" class="input big" inputmode="decimal" enterkeyhint="next" bind:value={price} oninput={() => edited('price')} placeholder={derivedPrice?.toString() ?? '0.00'} />
        </div>
        <div class="field" class:pend={pending.total} class:weak={pending.total && pending.total !== 'high'}>
          <div class="lrow"><label class="lbl" for="f-total">Total ₹</label>{@render flag('total', true)}</div>
          <input id="f-total" class="input big" inputmode="decimal" enterkeyhint="next" bind:value={total} oninput={() => edited('total')} placeholder={derivedTotal?.toString() ?? '0'} />
        </div>
      </div>
      {#each ['volume', 'price', 'total'] as const as k (k)}
        {#if notesFor[k] && pending[k]}<p class="note"><TriangleAlert size={14} /> {notesFor[k]}</p>{/if}
      {/each}
      {#if mismatch != null}
        {#if mismatch <= 1.5}
          <p class="sum ok"><CircleCheck size={15} /> {num(v, 2)} L × {inr(r, true)} = {inr(v! * r!, true)}</p>
        {:else}
          <p class="sum bad"><TriangleAlert size={15} /> {num(v, 2)} × {num(r, 2)} = {inr(v! * r!, true)}, not {inr(t, true)}. One of these is off.</p>
        {/if}
      {:else if derivedTotal || derivedPrice || derivedVolume}
        <p class="sum faint">The missing one is worked out for you.</p>
      {/if}
      {#each ['volume_l', 'price_per_l', 'total_cost'] as f (f)}{#if fieldErr(f)}<p class="err">{fieldErr(f)}</p>{/if}{/each}
    </section>

    <!-- Odometer + type -->
    <section class="card block">
      <div class="field">
        <div class="lrow">
          <label class="lbl" for="f-odo">Odometer</label>
          {#if lastOdo != null}<span class="faint small tnum">Last {km(lastOdo)} km</span>{/if}
        </div>
        <div class="input-wrap">
          <input id="f-odo" class="input big has-unit" inputmode="decimal" enterkeyhint="done" bind:value={odo} oninput={() => (errField = '')} placeholder={lastOdo != null ? km(lastOdo + 1) : 'e.g. 48,925'} />
          <span class="unit">km</span>
        </div>
        {#if odoWarn}<span class="hint warn">{odoWarn}</span>{:else if sinceLast}<span class="hint tnum">+{km(sinceLast)} km since last fill-up</span>{/if}
        {#if fieldErr('odometer_km')}<span class="err">{fieldErr('odometer_km')}</span>{/if}
      </div>
      <div class="field">
        <span class="lbl">Tank</span>
        <Segmented full value={fillType} onchange={(x) => (fillType = x)} options={[{ value: 'full' as const, label: 'Filled to full' }, { value: 'partial' as const, label: 'Partial' }]} />
        <span class="hint">{fillType === 'full' ? 'km/L is worked out between full tanks.' : 'Partial fills are added to the next full tank.'}</span>
      </div>
    </section>

    <!-- Bunk -->
    <section class="card block" class:pendcard={pending.station}>
      <div class="lrow"><span class="lbl">Bunk</span>{@render flag('station')}</div>
      <BunkPicker value={stationId} onchange={(id) => ((stationId = id), edited('station'))} {suggestBrand} {suggestName} pending={!!pending.station} />
      {#if notesFor.station && pending.station}<p class="note">{notesFor.station}</p>{/if}
    </section>

    <!-- Grade + date -->
    <section class="card block">
      <div class="field" class:pend={pending.grade}>
        <div class="lrow"><span class="lbl">Fuel</span>{@render flag('grade')}</div>
        <div class="chips" role="radiogroup" aria-label="Fuel grade">
          {#each grades.includes(grade) || !grade ? grades : [grade, ...grades] as g (g)}
            <button type="button" role="radio" aria-checked={grade === g} class="pill" class:on={grade === g} onclick={() => ((grade = grade === g ? '' : g), edited('grade'))}>{g === 'PETROL' ? 'Petrol' : g === 'DIESEL' ? 'Diesel' : g}</button>
          {/each}
        </div>
      </div>
      <div class="field" class:pend={pending.when} class:weak={pending.when && pending.when !== 'high'}>
        <div class="lrow"><label class="lbl" for="f-when">When</label>{@render flag('when')}</div>
        <input id="f-when" class="input" type="datetime-local" bind:value={when} oninput={() => edited('when')} />
        {#if fieldErr('filled_at')}<span class="err">{fieldErr('filled_at')}</span>{/if}
      </div>
    </section>

    <!-- More -->
    <section class="card block">
      <button type="button" class="more-btn" onclick={() => (more = !more)} aria-expanded={more}>
        <span>More details</span>
        <span class="faint small">{[mode !== 'mixed' ? mode : '', density ? 'density' : '', missed ? 'missed fill' : '', notes ? 'note' : ''].filter(Boolean).join(' · ')}</span>
        <ChevronDown size={18} class={more ? 'rot' : ''} />
      </button>
      {#if more}
        <div class="field">
          <span class="lbl">Driving since last fill</span>
          <Segmented full value={mode} onchange={(x) => (mode = x)} options={[{ value: 'city' as const, label: 'City' }, { value: 'mixed' as const, label: 'Mixed' }, { value: 'highway' as const, label: 'Highway' }]} />
        </div>
        <div class="field" class:pend={pending.density} class:weak={pending.density && pending.density !== 'high'}>
          <div class="lrow"><label class="lbl" for="f-den">Density</label>{@render flag('density')}</div>
          <div class="input-wrap"><input id="f-den" class="input has-unit" inputmode="decimal" bind:value={density} oninput={() => edited('density')} placeholder="From the pump, e.g. 746.8" /><span class="unit">kg/m³</span></div>
          {#if fieldErr('density')}<span class="err">{fieldErr('density')}</span>{/if}
        </div>
        <label class="check">
          <input type="checkbox" bind:checked={missed} />
          <span><strong>I missed logging a fill-up before this</strong><br /><span class="faint small">km/L restarts from here instead of showing a wrong number.</span></span>
        </label>
        <div class="field">
          <label class="lbl" for="f-notes">Notes</label>
          <textarea id="f-notes" class="input" bind:value={notes} maxlength="500" placeholder="Optional"></textarea>
        </div>
      {/if}
    </section>

    <div class="savebar">
      <button class="btn primary save" onclick={save} disabled={!canSave}>
        {#if saving}Saving…{:else if pendingCount}Confirm {pendingCount} field{pendingCount === 1 ? '' : 's'}{:else}{editId ? 'Save changes' : 'Save fill-up'}{/if}
      </button>
    </div>
  {/if}
</div>

{#if showVehicle}
  <VehicleDialog onclose={() => (showVehicle = false)} onsaved={(x) => ((vehicleId = x.id), loadContext())} />
{/if}

<style>
  .vsel {
    width: auto;
    min-height: 40px;
    max-width: 46%;
  }
  .card {
    padding: 16px;
  }
  .block {
    display: flex;
    flex-direction: column;
    gap: 16px;
  }
  .receipt {
    padding: 0;
    overflow: hidden;
  }
  .shot {
    position: relative;
    max-height: 260px;
    overflow: hidden;
    background: var(--surface-2);
    display: grid;
    place-items: center;
  }
  .shot img {
    width: 100%;
    max-height: 260px;
    object-fit: contain;
  }
  .shot-x {
    position: absolute;
    top: 8px;
    right: 8px;
    background: color-mix(in srgb, var(--bg) 70%, transparent);
    backdrop-filter: blur(8px);
  }
  .scan {
    position: absolute;
    inset: 0;
    background: linear-gradient(180deg, transparent 0%, color-mix(in srgb, var(--accent) 30%, transparent) 50%, transparent 100%);
    background-size: 100% 40%;
    background-repeat: no-repeat;
    animation: scan 1.4s var(--ease-in-out) infinite;
  }
  @keyframes scan {
    from {
      background-position: 0 -40%;
    }
    to {
      background-position: 0 140%;
    }
  }
  .r-body {
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding: 16px;
  }
  .r-status {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 6px;
    font-size: 14px;
  }
  .r-status :global(.ok) {
    color: var(--accent);
  }
  .r-status :global(.warn) {
    color: var(--accent-2);
  }
  .r-err {
    font-size: 13.5px;
    color: var(--danger);
  }
  .dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--accent);
    animation: pulse 1s ease-in-out infinite alternate;
  }
  @keyframes pulse {
    to {
      opacity: 0.3;
    }
  }
  .linkish {
    margin-left: auto;
    color: var(--accent);
    font-weight: 600;
    font-size: 13.5px;
    min-height: 32px;
    padding: 0 4px;
  }
  .r-actions {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 8px;
  }
  .act {
    flex-direction: column;
    gap: 5px;
    min-height: 68px;
    padding: 8px 4px;
    font-size: 12.5px;
    line-height: 1.2;
    text-align: center;
  }
  .act :global(svg) {
    color: var(--accent);
  }
  .act.on {
    background: var(--accent-soft);
    border-color: var(--accent-line);
  }
  .paste {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .money {
    gap: 8px;
  }
  .money .input.big {
    padding: 10px 10px;
    font-size: 19px;
    min-width: 0;
  }
  .lrow {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 6px;
    min-height: 22px;
  }
  .small {
    font-size: 12.5px;
  }
  .pend .input {
    border-color: var(--accent-line);
    background: var(--accent-softer);
  }
  .weak .input {
    border-style: dashed;
    border-color: var(--accent-2);
    background: color-mix(in srgb, var(--accent-2) 10%, transparent);
  }
  .pendcard {
    box-shadow: var(--shadow), inset 0 0 0 1px var(--accent-line);
  }
  .confirm {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    min-height: 26px;
    padding: 0 8px 0 6px;
    border-radius: var(--r-full);
    font-size: 11.5px;
    font-weight: 650;
    color: var(--on-accent);
    background: var(--accent);
    position: relative;
  }
  .confirm::after {
    /* 44px touch target around a small pill */
    content: '';
    position: absolute;
    inset: -9px -4px;
  }
  .confirm.compact {
    width: 24px;
    min-height: 24px;
    padding: 0;
    justify-content: center;
  }
  .confirm.weak {
    background: var(--accent-2);
  }
  .note {
    display: flex;
    gap: 6px;
    align-items: flex-start;
    font-size: 13px;
    color: var(--text-2);
  }
  .note :global(svg) {
    flex: none;
    margin-top: 2px;
    color: var(--accent-2);
  }
  .sum {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 13px;
    font-variant-numeric: tabular-nums;
  }
  .sum.ok {
    color: var(--text-2);
  }
  .sum.ok :global(svg) {
    color: var(--accent);
  }
  .sum.bad {
    color: var(--text);
  }
  .sum.bad :global(svg) {
    color: var(--accent-2);
    flex: none;
  }
  .err {
    font-size: 13px;
    color: var(--danger);
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .pill {
    min-height: 38px;
    padding: 0 14px;
    border-radius: var(--r-full);
    background: var(--surface-2);
    border: 1px solid var(--border);
    font-size: 13.5px;
    font-weight: 550;
    color: var(--text-2);
  }
  .pill.on {
    background: var(--accent-soft);
    border-color: var(--accent-line);
    color: var(--text);
  }
  .more-btn {
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 32px;
    width: 100%;
    font-weight: 600;
    font-size: 15px;
    text-align: left;
  }
  .more-btn > span:nth-child(2) {
    flex: 1;
    text-align: right;
    text-transform: capitalize;
  }
  .more-btn :global(svg) {
    color: var(--text-3);
    transition: transform var(--t-med) var(--ease-out);
  }
  .more-btn :global(.rot) {
    transform: rotate(180deg);
  }
  .check {
    display: flex;
    gap: 12px;
    align-items: flex-start;
    font-size: 14.5px;
    line-height: 1.4;
    min-height: 44px;
  }
  .check input {
    width: 20px;
    height: 20px;
    margin-top: 1px;
    accent-color: var(--accent);
    flex: none;
  }
  .check strong {
    font-weight: 550;
  }
  :global(:root.kb-open) .savebar {
    bottom: 10px;
  }
  .savebar {
    position: sticky;
    bottom: calc(var(--tabbar-h) + var(--safe-bottom) + 10px);
    z-index: 5;
    padding-top: 6px;
  }
  @media (min-width: 900px) {
    .savebar {
      bottom: 20px;
    }
  }
  .save {
    width: 100%;
    min-height: 52px;
    font-size: 16px;
    border-radius: var(--r-lg);
    box-shadow: var(--shadow-lg);
  }
  .save:disabled {
    opacity: 1;
    background: var(--surface-3);
    color: var(--text-2);
    border-color: var(--border-strong);
  }
</style>
