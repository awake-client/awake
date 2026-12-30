import { Component, inject } from '@angular/core';
import { THEMES, ThemeStore } from '@core/theme-store';
import { Icon } from '@shared/icon';

/** The theme, picked from previews. */
@Component({
  selector: 'app-appearance-settings',
  imports: [Icon],
  templateUrl: './appearance-settings.html',
  styleUrl: './appearance-settings.css',
})
export class AppearanceSettings {
  protected readonly theme = inject(ThemeStore);
  protected readonly themeGroups = [
    { label: 'Light', themes: THEMES.filter((theme) => theme.scheme === 'light') },
    { label: 'Dark', themes: THEMES.filter((theme) => theme.scheme === 'dark') },
  ];
}
