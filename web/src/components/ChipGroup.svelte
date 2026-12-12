<!--
  ChipGroup: the pill selector from Ritual's task dialog (When / Priority), plus the
  uppercase field label. 36px pills, surface-2 + border; hover → border-strong; selected →
  accent-soft fill, accent text, accent-line border. Single choice; wraps on narrow screens.

  <ChipGroup label="Priority" value={p} options={[{ value: 0, label: 'None' }, { value: 1, label: 'Medium' }, { value: 2, label: 'High' }]} onchange={(v) => (p = v)} />

  For a native date picker as the last chip, put <label class="opt date"><span>Pick date</span><input type="date" …/></label>
  in the `extra` snippet; the input is stretched invisibly over the pill.
  For an exclusive *mode* switch (Week | Month, Dark | Light) use the segmented control in SKILL.md instead.
-->
<script lang="ts" generics="T">
  import type { Snippet } from 'svelte';

  interface Props {
    label?: string;
    value: T;
    options: { value: T; label: string }[];
    onchange: (v: T) => void;
    extra?: Snippet;
  }
  let { label, value, options, onchange, extra }: Props = $props();
  const id = `cg-${Math.random().toString(36).slice(2, 8)}`;
</script>

<div class="field">
  {#if label}<span class="lbl" {id}>{label}</span>{/if}
  <div class="opts" role="radiogroup" aria-labelledby={label ? id : undefined}>
    {#each options as o (o.label)}
      <button type="button" role="radio" aria-checked={value === o.value} class="opt" class:on={value === o.value} onclick={() => onchange(o.value)}>{o.label}</button>
    {/each}
    {@render extra?.()}
  </div>
</div>

<style>
  .field {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .lbl {
    font-size: 12px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.06em;
    color: var(--text-3);
  }
  .opts {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .opt,
  .opts :global(.opt) {
    position: relative;
    display: inline-flex;
    align-items: center;
    height: 36px;
    padding: 0 14px;
    border-radius: var(--r-full);
    font-size: 13.5px;
    font-weight: 550;
    color: var(--text-2);
    background: var(--surface-2);
    border: 1px solid var(--border);
    transition: background-color var(--t-fast), color var(--t-fast), border-color var(--t-fast);
    cursor: pointer;
  }
  .opt:hover,
  .opts :global(.opt:hover) {
    color: var(--text);
    border-color: var(--border-strong);
  }
  .opt.on,
  .opts :global(.opt.on) {
    background: var(--accent-soft);
    color: var(--accent);
    border-color: var(--accent-line);
  }
  .opts :global(.opt.date input) {
    position: absolute;
    inset: 0;
    opacity: 0;
    cursor: pointer;
  }
  .opts :global(.opt.date:focus-within) {
    box-shadow: var(--focus);
  }
</style>
