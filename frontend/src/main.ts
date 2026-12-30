import { readLanguagePreference, resolveLanguage } from './app/core/language';
import { useLanguage } from './app/core/translations';

/** The application is imported once the texts of its language are loaded. */
async function start(): Promise<void> {
  await useLanguage(resolveLanguage(readLanguagePreference()));
  const { startApplication } = await import('./app/start');
  await startApplication();
}

start().catch((error) => console.error(error));
