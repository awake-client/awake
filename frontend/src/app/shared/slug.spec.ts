import { slugify } from './slug';

describe('slugify', () => {
  it.each([
    ['Production', 'production'],
    ['Pré-prod EU', 'pre-prod-eu'],
    ['  Staging (v2) / Paris  ', 'staging-v2-paris'],
    ['Développement local', 'developpement-local'],
    ['Мой тест', 'мой-тест'],
    ['生产 环境', '生产-环境'],
    ['بيئة الإنتاج', 'بيئة-الإنتاج'],
    ['***', ''],
  ])('turns %s into %s', (name, expected) => {
    expect(slugify(name)).toBe(expected);
  });
});
