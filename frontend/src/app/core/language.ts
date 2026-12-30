/** A language of the interface. */
export type Language = 'en' | 'fr' | 'es' | 'zh' | 'ar' | 'ru';

/** The language chosen in Settings: a language, or `system` to follow the computer. */
export type LanguagePreference = Language | 'system';

export interface LanguageDefinition {
  identifier: Language;
  /** The name of the language in that language. */
  label: string;
  direction: 'ltr' | 'rtl';
}

export const LANGUAGES: readonly LanguageDefinition[] = [
  { identifier: 'en', label: 'English', direction: 'ltr' },
  { identifier: 'fr', label: 'Français', direction: 'ltr' },
  { identifier: 'es', label: 'Español', direction: 'ltr' },
  { identifier: 'zh', label: '简体中文', direction: 'ltr' },
  { identifier: 'ar', label: 'العربية', direction: 'rtl' },
  { identifier: 'ru', label: 'Русский', direction: 'ltr' },
];

const STORAGE_KEY = 'awake.language';

export function readLanguagePreference(): LanguagePreference {
  try {
    const stored = localStorage.getItem(STORAGE_KEY);
    return LANGUAGES.find((language) => language.identifier === stored)?.identifier ?? 'system';
  } catch {
    return 'system';
  }
}

export function saveLanguagePreference(preference: LanguagePreference): void {
  if (preference === 'system') {
    localStorage.removeItem(STORAGE_KEY);
  } else {
    localStorage.setItem(STORAGE_KEY, preference);
  }
}

/**
 * The language a preference gives: the first one the computer prefers that
 * Awake speaks, for `system`, else English.
 */
export function resolveLanguage(
  preference: LanguagePreference,
  preferred: readonly string[] = navigator.languages,
): LanguageDefinition {
  const wanted = preference === 'system' ? preferred : [preference];
  for (const tag of wanted) {
    const base = tag.toLowerCase().split('-')[0];
    const language = LANGUAGES.find((candidate) => candidate.identifier === base);
    if (language) {
      return language;
    }
  }
  return LANGUAGES[0];
}

/** The language in use. It changes only when the interface reloads. */
export function currentLanguage(): Language {
  const language = document.documentElement.lang;
  return LANGUAGES.find((candidate) => candidate.identifier === language)?.identifier ?? 'en';
}

/** Whether the interface reads from right to left, as in Arabic. */
export function isRightToLeft(): boolean {
  return document.documentElement.dir === 'rtl';
}
