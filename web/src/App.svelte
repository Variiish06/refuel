<script lang="ts">
  import Nav from './components/Nav.svelte';
  import Toasts from './components/Toasts.svelte';
  import Home from './routes/Home.svelte';
  import History from './routes/History.svelte';
  import Add from './routes/Add.svelte';
  import Garage from './routes/Garage.svelte';
  import Settings from './routes/Settings.svelte';
  import { router } from './lib/router.svelte';
  import { app, applyTheme, type Theme } from './lib/app.svelte';
  import { api } from './lib/api';

  // Theme lives on the server too, so a new device picks it up.
  api
    .get<{ theme: Theme }>('/settings')
    .then((s) => {
      // A device that has its own choice keeps it; a new device adopts the saved one.
      if (!localStorage.getItem('refuel-theme') && s.theme && s.theme !== app.theme) {
        app.theme = s.theme;
        applyTheme(s.theme);
      }
    })
    .catch(() => {});
  app.loadVehicles().catch(() => {});

  // Coming back to the Home Screen app after a while: reload the page's data (not Add,
  // which keeps its draft anyway).
  let tick = $state(0);
  let hiddenAt = 0;
  document.addEventListener('visibilitychange', () => {
    if (document.hidden) hiddenAt = Date.now();
    else if (hiddenAt && Date.now() - hiddenAt > 120_000 && router.path !== '/add') tick++;
  });
  // Keyboard open on a phone: hide the tab bar (see app.css .kb-open).
  const typing = (el: EventTarget | null) =>
    el instanceof HTMLElement && (el.matches('input:not([type=checkbox]):not([type=file]), textarea, select') || el.isContentEditable);
  document.addEventListener('focusin', (e) => typing(e.target) && document.documentElement.classList.add('kb-open'));
  document.addEventListener('focusout', () =>
    setTimeout(() => !typing(document.activeElement) && document.documentElement.classList.remove('kb-open'), 50),
  );

  const routeKey = $derived(router.path + (router.path === '/add' ? router.search : '') + ':' + tick);
</script>

<a class="skip" href="#main">Skip to content</a>
<Nav />
<main id="main" tabindex="-1">
  {#key routeKey}
    {#if router.path === '/history'}
      <History />
    {:else if router.path === '/add'}
      <Add />
    {:else if router.path === '/garage'}
      <Garage />
    {:else if router.path === '/settings'}
      <Settings />
    {:else}
      <Home />
    {/if}
  {/key}
</main>
<Toasts />
