const backend = vi.hoisted(() => ({
  filters: [] as Record<string, string>[],
  entries: [] as Record<string, unknown>[],
}));

// The identifiers of the methods, as the generated bindings call them.
vi.mock('@wailsio/runtime', () => ({
  Call: {
    ByID: async (id: number, ...given: unknown[]) => {
      switch (id) {
        case 367206832: {
          const filter = given[1] as Record<string, string>;
          backend.filters.push(filter);
          return backend.entries.filter(
            (entry) => filter['Origin'] !== 'agent' || entry['Agent'] !== '',
          );
        }
        case 1275273000:
          return { Methods: ['GET'], StatusCodes: [200], Folders: [], Agents: ['claude-code'] };
        default:
          return undefined;
      }
    },
  },
}));

import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { Configuration } from '@bindings/github.com/awake-client/awake/src/features/workspace/models';
import { WorkspaceStore } from '@core/workspace-store';
import { HistoryPanel } from './history-panel';

function entry(id: number, name: string, agent: string) {
  return {
    ID: id,
    RequestPath: `collections/shop/${name}.yaml`,
    RequestName: name,
    Method: 'GET',
    URL: 'https://a.test',
    StatusCode: 200,
    DurationMilliseconds: 1,
    SizeBytes: 1,
    Environment: '',
    ExecutedAt: '2026-12-01T10:00:00Z',
    Agent: agent,
  };
}

async function render() {
  TestBed.inject(WorkspaceStore).open('/workspace', { Name: 'Test' } as Configuration);
  const fixture = TestBed.createComponent(HistoryPanel);
  const element = fixture.nativeElement as HTMLElement;
  const settle = async () => {
    for (let turn = 0; turn < 3; turn++) {
      await fixture.whenStable();
      await new Promise((resolve) => setTimeout(resolve));
    }
  };
  await settle();
  return { element, settle };
}

describe('HistoryPanel', () => {
  beforeEach(() => {
    backend.filters = [];
    backend.entries = [entry(2, 'orders', 'claude-code'), entry(1, 'users', '')];
  });
  afterEach(() => localStorage.clear());

  it('names the agent of a request, and filters in the backend', async () => {
    const { element, settle } = await render();
    const rows = () => [...element.querySelectorAll('.history-row')];
    expect(rows().length).toBe(2);
    expect(rows()[0].querySelector('app-agent-badge')?.textContent).toContain('claude-code');
    expect(rows()[1].querySelector('app-agent-badge')).toBeNull();

    element.querySelector<HTMLButtonElement>('[aria-label="Sender"]')!.click();
    await settle();
    const choice = [...element.querySelectorAll<HTMLElement>('[role="option"]')].find((option) =>
      option.textContent?.includes('Sent by agents'),
    );
    choice!.click();
    await settle();

    expect(backend.filters.at(-1)).toMatchObject({ Origin: 'agent' });
    expect(rows().length).toBe(1);
    // Clearing would delete more than what is on screen.
    expect(element.textContent).not.toContain('Clear history');
    expect(element.textContent).toContain('Clear filters');
  });

  it('opens the execution that was chosen', async () => {
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const { element } = await render();
    element.querySelectorAll<HTMLButtonElement>('.history-row')[1].click();
    expect(navigate).toHaveBeenCalledWith(
      ['/workspace/request', 'collections', 'shop', 'users.yaml'],
      { state: { execution: 1 } },
    );
  });
});
