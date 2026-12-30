import { KeepUnlocked } from '@bindings/github.com/awake-client/awake/src/features/bitwarden/models';

/** How long the vault stays unlocked: the choices, and what each one means. */
export const KEEP_UNLOCKED_OPTIONS: { value: KeepUnlocked; label: string; note: string }[] = [
  {
    value: KeepUnlocked.KeepForOneUse,
    label: 'Every time',
    note: 'The vault locks again right after. You can change this in Settings.',
  },
  {
    value: KeepUnlocked.KeepFifteenMinutes,
    label: 'After 15 minutes without use',
    note: 'The vault locks again after 15 minutes without use.',
  },
  {
    value: KeepUnlocked.KeepFourHours,
    label: 'After 4 hours without use',
    note: 'The vault locks again after 4 hours without use.',
  },
  {
    value: KeepUnlocked.KeepUntilQuit,
    label: 'When Awake restarts',
    note: 'The vault stays unlocked until Awake quits.',
  },
  {
    value: KeepUnlocked.KeepAfterRestart,
    label: 'Only after you lock it',
    note: 'The vault stays unlocked until you lock it in Settings.',
  },
];
