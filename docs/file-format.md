# File format

Awake stores a workspace as plain YAML files inside a git repository. Files are
the source of truth; the SQLite database is an index that can be rebuilt from
them at any time.

## Workspace layout

```
awake.yaml                      workspace configuration, tracked by git
AGENT.md                        instructions for coding agents, tracked by git
environments/
  development.yaml              shared variables, tracked by git
  development.local.yaml        local overrides, git ignored
collections/
  order.yaml                    order of the collections, optional
  platform/
    collection.yaml             collection metadata
    environments/
      development.yaml          refines the global environment of that name
      development.local.yaml    local overrides, git ignored
    users/
      folder.yaml               folder display name
      list-users.yaml           one file per request
local/                          private collections, same layout, git ignored
.awake/                         index and cache, git ignored
```

The application generates the `.gitignore` entries for `*.local.yaml`,
`local/` and `.awake/` when a workspace is created.

`AGENT.md` describes the workspace conventions to command line coding agents.
The Assistant writes a prefilled copy when the file is missing and asks the
agent to read it before changing the workspace. The file is tracked by git, so
the instructions travel with the workspace.

## Formatting rules

These rules exist to keep git diffs readable and mergeable.

- UTF-8, LF line endings, two-space indentation, one trailing newline.
- No YAML anchors, aliases or tags; they hide content from diffs.
- Canonical key order: `version`, `id`, `name`, then the rest in declaration
  order.
- Entry lists (headers, parameters, variables) use compact flow style, one
  entry per line, so a change touches a single line.
- Comments are preserved on save. Rewriting a file without changing its
  content must produce an empty git diff.

## Workspace configuration

`awake.yaml`:

```yaml
version: 1
id: workspace_01JABCDEF
name: Platform API
mode: team
defaultEnvironment: development
variables:
  apiVersion: v1
git:
  remote: origin
  branch: main
  automaticCommit: true
  automaticPull: true
  automaticPush: true
  synchronizationInterval: 5m
```

- `id` is generated once and never changes. It keys the local history database
  so history survives a move of the workspace directory.
- `mode` is `team` or `personal`. A personal workspace may omit the `git`
  section and stay local.
- `variables` are workspace defaults available to every request.
- `marketplaces` and `plugins` declare the plugins of the workspace, each pinned
  to a commit. See [plugins.md](plugins.md).

## Environments

`environments/development.yaml`:

```yaml
name: Development
variables:
  baseUrl: https://api.dev.example.com
  pageSize: 20
secretVariables:
  - apiToken
```

- `variables` are plain values committed to git.
- `secretVariables` lists names only. Values are stored in the operating system
  keychain under `awake/<workspace id>/<environment name>/<variable name>` and
  are never written to disk.
- A missing secret is reported when a request needs it, and the interface
  prompts for the value.
- `secretReferences` tells where a password manager keeps the value of a
  secret, instead of the keychain. See [below](#secrets-from-a-password-manager).

`environments/development.local.yaml` has the same shape and is git ignored. It
overrides the shared environment on the local machine.

### Secrets from a password manager

```yaml
secretVariables:
  - apiToken
  - clientSecret
secretReferences:
  clientSecret: bitwarden://<item id>/password
```

A reference is not a secret: it is committed, and each member of the team reads
the value with their own account. The name must also be listed in
`secretVariables`. A reference in `<name>.local.yaml` wins, for a value kept in
a personal vault. Awake never falls back to the keychain when a reference cannot
be read.

Awake reads Bitwarden Password Manager through `bw`, its official command line
client, to install separately and sign in to with `bw login`. In the editor of
an environment, **Choose from Bitwarden** lists the items of the vault by name
and writes the reference, which holds the identifier of the item:

| Reference | Value |
| --- | --- |
| `bitwarden://<item id>/password` | password of the login |
| `bitwarden://<item id>/username` | username of the login |
| `bitwarden://<item id>/notes` | notes |
| `bitwarden://<item id>/field/<name>` | custom field; encode special characters, as in `API%20key` |

Awake asks to unlock the vault when a request needs it, with the master password
or through the Bitwarden app (Touch ID, Windows Hello), which must be recent,
open, and have biometric unlock turned on. It asks every time by default;
Settings can keep the vault unlocked for 15 minutes or 4 hours without use,
until Awake quits, or until it is locked. Only the last choice stores the
session, in the keychain of the system. The values read stay in memory until
the vault locks.

- **Approval.** Since a shared file could point to anything in the vault of its
  reader, each reference must be approved once per workspace folder on each
  computer. Choosing a reference in the environment editor approves it. Approvals
  are kept in the user configuration directory, never in the workspace.
- **Reading.** A reference is read only when the request uses it, in a
  placeholder or when a script reads the variable. Listing the variables never
  reads it. A script that reads all variables at once, as in `{ ...variables }`,
  reads every reference.
- **Plugins.** A hook with the `secrets` permission sees the secrets from a
  password manager that the request uses, and no other.

### Private environments

An environment can also be private: it then lives in
`environments/<name>.local.yaml` and has no shared counterpart, so nothing of it
is committed to git. The editor offers both kinds, shared or private, and saving
in the private mode writes the git ignored local file; saving in the shared mode
writes the tracked file and drops the private one.

### Collection environments

A collection can declare its own environments in `<collection>/environments/`,
with the same format. A collection environment refines the global environment
of the same name: its variables win, and the variables it does not define are
inherited from the global one. A collection may also declare an environment
that has no global counterpart. The environment picker offers the global
environments and those of the collection of the open request (or of the
collection whose settings are open), never those of another collection.
Selecting an environment selects it at both levels. Secret values of a
collection environment are stored under `<collection path>:<environment name>`
so they never mix with global ones.

## Variables resolution order

From lowest to highest precedence:

1. workspace defaults (`awake.yaml`);
2. collection variables (`collection.yaml`), then the local overrides of the
   collection (`collection.local.yaml`), which git ignores;
3. global environment, then its local overrides and secrets;
4. collection environment of the same name, then its local overrides and
   secrets; the private file of an environment stands for the environment
   itself, so a private environment has no override layer on top of it.
5. values set by the pre-request script.

### Dynamic variables

Placeholders starting with `$` are generated each time a request is sent, and
each occurrence receives its own value:

| Placeholder | Value |
| --- | --- |
| `{{$uuid}}` | random UUID v4 |
| `{{$timestamp}}` | Unix time in seconds |
| `{{$timestampMs}}` | Unix time in milliseconds |
| `{{$isoTimestamp}}` | current time in ISO 8601, UTC |
| `{{$date}}` | current date, `YYYY-MM-DD` |
| `{{$randomInt}}` | integer between 0 and 1000 |
| `{{$randomHex}}` | 16 hexadecimal characters |

Enabled [plugins](plugins.md) add their own, such as `{{$requestId}}`. A
plugin placeholder is computed once per request, so its occurrences share the
value.

Secret values are resolved lazily when a request is sent: only the secrets its
placeholders use are read, and those of the keychain stay in memory for a
minute. A request with a script or the authentication of a
[plugin](plugins.md), or a plugin hook with the `secrets` permission, may use
any secret of the keychain, so these are then all read, as they are to show
which ones have a value. Referencing an undefined variable is an error, not an
empty string.

## Collections

`collections/platform/collection.yaml`:

```yaml
name: Platform
variables:
  apiVersion: v1
headers:
  - {name: Accept, value: application/json, enabled: true}
authentication:
  type: inherit
documentation: |
  Requests for the platform API.
```

- `headers` are default headers sent with every request below, after the
  request's own headers are applied: a request header with the same name wins.
  A folder's headers win over those of its collection and come after those of
  its parent folders. Disabled headers are not sent.

The directory tree defines nesting. A collection directory without a
`collection.yaml` is valid and inherits the parent metadata. A folder may hold a
`folder.yaml` with a display name, default variables, default headers and its
own authentication; the settings of the closest folder, then of the collection,
apply to the requests below it.

### Order

Without an order, the tree lists folders first, then requests, by name.
Reordering in the tree writes an `order` list of file and directory names:
in `collection.yaml` for the entries of a collection, in `folder.yaml` for the
entries of a folder, and in `order.yaml` at the root of `collections/` or
`local/` for the collections themselves.

```yaml
name: Users
order:
  - list-users.yaml
  - admins
  - create-user.yaml
```

Entries the list leaves out, such as a request added by another teammate,
follow the listed ones in the default order, and names that no longer exist are
ignored. Moving or deleting an entry updates the list of its directory.

## Requests

`collections/platform/users/list-users.yaml`:

```yaml
name: List users
method: GET
url: "{{baseUrl}}/{{apiVersion}}/users"
parameters:
  - {name: page, value: "1", enabled: true}
  - {name: query, value: "", enabled: false}
headers:
  - {name: Accept, value: application/json, enabled: true}
authentication:
  type: inherit
body:
  type: none
documentation: |
  Returns a paginated list of users.
```

### Request fields

| Field | Type | Description |
| --- | --- | --- |
| `name` | string | Display name |
| `method` | string | HTTP method |
| `url` | string | URL template with variables |
| `protocol` | string | `http` (default), `sse` or `websocket` |
| `parameters` | list | Query parameters |
| `headers` | list | Request headers |
| `authentication` | object | Authentication settings or `inherit` |
| `body` | object | Request body |
| `scripts` | object | JavaScript hooks |
| `documentation` | string | Free-form notes |

The editor keeps the query of `url` and `parameters` in sync: a query written
in the URL field is saved as `parameters`, and the parameters are shown in the
URL field. A whole `:name` value stays in `url` as a path parameter.

### Scripts

A request may attach two JavaScript hooks. They run inside the application
with goja, synchronously, and are interrupted after five seconds.

```yaml
scripts:
  preRequest: |
    request.headers["X-Request-Id"] = "abc-123";
    awake.log("sending", request.method, request.url);
  postResponse: |
    awake.test("successful", response.status === 200);
    awake.environment.set("lastUserId", response.json().id);
```

| Field | Description |
| --- | --- |
| `preRequest` | Runs before the request is built. May mutate `request`. |
| `postResponse` | Runs after the response preview is captured. |

The `request` object exposes `method`, `url`, `headers`, `query` and `body`.
Mutating it changes the outgoing request: setting a header or a query
parameter adds it, deleting one removes it. The `response` object exposes
`status`, `statusText`, `headers`, `body`, `encoding` and `duration`, and
`response.json()` parses the body. Repeated headers are joined with `, `, so
read cookies from `response.cookies` (name to value) or
`response.cookieHeader` (`a=1; b=2`, ready for a `Cookie` request header)
rather than from `Set-Cookie`.

The `awake` helper provides:

| Function | Description |
| --- | --- |
| `awake.log(...values)` | Appends a line to the script logs |
| `awake.test(name, value)` | Records an assertion; `value` may be a boolean or a function |
| `awake.getVariable(name)` | Reads a resolved variable |
| `awake.setVariable(name, value)` | Sets a variable for the current request only |
| `awake.environment.get(name)` | Reads a resolved variable |
| `awake.environment.set(name, value)` | Saves a variable in the selected environment |
| `awake.environment.unset(name)` | Removes a variable saved in the selected environment |
| `awake.environments.get(name)` | Opens another environment by file or display name, with its own `get`, `set` and `unset` |
| `awake.collection.setVariable(name, value)` | Saves a variable in the collection of the request |
| `awake.collection.unset(name)` | Removes a variable from the collection of the request |
| `awake.collection.local.setVariable(name, value)` | Saves a variable in the local overrides of the collection, which git ignores |
| `awake.collection.local.unset(name)` | Removes a variable from the local overrides of the collection |
| `awake.runRequest(path, options)` | Runs another saved request before this one and returns its response |

`console.log`, `info`, `debug`, `warn` and `error` also write to the script
logs.

```js
awake.environments.get("Production").set("cookies", response.cookieHeader);
```

`awake.runRequest(path, { timeout })` runs a request of the workspace before the
current one, such as a login whose token the next requests reuse. The path is
the workspace-relative path shown by the tree, for example
`collections/auth/login.yaml`. The call is only available to the pre-request
script and runs synchronously; it returns the same object as `response`, so
`awake.runRequest(path).json()` reads the body. `timeout` bounds that exchange
in milliseconds, up to the timeout chosen in Settings (60 seconds unless
changed), and the five second script timeout pauses while
the nested request runs. The nested exchange never appears in the request
history. A script cannot run the request it is in, nor chain more than one
nested request.

```js
const login = awake.runRequest("collections/auth/login.yaml", { timeout: 2000 });
request.headers["Authorization"] = "Bearer " + login.json().access_token;
```

`awake.setVariable` only applies to that execution. `awake.environment.set`
also saves the value for later requests, in the most specific environment of
the selected name: the collection's one when it declares it, otherwise the
global one. The value goes to the git ignored local overrides file, so tokens
never reach the repository, or to the keychain when the name is a declared
secret. Values that are not strings are stored as JSON. Without a selected
environment, nothing is saved and the response reports it.
`awake.environments.get(name)` follows the same rules for the environment it
opens, looking in the request's collection and in the workspace; its changes
are saved but do not affect the running request.

`awake.collection.setVariable` saves the value in the variables of the
request's collection, keeping the rest of `collection.yaml` and its comments.
Since collections are committed to git, the value is shared with the whole
team; removing a name uses `awake.collection.unset`. To keep a value on this
machine only, store it in the local overrides with
`awake.collection.local.setVariable` and `awake.collection.local.unset`: they
write to the git ignored `collection.local.yaml`, which wins over the shared
collection variables when resolving `{{name}}`, like the local overrides of an
environment. The collection must have been saved once in the interface for the
shared write. A failing script does not abort the request; its error is
reported with the response. Post-response scripts see the response preview
(first 256 KiB), so assertions on a large body only cover that preview.

### Streaming requests

`protocol` selects how Awake talks to the server. It is omitted for ordinary
HTTP requests.

```yaml
name: Deployment events
method: GET
url: "{{baseUrl}}/events"
protocol: sse
```

- `sse` keeps a GET connection open and consumes the `text/event-stream`
  response. Each dispatched event becomes one entry in the event log.
- `websocket` opens a bidirectional connection. The request URL may use
  `ws://` or `wss://`; an `http://` or `https://` URL is converted. A non-empty
  `body.content` is sent as the first text message.
- Streams are live sessions. Their events are kept in memory only and are
  never written to the workspace or the history database.

### Path parameters

A URL placeholder written `:name` takes its value from `pathParameters`. It
stands either as a path segment, `/:name`, or as a whole query value,
`name=:name` followed by `&`, `#` or the end of the URL. The value may hold
variables and is escaped for where it stands, so `a/b` stays one path segment
and `a&b` one query value. A missing value stops the request instead of
sending `:name` as is. The colon must follow a slash or an equals sign, so
`https://`, `:8080` and `?time=12:30` are not placeholders.

```yaml
url: "{{baseUrl}}/articles/:articleId/comments?author=:authorId"
pathParameters:
  - name: articleId
    value: "{{articleId}}"
  - name: authorId
    value: "42"
```

Local overrides of the parameters cover the path parameters too.

### Body types

`none`, `json`, `text`, `xml`, `form-urlencoded`, `multipart`, `binary`.

```yaml
body:
  type: json
  content: |
    {"name": "Ada"}
```

Form bodies, `form-urlencoded` and `multipart`, list their fields instead of
a `content`. Each enabled field is encoded after its variables are resolved,
so a value holding `&` or `=` stays one field. A form written as text by an
earlier version, `a=1&b=2` or one `name: value` per line, is read into fields.

```yaml
body:
  type: form-urlencoded
  fields:
    - name: title
      value: "{{title}}"
      enabled: true
    - name: draft
      value: "yes"
      enabled: false
```

Binary bodies reference a file relative to the request file. Files above the
configured inline limit are never embedded in YAML.

### Authentication types

`inherit`, `none`, `basic`, `bearer`, `apiKey`, `oauth2`, and
`plugin:<plugin id>/<type>` for an authentication a [plugin](plugins.md)
provides. Its values go in `fields`, under the keys its manifest declares:

```yaml
authentication:
  type: plugin:hmac-signer/hmac
  fields:
    keyId: "{{keyId}}"
```

A request with no `authentication` section, or with the `inherit` type, uses
the authentication of its closest folder that defines one, then of its
collection. A folder itself can inherit, or omit its `authentication` section
to pass the parent one through. A scope that defines its own authentication,
including `none`, replaces the inherited one.

```yaml
authentication:
  type: apiKey
  key: X-Api-Key
  value: "{{apiToken}}"
  location: header
```

OAuth2 stores client configuration in the YAML but keeps tokens out of the
workspace: they stay in memory for the session. Supported grants:
authorization code with PKCE, client credentials and resource owner password.

```yaml
authentication:
  type: oauth2
  grantType: authorizationCode
  authorizationUrl: "{{identityUrl}}/authorize"
  tokenUrl: "{{identityUrl}}/token"
  clientId: "{{clientId}}"
  clientSecret: "{{clientSecret}}"
  scopes: [read, write]
  redirectUrl: http://127.0.0.1:53682/callback
  audience: https://api.example.com
```

### Environment controlled authentication

Two variables are reserved in every scope, including environments: `authType`
and `grantType`. When an environment defines them, they choose how its requests
authenticate, without editing the request file. The credential fields stay in
the request and read ordinary variables as usual.

```yaml
# environments/production.yaml
name: Production
variables:
  authType: oauth2
  grantType: client_credentials
  tokenUrl: "{{identityUrl}}/token"
  clientId: production-client
  clientSecret: "{{clientSecret}}"
```

```yaml
# the request keeps its credential layout, whatever the environment
authentication:
  type: none
  tokenUrl: "{{tokenUrl}}"
  clientId: "{{clientId}}"
  clientSecret: "{{clientSecret}}"
```

`authType` accepts `none`, `basic`, `bearer`, `apiKey` (also written `apikey`)
and `oauth2`. `grantType` accepts `authorizationCode`,
`clientCredentials` (also `client_credential`) and `password` (also
`resource_owner_password_credentials`). A value outside these lists fails the
request with an error naming the variable. The environment closest to the
request wins, following the usual resolution order; a pre-request script runs
after this choice and may still adjust the request.

| Field | Description |
| --- | --- |
| `grantType` | `authorizationCode` or `clientCredentials` |
| `authorizationUrl` | Browser page of the authorization code flow |
| `tokenUrl` | Token endpoint |
| `clientId` | Client identifier |
| `clientSecret` | Secret value or `{{secretVariable}}` reference |
| `scopes` | Requested scopes |
| `redirectUrl` | Loopback callback; an empty value picks a free port |
| `audience` | Optional audience parameter |

The authorization code flow opens the default browser and listens on a
loopback address for the callback. Its access token stays in memory for the
session and is refreshed with the refresh token when one is returned. Tokens
are never written to the workspace or to request history.

## Editor schemas

Awake writes a JSON schema for each kind of file to `.vscode/awake/` and
associates them in `.vscode/settings.json` under `yaml.schemas`, when a
workspace is created or opened. Editors using the YAML language server, such
as VS Code and Cursor with the YAML extension, then validate and complete the
files by hand. These associations take precedence over the public SchemaStore
catalog, whose unrelated `**/collections/*/*.yaml` pattern would otherwise
claim requests. Files are rewritten only when they change; a settings file with
comments is left untouched, and its associations must then be added by hand.

## Private requests and local overlays

- A private collection lives in `local/` with the same layout as
  `collections/`. It is ignored by git and only visible on the local machine.
- Local environment files override shared values without changing tracked
  files; a private environment is one that only has such a local file, so no
  tracked environment goes with it.
- A request may have local overrides in `<name>.local.yaml`, next to it and
  git ignored. Each section present replaces the shared one when the request
  is sent, even when empty; an absent section keeps the shared one. Moving or
  deleting the request carries the overrides with it.

```yaml
# collections/platform/users/list.local.yaml
parameters:
  - name: page
    value: "2"
    enabled: true
body:
  type: json
  content: '{"debug": true}'
```

## Merge rules

Identity is the file path. Renaming a request is a move, not an edit.

When a merge involves both sides:

- maps (variables, workspace configuration) merge per key;
- request lists merge per entry, keyed by `name`; a removed entry stays removed
  unless the other side modified it;
- the same key modified with different values is a conflict and requires an
  explicit choice;
- added entries from both sides are combined, preserving each side's order;
- documentation fields merge as text and fall back to a three-way text merge.

Conflicts are presented per file with base, local and incoming versions, and
can be resolved field by field or by keeping one side entirely.

## Versioning

`version` is an integer. The application refuses to open a workspace with a
newer version than it supports, and migrates older versions on open after
creating a backup commit.
