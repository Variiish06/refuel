<script lang="ts">
  import Segmented from '../components/Segmented.svelte';
  import { app, applyTheme, type Theme } from '../lib/app.svelte';
  import { api } from '../lib/api';

  function setTheme(t: Theme) {
    app.theme = t;
    applyTheme(t);
    api.put('/settings', { theme: t }).catch(() => {});
  }
</script>

<div class="page">
  <header class="page-head"><div><div class="eyebrow">Refuel</div><h1>Settings</h1></div></header>
  <section class="card sec">
    <div class="section-title"><h2>Appearance</h2></div>
    <Segmented full label="Theme" value={app.theme} onchange={setTheme} options={[{ value: 'dark', label: 'Dark' }, { value: 'light', label: 'Light' }, { value: 'system', label: 'System' }]} />
  </section>
</div>

<style>
  .sec {
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding: 16px;
  }
</style>
