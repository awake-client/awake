import { Routes } from '@angular/router';
import { workspaceOpenGuard } from '@core/workspace-guard';

export const routes: Routes = [
  {
    path: '',
    pathMatch: 'full',
    loadComponent: () =>
      import('@features/workspace/workspace-picker').then((module) => module.WorkspacePicker),
  },
  {
    path: 'setup',
    loadComponent: () =>
      import('@features/setup/first-run-setup').then((module) => module.FirstRunSetup),
  },
  {
    path: 'workspace',
    canActivate: [workspaceOpenGuard],
    loadComponent: () =>
      import('@features/workspace-shell/workspace-shell').then((module) => module.WorkspaceShell),
    children: [
      {
        path: '',
        loadComponent: () =>
          import('@features/workspace-shell/workspace-welcome').then(
            (module) => module.WorkspaceWelcome,
          ),
      },
      {
        path: 'request',
        children: [
          {
            path: '**',
            loadComponent: () =>
              import('@features/request-editor/request-editor').then(
                (module) => module.RequestEditor,
              ),
          },
        ],
      },
      {
        path: 'history',
        loadComponent: () =>
          import('@features/history/history-panel').then((module) => module.HistoryPanel),
      },
      {
        path: 'git',
        loadComponent: () => import('@features/git/git-panel').then((module) => module.GitPanel),
      },
      {
        path: 'plugins',
        loadComponent: () =>
          import('@features/plugins/plugins-panel').then((module) => module.PluginsPanel),
      },
      {
        path: 'interop',
        loadComponent: () =>
          import('@features/interop/interop-panel').then((module) => module.InteropPanel),
      },
      {
        path: 'collection',
        children: [
          {
            path: '**',
            loadComponent: () =>
              import('@features/collection-settings/collection-settings').then(
                (module) => module.CollectionSettings,
              ),
          },
        ],
      },
      {
        path: 'assistant',
        loadComponent: () =>
          import('@features/assistant/assistant-panel').then((module) => module.AssistantPanel),
      },
      {
        path: 'environments',
        loadComponent: () =>
          import('@features/environments/environments-panel').then(
            (module) => module.EnvironmentsPanel,
          ),
      },
    ],
  },
  { path: '**', redirectTo: '' },
];
