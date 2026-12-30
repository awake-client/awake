import {
  Manifest,
  Permission,
  PluginState,
  PluginView,
  SettingType,
} from '@bindings/github.com/awake-client/awake/src/features/plugins/models';
import { translate } from '@core/translations';

/** Characters of a commit hash shown in lists, as git abbreviates it. */
const SHORT_COMMIT_LENGTH = 7;

/** What a permission lets a plugin do, in the words the approval dialog uses. */
// Wails enums also carry an empty $zero value, hence Partial.
export const PERMISSION_DESCRIPTIONS: Partial<Record<Permission, string>> = {
  [Permission.PermissionNetwork]: translate('Send HTTP requests to any server'),
  [Permission.PermissionSecrets]: translate('Read secret variables from your keychain'),
  [Permission.PermissionWorkspaceWrite]: translate('Change the files of this workspace'),
  [Permission.PermissionClipboard]: translate('Write to your clipboard'),
};

export function describePermission(permission: Permission): string {
  return PERMISSION_DESCRIPTIONS[permission] ?? permission;
}

/** How the state of a plugin is shown: a label and a tone. */
export interface StateBadge {
  label: string;
  tone: 'success' | 'attention' | 'muted' | 'danger';
}

const STATE_BADGES: Partial<Record<PluginState, StateBadge>> = {
  [PluginState.PluginApproved]: { label: translate('Enabled'), tone: 'success' },
  [PluginState.PluginNeedsApproval]: { label: translate('Needs approval'), tone: 'attention' },
  [PluginState.PluginNotDownloaded]: { label: translate('Not downloaded'), tone: 'muted' },
  [PluginState.PluginIncompatible]: { label: translate('Needs a newer Awake'), tone: 'danger' },
  [PluginState.PluginInvalid]: { label: translate('Invalid'), tone: 'danger' },
  [PluginState.PluginFailed]: { label: translate('Failed to load'), tone: 'danger' },
};

export function stateBadge(state: PluginState): StateBadge {
  return STATE_BADGES[state] ?? { label: state, tone: 'muted' };
}

/** Whether a plugin waits on the user before it runs. */
export function needsAttention(view: PluginView): boolean {
  return (
    view.state === PluginState.PluginNeedsApproval || view.state === PluginState.PluginNotDownloaded
  );
}

export function shortCommit(commit: string): string {
  return commit.slice(0, SHORT_COMMIT_LENGTH);
}

/** The name of a plugin, or its identifier until its manifest is downloaded. */
export function pluginTitle(view: PluginView): string {
  return view.manifest?.name || view.declaration.id;
}

/** One line per kind of contribution, for the approval dialog and the list. */
export function contributionSummary(manifest: Manifest): string[] {
  const contributions = manifest.contributes ?? {};
  const lines: string[] = [];
  const hooks = contributions.hooks ?? [];
  if (hooks.length > 0) {
    lines.push(
      translate(
        '{count, plural, =1 {Runs a hook on every request} other {Runs hooks on every request}}',
        { count: hooks.length },
      ),
    );
  }
  const counted: [unknown[] | null | undefined, (count: number) => string][] = [
    [
      contributions.dynamicVariables,
      (count) =>
        translate(
          '{count, plural, =1 {Adds {count} dynamic variable} other {Adds {count} dynamic variables}}',
          { count },
        ),
    ],
    [
      contributions.authentication,
      (count) =>
        translate(
          '{count, plural, =1 {Adds {count} authentication type} other {Adds {count} authentication types}}',
          { count },
        ),
    ],
    [
      contributions.importFormats,
      (count) =>
        translate(
          '{count, plural, =1 {Adds {count} import format} other {Adds {count} import formats}}',
          { count },
        ),
    ],
    [
      contributions.exportFormats,
      (count) =>
        translate(
          '{count, plural, =1 {Adds {count} export format} other {Adds {count} export formats}}',
          { count },
        ),
    ],
    [
      contributions.commands,
      (count) =>
        translate('{count, plural, =1 {Adds {count} command} other {Adds {count} commands}}', {
          count,
        }),
    ],
    [
      contributions.responseViewers,
      (count) =>
        translate(
          '{count, plural, =1 {Adds {count} response viewer} other {Adds {count} response viewers}}',
          { count },
        ),
    ],
    [
      contributions.requestTabs,
      (count) =>
        translate(
          '{count, plural, =1 {Adds {count} request tab} other {Adds {count} request tabs}}',
          { count },
        ),
    ],
  ];
  for (const [items, describe] of counted) {
    if (items && items.length > 0) {
      lines.push(describe(items.length));
    }
  }
  const views =
    (contributions.responseViewers?.length ?? 0) + (contributions.requestTabs?.length ?? 0);
  if (views > 0) {
    // A sandboxed page can still navigate its frame to a website.
    lines.push(
      translate(
        '{count, plural, =1 {Its view could send what it shows to a website, even without the network permission} other {Its views could send what they show to a website, even without the network permission}}',
        { count: views },
      ),
    );
  }
  return lines;
}

/** Settings the team shares through awake.yaml; secrets stay out of it. */
export function sharedSettings(manifest: Manifest) {
  return (manifest.settings ?? []).filter((setting) => setting.type !== SettingType.SettingSecret);
}

/** Settings kept in the keychain of each computer, never in awake.yaml. */
export function secretSettings(manifest: Manifest) {
  return (manifest.settings ?? []).filter((setting) => setting.type === SettingType.SettingSecret);
}

/** Whether a plugin has settings to show. */
export function hasSettings(manifest: Manifest | null | undefined): boolean {
  return (manifest?.settings ?? []).length > 0;
}

/** The value each shared setting has today: the stored one, or its default. */
export function settingsDraft(
  manifest: Manifest,
  stored: Record<string, string | undefined> | null | undefined,
): Record<string, string> {
  const draft: Record<string, string> = {};
  for (const setting of sharedSettings(manifest)) {
    draft[setting.key] = stored?.[setting.key] ?? setting.default ?? '';
  }
  return draft;
}

/**
 * The values to store: only those that differ from their default, so a new
 * default in a plugin update reaches the team.
 */
export function storedSettings(
  manifest: Manifest,
  draft: Record<string, string>,
): Record<string, string> {
  const stored: Record<string, string> = {};
  for (const setting of sharedSettings(manifest)) {
    const value = draft[setting.key] ?? '';
    if (value !== (setting.default ?? '')) {
      stored[setting.key] = value;
    }
  }
  return stored;
}
