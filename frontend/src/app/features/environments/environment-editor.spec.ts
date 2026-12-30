const backend = vi.hoisted(() => ({
  shared: { baseUrl: 'https://example.com', token: '' } as Record<string, string>,
  local: { token: 'mine' } as Record<string, string>,
  secretNames: [] as string[],
  failsToStore: false,
  calls: [] as string[],
}));

// The identifiers of the methods, as the generated bindings call them.
vi.mock('@wailsio/runtime', () => ({
  Call: {
    ByID: async (id: number, ...given: unknown[]) => {
      switch (id) {
        case 904810612:
          return {
            Name: 'Production',
            Private: false,
            Shared: {
              Name: 'Production',
              Variables: { ...backend.shared },
              SecretVariables: [...backend.secretNames],
            },
            Local: { Name: '', Variables: { ...backend.local } },
          };
        case 1066246037: {
          const saved = given[3] as {
            Variables: Record<string, string>;
            SecretVariables: string[];
          };
          backend.shared = saved.Variables;
          backend.secretNames = saved.SecretVariables;
          backend.calls.push('save');
          return undefined;
        }
        case 3161276824:
          backend.local = given[3] as Record<string, string>;
          backend.calls.push('save local');
          return undefined;
        case 3324662237:
          backend.calls.push(`store ${given[3]}=${given[4]}`);
          if (backend.failsToStore) {
            throw new Error('keychain locked');
          }
          return undefined;
        case 3690800109:
          return backend.secretNames.map((name) => ({ Name: name, IsSet: !backend.failsToStore }));
        default:
          return undefined;
      }
    },
  },
}));

import { TestBed } from '@angular/core/testing';
import { Configuration } from '@bindings/github.com/awake-client/awake/src/features/workspace/models';
import { WorkspaceStore } from '@core/workspace-store';
import { EnvironmentEditor } from './environment-editor';

async function render() {
  TestBed.inject(WorkspaceStore).open('/workspace', { Name: 'Test' } as Configuration);
  const fixture = TestBed.createComponent(EnvironmentEditor);
  fixture.componentRef.setInput('fileName', 'production');
  const element = fixture.nativeElement as HTMLElement;
  const settle = async () => {
    for (let turn = 0; turn < 5; turn++) {
      await fixture.whenStable();
      await new Promise((resolve) => setTimeout(resolve));
    }
  };
  await settle();
  const click = async (selector: string) => {
    element.querySelector<HTMLButtonElement>(selector)!.click();
    await settle();
  };
  return { fixture, element, click, settle };
}

describe('EnvironmentEditor', () => {
  beforeEach(() => {
    backend.shared = { baseUrl: 'https://example.com', token: '' };
    backend.local = { token: 'mine' };
    backend.secretNames = [];
    backend.failsToStore = false;
    backend.calls = [];
  });
  afterEach(() => localStorage.clear());

  it('moves a local token to the keychain on save, and out of both files', async () => {
    const { element, click } = await render();
    expect(element.textContent).toContain('This name looks like a secret.');

    await click('[aria-label="Make token secret"]');
    expect(backend.calls).toEqual([]);
    await click('.primary-button');

    expect(backend.calls).toEqual(['save', 'save local', 'store token=mine']);
    expect(backend.shared).toEqual({ baseUrl: 'https://example.com' });
    expect(backend.local).toEqual({});
    expect(backend.secretNames).toEqual(['token']);
    expect(element.textContent).toContain('Environment saved.');
  });

  it('keeps the value in its field when the keychain refuses it', async () => {
    backend.failsToStore = true;
    const { element, click } = await render();
    await click('[aria-label="Secret: token"]');
    await click('.primary-button');
    expect(element.querySelector('[role="alert"]')?.textContent).toContain('keychain locked');

    backend.failsToStore = false;
    backend.calls = [];
    await click('.primary-button');
    expect(backend.calls).toContain('store token=mine');
    expect(element.querySelector('[role="alert"]')).toBeNull();
  });

  it('warns when a value git may have kept becomes secret', async () => {
    backend.shared = { token: 'committed' };
    backend.local = {};
    const { element, click } = await render();
    await click('[aria-label="Secret: token"]');
    expect(element.textContent).toContain('This value was in a file git tracks.');
    await click('.primary-button');
    expect(element.textContent).toContain('git still has the old value');
  });
});
