import { Injectable, signal } from '@angular/core';

const STORAGE_KEY = 'awake.theme';

/** A theme offered in the picker; its colors are in `styles.css` and `themes.css`. */
export interface Theme {
  id: string;
  label: string;
  scheme: 'light' | 'dark';
}

/** Every theme, light ones first. */
export const THEMES: readonly Theme[] = [
  { id: 'light', label: 'Dawn', scheme: 'light' },
  { id: 'paper', label: 'Paper', scheme: 'light' },
  { id: 'lagoon', label: 'Lagoon', scheme: 'light' },
  { id: 'lilac', label: 'Lilac', scheme: 'light' },
  { id: 'contrast-light', label: 'High contrast', scheme: 'light' },
  { id: 'dark', label: 'Dusk', scheme: 'dark' },
  { id: 'midnight', label: 'Midnight', scheme: 'dark' },
  { id: 'graphite', label: 'Graphite', scheme: 'dark' },
  { id: 'forest', label: 'Forest', scheme: 'dark' },
  { id: 'plum', label: 'Plum', scheme: 'dark' },
  { id: 'contrast-dark', label: 'High contrast', scheme: 'dark' },
];

/** Theme chosen by the user: a theme id, or `system` to follow the operating system. */
export type ThemePreference = 'system' | string;

/**
 * Applies the chosen theme through a `data-theme` attribute on the document,
 * which the design tokens read. The choice is remembered on this computer.
 */
@Injectable({ providedIn: 'root' })
export class ThemeStore {
  readonly preference = signal<ThemePreference>(readPreference());

  constructor() {
    apply(this.preference());
  }

  set(preference: ThemePreference): void {
    this.preference.set(preference);
    apply(preference);
    try {
      localStorage.setItem(STORAGE_KEY, preference);
    } catch {
      // The theme still applies to this session.
    }
  }
}

function apply(preference: ThemePreference): void {
  if (preference === 'system') {
    delete document.documentElement.dataset['theme'];
  } else {
    document.documentElement.dataset['theme'] = preference;
  }
}

function readPreference(): ThemePreference {
  try {
    const stored = localStorage.getItem(STORAGE_KEY);
    return THEMES.some((theme) => theme.id === stored) ? stored! : 'system';
  } catch {
    return 'system';
  }
}
