import { registerLocaleData } from '@angular/common';
import { loadTranslations, ɵcomputeMsgId as computeMessageId } from '@angular/localize';
import { currentLanguage, Language, LanguageDefinition } from './language';

/** The translations of a language, by English text. */
type Catalogue = Record<string, string>;

interface LanguageFiles {
  catalogue: () => Promise<{ default: Catalogue }>;
  locale: () => Promise<{ default: unknown }>;
}

const FILES: Record<Exclude<Language, 'en'>, LanguageFiles> = {
  fr: {
    catalogue: () => import('../../translations/fr.json'),
    locale: () => import('@angular/common/locales/fr'),
  },
  es: {
    catalogue: () => import('../../translations/es.json'),
    locale: () => import('@angular/common/locales/es'),
  },
  zh: {
    catalogue: () => import('../../translations/zh.json'),
    locale: () => import('@angular/common/locales/zh'),
  },
  ar: {
    catalogue: () => import('../../translations/ar.json'),
    locale: () => import('@angular/common/locales/ar'),
  },
  ru: {
    catalogue: () => import('../../translations/ru.json'),
    locale: () => import('@angular/common/locales/ru'),
  },
};

let current: Catalogue = {};

/**
 * Loads the texts of a language. It runs before the application is imported:
 * the texts of constants are read when their module loads, so the interface
 * has to reload to change its language.
 */
export async function useLanguage(language: LanguageDefinition): Promise<void> {
  const { identifier, direction } = language;
  if (identifier !== 'en') {
    const files = FILES[identifier];
    const [catalogue, locale] = await Promise.all([files.catalogue(), files.locale()]);
    registerLocaleData(locale.default, identifier);
    current = catalogue.default;
    loadTranslations(
      Object.fromEntries(
        Object.entries(current)
          // A text that is not translated yet shows in English.
          .filter(([, translation]) => translation !== '')
          .map(([text, translation]) => [computeMessageId(text), translation]),
      ),
    );
  }
  document.documentElement.lang = identifier;
  document.documentElement.dir = direction;
}

/**
 * Translates a text that is not in a template. `{name}` is replaced by the
 * value of that name. A text that depends on a count is a plural, such as
 * `{count, plural, =1 {One file} other {{count} files}}`: a language adds the
 * forms it needs, such as `few` in Russian.
 *
 * It only takes literals, which `npm run translations` collects.
 */
export function translate(text: string, values: Record<string, string | number> = {}): string {
  const translation = current[text] || text;
  const plural = /^\{(\w+), plural, ([\s\S]*)\}$/.exec(translation);
  const message = plural ? pluralForm(plural[2], Number(values[plural[1]])) : translation;
  return message.replace(/\{(\w+)\}/g, (placeholder, name: string) =>
    name in values ? String(values[name]) : placeholder,
  );
}

/** Picks the form of a count: an exact one such as `=1`, else by category. */
function pluralForm(forms: string, count: number): string {
  const byName = new Map(
    [...forms.matchAll(/(=\d+|\w+) \{((?:[^{}]|\{\w+\})*)\}/g)].map(([, name, form]) => [
      name,
      form,
    ]),
  );
  const category = new Intl.PluralRules(currentLanguage()).select(count);
  return byName.get(`=${count}`) ?? byName.get(category) ?? byName.get('other') ?? '';
}
