<script lang="ts">
  import Dialog from './Dialog.svelte';
  import ChipGroup from './ChipGroup.svelte';
  import { api, ApiError } from '../lib/api';
  import { parseNum, todayIST } from '../lib/format';
  import { toasts } from './toast.svelte';
  import { expenseCats, type Expense, type ExpenseCategory } from '../lib/types';

  interface Props {
    expense?: Expense | null;
    vehicleId: string;
    lastOdo?: number | null;
    onclose: () => void;
    onsaved: () => void;
    ondelete?: (e: Expense) => void;
  }
  let { expense = null, vehicleId, lastOdo = null, onclose, onsaved, ondelete }: Props = $props();

  // svelte-ignore state_referenced_locally
  const ex = expense;
  // Sensible "next due" defaults per category (India): service yearly / 10,000 km, insurance yearly,
  // PUC 6 months (12 for new BS-VI is common, but 6 is the safe reminder), tyres by km.
  const nextDefaults: Record<ExpenseCategory, { months?: number; km?: number }> = {
    service: { months: 12, km: 10000 },
    tyres: { km: 40000 },
    insurance: { months: 12 },
    puc: { months: 6 },
    fastag: {},
    repairs: {},
    other: {},
  };

  let category = $state<ExpenseCategory>(ex?.category ?? 'service');
  let cost = $state(ex?.cost?.toString() ?? '');
  let spentOn = $state(ex?.spent_on ?? todayIST());
  // svelte-ignore state_referenced_locally
  let odo = $state(ex?.odometer_km?.toString() ?? (lastOdo ? Math.round(lastOdo).toString() : ''));
  let dueDate = $state(ex?.next_due_date ?? '');
  let dueKm = $state(ex?.next_due_km?.toString() ?? '');
  let notes = $state(ex?.notes ?? '');
  let touchedDue = $state(!!ex);
  let saving = $state(false);
  let errField = $state('');
  let errMsg = $state('');

  function addMonths(day: string, m: number) {
    const [y, mo, d] = day.split('-').map(Number);
    const t = new Date(Date.UTC(y, mo - 1 + m, d));
    return t.toISOString().slice(0, 10);
  }
  // Fill the reminder from the category until the user edits it.
  $effect(() => {
    if (touchedDue) return;
    const n = nextDefaults[category];
    dueDate = n.months && spentOn ? addMonths(spentOn, n.months) : '';
    const o = parseNum(odo);
    dueKm = n.km && o ? String(Math.round(o + n.km)) : '';
  });

  async function save(e: Event) {
    e.preventDefault();
    saving = true;
    errField = errMsg = '';
    const body = {
      vehicle_id: vehicleId,
      category,
      cost: parseNum(cost),
      spent_on: spentOn,
      odometer_km: parseNum(odo),
      next_due_date: dueDate || null,
      next_due_km: parseNum(dueKm),
      notes,
    };
    try {
      if (ex) await api.put(`/expenses/${ex.id}`, body);
      else await api.post('/expenses', body);
      toasts.show(ex ? 'Expense saved' : 'Expense added');
      onsaved();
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

<Dialog title={ex ? 'Edit expense' : 'Add an expense'} {onclose} width={500}>
  <form id="expense-form" class="form" onsubmit={save}>
    <ChipGroup label="Category" value={category} options={expenseCats} onchange={(c) => (category = c)} />
    {#if errField === 'category'}<span class="err">{errMsg}</span>{/if}
    <div class="grid2">
      <div class="field">
        <label class="lbl" for="e-cost">Cost</label>
        <div class="input-wrap"><input id="e-cost" class="input has-unit tnum" inputmode="decimal" enterkeyhint="next" bind:value={cost} placeholder="0" required /><span class="unit">₹</span></div>
        {#if errField === 'cost'}<span class="err">{errMsg}</span>{/if}
      </div>
      <div class="field">
        <label class="lbl" for="e-date">Date</label>
        <input id="e-date" class="input" type="date" bind:value={spentOn} max={todayIST()} required />
        {#if errField === 'spent_on'}<span class="err">{errMsg}</span>{/if}
      </div>
    </div>
    <div class="field">
      <label class="lbl" for="e-odo">Odometer</label>
      <div class="input-wrap"><input id="e-odo" class="input has-unit tnum" inputmode="decimal" bind:value={odo} placeholder="Optional" /><span class="unit">km</span></div>
      {#if errField === 'odometer_km'}<span class="err">{errMsg}</span>{/if}
    </div>
    <div class="field">
      <span class="lbl">Remind me next</span>
      <div class="grid2">
        <input aria-label="Next due date" class="input" type="date" bind:value={dueDate} oninput={() => (touchedDue = true)} />
        <div class="input-wrap"><input aria-label="Next due at km" class="input has-unit tnum" inputmode="decimal" bind:value={dueKm} oninput={() => (touchedDue = true)} placeholder="Optional" /><span class="unit">km</span></div>
      </div>
      <span class="hint">Shows on Home 14 days or 500 km before, whichever comes first. Leave both empty for no reminder.</span>
      {#if errField.startsWith('next_due')}<span class="err">{errMsg}</span>{/if}
    </div>
    <div class="field">
      <label class="lbl" for="e-notes">Notes</label>
      <textarea id="e-notes" class="input" rows="2" bind:value={notes} maxlength="500" placeholder={category === 'other' ? 'What was it? (used as the reminder title)' : 'Workshop, parts…'}></textarea>
    </div>
  </form>
  {#snippet footer()}
    {#if ex && ondelete}<button class="btn ghost danger" type="button" onclick={() => (ondelete(ex), onclose())}>Delete</button>{/if}
    <span style="flex:1"></span>
    <button class="btn ghost" type="button" onclick={onclose}>Cancel</button>
    <button class="btn primary" type="submit" form="expense-form" disabled={saving}>{saving ? 'Saving…' : ex ? 'Save' : 'Add expense'}</button>
  {/snippet}
</Dialog>

<style>
  .form {
    display: flex;
    flex-direction: column;
    gap: 16px;
  }
  textarea.input {
    resize: vertical;
    min-height: 64px;
    font: inherit;
  }
</style>
