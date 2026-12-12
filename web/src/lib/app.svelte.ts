import { api } from './api';
import type { Station, Vehicle } from './types';

export type Theme = 'dark' | 'light' | 'system';

class AppState {
  vehicles = $state<Vehicle[]>([]);
  stations = $state<Station[]>([]);
  loaded = $state(false);
  vehicleId = $state<string>(localStorage.getItem('refuel-vehicle') ?? '');
  theme = $state<Theme>(readTheme());

  get vehicle(): Vehicle | null {
    return this.vehicles.find((v) => v.id === this.vehicleId) ?? this.vehicles.find((v) => v.is_primary) ?? this.vehicles[0] ?? null;
  }

  selectVehicle(id: string) {
    this.vehicleId = id;
    localStorage.setItem('refuel-vehicle', id);
  }

  async loadVehicles() {
    this.vehicles = await api.get<Vehicle[]>('/vehicles');
    this.loaded = true;
  }

  async loadStations() {
    this.stations = await api.get<Station[]>('/stations');
  }
}

function readTheme(): Theme {
  try {
    return (JSON.parse(localStorage.getItem('refuel-theme') || '{}').theme as Theme) || 'dark';
  } catch {
    return 'dark';
  }
}

export const app = new AppState();

const mq = matchMedia('(prefers-color-scheme: light)');

export function applyTheme(theme: Theme) {
  const t = theme === 'system' ? (mq.matches ? 'light' : 'dark') : theme;
  const root = document.documentElement;
  root.classList.add('no-transitions');
  root.dataset.theme = t;
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', t === 'light' ? '#f7f7f5' : '#0f0f10');
  localStorage.setItem('refuel-theme', JSON.stringify({ theme }));
  requestAnimationFrame(() => requestAnimationFrame(() => root.classList.remove('no-transitions')));
}
mq.addEventListener('change', () => app.theme === 'system' && applyTheme('system'));
