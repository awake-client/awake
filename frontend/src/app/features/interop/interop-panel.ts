import { Component, computed, inject, signal } from '@angular/core';
import * as InteropService from '@bindings/github.com/awake-client/awake/src/features/interop/service';
import {
  ExportOptions,
  Format,
  PluginFormat,
  PluginFormatList,
} from '@bindings/github.com/awake-client/awake/src/features/interop/models';
import { notifyCollectionsChanged } from '@core/collection-events';
import { chooseDirectory, chooseFile, chooseSaveFile } from '@core/dialogs';
import { WorkspaceStore } from '@core/workspace-store';
import { Icon } from '@shared/icon';
import { Translate } from '@shared/translate';
import { translate } from '@core/translations';

const FORMAT_LABELS: Record<Format, string> = {
  [Format.$zero]: '',
  [Format.FormatOpenAPI]: 'OpenAPI',
  [Format.FormatPostman]: 'Postman',
  [Format.FormatBruno]: 'Bruno',
  [Format.FormatYaak]: 'Yaak',
};

const BUILT_IN_FORMATS = [
  Format.FormatOpenAPI,
  Format.FormatPostman,
  Format.FormatBruno,
  Format.FormatYaak,
];

/** Whether a format is provided by a plugin, named plugin:<id>/<format>. */
export function isPluginFormat(format: string): boolean {
  return format.startsWith('plugin:');
}

/** The file chooser pattern of a plugin format, such as *.har;*.json. */
export function extensionPattern(extensions: string[] | null | undefined): string {
  const patterns = (extensions ?? []).map((extension) => `*${extension}`);
  return patterns.length > 0 ? patterns.join(';') : '*.*';
}

/**
 * Imports external collections into the workspace and exports the workspace
 * collections to an interchange document. Enabled plugins add formats.
 */
@Component({
  selector: 'app-interop-panel',
  imports: [Translate, Icon],
  templateUrl: './interop-panel.html',
  styleUrl: './interop-panel.css',
})
export class InteropPanel {
  private readonly workspaceStore = inject(WorkspaceStore);

  private readonly pluginFormats = signal<PluginFormatList>({ imports: [], exports: [] });
  protected readonly importFormats = computed(() => [
    ...BUILT_IN_FORMATS,
    ...(this.pluginFormats().imports ?? []).map((format) => format.format),
  ]);
  protected readonly exportFormats = computed(() => [
    ...BUILT_IN_FORMATS,
    ...(this.pluginFormats().exports ?? []).map((format) => format.format),
  ]);

  /** The label of a built-in or plugin format. */
  protected formatLabel(format: Format): string {
    return FORMAT_LABELS[format] ?? this.pluginFormat(format)?.label ?? format;
  }

  private pluginFormat(format: Format): PluginFormat | undefined {
    const formats = [
      ...(this.pluginFormats().imports ?? []),
      ...(this.pluginFormats().exports ?? []),
    ];
    return formats.find((candidate) => candidate.format === format);
  }

  protected readonly importFormat = signal<Format>(Format.FormatOpenAPI);
  protected readonly importPath = signal('');
  protected readonly isImporting = signal(false);
  protected readonly importMessage = signal<string | null>(null);
  protected readonly importWarnings = signal<string[]>([]);
  protected readonly importError = signal<string | null>(null);

  protected readonly exportFormat = signal<Format>(Format.FormatOpenAPI);
  /** Writes one document per collection instead of one unified document. */
  protected readonly exportSplit = signal(false);
  protected readonly exportPath = signal('');
  protected readonly isExporting = signal(false);
  protected readonly exportMessage = signal<string | null>(null);
  protected readonly exportPaths = signal<string[]>([]);
  protected readonly exportWarnings = signal<string[]>([]);
  protected readonly exportError = signal<string | null>(null);

  protected readonly importHint = computed(() => {
    const format = this.importFormat();
    if (isPluginFormat(format)) {
      return translate('Path to a {format} document, read by its plugin.', {
        format: this.formatLabel(format),
      });
    }
    switch (format) {
      case Format.FormatBruno:
        return translate('Path to a Bruno collection directory (.bru or OpenCollection YAML).');
      case Format.FormatPostman:
        return translate('Path to a Postman collection JSON file.');
      case Format.FormatYaak:
        return translate('Path to a Yaak JSON export.');
      default:
        return translate('Path to an OpenAPI JSON or YAML file.');
    }
  });

  protected readonly exportHint = computed(() => {
    if (isPluginFormat(this.exportFormat())) {
      return translate('File that receives the {format} document, written by its plugin.', {
        format: this.formatLabel(this.exportFormat()),
      });
    }
    if (this.exportFormat() === Format.FormatBruno) {
      return translate(
        'Directory that receives one folder per collection, with their environments.',
      );
    }
    if (this.exportFormat() === Format.FormatYaak) {
      return this.exportSplit()
        ? translate('Directory that receives one Yaak file per collection, with its environments.')
        : translate('File that receives every collection, with their environments.');
    }
    if (this.exportSplit()) {
      return this.exportFormat() === Format.FormatPostman
        ? translate(
            'Directory that receives one Postman collection per Awake collection, plus environments.',
          )
        : translate('Directory that receives one OpenAPI document per collection.');
    }
    if (this.exportFormat() === Format.FormatPostman) {
      return translate(
        'File that receives the collection. Environments go to a .environments folder beside it.',
      );
    }
    return translate('File that receives the OpenAPI document.');
  });

  constructor() {
    const rootPath = this.workspaceStore.rootPath();
    if (rootPath) {
      this.exportPath.set(`${rootPath}/awake-export`);
      void InteropService.PluginFormats(rootPath)
        .then((formats) => this.pluginFormats.set(formats))
        .catch(() => this.pluginFormats.set({ imports: [], exports: [] }));
    }
  }

  protected readonly importIsDirectory = computed(() => this.importFormat() === Format.FormatBruno);
  /** OpenAPI, Postman and Yaak can split by collection; Bruno always does. */
  protected readonly exportSupportsSplit = computed(
    () => this.exportFormat() !== Format.FormatBruno && !isPluginFormat(this.exportFormat()),
  );
  protected readonly exportIsDirectory = computed(
    () => this.exportFormat() === Format.FormatBruno || this.exportSplit(),
  );

  protected selectImportFormat(format: Format): void {
    this.importFormat.set(format);
  }

  protected inputValue(event: Event): string {
    return (event.target as HTMLInputElement).value;
  }

  /** Opens a folder chooser for Bruno, a file chooser for the other formats. */
  protected async browseImport(): Promise<void> {
    const path = this.importIsDirectory()
      ? await chooseDirectory({
          title: translate('Choose a Bruno collection'),
          buttonText: translate('Import'),
        })
      : await chooseFile({
          title: translate('Choose a {format} document', {
            format: this.formatLabel(this.importFormat()),
          }),
          buttonText: translate('Choose'),
          types: [
            {
              name: translate('API documents'),
              pattern: isPluginFormat(this.importFormat())
                ? extensionPattern(this.pluginFormat(this.importFormat())?.extensions)
                : '*.json;*.yaml;*.yml',
            },
          ],
        });
    if (path) {
      this.importPath.set(path);
      this.importError.set(null);
    }
  }

  /** Opens a folder chooser for a directory export, a save dialog otherwise. */
  protected async browseExport(): Promise<void> {
    const format = this.exportFormat();
    const path = this.exportIsDirectory()
      ? await chooseDirectory({
          title:
            format === Format.FormatBruno
              ? translate('Choose where to write the Bruno collections')
              : translate('Choose where to write the collections'),
          buttonText: translate('Export here'),
        })
      : await chooseSaveFile({
          title: translate('Save the {format} export', { format: this.formatLabel(format) }),
          buttonText: translate('Save'),
          fileName: this.exportFileName(format),
        });
    if (path) {
      this.exportPath.set(path);
      this.exportError.set(null);
    }
  }

  private exportFileName(format: Format): string {
    if (isPluginFormat(format)) {
      return `awake-export${this.pluginFormat(format)?.extensions?.[0] ?? '.txt'}`;
    }
    switch (format) {
      case Format.FormatPostman:
        return 'collection.postman.json';
      case Format.FormatYaak:
        return 'awake.yaak.json';
      default:
        return 'openapi.yaml';
    }
  }

  protected selectExportFormat(format: Format): void {
    this.exportFormat.set(format);
    if (format === Format.FormatBruno || isPluginFormat(format)) {
      // Bruno always writes one directory per collection; a plugin writes
      // one document.
      this.exportSplit.set(false);
    }
  }

  protected setExportSplit(split: boolean): void {
    this.exportSplit.set(split);
    this.exportError.set(null);
  }

  protected async importDocument(): Promise<void> {
    const workspaceRoot = this.workspaceStore.rootPath();
    const sourcePath = this.importPath().trim();
    if (!workspaceRoot || this.isImporting()) {
      return;
    }
    if (sourcePath === '') {
      this.importError.set(translate('Choose the document to import.'));
      return;
    }

    this.isImporting.set(true);
    this.importError.set(null);
    this.importMessage.set(null);
    this.importWarnings.set([]);

    try {
      const result = await InteropService.Import(workspaceRoot, sourcePath, this.importFormat());

      const counts = [
        translate('{count, plural, =1 {{count} request} other {{count} requests}}', {
          count: result.Requests,
        }),
        translate('{count, plural, =1 {{count} collection} other {{count} collections}}', {
          count: result.Collections,
        }),
      ];
      if (result.Environments) {
        counts.push(
          translate('{count, plural, =1 {{count} environment} other {{count} environments}}', {
            count: result.Environments,
          }),
        );
      }
      this.importMessage.set(translate('Imported: {items}.', { items: counts.join(', ') }));
      this.importWarnings.set(result.Warnings ?? []);
      this.importPath.set('');
      notifyCollectionsChanged();
    } catch (error) {
      this.importError.set(describeError(error));
    } finally {
      this.isImporting.set(false);
    }
  }

  protected async exportDocument(): Promise<void> {
    const workspaceRoot = this.workspaceStore.rootPath();
    const destinationPath = this.exportPath().trim();
    if (!workspaceRoot || this.isExporting()) {
      return;
    }
    if (destinationPath === '') {
      this.exportError.set(translate('Choose where to write the export.'));
      return;
    }

    this.isExporting.set(true);
    this.exportError.set(null);
    this.exportMessage.set(null);
    this.exportPaths.set([]);
    this.exportWarnings.set([]);

    try {
      const result = await InteropService.Export(
        workspaceRoot,
        destinationPath,
        this.exportFormat(),
        {
          SplitCollections: this.exportSplit(),
        } as ExportOptions,
      );

      const paths = result.Paths ?? [];
      this.exportPaths.set(paths);
      this.exportWarnings.set(result.Warnings ?? []);
      this.exportMessage.set(
        paths.length === 1
          ? translate('Export written.')
          : translate('{count, plural, other {Export written as {count} files.}}', {
              count: paths.length,
            }),
      );
    } catch (error) {
      this.exportError.set(describeError(error));
    } finally {
      this.isExporting.set(false);
    }
  }
}

function describeError(error: unknown): string {
  if (error instanceof Error) {
    return error.message;
  }
  return String(error);
}
