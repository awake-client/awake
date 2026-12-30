import { NgTemplateOutlet } from '@angular/common';
import {
  Component,
  DestroyRef,
  ElementRef,
  computed,
  effect,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import * as CollectionsService from '@bindings/github.com/awake-client/awake/src/features/collections/service';
import * as HistoryService from '@bindings/github.com/awake-client/awake/src/features/history/service';
import * as SecretsService from '@bindings/github.com/awake-client/awake/src/features/secrets/service';
import * as HTTPClientService from '@bindings/github.com/awake-client/awake/src/features/httpclient/service';
import {
  Chunk,
  CopyFormat,
  Response as HTTPResponse,
} from '@bindings/github.com/awake-client/awake/src/features/httpclient/models';
import {
  Authentication,
  AuthenticationType,
  Body,
  BodyType,
  Header,
  OAuth2GrantType,
  Parameter,
  PathParameter,
  RequestOverride,
  Protocol,
  Request,
  ScriptOutcome,
} from '@bindings/github.com/awake-client/awake/src/domain/models';
import { Bitwarden } from '@core/bitwarden';
import { CopyPreferences } from '@core/copy-preferences';
import { EnvironmentStore } from '@core/environment-store';
import { OAuth2Actions } from '../oauth2/oauth2-actions';
import {
  COLLECTIONS_CHANGED_EVENT,
  CollectionsChange,
  notifyCollectionsChanged,
} from '@core/collection-events';
import { LayoutStore, RESPONSE_RATIO } from '@core/layout-store';
import { StashedEditorState, TabsStore } from '@core/tabs-store';
import { Shortcuts } from '@core/shortcuts';
import { emptyBody, isFormBody, parseFormContent } from '@shared/form-body';
import {
  pathParameterNames,
  replaceUrlPlaceholders,
  urlPlaceholders,
} from '@shared/path-parameters';
import {
  composeUrlQuery,
  mergeUrlParameters,
  parseUrlQuery,
  singleLineUrl,
} from '@shared/url-query';
import { unapprovedReferences } from '@shared/secret-reference';
import { VariableStore } from '@core/variable-store';
import { WorkspaceStore } from '@core/workspace-store';
import { AuthEditor, describeAuthentication } from '@shared/auth-editor';
import { CodeEditor, CodeLanguage, prettyJson } from '@shared/code-editor';
import { DocumentationEditor } from '@shared/documentation-editor';
import { DriftNotice } from './drift-notice';
import { bodyDrift, parameterDrift } from './override-drift';
import { describeResponseTiming } from './response-timing';
import { describeSendFailure } from './send-failure';
import { looksLikeMarkup, prettyMarkup } from '@shared/markup-format';
import { ResizeHandle } from '@shared/resize-handle';
import { applyEnvironmentAuthentication } from '@shared/environment-authentication';
import { EmptyState } from '@shared/empty-state';
import { Icon, IconName } from '@shared/icon';
import { VariableInput } from '@shared/variable-input';
import { RequestHistory } from './request-history/request-history';
import { StreamPanel } from './stream-panel/stream-panel';
import { copyText } from '@core/clipboard';
import { ViewItem } from '@bindings/github.com/awake-client/awake/src/features/plugins/models';
import { PluginContributions } from '@core/plugin-contributions';
import { PluginFrame } from '@shared/plugin-frame';
import { AgentBadge } from '@shared/agent-badge';
import { STATUS_TEXTS } from '@shared/status-texts';
import { Translate } from '@shared/translate';
import { translate } from '@core/translations';
import { currentLanguage, isRightToLeft } from '@core/language';

/** Sections of the request editor. */
type EditorTab =
  'parameters' | 'headers' | 'authentication' | 'body' | 'scripts' | 'documentation' | 'history';

/** A tab a plugin adds, keyed plugin:<plugin id>/<tab id>. */
type PluginTabKey = `plugin:${string}`;

/** The tab on screen: a built-in section or a plugin tab. */
type ActiveTab = EditorTab | PluginTabKey;

function viewerKey(viewer: ViewItem): string {
  return `${viewer.pluginId}/${viewer.id}`;
}

function isPluginTab(tab: ActiveTab): tab is PluginTabKey {
  return tab.startsWith('plugin:');
}

const HTTP_METHODS = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS'] as const;

/** Largest image the response panel decodes, so a huge payload stays in check. */
const MAX_IMAGE_BYTES = 16 << 20;

/** Above this size, the body is only loaded once the user asks for it. */
const LARGE_PAYLOAD_BYTES = 1 << 20;

/** Width the response pane keeps when it sits beside the request. */
const RESPONSE_MIN_WIDTH = 560;

/** How long a copy button shows its confirmation, in milliseconds. */
const COPIED_FEEDBACK_DURATION = 1500;

/** Width the request pane keeps when the response sits beside it. */
const REQUEST_MIN_WIDTH = 360;

/** Smaller minimums of the compact editor, made for small screens; they
    match the compact rules of request-layout.css. */
const COMPACT_RESPONSE_MIN_WIDTH = 320;
const COMPACT_REQUEST_MIN_WIDTH = 320;

/** Request paths offered to awake.runRequest, like the search palette. */
const SCRIPT_REQUEST_LIMIT = 500;

const TAB_LABELS: Record<EditorTab, string> = {
  parameters: translate('Parameters'),
  headers: translate('Headers'),
  authentication: translate('Authentication'),
  body: translate('Body'),
  scripts: translate('Scripts'),
  documentation: translate('Documentation'),
  history: translate('History'),
};

/**
 * Edits a single request file. Changes stay local until the user saves, which
 * writes the canonical YAML representation back to disk.
 */
/** The version of an overridable tab: tracked by git, or this machine only. */
type OverrideSource = 'shared' | 'local';
type OverrideSection = 'parameters' | 'body';

function emptyOverride(): RequestOverride {
  return { Parameters: null, PathParameters: null, Body: null };
}

/** Reads the execution passed by the history of the workspace. */
function requestedExecution(state: Record<string, unknown> | undefined): number | null {
  const execution = state?.['execution'];
  return typeof execution === 'number' ? execution : null;
}

function valueOf(parameters: PathParameter[] | null, name: string): string | undefined {
  return parameters?.find((parameter) => parameter.Name === name)?.Value;
}

@Component({
  selector: 'app-request-editor',
  imports: [
    AgentBadge,
    Translate,
    FormsModule,
    NgTemplateOutlet,
    RouterLink,
    StreamPanel,
    RequestHistory,
    Icon,
    AuthEditor,
    OAuth2Actions,
    CodeEditor,
    ResizeHandle,
    VariableInput,
    DriftNotice,
    EmptyState,
    DocumentationEditor,
    PluginFrame,
  ],
  templateUrl: './request-editor.html',
  styleUrls: ['./request-editor.css', './request-layout.css', './request-response.css'],
  host: {
    '(document:click)': 'closeMenus()',
  },
})
export class RequestEditor {
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly environmentStore = inject(EnvironmentStore);
  private readonly bitwarden = inject(Bitwarden);
  private readonly workspaceStore = inject(WorkspaceStore);
  private readonly variableStore = inject(VariableStore);
  private readonly tabsStore = inject(TabsStore);
  private readonly editor = viewChild.required<ElementRef<HTMLElement>>('editor');
  protected readonly layout = inject(LayoutStore);
  protected readonly shortcuts = inject(Shortcuts);
  protected readonly defaultResponseRatio = RESPONSE_RATIO.default;
  private readonly streamPanel = viewChild<StreamPanel>(StreamPanel);
  private readonly responseEditor = viewChild<CodeEditor>('responseEditor');

  protected readonly AuthenticationType = AuthenticationType;
  protected readonly OAuth2GrantType = OAuth2GrantType;
  protected readonly BodyType = BodyType;
  protected readonly Protocol = Protocol;
  protected readonly httpMethods = HTTP_METHODS;
  protected readonly tabs = Object.keys(TAB_LABELS) as EditorTab[];
  private readonly pluginContributions = inject(PluginContributions);
  /** Tabs the enabled plugins add after the built-in sections. */
  protected readonly pluginTabs = computed(() =>
    this.pluginContributions.contributions().requestTabs.map((tab) => ({
      key: `plugin:${tab.pluginId}/${tab.id}` as PluginTabKey,
      tab,
    })),
  );
  protected readonly isPluginTabActive = computed(() => isPluginTab(this.activeTab()));
  protected readonly activePluginTab = computed(() => {
    const active = this.activeTab();
    return this.pluginTabs().find((entry) => entry.key === active)?.tab ?? null;
  });
  /** What a plugin tab shows: the request as edited, variables unresolved. */
  protected readonly pluginTabData = computed(() => ({
    path: this.requestPath(),
    request: this.draft(),
  }));
  /** Viewers of the enabled plugins for the content type of the response. */
  protected readonly responseViewers = computed(() =>
    this.pluginContributions.viewersFor(this.response()?.ContentType ?? ''),
  );
  /** Viewer chosen for the response body, null for the built-in view. */
  protected readonly selectedViewer = signal<string | null>(null);
  protected readonly activeViewer = computed(() => {
    const selected = this.selectedViewer();
    return this.responseViewers().find((viewer) => viewerKey(viewer) === selected) ?? null;
  });
  protected readonly viewerKey = viewerKey;
  /**
   * What a response viewer receives. A binary body arrives as the base64
   * preview the backend keeps; text bodies as loaded so far.
   */
  protected readonly viewerData = computed(() => {
    const response = this.response();
    if (!response) {
      return null;
    }
    const binary = response.Encoding === 'base64';
    return {
      status: response.StatusCode,
      statusText: response.Status,
      headers: response.Headers ?? {},
      contentType: response.ContentType,
      encoding: response.Encoding,
      size: response.Size,
      body: binary ? response.Preview : this.responseBody(),
      complete: binary ? !response.Truncated : !this.responseHasMore(),
    };
  });
  protected readonly tabLabels = TAB_LABELS;
  /** Labels used when the request pane is narrow, side by side. */
  protected readonly shortTabLabels: Record<EditorTab, string> = {
    parameters: translate('Params'),
    headers: translate('Headers'),
    authentication: translate('Auth'),
    body: translate('Body'),
    scripts: translate('Scripts'),
    documentation: translate('Docs'),
    history: translate('History'),
  };
  protected readonly copyPreferences = inject(CopyPreferences);
  protected readonly copyFormats: {
    format: CopyFormat;
    label: string;
    hint: string;
    icon: IconName;
  }[] = [
    {
      format: CopyFormat.CopyFormatCurl,
      label: 'cURL',
      hint: translate('with headers and body'),
      icon: 'terminal',
    },
    {
      format: CopyFormat.CopyFormatFetch,
      label: 'fetch',
      hint: translate('for a browser console'),
      icon: 'globe',
    },
    {
      format: CopyFormat.CopyFormatNode,
      label: 'Node.js',
      hint: translate('script, ready to run'),
      icon: 'code',
    },
  ];
  protected readonly bodyTypes = [
    { type: BodyType.BodyNone, label: translate('None') },
    { type: BodyType.BodyJSON, label: 'JSON' },
    { type: BodyType.BodyText, label: translate('Text') },
    { type: BodyType.BodyXML, label: 'XML' },
    { type: BodyType.BodyFormURLEncoded, label: translate('Form') },
    { type: BodyType.BodyMultipart, label: translate('Multipart') },
    { type: BodyType.BodyBinary, label: translate('Binary') },
  ];
  protected readonly selectedEnvironment = this.environmentStore.selected;

  protected readonly requestPath = signal('');
  /** The collection or folder whose authentication the request inherits. */
  protected readonly authenticationSourcePath = signal('');
  protected readonly authenticationSourceName = signal('');
  protected readonly inheritedAuthentication = signal<Authentication | null>(null);
  /** The authentication sent: the request's own, or the inherited one. */
  protected readonly effectiveAuthentication = computed(() => {
    const authentication = this.authentication();
    return authentication.Type === AuthenticationType.AuthenticationInherit
      ? this.inheritedAuthentication()
      : authentication;
  });
  /** Request path split for the breadcrumb, without the collections root. */
  protected readonly pathSegments = computed(() => {
    const segments = this.requestPath().split('/').filter(Boolean);
    if (segments[0] === 'collections') {
      segments.shift();
    }
    return segments;
  });
  protected readonly isLoading = signal(true);
  protected readonly isSaving = signal(false);
  protected readonly errorMessage = signal<string | null>(null);
  protected readonly statusMessage = signal<string | null>(null);
  /** Name of the response header whose value was just copied. */
  protected readonly copiedHeader = signal<string | null>(null);
  private copiedHeaderTimer: ReturnType<typeof setTimeout> | undefined;

  protected readonly name = signal('');
  protected readonly method = signal<string>('GET');
  protected readonly protocol = signal<Protocol>(Protocol.ProtocolHTTP);
  protected readonly url = signal('');
  /**
   * Text of the URL field: the base URL of the request plus the query
   * parameters of the version on screen, so a parameter always shows there.
   */
  protected readonly urlInput = signal('');
  protected readonly documentation = signal('');
  protected readonly parameters = signal<Parameter[]>([]);
  protected readonly headers = signal<Header[]>([]);
  protected readonly authentication = signal<Authentication>(defaultAuthentication());
  protected readonly body = signal<Body>(emptyBody());
  /**
   * Local overrides, kept on this machine in <request>.local.yaml: null keeps
   * the shared section, a value replaces it when the request is sent.
   */
  protected readonly localParameters = signal<Parameter[] | null>(null);
  /** Values of the :name segments of the URL, shared and local. */
  protected readonly pathParameters = signal<PathParameter[]>([]);
  protected readonly localPathParameters = signal<PathParameter[] | null>(null);
  protected readonly pathNames = computed(() => pathParameterNames(this.url()));
  /**
   * One row per :name segment of the URL, with the value of the version on
   * screen; a local override falls back to the shared value of a segment it
   * does not set.
   */
  protected readonly shownPathParameters = computed<(PathParameter & { InQuery: boolean })[]>(
    () => {
      const local = this.parametersSource() === 'local' && this.localParameters() !== null;
      const placeholders = urlPlaceholders(this.url());
      return this.pathNames().map((name) => ({
        Name: name,
        Value:
          (local ? valueOf(this.localPathParameters(), name) : undefined) ??
          valueOf(this.pathParameters(), name) ??
          '',
        // Tagged when the name only stands in the query.
        InQuery: placeholders.every(
          (placeholder) => placeholder.name !== name || placeholder.inQuery,
        ),
      }));
    },
  );
  protected readonly localBody = signal<Body | null>(null);
  /** Which version each overridable tab shows and edits. */
  protected readonly parametersSource = signal<OverrideSource>('shared');
  protected readonly bodySource = signal<OverrideSource>('shared');
  /** The parameters and body shown, local when a local override is open. */
  protected readonly shownParameters = computed(() =>
    this.parametersSource() === 'local' ? (this.localParameters() ?? []) : this.parameters(),
  );
  /** The parameters a change of the URL field or of their list edits. */
  private readonly parametersBeingEdited = computed(() =>
    this.parametersSource() === 'local' && this.localParameters() !== null
      ? (this.localParameters() ?? [])
      : this.parameters(),
  );
  /**
   * Tabs whose settings are in use, marked with a dot titled with what they
   * hold: an authentication sent, a body, scripts or documentation.
   */
  protected readonly tabInUse = computed<Partial<Record<EditorTab, string>>>(() => {
    const inUse: Partial<Record<EditorTab, string>> = {};

    const values = new Map<string, string>();
    for (const [name, variable] of this.variableStore.variables()) {
      values.set(name, variable.value);
    }
    const authentication = applyEnvironmentAuthentication(
      this.effectiveAuthentication(),
      values,
    ).authentication;
    if (authentication && authentication.Type !== AuthenticationType.AuthenticationNone) {
      inUse.authentication = describeAuthentication(authentication);
    }

    const body = this.localBody() ?? this.body();
    if (body.Type && body.Type !== BodyType.BodyNone) {
      inUse.body = translate('Sends a body');
    }
    if (this.preRequestScript().trim() || this.postResponseScript().trim()) {
      inUse.scripts = translate('Runs scripts');
    }
    if (this.documentation().trim()) {
      inUse.documentation = translate('Documented');
    }
    return inUse;
  });
  /**
   * How each local override differs from the shared version it replaces,
   * which shows when the shared request changed after the override was made.
   */
  protected readonly parametersDrift = computed(() => {
    const local = this.localParameters();
    return local ? parameterDrift(this.parameters(), local) : [];
  });
  protected readonly bodyDrift = computed(() => {
    const local = this.localBody();
    return local ? bodyDrift(this.body(), local) : [];
  });
  protected readonly shownBody = computed(() =>
    this.bodySource() === 'local' ? (this.localBody() ?? emptyBody()) : this.body(),
  );
  /** The parameters the request sends, for the tab count. */
  /** The value sent for each :name of the URL, local when overridden. */
  protected readonly sentPathValues = computed<Record<string, string>>(() => {
    const local = this.localParameters() !== null ? this.localPathParameters() : null;
    return Object.fromEntries(
      this.pathNames().map((name) => [
        name,
        valueOf(local, name) ?? valueOf(this.pathParameters(), name) ?? '',
      ]),
    );
  });
  /**
   * The URL as it will be sent: variables resolved (secrets masked), path
   * parameters filled in and enabled query parameters appended. Shown only
   * when it differs from what is typed.
   */
  protected readonly resolvedUrl = computed(() => {
    const raw = this.url().trim();
    const pathValues = this.sentPathValues();
    const encode = (text: string) =>
      encodeURIComponent(this.variableStore.preview(text)).replace(/%E2%80%A2/g, '•');

    let resolved = replaceUrlPlaceholders(raw, (placeholder) => {
      const value = pathValues[placeholder.name] ?? '';
      return value.trim() === '' ? ':' + placeholder.name : encode(value);
    });
    resolved = this.variableStore.preview(resolved);

    const query = (this.localParameters() ?? this.parameters())
      .filter((parameter) => parameter.Enabled && parameter.Name.trim() !== '')
      .map((parameter) => `${encode(parameter.Name)}=${encode(parameter.Value)}`);
    if (query.length > 0) {
      resolved += (resolved.includes('?') ? '&' : '?') + query.join('&');
    }
    return resolved === raw ? '' : resolved;
  });

  protected readonly sentParameters = computed(
    () => (this.localParameters() ?? this.parameters()).length + this.pathNames().length,
  );
  protected readonly overrideFileName = computed(
    () => (this.requestPath().split('/').pop() ?? '').replace(/\.yaml$/, '') + '.local.yaml',
  );
  protected readonly preRequestScript = signal('');
  protected readonly postResponseScript = signal('');
  /** Request paths the pre-request script can pass to awake.runRequest. */
  protected readonly scriptRequests = signal<readonly string[]>([]);
  protected readonly activeTab = signal<ActiveTab>('parameters');
  /** Bumped when the request is loaded or saved, so OAuth 2 status reloads. */
  protected readonly savedRevision = signal(0);
  /** Saves pending edits before an OAuth 2 flow reads the request file. */
  protected readonly saveBeforeAuthorize = async (): Promise<boolean> =>
    !this.isDirty() || (await this.save());

  protected readonly response = signal<HTTPResponse | null>(null);
  protected readonly responseBody = signal('');
  protected readonly responseHasMore = signal(false);
  protected readonly responseTab = signal<'body' | 'headers' | 'scripts'>('body');
  protected readonly responseError = signal<string | null>(null);
  protected readonly sendFailure = computed(() => {
    const message = this.responseError();
    return message ? describeSendFailure(message) : null;
  });
  /** Secret references the last request was stopped for. */
  protected readonly unapprovedReferences = computed(() =>
    unapprovedReferences(this.responseError() ?? ''),
  );
  /** Requests waiting for a response, so switching tabs keeps each its own state. */
  private readonly sendingPaths = signal<ReadonlySet<string>>(new Set());
  protected readonly isSending = computed(() => this.sendingPaths().has(this.requestPath()));
  protected readonly isLoadingChunk = signal(false);

  /** Images get a picture instead of the "binary response" note. */
  protected readonly isImageResponse = computed(() =>
    isImageContentType(this.response()?.ContentType ?? ''),
  );
  protected readonly isHtmlResponse = computed(() =>
    isHtmlContentType(this.response()?.ContentType ?? ''),
  );
  /** HTML responses can also be rendered, not just shown as source. */
  protected readonly htmlPreview = signal(false);
  protected readonly imageUrl = signal<string | null>(null);
  protected readonly isLoadingImage = signal(false);
  protected readonly imageError = signal<string | null>(null);
  /** A large body stays hidden until the user agrees to load it. */
  protected readonly largeResponseShown = signal(false);
  protected readonly awaitingLargeResponse = computed(() => {
    const response = this.response();
    return (
      !!response &&
      response.Encoding === 'utf-8' &&
      response.Size > LARGE_PAYLOAD_BYTES &&
      this.responseHasMore() &&
      !this.largeResponseShown() &&
      !isImageContentType(response.ContentType)
    );
  });
  private imageObjectUrl: string | null = null;
  private imageLoadToken = 0;

  private readonly snapshot = signal('');
  private readonly overrideSnapshot = signal('');
  /** What the URL field last wrote, to keep its text as typed. */
  private urlFieldEdit: { url: string; parameters: Parameter[] } | null = null;
  private responseNextOffset = 0;

  private readonly draft = computed<Request>(() => ({
    Name: this.name(),
    Method: this.method(),
    URL: this.url(),
    Protocol: this.protocol(),
    Parameters: this.parameters().filter((parameter) => parameter.Name.trim() !== ''),
    // Only the segments still in the URL are kept.
    PathParameters: this.pathNames().length
      ? this.pathNames().map((name) => ({
          Name: name,
          Value: valueOf(this.pathParameters(), name) ?? '',
        }))
      : null,
    Headers: this.headers().filter((header) => header.Name.trim() !== ''),
    Authentication: this.authentication(),
    Body: this.body(),
    Scripts:
      this.preRequestScript().trim() === '' && this.postResponseScript().trim() === ''
        ? null
        : {
            PreRequest: this.preRequestScript(),
            PostResponse: this.postResponseScript(),
          },
    Documentation: this.documentation(),
  }));

  private readonly overrideDraft = computed<RequestOverride>(() => ({
    PathParameters:
      this.localParameters() !== null && this.pathNames().length
        ? this.pathNames().map((name) => ({
            Name: name,
            Value:
              valueOf(this.localPathParameters(), name) ??
              valueOf(this.pathParameters(), name) ??
              '',
          }))
        : null,
    Parameters: this.localParameters()?.filter((parameter) => parameter.Name.trim() !== '') ?? null,
    Body: this.localBody(),
  }));

  private readonly isOverrideDirty = computed(
    () => JSON.stringify(this.overrideDraft()) !== this.overrideSnapshot(),
  );

  protected readonly isDirty = computed(
    () => JSON.stringify(this.draft()) !== this.snapshot() || this.isOverrideDirty(),
  );

  protected readonly isStreaming = computed(() => this.protocol() !== Protocol.ProtocolHTTP);

  protected readonly hasResponseScripts = computed(() => {
    const response = this.response();
    return response ? this.hasScriptOutcome(response) : false;
  });

  protected readonly streamLive = computed(() => this.streamPanel()?.isLive() ?? false);

  protected readonly bodyLanguage = computed<CodeLanguage>(() => {
    switch (this.shownBody().Type) {
      case BodyType.BodyJSON:
        return 'json';
      case BodyType.BodyXML:
        return 'xml';
      default:
        return 'text';
    }
  });

  /** Language of the response, from its content type. */
  protected readonly responseLanguage = computed<CodeLanguage>(() => {
    const contentType = (this.response()?.ContentType ?? '').toLowerCase();
    if (contentType.includes('json')) {
      return 'json';
    }
    if (contentType.includes('xml') || contentType.includes('html')) {
      return 'xml';
    }

    // A missing or generic content type still gets formatted when the body
    // clearly is JSON or markup.
    const body = this.responseBody();
    if (prettyJson(body) !== body) {
      return 'json';
    }
    return looksLikeMarkup(body) ? 'xml' : 'text';
  });

  /** The response body, indented when it is JSON, XML or HTML. */
  protected readonly formattedResponseBody = computed(() => this.responseFormatting().text);

  /** The formatted body, with the time Awake took to parse and indent it. */
  private readonly responseFormatting = computed<{ text: string; milliseconds: number | null }>(
    () => {
      const body = this.responseBody();
      const language = this.responseLanguage();
      if (language !== 'json' && language !== 'xml') {
        return { text: body, milliseconds: null };
      }
      const startedAt = performance.now();
      const text = language === 'json' ? prettyJson(body) : prettyMarkup(body);
      return { text, milliseconds: performance.now() - startedAt };
    },
  );

  /** Set when the response shown is the last run read from the history. */
  protected readonly lastRunAt = signal<string | null>(null);
  /** The agent that sent the execution shown from the history, if any. */
  protected readonly lastRunAgent = signal('');
  /** The execution chosen in the history of the workspace, if any. */
  protected readonly requestedExecution = signal<number | null>(null);

  /** Breakdown of the response time, shown when hovering it. */
  protected readonly responseTiming = computed(() => {
    const response = this.response();
    if (!response) {
      return '';
    }
    // Binary and partly loaded bodies are not parsed as a whole.
    const isParsed = response.Encoding === 'utf-8' && !this.responseHasMore();
    return describeResponseTiming({
      headersMilliseconds: response.DurationMilliseconds,
      // The history does not keep the download time.
      downloadMilliseconds: this.lastRunAt() ? null : response.DownloadMilliseconds,
      deserializationMilliseconds: isParsed ? this.responseFormatting().milliseconds : null,
    });
  });

  protected readonly isKindMenuOpen = signal(false);
  protected readonly isCopyMenuOpen = signal(false);

  /** Label of the method and protocol picker: the method, SSE or WS. */
  protected readonly kindLabel = computed(() => {
    switch (this.protocol()) {
      case Protocol.ProtocolSSE:
        return 'SSE';
      case Protocol.ProtocolWebSocket:
        return 'WS';
      default:
        return this.method();
    }
  });

  /**
   * Variables of the URL that the active environment does not define, shown
   * as a compact warning in the URL bar. The resolved URL is in its tooltip.
   */
  protected readonly missingVariables = computed(() => {
    const references = this.variableStore.references(this.urlInput());
    const missing = [
      ...new Set(
        references.filter((reference) => !reference.variable).map((reference) => reference.name),
      ),
    ];
    if (missing.length === 0) {
      return null;
    }
    const noEnvironment = !this.selectedEnvironment();
    return {
      label: noEnvironment
        ? translate('No environment')
        : missing.length === 1
          ? translate('{name} undefined', { name: missing[0] })
          : translate('{count, plural, other {{count} undefined}}', { count: missing.length }),
      title: noEnvironment
        ? translate('Select an environment to resolve {missing}.', { missing: missing.join(', ') })
        : translate(
            'Not defined in the active environment: {missing}. Click to edit environments.',
            { missing: missing.join(', ') },
          ),
    };
  });

  protected readonly sendLabel = computed(() => {
    if (this.isStreaming()) {
      return this.streamLive() ? translate('Disconnect') : translate('Connect');
    }
    return this.isSending() ? translate('Sending…') : translate('Send');
  });

  constructor() {
    // Listen in the capture phase: the code editor handles keydown on its own
    // element first, and would insert a line before the shortcut reaches the
    // document. Capturing lets Ctrl+Enter send without touching the body.
    const onKeydown = (event: KeyboardEvent) => this.handleShortcut(event);
    document.addEventListener('keydown', onKeydown, true);
    inject(DestroyRef).onDestroy(() => document.removeEventListener('keydown', onKeydown, true));

    this.route.url.pipe(takeUntilDestroyed()).subscribe((segments) => {
      const path = segments.map((segment) => segment.path).join('/');
      if (path) {
        const execution = requestedExecution(this.router.currentNavigation()?.extras.state);
        void this.load(path).then(() => this.showExecution(path, execution));
      }
    });

    // Follow the request when it moves in the tree, keeping unsaved edits.
    const collectionsChanged = (event: Event) => {
      void this.loadInheritedAuthentication(this.requestPath());
      if (this.activeTab() === 'scripts') {
        void this.loadScriptRequests();
      }
      const moved = (event as CustomEvent<CollectionsChange | null>).detail?.moved;
      const path = this.requestPath();
      if (moved && path && (path === moved.from || path.startsWith(`${moved.from}/`))) {
        this.requestPath.set(moved.to + path.slice(moved.from.length));
      }
    };
    window.addEventListener(COLLECTIONS_CHANGED_EVENT, collectionsChanged);
    inject(DestroyRef).onDestroy(() =>
      window.removeEventListener(COLLECTIONS_CHANGED_EVENT, collectionsChanged),
    );

    // Load what an inheriting request receives from its closest folder or
    // collection, so the editor shows the authentication that is applied.
    effect(() => {
      void this.loadInheritedAuthentication(this.requestPath());
    });

    // The URL field always shows the query parameters of the version on
    // screen. When the field itself is the source of the change, its text is
    // kept as typed so the caret does not jump.
    effect(() => {
      const url = this.url();
      const parameters = this.parametersBeingEdited();
      const fromField =
        this.urlFieldEdit?.url === url && this.urlFieldEdit.parameters === parameters;
      if (fromField) {
        this.urlFieldEdit = null;
        return;
      }
      this.urlInput.set(composeUrlQuery(url, parameters));
    });

    // Confirmations such as "Saved" fade after a moment.
    effect((onCleanup) => {
      if (this.statusMessage()) {
        const timer = setTimeout(() => this.statusMessage.set(null), 2500);
        onCleanup(() => clearTimeout(timer));
      }
    });

    // Keep the tab title, method and unsaved marker in sync with the editor.
    effect(() => {
      const path = this.requestPath();
      if (!path || this.isLoading()) {
        return;
      }
      this.tabsStore.describe(path, {
        name: this.name() || translate('Untitled'),
        method: this.method(),
        protocol: this.protocol(),
      });
      this.tabsStore.markDirty(path, this.isDirty());
    });
  }

  ngOnDestroy(): void {
    clearTimeout(this.copiedHeaderTimer);
    void this.streamPanel()?.release();
    this.stashCurrent();
    this.releaseImage();
  }

  /** Turns the handle position into the share of the editor the response takes. */
  protected resizeResponse(position: { x: number; y: number }): void {
    const rect = this.editor().nativeElement.getBoundingClientRect();
    const side = this.layout.responsePlacement() === 'side';
    let ratio = side
      ? (isRightToLeft() ? position.x - rect.left : rect.right - position.x) / rect.width
      : (rect.bottom - position.y) / rect.height;

    // Beside the request, the pane stays wide enough for its toolbar without
    // squeezing the request pane below its own minimum.
    if (side && rect.width > 0) {
      const compact = this.layout.compactEditor();
      const requestMinimum = compact ? COMPACT_REQUEST_MIN_WIDTH : REQUEST_MIN_WIDTH;
      const responseMinimum = compact ? COMPACT_RESPONSE_MIN_WIDTH : RESPONSE_MIN_WIDTH;
      const available = Math.max(0, rect.width - requestMinimum);
      const minimum = Math.min(responseMinimum, available) / rect.width;
      const maximum = available / rect.width;
      ratio = Math.min(Math.max(ratio, minimum), maximum);
    }

    this.layout.setResponseRatio(ratio);
  }

  protected selectTab(tab: ActiveTab): void {
    this.activeTab.set(tab);
    if (tab === 'scripts') {
      void this.loadScriptRequests();
    }
  }

  /**
   * Loads the request paths a pre-request script can pass to
   * awake.runRequest. The current request is left out so a script cannot run
   * itself.
   */
  private async loadScriptRequests(): Promise<void> {
    const workspaceRoot = this.workspaceStore.rootPath();
    if (!workspaceRoot) {
      this.scriptRequests.set([]);
      return;
    }

    try {
      const entries =
        (await CollectionsService.SearchRequests(workspaceRoot, '', SCRIPT_REQUEST_LIMIT)) ?? [];
      const currentPath = this.requestPath();
      this.scriptRequests.set(
        entries.map((entry) => entry.Path).filter((path) => path !== currentPath),
      );
    } catch {
      this.scriptRequests.set([]);
    }
  }

  protected async save(): Promise<boolean> {
    const draft = this.draft();
    if (draft.Name.trim() === '' || draft.URL.trim() === '') {
      this.errorMessage.set(translate('A request needs a name and a URL.'));
      return false;
    }

    const previousName = this.savedName();

    const request: Request = {
      ...draft,
      Name: draft.Name.trim(),
      URL: draft.URL.trim(),
    };

    this.isSaving.set(true);
    this.errorMessage.set(null);
    this.statusMessage.set(null);

    try {
      await CollectionsService.UpdateRequest(
        this.workspaceStore.rootPath() ?? '',
        this.requestPath(),
        request,
      );

      if (this.isOverrideDirty()) {
        await CollectionsService.SaveRequestOverride(
          this.workspaceStore.rootPath() ?? '',
          this.requestPath(),
          this.overrideDraft(),
        );
        this.overrideSnapshot.set(JSON.stringify(this.overrideDraft()));
      }

      this.name.set(request.Name);
      this.url.set(request.URL);
      this.snapshot.set(JSON.stringify(this.draft()));
      this.statusMessage.set(translate('Saved'));
      this.savedRevision.update((revision) => revision + 1);
      // The tree labels requests with their name from the file, so a rename
      // only shows there once it reloads.
      if (request.Name !== previousName) {
        notifyCollectionsChanged();
      }
      return true;
    } catch (error) {
      this.errorMessage.set(describeError(error));
      return false;
    } finally {
      this.isSaving.set(false);
    }
  }

  protected async send(): Promise<void> {
    if (this.isLoading() || this.isSending()) {
      return;
    }

    if (this.isDirty() && !(await this.save())) {
      return;
    }

    if (this.isStreaming()) {
      await this.streamPanel()?.toggle();
      return;
    }

    const path = this.requestPath();
    this.setSending(path, true);
    this.responseError.set(null);
    this.lastRunAt.set(null);
    await this.closeResponse();

    try {
      const rootPath = this.workspaceStore.rootPath() ?? '';
      const environment = this.environmentStore.selected();
      const response = await this.bitwarden.withVault(() =>
        HTTPClientService.Send(rootPath, path, environment),
      );

      // A script may have stored variables in collection.yaml: reload the tree
      // and the resolved variables so the change shows immediately.
      if (
        (response.PostResponseOutcome?.CollectionChanges?.length ?? 0) > 0 ||
        (response.PreRequestOutcome?.CollectionChanges?.length ?? 0) > 0
      ) {
        notifyCollectionsChanged();
      }

      const body = initialBody(response);
      if (this.requestPath() !== path) {
        this.deliverToStash(path, { response, error: null, ...body });
        return;
      }

      this.response.set(response);
      this.responseTab.set('body');
      this.htmlPreview.set(false);
      this.largeResponseShown.set(false);
      this.responseBody.set(body.responseBody);
      this.responseNextOffset = body.responseNextOffset;
      this.responseHasMore.set(body.responseHasMore);
      void this.loadImage(response);
    } catch (error) {
      if (this.requestPath() !== path) {
        this.deliverToStash(path, {
          response: null,
          error: describeError(error),
          ...initialBody(null),
        });
      } else {
        this.responseError.set(describeError(error));
      }
    } finally {
      this.setSending(path, false);
    }
  }

  /** Allows the workspace to read the listed secrets, then sends again. */
  protected async approveReferences(): Promise<void> {
    const references = this.unapprovedReferences().map(({ reference }) => ({
      Reference: reference,
      Label: '',
    }));
    try {
      await SecretsService.ApproveReferences(this.workspaceStore.rootPath() ?? '', references);
    } catch (error) {
      this.responseError.set(describeError(error));
      return;
    }
    await this.send();
  }

  private setSending(path: string, sending: boolean): void {
    this.sendingPaths.update((paths) => {
      const next = new Set(paths);
      if (sending) {
        next.add(path);
      } else {
        next.delete(path);
      }
      return next;
    });
  }

  /**
   * The user switched to another tab while the request was in flight: the
   * outcome goes to its stashed state, shown when they come back to it.
   */
  private deliverToStash(
    path: string,
    outcome: { response: HTTPResponse | null; error: string | null } & ReturnType<
      typeof initialBody
    >,
  ): void {
    const state = this.tabsStore.takeStash(path);
    if (!state) {
      // Its tab was closed: nobody will show the response.
      if (outcome.response?.ID) {
        void HTTPClientService.Close(outcome.response.ID).catch(() => undefined);
      }
      return;
    }
    this.tabsStore.stash(path, {
      ...state,
      responseIdentifier: outcome.response?.ID,
      response: outcome.response,
      responseBody: outcome.responseBody,
      responseHasMore: outcome.responseHasMore,
      responseNextOffset: outcome.responseNextOffset,
      responseTab: 'body',
      responseError: outcome.error,
      lastRunAt: null,
    });
  }

  /**
   * Builds a blob URL for an image response. The preview covers small images;
   * larger ones are read from the stored body one chunk at a time.
   */
  private async loadImage(response: HTTPResponse | null): Promise<void> {
    this.releaseImage();
    if (!response || !isImageContentType(response.ContentType)) {
      return;
    }

    if (response.Size === 0) {
      this.imageError.set(translate('The response has no image data.'));
      return;
    }
    if (response.Size > MAX_IMAGE_BYTES) {
      this.imageError.set(
        translate('Image too large to preview ({size}).', {
          size: this.formatSize(response.Size),
        }),
      );
      return;
    }

    const token = ++this.imageLoadToken;
    this.isLoadingImage.set(true);

    try {
      const bytes = await this.imageBytes(response, token);
      if (token !== this.imageLoadToken) {
        return;
      }
      const type = mediaTypeOf(response.ContentType) || 'application/octet-stream';
      const url = URL.createObjectURL(new Blob([bytes.buffer as ArrayBuffer], { type }));
      this.imageObjectUrl = url;
      this.imageUrl.set(url);
    } catch (error) {
      if (token === this.imageLoadToken) {
        this.imageError.set(describeError(error));
      }
    } finally {
      if (token === this.imageLoadToken) {
        this.isLoadingImage.set(false);
      }
    }
  }

  private async imageBytes(response: HTTPResponse, token: number): Promise<Uint8Array> {
    if (response.Encoding === 'utf-8') {
      // SVG arrives as text; read the rest of the body when it was truncated.
      let text = this.responseBody();
      let offset = new TextEncoder().encode(text).length;
      while (response.ID && offset < response.Size) {
        const chunk = await HTTPClientService.ReadChunk(response.ID, offset, 1 << 20);
        if (token !== this.imageLoadToken) {
          throw new Error(translate('Image preview replaced.'));
        }
        text += decodeChunk(chunk);
        if (!chunk.HasMore) {
          break;
        }
        offset = chunk.NextOffset;
      }
      return new TextEncoder().encode(text);
    }

    const preview = base64Bytes(response.Preview);
    if (preview.length >= response.Size) {
      return preview;
    }
    if (!response.ID) {
      throw new Error(translate('This image is truncated in the history.'));
    }

    const parts = [preview];
    let offset = preview.length;
    while (offset < response.Size) {
      const chunk = await HTTPClientService.ReadChunk(response.ID, offset, 1 << 20);
      if (token !== this.imageLoadToken) {
        throw new Error(translate('Image preview replaced.'));
      }
      parts.push(base64Bytes(chunk.Content));
      if (!chunk.HasMore) {
        break;
      }
      offset = chunk.NextOffset;
    }
    return concatBytes(parts);
  }

  private releaseImage(): void {
    this.imageLoadToken += 1;
    if (this.imageObjectUrl) {
      URL.revokeObjectURL(this.imageObjectUrl);
      this.imageObjectUrl = null;
    }
    this.imageUrl.set(null);
    this.imageError.set(null);
    this.isLoadingImage.set(false);
  }

  protected async loadMore(): Promise<void> {
    const response = this.response();
    if (!response || this.isLoadingChunk() || !this.responseHasMore()) {
      return;
    }

    this.isLoadingChunk.set(true);

    try {
      const chunk = await HTTPClientService.ReadChunk(
        response.ID,
        this.responseNextOffset,
        256 << 10,
      );
      this.responseBody.update((body) => body + decodeChunk(chunk));
      this.responseNextOffset = chunk.NextOffset;
      this.responseHasMore.set(chunk.HasMore);
    } catch (error) {
      this.responseError.set(describeError(error));
    } finally {
      this.isLoadingChunk.set(false);
    }
  }

  /** Loads the whole body after the user agreed to see a large response. */
  protected async displayLargeResponse(): Promise<void> {
    this.largeResponseShown.set(true);
    const response = this.response();
    if (!response || this.isLoadingChunk() || !this.responseHasMore()) {
      return;
    }

    this.isLoadingChunk.set(true);
    this.responseError.set(null);
    let body = this.responseBody();
    let offset = this.responseNextOffset;
    let hasMore = this.responseHasMore();

    try {
      while (hasMore) {
        const chunk = await HTTPClientService.ReadChunk(response.ID, offset, 1 << 20);
        if (this.response()?.ID !== response.ID) {
          return;
        }
        body += decodeChunk(chunk);
        offset = chunk.NextOffset;
        hasMore = chunk.HasMore;
      }
    } catch (error) {
      this.responseError.set(describeError(error));
    } finally {
      if (this.response()?.ID === response.ID) {
        this.responseBody.set(body);
        this.responseNextOffset = offset;
        this.responseHasMore.set(hasMore);
      }
      this.isLoadingChunk.set(false);
    }
  }

  protected selectResponseTab(tab: 'body' | 'headers' | 'scripts'): void {
    this.responseTab.set(tab);
  }

  protected hasScriptOutcome(response: HTTPResponse): boolean {
    return (
      hasScriptContent(response.PreRequestOutcome) || hasScriptContent(response.PostResponseOutcome)
    );
  }

  protected scriptOutcomes(response: HTTPResponse): { label: string; outcome: ScriptOutcome }[] {
    return [
      { label: translate('Before the request'), outcome: response.PreRequestOutcome },
      { label: translate('After the response'), outcome: response.PostResponseOutcome },
    ].filter((entry) => hasScriptContent(entry.outcome));
  }

  protected statusClass(response: HTTPResponse): string {
    if (response.StatusCode >= 500) {
      return 'server-error';
    }
    if (response.StatusCode >= 400) {
      return 'client-error';
    }
    return 'success';
  }

  protected async copyHeaderValue(name: string, value: string): Promise<void> {
    try {
      await copyText(value);
    } catch (error) {
      this.errorMessage.set(describeError(error));
      return;
    }
    this.copiedHeader.set(name);
    clearTimeout(this.copiedHeaderTimer);
    this.copiedHeaderTimer = setTimeout(
      () => this.copiedHeader.set(null),
      COPIED_FEEDBACK_DURATION,
    );
  }

  protected headerEntries(response: HTTPResponse): { name: string; value: string }[] {
    return Object.entries(response.Headers ?? {}).map(([name, values]) => ({
      name,
      value: (values ?? []).join(', '),
    }));
  }

  protected formatSize(bytes: number): string {
    if (bytes < 1024) {
      return `${bytes} B`;
    }
    if (bytes < 1024 * 1024) {
      return `${(bytes / 1024).toFixed(1)} kB`;
    }
    return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  }

  protected handleShortcut(event: KeyboardEvent): void {
    if (!(event.metaKey || event.ctrlKey)) {
      return;
    }

    if (event.key.toLowerCase() === 's') {
      event.preventDefault();
      event.stopPropagation();
      if (this.isDirty() && !this.isSaving()) {
        void this.save();
      }
      return;
    }

    if (event.key === 'Enter') {
      event.preventDefault();
      event.stopPropagation();
      void this.send();
      return;
    }

    if (event.key.toLowerCase() === 'f' && !event.shiftKey && !event.altKey) {
      this.searchResponse(event);
    }
  }

  /**
   * Opens the search of the response body. A request body or script editor
   * with the focus keeps the shortcut and searches its own content.
   */
  private searchResponse(event: KeyboardEvent): void {
    const responseEditor = this.responseEditor();
    if (!responseEditor) {
      return;
    }
    const focused = document.activeElement;
    if (!responseEditor.hasFocus() && focused instanceof Element && focused.closest('.cm-editor')) {
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    responseEditor.openSearch();
  }

  protected addParameter(): void {
    this.editParameters((parameters) => [...parameters, { Name: '', Value: '', Enabled: true }]);
  }

  /**
   * Reads the URL field: its query entries become the parameters of the
   * version being edited, so adding one there updates the list and vice versa.
   * A whole :name value stays in the URL as a path parameter.
   */
  protected updateUrl(value: string): void {
    // A URL is a single logical line even when the field wraps it.
    const line = singleLineUrl(value);
    this.urlInput.set(line);

    const parsed = parseUrlQuery(line);
    this.url.set(parsed.url);

    // Disabled and still unnamed rows are not in the URL; keep them.
    const retained = this.parametersBeingEdited().filter(
      (parameter) => !parameter.Enabled || parameter.Name.trim() === '',
    );
    this.editParameters(() => mergeUrlParameters(parsed.parameters, retained));
    this.urlFieldEdit = { url: this.url(), parameters: this.parametersBeingEdited() };
  }

  protected updateParameter(
    index: number,
    field: 'Name' | 'Value' | 'Enabled',
    value: string | boolean,
  ): void {
    this.editParameters((parameters) =>
      parameters.map((parameter, position) =>
        position === index ? ({ ...parameter, [field]: value } as Parameter) : parameter,
      ),
    );
  }

  protected removeParameter(index: number): void {
    this.editParameters((parameters) =>
      parameters.filter((_parameter, position) => position !== index),
    );
  }

  protected addHeader(): void {
    this.headers.update((headers) => [...headers, { Name: '', Value: '', Enabled: true }]);
  }

  protected updateHeader(
    index: number,
    field: 'Name' | 'Value' | 'Enabled',
    value: string | boolean,
  ): void {
    this.headers.update((headers) =>
      headers.map((header, position) =>
        position === index ? ({ ...header, [field]: value } as Header) : header,
      ),
    );
  }

  protected removeHeader(index: number): void {
    this.headers.update((headers) => headers.filter((_header, position) => position !== index));
  }

  /**
   * Shows the last execution of the request, from the history, so opening a
   * request always shows what it returned last time.
   */
  private async loadLastRun(path: string): Promise<void> {
    const rootPath = this.workspaceStore.rootPath();
    if (!rootPath) {
      return;
    }
    try {
      const [latest] = (await HistoryService.ListForRequest(rootPath, path, 1, 0)) ?? [];
      if (!latest) {
        return;
      }
      const entry = await HistoryService.Entry(rootPath, latest.ID);
      const exchange = entry.Exchange;
      // The user may have moved on, or sent the request, in the meantime.
      if (!exchange || this.requestPath() !== path || this.response() || this.isSending()) {
        return;
      }
      const emptyOutcome = {
        Logs: null,
        Tests: null,
        Error: '',
        EnvironmentChanges: null,
        EnvironmentError: '',
        CollectionChanges: null,
        CollectionError: '',
      };
      this.response.set({
        ID: '',
        StatusCode: entry.StatusCode,
        Status: `${entry.StatusCode} ${STATUS_TEXTS[entry.StatusCode] ?? ''}`.trim(),
        Headers: exchange.ResponseHeaders,
        DurationMilliseconds: entry.DurationMilliseconds,
        DownloadMilliseconds: 0,
        Size: entry.SizeBytes,
        ContentType: exchange.ResponseHeaders?.['Content-Type']?.[0] ?? '',
        Preview: exchange.ResponseBody,
        Encoding: exchange.ResponseEncoding,
        Truncated: exchange.ResponseTruncated,
        HistoryWarning: '',
        PreRequestOutcome: emptyOutcome,
        PostResponseOutcome: emptyOutcome,
      });
      this.responseBody.set(exchange.ResponseEncoding === 'base64' ? '' : exchange.ResponseBody);
      this.responseHasMore.set(false);
      this.htmlPreview.set(false);
      this.largeResponseShown.set(false);
      void this.loadImage(this.response());
      this.lastRunAt.set(entry.ExecutedAt);
      this.lastRunAgent.set(entry.Agent);
    } catch {
      // Without history, the editor simply opens without a response.
    }
  }

  protected lastRunLabel(executedAt: string): string {
    const minutes = Math.round((Date.now() - new Date(executedAt).getTime()) / 60_000);
    if (minutes < 1) {
      return translate('just now');
    }
    if (minutes < 60) {
      return translate('{count} min ago', { count: minutes });
    }
    if (minutes < 1440) {
      return translate('{count} h ago', { count: Math.floor(minutes / 60) });
    }
    return new Date(executedAt).toLocaleDateString(currentLanguage());
  }

  private async loadInheritedAuthentication(requestPath: string): Promise<void> {
    const rootPath = this.workspaceStore.rootPath();
    if (!rootPath || !requestPath) {
      this.authenticationSourceName.set('');
      this.authenticationSourcePath.set('');
      this.inheritedAuthentication.set(null);
      return;
    }
    try {
      const inherited = await CollectionsService.LoadInheritedAuthentication(rootPath, requestPath);
      this.authenticationSourceName.set(inherited.SourceName);
      this.authenticationSourcePath.set(inherited.SourcePath);
      this.inheritedAuthentication.set(inherited.Authentication);
    } catch {
      this.authenticationSourceName.set('');
      this.authenticationSourcePath.set('');
      this.inheritedAuthentication.set(null);
    }
  }

  protected setAuthentication(authentication: Authentication): void {
    this.authentication.set(authentication);
  }

  /** Starts a local override of a tab from a copy of its shared version. */
  protected overrideLocally(section: OverrideSection): void {
    if (section === 'parameters') {
      this.localParameters.set(this.parameters().map((parameter) => ({ ...parameter })));
      this.localPathParameters.set(this.pathParameters().map((parameter) => ({ ...parameter })));
      this.parametersSource.set('local');
    } else {
      this.localBody.set({ ...this.body() });
      this.bodySource.set('local');
    }
  }

  /** Drops a local override; the shared version is sent again once saved. */
  protected removeOverride(section: OverrideSection): void {
    if (section === 'parameters') {
      this.localParameters.set(null);
      this.localPathParameters.set(null);
      this.parametersSource.set('shared');
    } else {
      this.localBody.set(null);
      this.bodySource.set('shared');
    }
  }

  /** Sets the value of a :name segment in the version on screen. */
  protected updatePathParameter(name: string, value: string): void {
    const upsert = (parameters: PathParameter[] | null): PathParameter[] => [
      ...(parameters ?? []).filter((parameter) => parameter.Name !== name),
      { Name: name, Value: value },
    ];
    if (this.parametersSource() === 'local' && this.localParameters()) {
      this.localPathParameters.update(upsert);
    } else {
      this.pathParameters.update(upsert);
    }
  }

  private editParameters(change: (parameters: Parameter[]) => Parameter[]): void {
    if (this.parametersSource() === 'local' && this.localParameters()) {
      this.localParameters.update((parameters) => change(parameters ?? []));
    } else {
      this.parameters.update(change);
    }
  }

  private editBody(change: (body: Body) => Body): void {
    if (this.bodySource() === 'local' && this.localBody()) {
      this.localBody.update((body) => change(body ?? emptyBody()));
    } else {
      this.body.update(change);
    }
  }

  protected formatBody(): void {
    const content = this.shownBody().Content;
    const formatted = prettyJson(content);
    if (formatted !== content) {
      this.updateBodyContent(formatted);
    }
  }

  /**
   * Changes the body format. A text body becoming a form is read into
   * fields, so nothing typed is lost.
   */
  protected selectBodyType(type: BodyType): void {
    this.editBody((body) => {
      if (isFormBody(type) && !body.Fields?.length && body.Content.trim() !== '') {
        return { Type: type, Content: '', Fields: parseFormContent(body.Content) };
      }
      return { ...body, Type: type };
    });
  }

  protected addFormField(): void {
    this.editBody((body) => ({
      ...body,
      Fields: [...(body.Fields ?? []), { Name: '', Value: '', Enabled: true }],
    }));
  }

  protected updateFormField(index: number, field: keyof Parameter, value: string | boolean): void {
    this.editBody((body) => ({
      ...body,
      Fields: (body.Fields ?? []).map((entry, position) =>
        position === index ? ({ ...entry, [field]: value } as Parameter) : entry,
      ),
    }));
  }

  protected removeFormField(index: number): void {
    this.editBody((body) => ({
      ...body,
      Fields: (body.Fields ?? []).filter((_entry, position) => position !== index),
    }));
  }

  protected toggleKindMenu(event: Event): void {
    event.stopPropagation();
    this.isCopyMenuOpen.set(false);
    this.isKindMenuOpen.update((open) => !open);
  }

  protected closeMenus(): void {
    this.isKindMenuOpen.set(false);
    this.isCopyMenuOpen.set(false);
  }

  protected toggleCopyMenu(event: Event): void {
    event.stopPropagation();
    this.isKindMenuOpen.set(false);
    this.isCopyMenuOpen.update((open) => !open);
  }

  protected async copyAs(format: CopyFormat, label: string): Promise<void> {
    this.isCopyMenuOpen.set(false);
    if (this.isDirty() && !(await this.save())) {
      return;
    }

    try {
      const rootPath = this.workspaceStore.rootPath() ?? '';
      const path = this.requestPath();
      const environment = this.environmentStore.selected();
      const included = this.copyPreferences.includesCredentials();
      const text = await this.bitwarden.withVault(() =>
        HTTPClientService.CopyAs(rootPath, path, environment, format, included),
      );
      await copyText(text);
      this.errorMessage.set(null);
      this.statusMessage.set(
        included
          ? translate('{label} copied', { label })
          : translate('{label} copied without credentials', { label }),
      );
    } catch (error) {
      this.errorMessage.set(describeError(error));
    }
  }

  protected chooseMethod(method: string): void {
    this.method.set(method);
    this.selectProtocol(Protocol.ProtocolHTTP);
    this.isKindMenuOpen.set(false);
  }

  protected chooseProtocol(protocol: Protocol): void {
    this.selectProtocol(protocol);
    this.isKindMenuOpen.set(false);
  }

  protected selectProtocol(value: string): void {
    const protocol = value as Protocol;
    if (protocol === this.protocol()) {
      return;
    }

    void this.streamPanel()?.release();
    void this.closeResponse();
    this.protocol.set(protocol);
  }

  protected updateBodyContent(value: string): void {
    this.editBody((body) => ({ ...body, Content: value }));
  }

  /**
   * Hands the edits and the last response of the request on screen to the
   * tabs store, so coming back to its tab restores them.
   */
  private stashCurrent(): void {
    const path = this.requestPath();
    if (!path || this.isLoading()) {
      return;
    }
    const state: StashedEditorState = {
      draft: this.draft(),
      snapshot: this.snapshot(),
      override: this.overrideDraft(),
      overrideSnapshot: this.overrideSnapshot(),
      responseIdentifier: this.response()?.ID,
      response: this.response(),
      responseBody: this.responseBody(),
      responseHasMore: this.responseHasMore(),
      responseNextOffset: this.responseNextOffset,
      responseTab: this.responseTab(),
      responseError: this.responseError(),
      activeTab: this.activeTab(),
      lastRunAt: this.lastRunAt(),
      lastRunAgent: this.lastRunAgent(),
    };
    this.tabsStore.stash(path, state);
    // The store owns the response handle from now on.
    this.response.set(null);
    this.releaseImage();
  }

  private restore(state: StashedEditorState): void {
    this.applyRequest(state.draft as Request);
    this.applyOverride((state['override'] as RequestOverride | undefined) ?? emptyOverride());
    this.snapshot.set(state.snapshot);
    this.overrideSnapshot.set((state['overrideSnapshot'] as string) ?? this.overrideSnapshot());
    this.response.set((state['response'] as HTTPResponse | null) ?? null);
    this.responseBody.set((state['responseBody'] as string) ?? '');
    this.responseHasMore.set(Boolean(state['responseHasMore']));
    this.responseNextOffset = (state['responseNextOffset'] as number) ?? 0;
    this.responseTab.set((state['responseTab'] as 'body' | 'headers' | 'scripts') ?? 'body');
    this.responseError.set((state['responseError'] as string | null) ?? null);
    this.activeTab.set((state['activeTab'] as ActiveTab) ?? 'parameters');
    this.lastRunAt.set((state['lastRunAt'] as string | null) ?? null);
    this.lastRunAgent.set((state['lastRunAgent'] as string) ?? '');
    this.htmlPreview.set(false);
    this.largeResponseShown.set(false);
    void this.loadImage(this.response());
  }

  /** Opens the history tab on the execution a navigation asked for. */
  private showExecution(path: string, execution: number | null): void {
    if (this.requestPath() !== path) {
      return;
    }
    this.requestedExecution.set(execution);
    if (execution !== null) {
      this.activeTab.set('history');
    }
  }

  private async load(path: string): Promise<void> {
    // Already on screen, for instance after the request moved in the tree.
    if (path === this.requestPath() && !this.isLoading()) {
      return;
    }
    await this.streamPanel()?.release();
    if (this.requestPath() && this.requestPath() !== path) {
      this.stashCurrent();
    }
    await this.closeResponse();
    this.lastRunAt.set(null);
    this.requestPath.set(path);
    this.errorMessage.set(null);
    this.statusMessage.set(null);

    const stashed = this.tabsStore.takeStash(path);
    if (stashed) {
      this.restore(stashed);
      this.isLoading.set(false);
      return;
    }

    this.isLoading.set(true);
    try {
      const rootPath = this.workspaceStore.rootPath() ?? '';
      const [request, override] = await Promise.all([
        CollectionsService.LoadRequest(rootPath, path),
        CollectionsService.LoadRequestOverride(rootPath, path),
      ]);
      this.applyRequest(request);
      this.applyOverride(override);
      void this.loadLastRun(path);
    } catch (error) {
      this.errorMessage.set(describeError(error));
    } finally {
      this.isLoading.set(false);
    }
  }

  /** Name of the last version written to disk, from the saved draft snapshot. */
  private savedName(): string {
    try {
      return (JSON.parse(this.snapshot()) as Request).Name ?? '';
    } catch {
      return '';
    }
  }

  private applyRequest(request: Request): void {
    this.name.set(request.Name);
    this.method.set(request.Method || 'GET');
    this.protocol.set(normalizeProtocol(request.Protocol));
    // The query belongs to the parameters list; the URL only keeps the
    // :name placeholders and its fragment.
    const parsedUrl = parseUrlQuery(request.URL);
    this.url.set(parsedUrl.url);
    this.documentation.set(request.Documentation ?? '');
    this.parameters.set(mergeUrlParameters(parsedUrl.parameters, request.Parameters ?? []));
    this.pathParameters.set(request.PathParameters ?? []);
    this.headers.set(request.Headers ?? []);
    this.authentication.set({
      ...defaultAuthentication(),
      ...(request.Authentication ?? {}),
    });
    this.body.set({
      Type: request.Body?.Type ?? BodyType.BodyNone,
      Content: request.Body?.Content ?? '',
      Fields: request.Body?.Fields ?? null,
    });
    this.preRequestScript.set(request.Scripts?.PreRequest ?? '');
    this.postResponseScript.set(request.Scripts?.PostResponse ?? '');
    this.activeTab.set('parameters');
    this.snapshot.set(JSON.stringify(this.draft()));
    if (parsedUrl.url !== request.URL) {
      // The query moved to the parameters list. The file still holds both, so
      // it is marked changed to save the normalized layout before sending,
      // which would otherwise append the query twice.
      this.snapshot.set(JSON.stringify({ ...this.draft(), URL: request.URL }));
    }
    this.savedRevision.update((revision) => revision + 1);
  }

  /** Shows the local version of a tab whenever it has one. */
  private applyOverride(override: RequestOverride): void {
    const overridesParameters = !!override.Parameters || !!override.PathParameters;
    this.localParameters.set(
      override.Parameters
        ? [...override.Parameters]
        : overridesParameters
          ? this.parameters().map((parameter) => ({ ...parameter }))
          : null,
    );
    this.localPathParameters.set(override.PathParameters ? [...override.PathParameters] : null);
    this.localBody.set(override.Body ? { ...override.Body } : null);
    this.parametersSource.set(overridesParameters ? 'local' : 'shared');
    this.bodySource.set(override.Body ? 'local' : 'shared');
    this.overrideSnapshot.set(JSON.stringify(this.overrideDraft()));
  }

  private async closeResponse(): Promise<void> {
    const response = this.response();
    this.releaseImage();
    this.largeResponseShown.set(false);
    this.response.set(null);
    this.responseBody.set('');
    this.responseHasMore.set(false);
    this.responseNextOffset = 0;

    if (!response?.ID) {
      return;
    }

    try {
      await HTTPClientService.Close(response.ID);
    } catch {
      // The response may already have expired; nothing else to release.
    }
  }
}

function decodeChunk(chunk: Chunk): string {
  if (chunk.Encoding === 'utf-8') {
    return chunk.Content;
  }

  const binary = atob(chunk.Content);
  const bytes = Uint8Array.from(binary, (character) => character.charCodeAt(0));
  return new TextDecoder().decode(bytes);
}

/** "image/png; charset=binary" becomes "image/png". */
function mediaTypeOf(contentType: string): string {
  return contentType.split(';', 1)[0].trim().toLowerCase();
}

function isImageContentType(contentType: string): boolean {
  return mediaTypeOf(contentType).startsWith('image/');
}

function isHtmlContentType(contentType: string): boolean {
  const mediaType = mediaTypeOf(contentType);
  return mediaType === 'text/html' || mediaType === 'application/xhtml+xml';
}

function base64Bytes(value: string): Uint8Array {
  const binary = atob(value);
  const bytes = new Uint8Array(binary.length);
  for (let index = 0; index < binary.length; index += 1) {
    bytes[index] = binary.charCodeAt(index);
  }
  return bytes;
}

function concatBytes(parts: Uint8Array[]): Uint8Array {
  const total = parts.reduce((size, part) => size + part.length, 0);
  const result = new Uint8Array(total);
  let offset = 0;
  for (const part of parts) {
    result.set(part, offset);
    offset += part.length;
  }
  return result;
}

function defaultAuthentication(): Authentication {
  return {
    Type: AuthenticationType.AuthenticationInherit,
    Username: '',
    Password: '',
    Token: '',
    Key: '',
    Value: '',
    Location: 'header',
    GrantType: OAuth2GrantType.OAuth2GrantAuthorizationCode,
    AuthorizationURL: '',
    TokenURL: '',
    ClientID: '',
    ClientSecret: '',
    Scopes: [],
    RedirectURL: '',
    Audience: '',
  };
}

function normalizeProtocol(protocol: Protocol | undefined): Protocol {
  switch (protocol) {
    case Protocol.ProtocolSSE:
      return Protocol.ProtocolSSE;
    case Protocol.ProtocolWebSocket:
      return Protocol.ProtocolWebSocket;
    default:
      return Protocol.ProtocolHTTP;
  }
}

/** The body shown first: the text preview, with an offset to read the rest. */
function initialBody(response: HTTPResponse | null) {
  if (!response || response.Encoding !== 'utf-8') {
    return { responseBody: '', responseNextOffset: 0, responseHasMore: false };
  }
  const responseNextOffset = new TextEncoder().encode(response.Preview).length;
  return {
    responseBody: response.Preview,
    responseNextOffset,
    responseHasMore: responseNextOffset < response.Size,
  };
}

function describeError(error: unknown): string {
  if (error instanceof Error) {
    return error.message;
  }
  return String(error);
}

function hasScriptContent(outcome: ScriptOutcome | null | undefined): boolean {
  return Boolean(
    outcome &&
    (outcome.Error ||
      outcome.EnvironmentError ||
      outcome.CollectionError ||
      (outcome.Logs?.length ?? 0) > 0 ||
      (outcome.Tests?.length ?? 0) > 0 ||
      (outcome.EnvironmentChanges?.length ?? 0) > 0 ||
      (outcome.CollectionChanges?.length ?? 0) > 0),
  );
}
