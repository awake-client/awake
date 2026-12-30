import { KeepUnlocked } from '@bindings/github.com/awake-client/awake/src/features/bitwarden/models';
import { translate } from '@core/translations';

/** How long the vault stays unlocked: the choices, and what each one means. */
export const KEEP_UNLOCKED_OPTIONS: { value: KeepUnlocked; label: string; note: string }[] = [
  {
    value: KeepUnlocked.KeepForOneUse,
    label: translate('Every time'),
    note: translate('The vault locks again right after. You can change this in Settings.'),
  },
  {
    value: KeepUnlocked.KeepFifteenMinutes,
    label: translate('After 15 minutes without use'),
    note: translate('The vault locks again after 15 minutes without use.'),
  },
  {
    value: KeepUnlocked.KeepFourHours,
    label: translate('After 4 hours without use'),
    note: translate('The vault locks again after 4 hours without use.'),
  },
  {
    value: KeepUnlocked.KeepUntilQuit,
    label: translate('When Awake restarts'),
    note: translate('The vault stays unlocked until Awake quits.'),
  },
  {
    value: KeepUnlocked.KeepAfterRestart,
    label: translate('Only after you lock it'),
    note: translate('The vault stays unlocked until you lock it in Settings.'),
  },
];
