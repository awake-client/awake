import { currentLanguage } from './language';
import { translate } from './translations';

/**
 * Translations of the texts the backend writes and the interface shows, by
 * the English text it sends. The backend itself only speaks English: its
 * errors are also read by agents, scripts and logs.
 */
const BACKEND_TEXTS: Record<string, string> = {
  // Where a variable comes from.
  workspace: translate('workspace'),
  environment: translate('environment'),
  'environment (local)': translate('environment (local)'),
  'environment (private)': translate('environment (private)'),
  'collection environment': translate('collection environment'),
  'collection environment (local)': translate('collection environment (local)'),
  'collection environment (private)': translate('collection environment (private)'),
  'folder environment': translate('folder environment'),
  'folder environment (local)': translate('folder environment (local)'),
  'folder environment (private)': translate('folder environment (private)'),
  secret: translate('secret'),
  dynamic: translate('dynamic'),

  // Dynamic variables.
  'Random UUID v4': translate('Random UUID v4'),
  'Unix time in seconds': translate('Unix time in seconds'),
  'Unix time in milliseconds': translate('Unix time in milliseconds'),
  'Current time in ISO 8601, UTC': translate('Current time in ISO 8601, UTC'),
  'Current date, YYYY-MM-DD': translate('Current date, YYYY-MM-DD'),
  'Random integer between 0 and 1000': translate('Random integer between 0 and 1000'),
  'Random 16 character hexadecimal string': translate('Random 16 character hexadecimal string'),

  // Errors of the vault, without their prefix.
  'the vault is locked, try again to unlock it': translate(
    'the vault is locked, try again to unlock it',
  ),
  'the command line client, bw, is not installed': translate(
    'the command line client, bw, is not installed',
  ),
  'the Bitwarden app did not unlock the vault; open it, unlock it, and check that biometric unlock is on':
    translate(
      'the Bitwarden app did not unlock the vault; open it, unlock it, and check that biometric unlock is on',
    ),
  'a reference is bitwarden://<item id>/ followed by password, username, notes or field/<name>':
    translate(
      'a reference is bitwarden://<item id>/ followed by password, username, notes or field/<name>',
    ),
  'item not found in this account; synchronize if it is new': translate(
    'item not found in this account; synchronize if it is new',
  ),
  'the item has no such value': translate('the item has no such value'),
};

/** Translates a text of the backend, or gives it back when it is not a known one. */
export function translateBackendText(text: string): string {
  return BACKEND_TEXTS[text] ?? text;
}

/** Writes a text of the backend as a sentence: translated, with a capital and a period. */
export function backendSentence(text: string): string {
  const translated = translateBackendText(text);
  const period = currentLanguage() === 'zh' ? '。' : '.';
  const ending = /[.!?。]$/.test(translated) ? '' : period;
  return `${translated.charAt(0).toUpperCase()}${translated.slice(1)}${ending}`;
}
