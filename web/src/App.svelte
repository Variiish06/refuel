<script lang="ts">
  import Nav from './components/Nav.svelte';
  import Toasts from './components/Toasts.svelte';
  import Home from './routes/Home.svelte';
  import History from './routes/History.svelte';
  import Add from './routes/Add.svelte';
  import Garage from './routes/Garage.svelte';
  import Settings from './routes/Settings.svelte';
  import { router } from './lib/router.svelte';
</script>

<a class="skip" href="#main">Skip to content</a>
<Nav />
<main id="main" tabindex="-1">
  {#key router.path}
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
