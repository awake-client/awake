import { IconName } from '@shared/icon';
import { translate } from '@core/translations';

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
    label: translate('Interface'),
    sections: [
      {
        identifier: 'appearance',
        label: translate('Appearance'),
        icon: 'sun',
        description: translate('The language and the theme of Awake.'),
      },
      {
        identifier: 'editor',
        label: translate('Request editor'),
        icon: 'layout-columns',
        description: translate('How a request and its response share the window.'),
      },
    ],
  },
  {
    label: translate('Requests'),
    sections: [
      {
        identifier: 'requests',
        label: translate('Sending'),
        icon: 'send',
        description: translate('Timeout and certificates of every request.'),
      },
    ],
  },
  {
    label: translate('Integrations'),
    sections: [
      {
        identifier: 'bitwarden',
        label: 'Bitwarden',
        icon: 'key',
        description: translate('Read the secrets of your environments from your vault.'),
      },
    ],
  },
];

export const SETTINGS_SECTIONS = SETTINGS_GROUPS.flatMap((group) => group.sections);
