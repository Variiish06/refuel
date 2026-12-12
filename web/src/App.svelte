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

  const routeKey = $derived(router.path + (router.path === '/add' ? router.search : ''));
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
