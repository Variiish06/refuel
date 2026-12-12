// A tiny history-API router (Ritual's). Routes are matched in App.svelte.
class Router {
  path = $state(location.pathname);
  search = $state(location.search);

  go(to: string, opts: { replace?: boolean } = {}) {
    const url = new URL(to, location.origin);
    if (url.pathname + url.search === location.pathname + location.search) return;
    if (opts.replace) history.replaceState(null, '', url);
    else history.pushState(null, '', url);
    this.path = url.pathname;
    this.search = url.search;
    window.scrollTo({ top: 0 });
  }

  param(key: string): string | null {
    return new URLSearchParams(this.search).get(key);
  }
}

export const router = new Router();

window.addEventListener('popstate', () => {
  router.path = location.pathname;
  router.search = location.search;
});

/** Svelte action: make an <a href> navigate client-side. */
export function link(node: HTMLAnchorElement) {
  const onclick = (e: MouseEvent) => {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    const href = node.getAttribute('href');
    if (!href || !href.startsWith('/')) return;
    e.preventDefault();
    router.go(href);
  };
  node.addEventListener('click', onclick);
  return { destroy: () => node.removeEventListener('click', onclick) };
}
