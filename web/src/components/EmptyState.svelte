<!--
  EmptyState (Ritual's EmptyState.svelte, unchanged). Small hand-drawn SVG art in accent
  gradient + a friendly title, optional body and actions. Dashed outline; `compact` drops it.

  <EmptyState art="tasks" title="A clean slate" body="Type above and press Enter." />
  <EmptyState title="Couldn't load" body="Check your connection."><button class="btn">Try again</button></EmptyState>
  art: 'ring' | 'tasks' | 'done' | 'chart'
-->
<script lang="ts">
  import type { Snippet } from 'svelte';

  interface Props {
    title: string;
    body?: string;
    art?: 'ring' | 'tasks' | 'done' | 'chart';
    compact?: boolean;
    children?: Snippet;
  }
  let { title, body, art = 'ring', compact = false, children }: Props = $props();
  const gid = `es-g-${Math.random().toString(36).slice(2, 8)}`;
</script>

<div class="empty" class:compact>
  <svg class="art" width="96" height="72" viewBox="0 0 96 72" aria-hidden="true">
    <defs>
      <linearGradient id={gid} x1="0" y1="0" x2="1" y2="1">
        <stop offset="0%" stop-color="var(--accent)" />
        <stop offset="100%" stop-color="var(--accent-2)" />
      </linearGradient>
    </defs>
    {#if art === 'tasks'}
      <rect x="18" y="12" width="60" height="50" rx="10" fill="var(--surface-2)" stroke="var(--border-strong)" />
      <circle cx="31" cy="27" r="4.5" fill="none" stroke="url(#{gid})" stroke-width="2.2" />
      <rect x="40" y="25" width="26" height="4" rx="2" fill="var(--surface-3)" />
      <circle cx="31" cy="41" r="4.5" fill="none" stroke="var(--border-strong)" stroke-width="2.2" />
      <rect x="40" y="39" width="20" height="4" rx="2" fill="var(--surface-3)" />
      <circle cx="74" cy="14" r="3" fill="var(--accent)" opacity="0.7" />
      <circle cx="16" cy="56" r="2" fill="var(--accent-2)" opacity="0.6" />
    {:else if art === 'done'}
      <circle cx="48" cy="36" r="24" fill="var(--accent-soft)" />
      <path d="M37 37l7.5 7.5L60 29" fill="none" stroke="url(#{gid})" stroke-width="4" stroke-linecap="round" stroke-linejoin="round" />
      <circle cx="76" cy="16" r="3" fill="var(--accent-2)" opacity="0.7" />
      <circle cx="20" cy="54" r="2.5" fill="var(--accent)" opacity="0.6" />
      <circle cx="22" cy="18" r="1.8" fill="var(--accent)" opacity="0.5" />
    {:else if art === 'chart'}
      <rect x="20" y="40" width="10" height="18" rx="3" fill="var(--surface-3)" />
      <rect x="36" y="28" width="10" height="30" rx="3" fill="var(--surface-3)" />
      <rect x="52" y="20" width="10" height="38" rx="3" fill="url(#{gid})" />
      <rect x="68" y="34" width="10" height="24" rx="3" fill="var(--surface-3)" />
    {:else}
      <circle cx="48" cy="36" r="22" fill="none" stroke="var(--surface-3)" stroke-width="8" />
      <circle cx="48" cy="36" r="22" fill="none" stroke="url(#{gid})" stroke-width="8" stroke-linecap="round" stroke-dasharray="40 200" transform="rotate(-90 48 36)" />
      <circle cx="80" cy="14" r="3" fill="var(--accent-2)" opacity="0.6" />
      <circle cx="16" cy="58" r="2" fill="var(--accent)" opacity="0.6" />
    {/if}
  </svg>
  <p class="title">{title}</p>
  {#if body}<p class="body">{body}</p>{/if}
  {#if children}<div class="actions">{@render children()}</div>{/if}
</div>

<style>
  .empty {
    display: flex;
    flex-direction: column;
    align-items: center;
    text-align: center;
    gap: 6px;
    padding: 32px 20px;
    border: 1px dashed var(--border-strong);
    border-radius: var(--r-lg);
  }
  .compact {
    padding: 20px 16px;
    border: 0;
  }
  .art {
    margin-bottom: 8px;
  }
  .compact .art {
    width: 72px;
    height: 54px;
    margin-bottom: 4px;
  }
  .title {
    font-weight: 600;
    font-size: 15px;
  }
  .body {
    color: var(--text-2);
    font-size: 14px;
    max-width: 34ch;
  }
  .actions {
    margin-top: 12px;
    display: flex;
    gap: 8px;
  }
</style>
