<!--
  Toasts (Ritual's Toasts.svelte). Mount once at the app root: <Toasts />.
  Bottom-centre, above the mobile tab bar; offset by --sidebar-w in Landscape, centred in
  Portrait. In: fly up 16px 260ms; out: 8px 180ms. Errors get an alert icon and role=alert.
-->
<script lang="ts">
  import { fly } from 'svelte/transition';
  import { cubicOut } from 'svelte/easing';
  import { toasts } from './toast.svelte';
  import CircleAlert from '@lucide/svelte/icons/circle-alert';
</script>

<div class="toasts" aria-live="polite" aria-atomic="false">
  {#each toasts.items as t (t.id)}
    <div class="toast" class:error={t.tone === 'error'} role={t.tone === 'error' ? 'alert' : 'status'} in:fly={{ y: 16, duration: 260, easing: cubicOut }} out:fly={{ y: 8, duration: 180 }}>
      {#if t.tone === 'error'}<CircleAlert size={16} />{/if}
      <span class="msg">{t.message}</span>
      {#if t.action}
        <button
          class="action"
          onclick={() => {
            t.action!.run();
            toasts.dismiss(t.id);
          }}>{t.action.label}</button
        >
      {/if}
    </div>
  {/each}
</div>

<style>
  .toasts {
    position: fixed;
    left: 50%;
    bottom: calc(var(--tabbar-h) + var(--safe-bottom) + 12px);
    transform: translateX(-50%);
    z-index: 100;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 8px;
    width: min(440px, calc(100vw - 24px));
    pointer-events: none;
  }
  @media (min-width: 900px) {
    .toasts {
      bottom: 24px;
      left: calc(50% + var(--sidebar-w) / 2);
    }
    :global(:root[data-layout='portrait']) .toasts {
      left: 50%;
      bottom: 32px;
    }
  }
  .toast {
    pointer-events: auto;
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 44px;
    max-width: 100%;
    padding: 8px 8px 8px 16px;
    border-radius: var(--r-md);
    background: var(--surface-3);
    border: 1px solid var(--border-strong);
    box-shadow: var(--shadow-lg);
    font-size: 14px;
    color: var(--text);
  }
  .toast:not(:has(.action)) {
    padding-right: 16px;
  }
  .toast.error :global(svg) {
    color: #fca5a5;
    flex: none;
  }
  :global(:root[data-theme='light']) .toast.error :global(svg) {
    color: #b91c1c;
  }
  .msg {
    flex: 1;
  }
  .action {
    flex: none;
    height: 32px;
    padding: 0 12px;
    border-radius: var(--r-sm);
    font-weight: 600;
    font-size: 13px;
    color: var(--accent);
    transition: background-color var(--t-fast);
  }
  .action:hover {
    background: var(--accent-soft);
  }
</style>
