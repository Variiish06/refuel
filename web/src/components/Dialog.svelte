<!--
  Dialog: the one modal for everything (from Ritual's Sheet.svelte).
  Centred dialog at >= 600px (Landscape and Portrait desktops), bottom sheet with a grab
  handle on phones. Fade + scale 0.96→1 in 180ms (sheet: slide up 300ms), reversed on close.
  Esc / backdrop / X close it; Tab is trapped; focus returns to the opener on close.
  Needs tokens.css + base.css (.icon-btn) and @lucide/svelte.

  <Dialog title="Task" width={560} onclose={() => (open = false)}>
    …content…
    {#snippet footer()}
      <button class="btn ghost danger">Delete</button><span style="flex:1"></span>
      <button class="btn primary" onclick={() => (open = false)}>Done</button>
    {/snippet}
  </Dialog>

  Render it inside {#if open}…{/if}. mode="sheet" forces a bottom sheet, mode="dialog" forces
  centred; the default "auto" picks by width once, when it opens.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { fade, fly } from 'svelte/transition';
  import { cubicOut } from 'svelte/easing';
  import X from '@lucide/svelte/icons/x';

  interface Props {
    title: string;
    onclose: () => void;
    children: Snippet;
    footer?: Snippet;
    width?: number;
    mode?: 'auto' | 'dialog' | 'sheet';
  }
  let { title, onclose, children, footer, width = 480, mode = 'auto' }: Props = $props();

  let panel: HTMLDivElement | undefined = $state();
  const previous = document.activeElement as HTMLElement | null;
  // A bottom sheet on phones; a centred dialog everywhere else (Landscape and Portrait).
  // svelte-ignore state_referenced_locally
  const mobile = mode === 'sheet' || (mode === 'auto' && matchMedia('(max-width: 599px)').matches);

  // Fade + scale 0.96 → 1. The outro plays the same curve in reverse.
  function pop(_: Element) {
    return { duration: 180, easing: cubicOut, css: (t: number) => `opacity:${t};transform:scale(${0.96 + 0.04 * t})` };
  }

  $effect(() => {
    const first = panel?.querySelector<HTMLElement>('[autofocus], input, textarea, button:not(.close)');
    (first ?? panel)?.focus();
    document.body.style.overflow = 'hidden';
    return () => {
      document.body.style.overflow = '';
      previous?.focus?.();
    };
  });

  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.stopPropagation();
      onclose();
    }
    if (e.key === 'Tab' && panel) {
      const f = [...panel.querySelectorAll<HTMLElement>('button, [href], input, textarea, select, [tabindex]:not([tabindex="-1"])')].filter((el) => !el.hasAttribute('disabled'));
      if (!f.length) return;
      const [a, b] = [f[0], f[f.length - 1]];
      if (e.shiftKey && document.activeElement === a) {
        e.preventDefault();
        b.focus();
      } else if (!e.shiftKey && document.activeElement === b) {
        e.preventDefault();
        a.focus();
      }
    }
  }
</script>

<div class="backdrop" transition:fade={{ duration: 180 }} onclick={onclose} role="presentation"></div>
<div class="wrap" class:mobile>
  {#if mobile}
    <div class="sheet" bind:this={panel} role="dialog" aria-modal="true" aria-label={title} tabindex="-1" style:--w="{width}px" {onkeydown} transition:fly={{ y: 400, duration: 300, easing: cubicOut, opacity: 1 }}>
      <div class="grab" aria-hidden="true"></div>
      {@render body()}
    </div>
  {:else}
    <div class="sheet" bind:this={panel} role="dialog" aria-modal="true" aria-label={title} tabindex="-1" style:--w="{width}px" {onkeydown} transition:pop>
      {@render body()}
    </div>
  {/if}
</div>

{#snippet body()}
  <header>
    <h2>{title}</h2>
    <button class="icon-btn close" aria-label="Close" onclick={onclose}><X size={18} /></button>
  </header>
  <div class="content">{@render children()}</div>
  {#if footer}<footer>{@render footer()}</footer>{/if}
{/snippet}

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    background: var(--overlay);
    backdrop-filter: blur(2px);
    z-index: 60;
  }
  /* Centred dialog (Landscape and Portrait desktop). Sizes divide by --zoom because
     viewport units are scaled by the Portrait layout's body zoom. */
  .wrap {
    position: fixed;
    inset: 0;
    z-index: 61;
    display: grid;
    place-items: center;
    padding: 24px;
    pointer-events: none;
  }
  .sheet {
    pointer-events: auto;
    display: flex;
    flex-direction: column;
    width: min(var(--w), calc(92vw / var(--zoom)));
    max-height: calc(85dvh / var(--zoom));
    background: var(--surface);
    border: 1px solid var(--border-strong);
    border-radius: var(--r-xl);
    box-shadow: var(--shadow-lg);
    transform-origin: center;
  }
  .sheet:focus-visible {
    box-shadow: var(--shadow-lg);
  }
  /* Phones: a bottom sheet with a grab handle. */
  .wrap.mobile {
    place-items: end stretch;
    padding: 0;
  }
  .mobile .sheet {
    width: 100%;
    max-height: 88dvh;
    border-bottom: 0;
    border-radius: var(--r-xl) var(--r-xl) 0 0;
    padding-bottom: var(--safe-bottom);
  }
  .grab {
    width: 36px;
    height: 4px;
    border-radius: 2px;
    background: var(--surface-3);
    margin: 8px auto 0;
  }
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 12px 12px 4px 20px;
  }
  .content {
    padding: 8px 20px 20px;
    overflow-y: auto;
    overscroll-behavior: contain;
  }
  footer {
    display: flex;
    gap: 8px;
    justify-content: flex-end;
    padding: 12px 20px 16px;
    border-top: 1px solid var(--border);
  }
</style>
