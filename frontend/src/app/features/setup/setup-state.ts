import { ImportResult } from '@bindings/github.com/awake-client/awake/src/features/interop/models';

const SETUP_DONE_KEY = 'awake.setupDone';

/**
 * Whether Awake runs for the first time on this computer: the setup was
 * never finished or skipped, and no workspace was ever opened.
 */
export function isFirstLaunch(hasOpenedWorkspaces: boolean): boolean {
  if (hasOpenedWorkspaces) {
    return false;
  }
  try {
    return localStorage.getItem(SETUP_DONE_KEY) === null;
  } catch {
    return false;
  }
}

/** Remembers that the setup ran, so it does not come back at every launch. */
export function markSetupDone(): void {
  try {
    localStorage.setItem(SETUP_DONE_KEY, new Date().toISOString());
  } catch {
    // The setup may show again next time; nothing else depends on it.
  }
}

/**
 * The name of a repository from its URL, to name the folder of a clone:
 * `git@github.com:team/platform-api.git` gives `platform-api`.
 */
export function repositoryName(url: string): string {
  const path = url
    .trim()
    .replace(/[?#].*$/, '')
    .replace(/[/\\]+$/, '');
  const last = path.split(/[/\\:]/).pop() ?? '';
  return last.replace(/\.git$/i, '');
}

/** The outcome of one source the setup imported. */
export interface ImportOutcome {
  label: string;
  result?: ImportResult;
  error?: string;
}

/** What the setup imported, in total, for the last step. */
export interface ImportSummary {
  collections: number;
  requests: number;
  environments: number;
  warnings: string[];
  failures: { label: string; error: string }[];
}

export function summarizeImports(outcomes: ImportOutcome[]): ImportSummary {
  const summary: ImportSummary = {
    collections: 0,
    requests: 0,
    environments: 0,
    warnings: [],
    failures: [],
  };
  for (const outcome of outcomes) {
    if (outcome.error !== undefined) {
      summary.failures.push({ label: outcome.label, error: outcome.error });
    }
    if (outcome.result) {
      summary.collections += outcome.result.Collections;
      summary.requests += outcome.result.Requests;
      summary.environments += outcome.result.Environments;
      summary.warnings.push(
        ...(outcome.result.Warnings ?? []).map((warning) => `${outcome.label}: ${warning}`),
      );
    }
  }
  return summary;
}

/** "1 collection", "3 requests": a count with its noun. */
export function plural(count: number, noun: string): string {
  return `${count} ${noun}${count === 1 ? '' : 's'}`;
}
