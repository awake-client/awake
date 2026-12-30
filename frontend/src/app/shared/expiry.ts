import { translate } from '@core/translations';
import { currentLanguage } from '@core/language';

/** How close a token is to its expiry. */
export type ExpiryState = 'valid' | 'expiring' | 'expired' | 'none';

/** A token expiry described for display. */
export interface Expiry {
  state: ExpiryState;
  /** Short sentence such as "Expires in 4 min 32 s" or "Expired 3 min ago". */
  label: string;
  /** Local date and time of the expiry; empty without one. */
  at: string;
}

/** Below this remaining time a token is shown as about to expire. */
const EXPIRING_SOON_MILLISECONDS = 60_000;

/**
 * Describes an expiry given in milliseconds since the epoch. Zero or a missing
 * value means the server gave no expiry.
 */
export function describeExpiry(
  expiresAtMilliseconds: number | null | undefined,
  now: number = Date.now(),
): Expiry {
  if (!expiresAtMilliseconds) {
    return { state: 'none', label: translate('No expiry given'), at: '' };
  }

  const remaining = expiresAtMilliseconds - now;
  const at = new Date(expiresAtMilliseconds).toLocaleString(currentLanguage());
  if (remaining <= 0) {
    return {
      state: 'expired',
      label: translate('Expired {format} ago', { format: formatDuration(-remaining) }),
      at,
    };
  }
  return {
    state: remaining < EXPIRING_SOON_MILLISECONDS ? 'expiring' : 'valid',
    label: translate('Expires in {format}', { format: formatDuration(remaining) }),
    at,
  };
}

/** Formats a duration with its two largest units, such as "2 h 5 min". */
export function formatDuration(milliseconds: number): string {
  const total = Math.max(0, Math.floor(milliseconds / 1000));
  const units: [number, (count: number) => string][] = [
    [Math.floor(total / 86_400), (count) => translate('{count} d', { count })],
    [Math.floor((total % 86_400) / 3600), (count) => translate('{count} h', { count })],
    [Math.floor((total % 3600) / 60), (count) => translate('{count} min', { count })],
    [total % 60, (count) => translate('{count} s', { count })],
  ];
  const first = units.findIndex(([value]) => value > 0);
  if (first === -1) {
    return translate('{count} s', { count: 0 });
  }
  return units
    .slice(first, first + 2)
    .filter(([value]) => value > 0)
    .map(([value, describe]) => describe(value))
    .join(' ');
}
