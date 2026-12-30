import { Component, inject } from '@angular/core';
import { LayoutStore } from '@core/layout-store';

/** The layout of the request editor. */
@Component({
  selector: 'app-editor-settings',
  templateUrl: './editor-settings.html',
  styleUrl: './editor-settings.css',
})
export class EditorSettings {
  protected readonly layout = inject(LayoutStore);
}
