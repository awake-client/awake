# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.12.0] - 2026-12-30

### Added

- A secret can refer to a password manager with `secretReferences`, so a team
  shares where a value is rather than the value. Each reference is approved
  once per workspace on each computer, and read only when a request or a script
  uses it.
- Secrets can be read from Bitwarden Password Manager, through its command line
  client, `bw`. Awake asks to unlock the vault when a request needs it, with the
  master password or the Bitwarden app: every time, or as often as chosen in
  Settings. The environment editor lists the items by name to choose one.
- A request can be copied as a `fetch` call for the console of a browser, or as
  a Node.js script, in addition to cURL. Placeholders can take the place of the
  tokens and credentials, to share the copy.
- The interface is available in French, Spanish, Simplified Chinese, Arabic and
  Russian, besides English. It follows the language of the computer; Settings ›
  Appearance and the first launch let you choose another one. Arabic is laid out
  from right to left, and dates follow the language.
- The history can be searched by text and filtered by method, folder, status,
  date and sender, over all its entries. Opening a result shows that execution.
- Requests sent by an agent through the MCP server carry the name of the agent
  in the history. The list follows them while it is open.
- Collections can be imported from and exported to Yaak, with their folders,
  environments, headers and authentication. What the other application does not
  support, such as gRPC requests or encrypted values, is listed afterwards.

### Changed

- Imported folders keep their name and their documentation, and exports use the
  name of a folder rather than that of its directory.
- Hovering the URL of a request shows the value of each `:name` placeholder.
- The lists of scopes, locations and assistant models can be searched, and
  follow the theme.
- The response has no close button anymore: sending again replaces it.
- The menu of the collection tree no longer has Move up and Move down: drag a row,
  or press Alt with an arrow key.
- The variables and secrets of an environment are one list. The lock of a
  variable moves its value to the keychain when the environment is saved, along
  with its local override; opening the lock never writes the secret in the file.
- The bar that saves, clones or deletes an environment stays in view.
- The settings open as a page over the workspace, sorted in categories:
  Appearance, Request editor, Sending and Bitwarden.
- Sending a request reads only the secrets it uses from the keychain, and
  keeps them in memory for a minute. Every secret is still read when the
  request has a script, uses the authentication of a plugin, or when a plugin
  hook has the `secrets` permission, since those may use any of them.

### Fixed

- Collections, requests and environments can be named in any alphabet. Names
  without a Latin letter or a digit were refused.
- The macOS icon follows the system grid, so macOS 26 no longer shrinks it onto
  a gray tile.
- On macOS 15 and later, a right click on the title bar no longer opens the
  menu of the native toolbar.
- The check of a checkbox can be read on light accent colors.
- The script editor no longer suggests the wrong names inside a string when the
  computer is busy.

## [0.11.2] - 2026-12-26

### Added

- A guided setup on first launch: it picks the appearance, creates the first
  workspace in a suggested folder (with a git repository and an optional
  remote) or clones a team workspace, then offers to import collections.
  Bruno and Postman are detected on the computer; the Bruno collections
  opened recently are listed, ready to import, and Postman collections and
  environments are downloaded with an API key that is used once and never
  saved. The workspace picker links back to the setup.
- Hovering the response time shows the network time, split between the headers
  and the body, and the time Awake took to deserialize the body.

### Fixed

- The sync status in the footer read "now ago"; it now reads "Just now",
  then "5 min ago".
- The shortcuts in the collection menu were hard to read on the highlighted
  and disabled entries.

## [0.11.1] - 2026-12-06

### Added

- An install script for Windows:
  `irm https://raw.githubusercontent.com/awake-client/awake/main/install.ps1 | iex`
  installs Awake for the current user, without administrator rights, with a
  Start menu shortcut and the `awake` command on the PATH. It takes
  `-Version`, `-Dir`, `-NoPath`, `-NoShortcut` and `-Uninstall`.
- Settings, opened from the gear in the sidebar footer, gather the theme,
  now chosen from previews, and the layout of the request editor.
- Settings hold how requests are sent on this computer: the timeout of an
  exchange, 60 seconds by default and up to an hour, and whether TLS
  certificates are verified. Turning verification off accepts self-signed
  certificates of local and test servers, for HTTP, server-sent events and
  WebSocket. A refused certificate now points to that setting.
- A compact layout for small screens, turned on from Settings: the method,
  URL, copy and save actions and Send share one bar across the editor, the
  request name and path are hidden, and the response always sits beside the
  request, with underlined tabs.

## [0.11.0] - 2026-12-06

### Added

- Plugins extend Awake from git repositories: hooks run before and after each
  request, dynamic variables, authentication types that sign the final
  request, import and export formats, command palette commands, response
  viewers and request tabs. Open Plugins in the sidebar to browse marketplaces,
  which are git repositories listing plugins, or to install a plugin from its
  repository. See [docs/plugins.md](docs/plugins.md).
- An installed plugin is pinned to one commit in `awake.yaml`, so the team
  shares the same version through git. It only runs once each teammate has
  reviewed and enabled that commit and its permissions on their own computer;
  an update or a new permission asks again. Secret settings of plugins stay
  in the keychain.
- Plugins run isolated, without modules, file system or network unless they
  ask for it, and their views render in a sandboxed frame that cannot reach
  the application.
- Nine more themes in the theme menu, each with a preview: Paper, Lagoon,
  Lilac and High contrast in light; Midnight, Graphite, Forest, Plum and High
  contrast in dark. Paper, Graphite and both High contrast themes are flat,
  without gradients. The two existing themes are now named Dawn and Dusk.

### Changed

- The environment button in the title bar no longer shows a dot before the
  environment name.

## [0.10.1] - 2026-11-23

### Fixed

- The line showing where a dragged request, folder or collection lands in the
  tree is straight, instead of bending with the rounded corners of the row.

## [0.10.0] - 2026-11-23

### Added

- Requests, folders and collections can be reordered by dragging them onto
  the upper or lower edge of another row, or with Move up and Move down in
  their menu (Alt+↑ and Alt+↓). The order is saved in the collection and
  folder files, so it is shared through git; private collections keep theirs
  on this computer.
- Coding agents can delete a request through the MCP server with
  `delete_request`. Folders and collections stay out of their reach.

### Fixed

- On Windows, the restore button of a maximized window shows two overlapping
  windows with sharp lines, like the system one.

## [0.9.3] - 2026-11-23

### Changed

- A request that could not be sent says why in plain words: host not found,
  network unreachable, connection refused, timeout, certificate problem,
  connection closed or invalid URL. The original error stays under Technical
  details.
- The sync status in the sidebar uses shorter labels, such as "Off",
  "Conflicts" or "5 min ago".

### Fixed

- Switching tabs while a request is on its way no longer leaves the spinner on
  another request, and the response lands in the tab of the request that sent
  it.
- On a narrow window, the response tabs and the close button stay together on
  the right when the status line wraps.

## [0.9.2] - 2026-11-20

### Added

- Search the response body with ⌘F on macOS, Ctrl+F on Windows and Linux. The
  search bar counts the matches and steps through them with Enter and
  Shift+Enter; the shortcut also searches a request body or script while one
  of them has the focus.
- Each response header has a button copying its value, and the values can be
  selected with the mouse.
- Awake warns when a local override drifts from the shared request it
  replaces. A JSON body is checked against the structure of the shared one:
  keys missing, added or holding another kind of value are listed with their
  path, and a variable written as a bare value matches anything. Query
  parameters and form fields are compared by name. The Local switch shows the
  warning, and the list sits above the override.
- A spinner fills the response pane while a request is on its way.
- Request scripts can store variables in the collection of a request with
  `awake.collection.setVariable` and remove them with
  `awake.collection.unset`. Unlike `awake.setVariable`, the value is saved in
  `collection.yaml` and shared with the team through git.
  `awake.collection.local.setVariable` keeps the value on this machine in the
  git ignored `collection.local.yaml`, which wins over the shared collection
  variables when resolving `{{name}}`.
- macOS releases also ship as a disk image, `awake-darwin-<arch>.dmg`, to drag
  Awake to Applications. The zip archives stay for the installer script and
  in-app updates.

### Changed

- Updates are checked from within the application instead of a separate
  window. Awake looks for one quietly a few seconds after it starts and shows
  a hint in the sidebar when one is out; the update dialog lists what changed
  in every version since the running one and installs nothing until it is
  confirmed. It then follows the download and asks before restarting, warning
  about requests with unsaved changes.
- When Awake cannot replace itself, such as an installation in Program Files
  or `/usr/local/bin` that the account cannot write to, the update dialog says
  so and links to the release page instead of failing during the installation.
- The WebSocket and server-sent events panel is redesigned: its toolbar stays
  on one line at every width and shows the connection state with a dot,
  events are listed as plain rows with an icon for their direction, and the
  empty states sit in the middle of the panel.
- The environment picker no longer offers "No environment".
- An empty local override of the parameters or the body just reads "No local
  override"; the Local switch explains where overrides are kept.
- The handle resizing the sidebar and the response pane is a thin line with a
  grip, shown after a short hover, instead of a bright bar.
- Release notes on GitHub are the changelog section of the version instead of
  a generated list of commits.

### Fixed

- Copying a request as `curl` no longer fails with "The request is not allowed
  by the user agent"; every copy button uses the clipboard of the system.
- Switching a request body between its shared and local versions no longer
  leaves the cursor floating above the first line on macOS.
- Creating a git repository and talking to a coding agent no longer flash an
  empty console window over the application on Windows.
- Updating from within the application works on Linux: the release archive
  also carries the icon and desktop entry, which the updater refused.

## [0.9.1] - 2026-11-18

### Added

- Folders can be hidden from the tree, like collections.
- Tabs can be pinned from their menu.

### Fixed

- Ctrl+Enter sends the request without inserting a line in the body.
- The collection tree keeps its scroll position when it reloads.
- Secrets refresh after a change, writes to private environments land in
  their local file, and the macOS window controls sit in their place.

## [0.9.0] - 2026-11-13

### Added

- `awake mcp` serves a workspace to coding agents such as Claude Code over
  the Model Context Protocol, locally over stdio: they list, read, send,
  create and update requests, without ever seeing secret values. The
  Assistant page shows the command registering it and a switch turning it off
  for a workspace on this computer.
- Collections get, inspect and share OAuth 2 tokens, with a viewer that
  decodes JWTs.
- Environment controlled authentication picks `authType` and `grantType` from
  a selector.
- The environment dialog saves with Ctrl+S.
- Tabs whose settings are in use, such as a body or scripts, are marked with a
  dot.
- Double clicking a folder or a collection opens its settings, and clicking a
  collection again folds it.

## [0.8.0] - 2026-11-10

### Added

- The request editor copies the request as a `curl` command, with its
  variables, headers, authentication and body resolved as sending would.
- A context that offers a single environment selects it automatically, instead
  of leaving the request without one.

### Changed

- The eye button shows the hidden collections dimmed in the tree instead of
  bringing them back, and the row menu of a dimmed collection unhides it.

### Fixed

- Choosing "No environment" after switching context keeps that choice instead
  of selecting the default environment again.

## [0.7.0] - 2026-11-10

### Added

- The pre-request script editor completes the request paths of the workspace
  inside `awake.runRequest("…")`, so the path no longer has to be typed from
  memory. The members of `awake` keep completing as before.
- The row menu of a request copies its workspace-relative path, such as
  `collections/auth/login.yaml`, ready to paste in a script.

### Fixed

- Creating an environment from the environment picker while a request is open
  preselects the scope of that request's collection, instead of Global.

### Changed

- The Scripts tab no longer shows the help paragraph above its editors.
- The environment dropdown is 30 pixels wider, so environment names are less
  often truncated.

## [0.6.0] - 2026-11-10

### Added

- A pre-request script can run another saved request with
  `awake.runRequest("collections/auth/login.yaml", { timeout: 2000 })`, for
  example to log in and reuse the token. The response comes back synchronously,
  with the same fields as `response`, and the nested exchange stays out of the
  request history.

### Fixed

- The hidden collections button of the tree header brings every hidden
  collection back at once, instead of opening a menu to reveal them one by one.

### Changed

- On Windows the title bar is drawn by the application: it follows the light or
  dark theme chosen in Awake and draws its own minimize, maximize and close
  buttons. The native bar could only follow the system theme, set at startup.
- The collection tree scrolls with the wheel or the trackpad without showing a
  scrollbar.

## [0.5.1] - 2026-11-10

### Added

- Workspace tools (Assistant, Environments, History, Git, Import / Export) are
  grouped in a Tools menu at the bottom of the sidebar.

### Fixed

- The body editor no longer scrolls twice: the code editor keeps its own
  scrollbar instead of also scrolling the tab panel.

### Changed

- Scrollbars use the native Windows look instead of the thin custom bars,
  which were harder to grab.

## [0.5.0] - 2026-11-10

### Added

- A request opened from the search palette, the history or a tab unfolds its
  folder in the collection tree, so it is also visible there.
- Default headers per collection and folder, edited in a new Headers tab. They
  are sent with every request below, and a request header of the same name
  wins; a folder's headers win over those of its collection.

## [0.4.0] - 2026-11-10

### Added

- Environment picker search, name sorting and pinned environments: pins stay
  first in the list and are remembered per workspace on this computer.
- Environment controlled authentication: the reserved `authType` and
  `grantType` variables choose how a request authenticates, so one request can
  switch between none, basic, bearer, API key and OAuth 2, and between OAuth 2
  grants, across environments.

### Fixed

- The environment editor stays open when the page behind it is clicked; only
  its close button or the Escape key closes it.
- Password and client secret fields show a value that references a variable
  instead of masking it, including while the reference is being typed.

## [0.3.0] - 2026-11-10

### Added

- Git-native workspaces: collections, requests and environments stored as plain
  YAML files with reviewable diffs and ordinary git history.
- HTTP, SSE and WebSocket requests with parameters, headers, bodies, request
  scripts, and basic, bearer, API key and OAuth 2 authentication.
- Shared environments with local overrides; secret values are stored in the
  operating system keychain.
- Private environments: an environment can live in a git ignored local file
  instead of a shared one, with editor, picker and secrets handling.
- Coding-agent integration for Claude Code and OpenCode.
- Import and export for Bruno, OpenCollection, OpenAPI and Postman.
- Virtualized collection tree, SQLite index, search, command palette, request
  history, and light and dark themes.
- Hiding a collection from the tree, with a menu to display the hidden ones again.
- Folder level configuration: a settings page per folder like the collections,
  reachable from the folder menu, with its own variables and authentication.
- Requests automatically inherit the authentication of their closest folder,
  then of their collection, even when their file omits the `authentication`
  section; the editor shows the inherited credentials and where they come from.
- In-app update checker backed by GitHub Releases.
- macOS and Linux installers, plus a Windows NSIS installer and portable archive.

### Fixed

- Folder settings open for folders created outside Awake, such as imported ones
  without a `folder.yaml`: they start empty, named after their directory, and
  saving writes the metadata file.
- Importing an OpenCollection whose OAuth 2 password flow nests its client and
  resource owner credentials now keeps them, so Keycloak-style collections no
  longer fail with `domain: invalid collection`.
- Requests inside a folder keep the environments of their collection: the
  picker offers them and the title bar keeps the selected one, instead of
  showing "No environment". Scripts writing environment variables find the
  collection environment from a request in one of its folders.

[Unreleased]: https://github.com/awake-client/awake/compare/v0.12.0...HEAD
[0.12.0]: https://github.com/awake-client/awake/compare/v0.11.2...v0.12.0
[0.11.2]: https://github.com/awake-client/awake/compare/v0.11.1...v0.11.2
[0.11.1]: https://github.com/awake-client/awake/compare/v0.11.0...v0.11.1
[0.11.0]: https://github.com/awake-client/awake/compare/v0.10.1...v0.11.0
[0.10.1]: https://github.com/awake-client/awake/compare/v0.10.0...v0.10.1
[0.10.0]: https://github.com/awake-client/awake/compare/v0.9.3...v0.10.0
[0.9.3]: https://github.com/awake-client/awake/compare/v0.9.2...v0.9.3
[0.9.2]: https://github.com/awake-client/awake/compare/v0.9.1...v0.9.2
[0.9.1]: https://github.com/awake-client/awake/compare/v0.9.0...v0.9.1
[0.9.0]: https://github.com/awake-client/awake/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/awake-client/awake/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/awake-client/awake/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/awake-client/awake/compare/v0.5.1...v0.6.0
[0.5.1]: https://github.com/awake-client/awake/compare/v0.5.0...v0.5.1
[0.5.0]: https://github.com/awake-client/awake/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/awake-client/awake/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/awake-client/awake/compare/v0.2.3...v0.3.0
