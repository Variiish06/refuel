<!-- Segmented control (ritual-ui): exclusive choice, role=radiogroup. -->
<script lang="ts" generics="T">
  interface Props {
    value: T;
    options: { value: T; label: string }[];
    onchange: (v: T) => void;
    label?: string;
    full?: boolean;
  }
  let { value, options, onchange, label, full = false }: Props = $props();
</script>

<div class="seg" class:full role="radiogroup" aria-label={label}>
  {#each options as o (o.label)}
    <button type="button" role="radio" aria-checked={value === o.value} onclick={() => onchange(o.value)}>{o.label}</button>
  {/each}
</div>

<style>
  .full {
    display: grid;
    width: 100%;
  }
</style>
