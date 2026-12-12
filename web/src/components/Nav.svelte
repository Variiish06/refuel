<!--
  Refuel nav (from ritual-ui TopNav): phone → bottom tab bar with a raised accent "+" in the
  middle (Add); >= 900px → fixed sidebar with a primary "Add fill-up" button.
-->
<script lang="ts">
  import Gauge from '@lucide/svelte/icons/gauge';
  import History from '@lucide/svelte/icons/history';
  import Plus from '@lucide/svelte/icons/plus';
  import Car from '@lucide/svelte/icons/car';
  import Settings from '@lucide/svelte/icons/settings-2';
  import Fuel from '@lucide/svelte/icons/fuel';
  import { router } from '../lib/router.svelte';

  const items = [
    { href: '/', label: 'Home', icon: Gauge },
    { href: '/history', label: 'History', icon: History },
    { href: '/add', label: 'Add', icon: Plus, primary: true },
    { href: '/garage', label: 'Garage', icon: Car },
    { href: '/settings', label: 'Settings', icon: Settings },
  ];
  const active = (href: string) =>
    href === '/' ? router.path === '/' : router.path === href || router.path.startsWith(href + '/');
  const go = (href: string) => (e: MouseEvent) => {
    if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
    e.preventDefault();
    router.go(href);
  };
</script>

<aside class="sidebar" aria-label="Main navigation">
  <a href="/" onclick={go('/')} class="brand"><span class="logo"><Fuel size={16} strokeWidth={2.2} /></span>Refuel</a>
  <a href="/add" onclick={go('/add')} class="btn primary add-side"><Plus size={18} />Add fill-up</a>
  <nav>
    {#each items.filter((i) => !i.primary) as it (it.href)}
      <a href={it.href} onclick={go(it.href)} class="item" class:active={active(it.href)} aria-current={active(it.href) ? 'page' : undefined}>
        <it.icon size={18} strokeWidth={1.9} />
        <span>{it.label}</span>
      </a>
    {/each}
  </nav>
</aside>

<nav class="tabbar tabbar-host" aria-label="Main navigation">
  {#each items as it (it.href)}
    {#if it.primary}
      <a href={it.href} onclick={go(it.href)} class="tab plus" class:active={active(it.href)} aria-label="Add fill-up" aria-current={active(it.href) ? 'page' : undefined}>
        <span class="plus-btn"><Plus size={26} strokeWidth={2.4} /></span>
      </a>
    {:else}
      <a href={it.href} onclick={go(it.href)} class="tab" class:active={active(it.href)} aria-current={active(it.href) ? 'page' : undefined}>
        <span class="tab-icon"><it.icon size={22} strokeWidth={active(it.href) ? 2.2 : 1.8} /></span>
        <span class="tab-label">{it.label}</span>
      </a>
    {/if}
  {/each}
</nav>

<style>
  .sidebar {
    display: none;
  }
  @media (min-width: 900px) {
    .sidebar {
      position: fixed;
      inset: 0 auto 0 0;
      width: var(--sidebar-w);
      display: flex;
      flex-direction: column;
      gap: 4px;
      padding: 20px 12px;
      border-right: 1px solid var(--border);
      background: var(--bg-2);
      z-index: 20;
    }
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 6px 10px 18px;
    font-weight: 700;
    font-size: 16px;
    letter-spacing: -0.02em;
  }
  .logo {
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
    border-radius: 8px;
    color: var(--on-accent);
    background: linear-gradient(135deg, var(--accent), var(--accent-2));
  }
  .add-side {
    margin: 0 2px 14px;
    gap: 8px;
  }
  nav {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .item {
    display: flex;
    align-items: center;
    gap: 12px;
    height: 38px;
    padding: 0 10px;
    border-radius: var(--r-sm);
    color: var(--text-2);
    font-size: 14px;
    font-weight: 500;
    transition: background-color var(--t-fast) var(--ease-out), color var(--t-fast);
  }
  .item:hover,
  .item.active {
    background: var(--surface-2);
    color: var(--text);
  }
  .item.active :global(svg) {
    color: var(--accent);
  }

  .tabbar {
    position: fixed;
    inset: auto 0 0 0;
    z-index: 30;
    display: grid;
    grid-template-columns: repeat(5, 1fr);
    flex-direction: row;
    height: calc(var(--tabbar-h) + var(--safe-bottom));
    padding: 0 8px var(--safe-bottom);
    background: color-mix(in srgb, var(--bg) 82%, transparent);
    backdrop-filter: saturate(160%) blur(18px);
    -webkit-backdrop-filter: saturate(160%) blur(18px);
    border-top: 1px solid var(--border);
  }
  @media (min-width: 900px) {
    .tabbar {
      display: none;
    }
  }
  .tab {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 3px;
    min-height: 44px;
    color: var(--text-3);
    font-size: 11px;
    font-weight: 550;
    transition: color var(--t-fast);
    -webkit-tap-highlight-color: transparent;
  }
  .tab:active .tab-icon,
  .tab:active .plus-btn {
    transform: scale(0.88);
  }
  .tab-icon {
    display: grid;
    place-items: center;
    width: 52px;
    height: 30px;
    border-radius: var(--r-full);
    transition: background-color var(--t-med) var(--ease-out), transform var(--t-fast) var(--ease-out);
  }
  .tab.active {
    color: var(--text);
  }
  .tab.active .tab-icon {
    background: var(--accent-soft);
    color: var(--accent);
  }
  .plus-btn {
    display: grid;
    place-items: center;
    width: 56px;
    height: 56px;
    margin-top: -22px;
    border-radius: 50%;
    color: var(--on-accent);
    background: linear-gradient(135deg, var(--accent), var(--accent-2));
    box-shadow:
      0 0 0 5px var(--bg),
      0 8px 24px -6px color-mix(in srgb, var(--accent) 60%, transparent);
    transition: transform var(--t-fast) var(--ease-spring);
  }
  .tab.plus.active .plus-btn {
    box-shadow:
      0 0 0 5px var(--bg),
      0 0 0 7px var(--accent-line);
  }
  .tab:focus-visible {
    box-shadow: none;
  }
  .tab:focus-visible .tab-icon,
  .tab:focus-visible .plus-btn {
    box-shadow: var(--focus);
  }
</style>
