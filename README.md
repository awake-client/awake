# Awake

[![continuous integration](https://github.com/awake-client/awake/actions/workflows/continuous-integration.yml/badge.svg)](https://github.com/awake-client/awake/actions/workflows/continuous-integration.yml)
[![release](https://github.com/awake-client/awake/actions/workflows/release.yml/badge.svg)](https://github.com/awake-client/awake/actions/workflows/release.yml)
[![license: GPLv3](https://img.shields.io/badge/license-GPLv3-blue.svg)](LICENSE)

A git-native API client for macOS, Linux and Windows. Collections, requests and
environments are plain YAML files in a git repository, so a team collaborates
through git instead of a cloud account.

![The request editor, collection tree and a JSON response in Awake](docs/screenshot-light-iss.png)

## Features

- **Files as the source of truth** — one readable YAML file per request, with
  reviewable diffs and ordinary git history.
- **HTTP, SSE and WebSocket** — parameters, headers, basic, bearer, API key and
  OAuth 2 authentication, bodies and request scripts.
- **Environments** — shared variables with local overrides; secret values stay
  in the operating system keychain and never in the repository.
- **Coding agents** — chat with Claude Code or OpenCode to rename requests,
  extract base URLs or change anything else in the workspace, or let agents
  list, send and write requests through the local [MCP server](docs/mcp.md).
- **Import and export** — Bruno, OpenCollection, OpenAPI, Postman and Yaak.
- **Plugins** — hooks, dynamic variables, authentication types, formats,
  commands and response views from git repositories, pinned in `awake.yaml`
  and enabled by each teammate after reviewing their permissions. See
  [docs/plugins.md](docs/plugins.md).
- **Built to stay fast** — virtualized tree, SQLite index, search, command
  palette, request history, light and dark themes.
- **In your language** — English, French, Spanish, Simplified Chinese, Arabic
  and Russian.

## Install

macOS and Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/awake-client/awake/main/install.sh | sh
```

The script downloads the latest release, verifies its SHA-256 checksum, installs
`Awake.app` into `/Applications` (or `~/Applications`) on macOS, and adds the
`awake` binary with an application menu entry on Linux. It takes `--version`,
`--dir`, `--system`, `--no-path` and `--uninstall`; run
`curl -fsSL .../install.sh | sh -s -- --help` for details.

Awake needs GTK4 and WebKitGTK 6.0 on Linux (Ubuntu 24.04+, Debian 13+ or
equivalent).

Windows, in PowerShell:

```powershell
irm https://raw.githubusercontent.com/awake-client/awake/main/install.ps1 | iex
```

The script downloads the latest release, verifies its SHA-256 checksum and
installs `awake.exe` into `%LOCALAPPDATA%\Programs\Awake`, with a Start menu
shortcut and the folder on your user PATH. No administrator rights are needed,
and Awake can update itself there. It takes `-Version`, `-Dir`, `-NoPath`,
`-NoShortcut` and `-Uninstall`; pass them through a script block:
`& ([scriptblock]::Create((irm .../install.ps1))) -Help`. Awake needs Microsoft
Edge WebView2, included in Windows 11 and up-to-date Windows 10.

Manual downloads are available from
[Releases](https://github.com/awake-client/awake/releases). On macOS, open
`awake-darwin-arm64.dmg` (Apple silicon) or `awake-darwin-amd64.dmg` (Intel)
and drag Awake to Applications. The build is ad-hoc signed, not notarized: if
macOS refuses to open it the first time, click Open Anyway in System Settings >
Privacy & Security. On Windows, download
`awake-windows-amd64-installer.exe` for a per-user install (no administrator
rights required), or `awake-windows-amd64.zip` for a portable copy. Every `v*`
tag publishes macOS (`arm64`, `amd64`), Linux (`amd64`, `arm64`) and Windows
(`amd64`) builds.

## Development

Requires Go 1.26+, Node.js 22+ and the
[Wails v3 CLI](https://v3.wails.io) (`go install github.com/wailsapp/wails/v3/cmd/wails3@latest`).

```sh
wails3 task dev     # run with hot reload
wails3 task test    # Go and Angular test suites
wails3 task build   # build for the host platform
wails3 task package # create the platform package
```

## Documentation

- [File format](docs/file-format.md)
- [MCP server](docs/mcp.md)
- [Architecture and conventions](docs/conventions.md)
- [Changelog](CHANGELOG.md)

## Contributing

Contributions are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md), the
[Code of Conduct](CODE_OF_CONDUCT.md), and [SECURITY.md](SECURITY.md) for
reporting vulnerabilities.

## License

GPL-3.0-or-later. See [LICENSE](LICENSE).
