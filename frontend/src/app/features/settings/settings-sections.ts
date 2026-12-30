import { IconName } from '@shared/icon';

/** Names a page of the settings. */
export type SettingsSection = 'appearance' | 'editor' | 'requests' | 'bitwarden';

export interface SectionDefinition {
  identifier: SettingsSection;
  label: string;
  icon: IconName;
  description: string;
}

/** The pages of the settings, in the groups of the navigation. */
export const SETTINGS_GROUPS: { label: string; sections: SectionDefinition[] }[] = [
  {
    label: 'Interface',
    sections: [
      {
        identifier: 'appearance',
        label: 'Appearance',
        icon: 'sun',
        description: 'The theme of Awake, light or dark.',
      },
      {
        identifier: 'editor',
        label: 'Request editor',
        icon: 'layout-columns',
        description: 'How a request and its response share the window.',
      },
    ],
  },
  {
    label: 'Requests',
    sections: [
      {
        identifier: 'requests',
        label: 'Sending',
        icon: 'send',
        description: 'Timeout and certificates of every request.',
      },
    ],
  },
  {
    label: 'Integrations',
    sections: [
      {
        identifier: 'bitwarden',
        label: 'Bitwarden',
        icon: 'key',
        description: 'Read the secrets of your environments from your vault.',
      },
    ],
  },
];

export const SETTINGS_SECTIONS = SETTINGS_GROUPS.flatMap((group) => group.sections);
