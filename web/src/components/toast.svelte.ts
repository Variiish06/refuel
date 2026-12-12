// Toast store (Ritual's lib/toast.svelte.ts, unchanged). Pair with Toasts.svelte, mounted once.
//
//   toasts.show('Saved');
//   toasts.error('Couldn’t save. Check your connection.');
//   toasts.show('Habit archived', { action: { label: 'Undo', run: restore }, duration: 8000 });
//
// Max 3 on screen (oldest dropped). Default 3s, 5s with an action, 4.5s for errors.
// Undo pattern: do the change optimistically, show the toast with Undo for 8s; the action reverts.
export interface Toast {
  id: number;
  message: string;
  tone: 'default' | 'error' | 'success';
  action?: { label: string; run: () => void };
}

let nextId = 1;

class Toasts {
  items = $state<Toast[]>([]);
  private timers = new Map<number, ReturnType<typeof setTimeout>>();

  show(message: string, opts: { tone?: Toast['tone']; action?: Toast['action']; duration?: number } = {}) {
    const id = nextId++;
    this.items = [...this.items.slice(-2), { id, message, tone: opts.tone ?? 'default', action: opts.action }];
    this.timers.set(id, setTimeout(() => this.dismiss(id), opts.duration ?? (opts.action ? 5000 : 3000)));
    return id;
  }

  error(message: string) {
    return this.show(message, { tone: 'error', duration: 4500 });
  }

  dismiss(id: number) {
    clearTimeout(this.timers.get(id));
    this.timers.delete(id);
    this.items = this.items.filter((t) => t.id !== id);
  }
}

export const toasts = new Toasts();
