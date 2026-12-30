import { ItemSummary } from '@bindings/github.com/awake-client/awake/src/features/bitwarden/models';

/** Keeps the items whose name or username holds every word of the query. */
export function matchingItems(items: ItemSummary[], query: string): ItemSummary[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  return items.filter((item) => {
    const text = `${item.Name} ${item.Username}`.toLowerCase();
    return words.every((word) => text.includes(word));
  });
}
