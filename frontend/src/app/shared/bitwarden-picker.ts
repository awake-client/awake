import { Component, ElementRef, computed, effect, inject, signal, viewChild } from '@angular/core';
import {
  ItemSummary,
  ItemValue,
} from '@bindings/github.com/awake-client/awake/src/features/bitwarden/models';
import { Bitwarden, describeVaultError } from '@core/bitwarden';
import { matchingItems } from './bitwarden-search';
import { Icon } from './icon';
import { isSecretReference } from './secret-reference';

/** More results than this are not read: the user types a more precise search. */
const SHOWN_ITEMS = 50;

/**
 * Chooses a value of the Bitwarden vault: an item, then one of its values. It
 * only receives names, never the secrets. A reference can also be pasted, for
 * instance when a teammate sent it.
 */
@Component({
  selector: 'app-bitwarden-picker',
  imports: [Icon],
  templateUrl: './bitwarden-picker.html',
  styleUrl: './bitwarden-picker.css',
})
export class BitwardenPicker {
  protected readonly bitwarden = inject(Bitwarden);
  protected readonly items = signal<ItemSummary[] | null>(null);
  protected readonly errorMessage = signal<string | null>(null);
  protected readonly query = signal('');
  protected readonly opened = signal<string | null>(null);
  protected readonly pasted = signal('');
  protected readonly pastedIsValid = computed(() => isSecretReference(this.pasted().trim()));
  private readonly matches = computed(() => matchingItems(this.items() ?? [], this.query()));
  protected readonly shown = computed(() => this.matches().slice(0, SHOWN_ITEMS));
  protected readonly hiddenCount = computed(() => this.matches().length - this.shown().length);
  private readonly dialog = viewChild.required<ElementRef<HTMLDialogElement>>('dialog');
  private readonly search = viewChild<ElementRef<HTMLInputElement>>('search');

  constructor() {
    effect(() => {
      const isChoosing = this.bitwarden.isChoosing() !== null;
      const dialog = this.dialog().nativeElement;
      this.items.set(null);
      this.query.set('');
      this.opened.set(null);
      this.pasted.set('');
      if (isChoosing && !dialog.open) {
        dialog.showModal();
        void this.load();
      } else if (!isChoosing && dialog.open) {
        dialog.close();
      }
    });
  }

  protected inputValue(event: Event): string {
    return (event.target as HTMLInputElement).value;
  }

  protected async load(): Promise<void> {
    const asked = this.bitwarden.isChoosing();
    this.errorMessage.set(null);
    try {
      const items = await this.bitwarden.items();
      if (this.bitwarden.isChoosing() === asked) {
        this.items.set(items);
        setTimeout(() => this.search()?.nativeElement.focus());
      }
    } catch (error) {
      if (this.bitwarden.isChoosing() === asked) {
        this.errorMessage.set(describeVaultError(error));
      }
    }
  }

  protected toggle(item: ItemSummary): void {
    this.opened.update((opened) => (opened === item.ID ? null : item.ID));
  }

  protected choose(item: ItemSummary, value: ItemValue): void {
    this.bitwarden.choice({ reference: value.Reference, label: `${item.Name} · ${value.Label}` });
  }

  protected usePasted(): void {
    if (this.pastedIsValid()) {
      this.bitwarden.choice({ reference: this.pasted().trim(), label: '' });
    }
  }

  protected cancel(): void {
    this.bitwarden.choice(null);
  }
}
