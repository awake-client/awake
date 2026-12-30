import { matchingItems } from './bitwarden-search';

const ITEMS = [
  { ID: '1', Name: 'Payment API staging', Username: 'ada', Values: [] },
  { ID: '2', Name: 'Payment API production', Username: 'grace', Values: [] },
];

describe('matchingItems', () => {
  it('matches words in any order, in the name or the username', () => {
    expect(matchingItems(ITEMS, 'staging payment').map((item) => item.ID)).toEqual(['1']);
    expect(matchingItems(ITEMS, 'GRACE').map((item) => item.ID)).toEqual(['2']);
    expect(matchingItems(ITEMS, 'other')).toEqual([]);
  });

  it('keeps every item without a query', () => {
    expect(matchingItems(ITEMS, ' ')).toEqual(ITEMS);
  });
});
