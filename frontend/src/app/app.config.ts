import {
  ApplicationConfig,
  LOCALE_ID,
  provideAppInitializer,
  provideBrowserGlobalErrorListeners,
} from '@angular/core';
import { provideRouter, withHashLocation } from '@angular/router';
import { currentLanguage } from '@core/language';
import { detectPlatform } from '@core/platform';
import { routes } from './app.routes';

export const appConfig: ApplicationConfig = {
  providers: [
    { provide: LOCALE_ID, useFactory: currentLanguage },
    provideBrowserGlobalErrorListeners(),
    provideAppInitializer(() => detectPlatform()),
    provideRouter(routes, withHashLocation()),
  ],
};
