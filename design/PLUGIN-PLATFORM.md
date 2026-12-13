# Plugin platform: architecture plan

Status: proposed, 2026-11-29. [Issue #265](https://github.com/Helms-AI/agent-commander/issues/265). This is the architecture plan. The [implementation plan](PLUGIN-PLATFORM-IMPLEMENTATION.md) lists the issues, owners and acceptance checks. Every pattern named here is proposed until the [decision record](PATTERN-DECISIONS.md) records it with evidence.

## Outcome

Agent Commander becomes a small kernel plus plugins. Every feature, from a theme to the Teams mode, reaches the app through one contribution registry and one manifest format. A **system plugin** is compiled into the app and always on. A **third-party plugin** runs out of process, installs from a GitHub release, and can be disabled or removed.

## Decisions from the interview

| Topic | Decision |
| --- | --- |
| Third-party UI | Declarative pages drawn by Commander's own components, plus a sandboxed web panel for custom drawing. No third-party code in process. |
| System plugins | Compiled in, registered through the same registry and manifest as third parties. Always on; no disable switch. |
| SDKs | Go and Node first, both generated from one contract so more languages are cheap to add. |
| Install source | GitHub release artifacts first. Building a Go repository from source at a pinned commit is a labelled later phase. |
| Wire protocol | MCP over stdio, plus a versioned `agentcommander/*` method namespace. JSON Schema is the source of truth. |
| Repositories | Contract and conformance suite here, in `plugin-api/`. Public repositories for the Go SDK, Node SDK, plugin template and index. |
| Trust | Declared capabilities shown for consent at install; signed release artifacts with the publisher key pinned on first install. Sandbox enforcement later. |
| Lifecycle | Live. Install, enable, disable and update apply without a restart. |
| Discovery | Install by `owner/repo`; a public index repository feeds a Browse page; update notices need approval; rollback to the previous pin. |
| Themes | Token roles plus layout variants (navigation template, density). Console and Terminal stay frozen. |
| Scope | Per device and per project; headless hosts load backend plugins; workspaces recommend plugins; plugin pages travel over the relay. |
| Relay | Named registries for built-in strategies, transports, discovery, identity and device actions now. Third-party relay extensions later. |
| Extension | Plugins may define their own extension points and depend on other plugins. |
| Order | Kernel and registry, then Themes, then the MQTT panel, then Harnesses. |

## The parts

```
 App (Swift)                         Service (Go)                    Relay (Go)
 ┌───────────────────────┐          ┌──────────────────────────┐    ┌──────────────────┐
 │ Shell kernel          │  API +   │ Service kernel           │    │ Relay kernel     │
 │  contribution registry│◄────────►│  contribution registry   │◄──►│  named registries│
 │  theme + layout engine│  events  │  plugin host (supervisor)│    └──────────────────┘
 │  page renderer        │          │  auth classes, event bus │
 │  web panel host       │          │  plugin state store      │
 ├───────────────────────┤          ├──────────────────────────┤
 │ System plugins (Swift)│          │ System plugins (Go)      │
 └───────────────────────┘          └────────────┬─────────────┘
                                                 │ MCP + agentcommander/*
                                    ┌────────────▼─────────────┐
                                    │ Third-party plugins      │
                                    │ (one process each)       │
                                    └──────────────────────────┘
```

- **Kernel.** The registry, the plugin host, the window shell, the theme and layout engine, the declarative page renderer, the service API core, auth, the state store and the event bus. The kernel owns only the generic extension points (navigation, pages, themes, commands, routes, events, tools, state). Feature points such as `needs_you.request_kinds` or `wall.tiles` belong to the system plugin that owns the feature, through the plugin-defined extension point mechanism below.
- **Registry.** Two halves with one shape. The app's half holds the Swift contributions of system plugins; they are compiled in, so the shell, every system page and the built-in themes draw with the service offline. The service's half holds backend contributions and everything from third-party plugins, and mirrors to the app over an owner-only event stream. The app caches the last third-party snapshot: a chosen third-party theme still draws offline, and a third-party place stays in the nav with an offline note. Each half publishes a change when a contribution is added or removed.
- **System plugin.** A Swift half and a Go half that share one manifest. Each half registers its contributions at start through the same registry API a third-party manifest feeds.
- **Third-party plugin.** Today's supervised MCP process (`internal/plugins`), extended. Its manifest is its whole registration.

## System plugins: every nav option as a plugin

Each row becomes one system plugin with a Swift half and a Go half. The places come from `ShellLive.swift` today.

| System plugin | Mode and places it contributes | Also contributes | Points it owns for others |
| --- | --- | --- | --- |
| **Agents** | Agents mode: Runs (the wall), New run, Open folder…; the Projects group, one place per project | Run and worker routes, AG-UI streams, the composer, Pretty transcript, core `mcpbridge` tools | `wall.*`, `pip.rows`, `composer.*`, `transcript.*`, `context.actions`, `integrations.tasks`, `integrations.vcs` |
| **Needs you** | Needs you place, the pinned inbox, the floating attention panel | Request and elicitation routes, the `agentcommander://needs-you` link | `needs_you.request_kinds`, `attention.presentations`, `elicitation.fields` |
| **Hosts** | Hosts place | Host deploy, SSH link, headless host settings | `hosts.types` |
| **Network** | Network mode: Servers, Directory, Approvals, Hand-offs, Threads, Audit, Fan-out, Shared | Network coordinator routes, the 7 network tools, the tray | `tray.routes`, the `relay.*` points on the device side |
| **People** | People mode: People | Friends, presence, the profile row | — |
| **Teams** | Teams mode: Workspaces (one place per workspace); Team tools: Groups, Hosts, Knowledge, Directory, Admin | Workspace hand-offs, claims, board | `teams.workspace_tools`, `agent.packs` (knowledge) |
| **Harnesses** | Harnesses mode: Sign in, Installed, Available | Harness routes and events, the ACP catalog, provider launch | `harnesses.entries`, `harnesses.providers`, `history.readers`, `acp.updates` |
| **Plugins** | Plugins mode: Problems, Installed, and later Browse and Updates | Plugin routes, grants, logs | — (it is the registry's own page) |
| **Appearance** | — | Black glass and Console themes, the navigation templates | — |
| **Settings** | Settings mode, pinned to the foot | Preferences sections, transcript settings | `preferences.sections` |
| **Linear** | — | `linear.issue.read`, and an `integrations.tasks` entry that names it | — |

**Where a contributed place goes.** System modes keep a fixed order, so their ⌘-numbers never move. A third-party place lands in the Plugins mode, in a section named after its plugin. To sit inside another mode, it contributes to that mode's own point (for example `teams.workspace_tools`), and the owning plugin decides the position. Settings stays last.

## Rules from today's plugin design: kept or changed

| Rule in [PLUGINS.md](PLUGINS.md) | In this plan |
| --- | --- |
| Installing grants nothing; `tool-grants.json` is the only route from a plugin tool to an agent | **Kept.** Anything an agent can reach (tools, companions, MCP servers, hooks, agent packs, composer attachments) still needs a per-project grant. |
| Enabling is not granting | **New.** What only the person sees (themes, layouts, nav places, pages, commands, preference sections) is enabled per device at install consent. |
| A plugin never receives a Commander token or socket | **Kept.** A plugin calls the host only over its own MCP pipe, as a plugin principal limited to its declared capabilities. |
| Plugin routes refuse bearer and relay requests with 403 | **Kept** for owner routes. **Changed in phase 7 only:** a declarative page may be read over the relay under a Watch or Control grant, through a new device auth class. |
| Plugins and grants load at service start | **Changed.** They bind live. |
| Read tools only | **Changed in phase 6.** Write tools, each call approved through Needs you. |

## Manifest schema 2

Schema 1 requires a command and at least one read tool, and rejects unknown fields. Schema 2 removes both limits, so a theme-only plugin is valid.

```json
{
  "schema": 2,
  "id": "acme.jira",
  "version": "1.2.0",
  "api": "1",
  "name": "Jira",
  "runtime": { "command": ["./acme-jira"], "env_allow": ["JIRA_TOKEN"] },
  "requires": { "plugins": { "acme.auth": "^1.0" } },
  "capabilities": { "network": ["*.atlassian.net"], "events": ["run.*"], "ui": ["page", "panel"] },
  "contributes": {
    "nav.places": [], "pages": [], "themes": [], "tools": [], "commands": []
  },
  "extension_points": [{ "id": "acme.jira.issue_actions", "version": 1, "schema": {} }],
  "settings_schema": {}
}
```

- `runtime` is optional. A plugin with only themes, layouts, static pages or knowledge packs has no process.
- `capabilities` is what install shows for consent and what the sandbox later enforces.
- The host still reads schema 1. An installed schema 1 plugin keeps working and reads as schema 2 with `contributes.tools`.

## Contract and SDKs

`plugin-api/` in this repository holds JSON Schema for the manifest, every `agentcommander/*` message, every extension point's contribution shape and the declarative page vocabulary. From it we generate:

- Go and Swift host types, including the enums copied by hand today (`CommanderTool` from the `mcpbridge` tools, `MultiplayerVerb` from the tray verbs).
- The Go SDK and the Node SDK, each in its own public repository.
- A conformance suite that runs any plugin binary through handshake, version negotiation, deadlines, cancellation, size limits and refusal of undeclared capabilities.

`api` is a major version negotiated at `initialize`. The host supports the current and previous major.

## Extension point catalog

"Who" is S for system plugins only, or S+T for system and third-party. The interview confirmed navigation, pages, themes, layouts, tools, companions, harnesses, providers, routes, events, the relay points, result renderers, Needs you kinds, wall tiles, PiP rows, composer attachments and commands. Every other row is my proposal from the seam inventory; strike any you do not want.

### Shell and appearance

| Point | Replaces today | Contribution | Who |
| --- | --- | --- | --- |
| `nav.modes`, `nav.groups`, `nav.places` | Hand-built lists in `ShellLive.swift` | Place, group and mode values with counts and hot state bound to a data source | S+T |
| `pages` | The if/else chain at `CockpitView.swift:925` | Native view (S), declarative page or web panel (T) | S+T |
| `page.asides`, `page.inspectors` | Per-page aside code | Aside content for a page or selection | S+T |
| `themes` | The closed `ThemeID` enum | A token file with the same roles as Black glass and Console | S+T |
| `layouts` | Three navigation templates fixed in code | Navigation template and density choice. A system plugin adds a native template; a third party adds one as a declarative description the host draws. | S+T |
| `commands`, `shortcuts`, `menus` | `CockpitCommand` and the shortcut tables | A named command, its default key and menu position | S+T |
| `preferences.sections` | Three fixed sections in `SetupPages.swift` | A settings section, drawn from a JSON Schema for third parties | S+T |
| `toolbar.readouts`, `status.items` | Fixed readouts such as server health | A figure, tone and target place | S+T |
| `tray.routes`, `menubar.items` | `MultiplayerTrayRoute`, 8 cases | A tray page or menu bar entry | S, T later |
| `open.handlers`, `url.handlers` | `CommanderOpenRequest.Item`, the `agentcommander://` adapter | A request kind and where it lands | S+T |
| `search.providers` | Search history page only | Results for a query, each with a landing request | S+T |
| `onboarding.steps` | First-run pages | A setup step with a completion check | S+T |
| `notices` | Catalog notices only | A notice with tone, text and action | S+T |

### Conversation and attention

| Point | Replaces today | Contribution | Who |
| --- | --- | --- | --- |
| `transcript.result_renderers` | `ResultShape` heuristics keyed on tool names | A tool ID mapped to a host shape (table, key-value, diff, image, link list, tree) and field bindings. Pretty only. | S+T |
| `transcript.tool_kinds` | `ProviderToolKind`, `ProviderTool`, `PrettyToolCard.kind` | Tool kind, icon and activity sentence | S+T |
| `needs_you.request_kinds` | `NeedsYouItem.Kind`, 6 kinds | A request kind with verbs and urgency. Write tools use it for per-call approval. | S+T |
| `elicitation.fields` | Fixed schema field kinds | A form field kind | S |
| `attention.presentations` | `AttentionPresentation`, switched in 6 files | A way to present a pending request (PiP, queue, drawer) | S |
| `wall.tiles`, `wall.work_lists` | Four fixed lists in `WallLiveWork` | A tile or list fed by a data source | S+T |
| `pip.rows` | Fixed PiP content | A row with a figure and target | S+T |
| `composer.attachments` | `PromptAttachmentOffer`, `ReplyAttachment` | An attachment source with a picker and a resolved payload | S+T |
| `composer.commands` | None | A slash command that expands or acts | S+T |
| `context.actions` | Per-row menus | An action offered on a run, worker, tool result or place | S+T |

### Agents and backend

| Point | Replaces today | Contribution | Who |
| --- | --- | --- | --- |
| `tools` (read and write) | `toolregistry`, read only for plugins | A versioned tool. Write tools require `needs_you` approval. | S+T |
| `companions` | `RegisterCompanion`, first-party | A session companion with a probe | S+T |
| `mcp.servers` | 13 core tools registered in `mcpbridge/server.go` | An MCP server or tool set offered to agents by role | S+T |
| `harnesses.entries`, `harnesses.providers` | `harnesses.json`, the launch chain in `provider/local.go` | A harness entry with probe, install, sign-in and an ACP adapter | S+T |
| `history.readers` | Switches on `HarnessInstance` prefixes | A history and journal reader per harness | S, T with a harness |
| `acp.updates` | A switch over 19 `sessionUpdate` kinds | A handler for a session update kind | S |
| `routes` | Hand-written route table, implicit auth | A route under `/v1/plugins/{id}/…` with a declared auth class | S+T |
| `events` | `signalConsole`, an empty signal with no topics | Publish and subscribe on named topics, filtered by capability | S+T |
| `hooks` | None | Before and after hooks on run start, tool call, hand-off and commit. Observe by default. With the veto capability, granted at install consent, a hook may block any hooked operation; the agent and Needs you show which plugin blocked it and why. | S+T |
| `agent.packs` | Relay knowledge kinds only | Prompts, skills, instructions and run templates. Listed only until packs have a per-project grant | S+T |
| `integrations.tasks`, `integrations.vcs` | Linear compiled in; `worktrees.Git` concrete | An issue tracker and its own read tool, or a version control system and its checkout markers. Listed only for now: runs use Git directly | S+T |
| `hosts.types` | SSH only in `hostdeploy` | A host type: how to deploy, reach and supervise | S, T later |
| `cli.commands` | Switches in `cmd/agentctl/main.go` | An `agentctl` subcommand | S+T |
| `state.sections`, `settings.files` | Nine files, each with its own loader | A named, versioned section with a migration | S+T (own section only) |

### Relay (built-ins register now; third parties later)

| Point | Replaces today |
| --- | --- |
| `relay.selection`, `relay.transport`, `relay.delivery` | Interfaces in the relay design; JetStream hard-coded |
| `relay.discovery` | Tailnet, Bonjour and directory, fixed |
| `relay.identity` | Google only |
| `relay.actions` | The device action registry and its hard-coded workspace capability list |
| `relay.kinds` (resource, knowledge, claim) | Postgres CHECK constraints. Opening these is the later phase. |

## Third-party pages

**Declarative page.** The plugin answers `agentcommander/page/render` with a tree of host components from the existing atomic vocabulary: page header, data table, fact column, callout, setting row, filter chips, schema form, tree, live list, inspector, log tail and aside. Values bind to a data source the plugin updates by notification. A press sends a command message back to the plugin. The page is always themed and accessible because Commander draws it.

**Web panel.** For drawing the vocabulary cannot express, the package ships static files shown in a sandboxed web view. The panel has no network unless declared, receives the theme tokens as CSS variables, and reaches its plugin only through the host bridge. We align it with MCP Apps `ui://` resources so a panel also works in other hosts; the implementation plan verifies this.

**Test case.** The MQTT panel was hard-coded for `adag.mqtt`. It needed a figure strip, a topic tree, a live message list and a payload inspector. Rebuilding it as a declarative page proves the vocabulary and removes the plugin's name from the host. Two costs: the app read the bridge's loopback HTTP API directly, so the data moved behind the plugin, with a rate and size budget for the live stream; and `adag.mqtt` lives in another repository, so its half was handed to a session there. The plugin now serves the page (item 3.13) and the host's panel is removed (item 3.14).

## Themes and layouts

A theme contribution is a token file validated against the role set in `design/system/tokens.json`, including the Increase Contrast and Reduce Transparency roles. The host refuses a theme that misses a role. A layout contribution picks or supplies the navigation template and sets density. A third-party template is declarative: it arranges the host's own navigation components (rail, place list, pinned inbox, profile row) and the host draws it. Its format is in `DESIGN.md` (Declarative navigation templates) and is provisional until approved. Three templates exist as components (grouped sidebar, mode rail, Needs you first). The live window draws whichever the chosen layout names, the mode rail by default; the grouped sidebar and Needs you first draw the live navigation since item 2.4 and are verified in the running app by item 2.6. Black glass and Console become two contributions of a system Appearance plugin. `DESIGN.md` and the atomic component map change in the same commits, as the design rules require.

## Plugin-defined extension points

A plugin declares `extension_points`, each with an ID under its own namespace, a version and a JSON Schema. Another plugin contributes by using that ID as a key in `contributes` and naming the owner in `requires`.

- The host validates every contribution against the owner's schema and stores it in the registry.
- The owner reads its contributions with `agentcommander/extensions/list` and gets a change notification.
- Plugins never connect to each other. A call between plugins is a host-routed request that the callee declared in its manifest's `methods` and the caller names the callee for in `requires`, with the person's consent. The host sets the caller's identity and bounds each call's size, time and depth.
- Removing an owner disables its contributors' entries for that point and says so on the Plugins page.

System plugins use the same mechanism. Teams publishes `teams.workspace_tools`; Needs you publishes `needs_you.request_kinds`.

Every plugin-defined point has a dotted ID. Single-word names belong to the kernel's generic points (`pages`, `themes`, `tools` and the rest), because a manifest's `contributes` accepts no other undotted key. A system plugin uses the catalog name and needs no plugin-ID prefix: the Harnesses plugin owns `harnesses.entries`. Catalog rows still written as one word (`shortcuts`, `menus`, `notices`, `companions`, `hooks`) take a dotted name when their item builds them.

## Trust and install

```sh
agentctl plugin install acme/commander-jira          # latest release
agentctl plugin install acme/commander-jira@v1.2.0   # a named release
agentctl plugin install ./my-plugin                  # local folder, as today
```

1. Resolve the release and pick the asset for this platform. The download runs through `gh`, so a private repository works with your own sign-in and Commander holds no GitHub token.
2. Verify the checksum and the publisher signature. Pin the publisher key on first install; a changed key stops the update.
3. Show the declared capabilities, the source repository and the publisher key for consent.
4. Stage, probe, pin the digest and activate. Keep the previous version for rollback.

`internal/catalog` already stages, verifies an ed25519 publisher proof, pins, activates and rolls back ACP adapters. It is a reuse candidate, not a drop-in: it is tied to the ACP registry snapshot and its ACP probe, and the operator supplies the publisher key by hand. For plugins the key comes from the index entry or the release, and is pinned on first install. The implementation plan decides how much is shared. An update that adds a capability asks for consent again.

### Release layout

A plugin release carries these assets. Item 3.12's template produces them.

| Asset | Content |
| --- | --- |
| `plugin-release.json` | The signed statement, described below |
| `plugin-release.json.sig` | The Ed25519 signature over the exact bytes of `plugin-release.json`: 64 raw bytes, or their base64 text |
| `publisher.pem` | The publisher's Ed25519 public key as a PEM `PUBLIC KEY` block (PKIX) |
| One archive per platform | `.tar.gz`, `.tgz` or `.zip`, with `plugin.json` at the archive root and no wrapper folder |

```json
{
  "schema": 1,
  "repository": "acme/commander-jira",
  "tag": "v1.2.0",
  "id": "acme.jira",
  "version": "1.2.0",
  "assets": [
    { "platform": "darwin-arm64", "name": "acme-jira-1.2.0-darwin-arm64.tar.gz", "sha256": "<64 lowercase hex>", "size": 123456 },
    { "platform": "any", "name": "acme-jira-1.2.0.tar.gz", "sha256": "<64 lowercase hex>", "size": 7890 }
  ]
}
```

- `repository` and `tag` must name the release that carries the statement, and `id` and `version` the manifest in the archive.
- `platform` is `darwin-arm64`, `darwin-amd64`, `linux-arm64`, `linux-amd64` or `any`. The host takes its own platform first, then `any`.
- Each archive is at most 256 MiB and unpacks to at most 1 GiB, 10,000 entries and 200 times its own size, counting a small archive as 1 MiB. Archives hold only regular files and folders: links, absolute paths and `..` are refused. Only the owner executable bit is kept.
- The key fingerprint is `sha256:` and the hex SHA-256 of the key's DER bytes.
- Asset names match `^[A-Za-z0-9][A-Za-z0-9._+-]{0,199}$` (no spaces, `/` or glob characters) and differ from the three fixed names. Each statement `size` equals the GitHub asset's size exactly.
- Tags match `^[A-Za-z0-9][A-Za-z0-9._+-]{0,127}$`, so `release/1.0` or a tag starting with `-` is refused. A repository name may not start with `.`.
- A Node plugin leaves out `node_modules/.bin` and any other symlinks.

## Lifecycle

Each plugin moves through installed, consented, enabled, running, degraded, disabled and removed. The registry holds a versioned snapshot. Enabling adds contributions and publishes a change; the nav place appears at once. A running worker keeps the tool versions it started with. Disabling withdraws contributions, stops the process and keeps the plugin's data.

## Changes the kernel needs first

The seam inventory found seven things that block contributions until they change.

| Blocker | Change |
| --- | --- |
| A route's auth is inferred from whether an `Authorization` header is present, with about 25 inline checks | Every route declares an auth class: owner, worker, device or plugin |
| Events are an empty signal to every observer | A topic-based event bus with per-subscriber filters and redaction |
| One state lock with whole-state rollback; the projection has only `runs` | Per-plugin state sections outside the rollback, and a projection section per plugin |
| Enums copied by hand between Go and Swift | Generate both from the contract |
| The app has about 40 hand-written client methods and three copied SSE clients | One generated client and one stream client |
| Plugins and grants are read only at service start | The registry binds and unbinds contributions while the service runs |
| Provider launch is one if/else chain (legacy Claude, SSH, built-in, ACP profile, local), and history readers switch on `HarnessInstance` string prefixes | A harness contribution supplies its launcher and history reader. This is the hardest part of phase 4. |

## Multiplayer, headless and relay

- **Headless.** A Linux Commander loads plugins that have no UI contributions. The Mac deploys them through the existing host deploy path.
- **Workspace recommendations.** A workspace lists plugins. A member sees the same consent step; nothing installs without it.
- **Pages over the relay.** A declarative page is data, so a remote Commander's plugin page can draw in your cockpit under the Watch and Control grants. Web panels do not travel in the first version.
- **Relay registries.** Built-in strategies, transports, discovery sources, identity providers and device actions register by name at startup. Startup rejects duplicate names and incompatible versions, as the relay design already requires.

## Proposed patterns

The decision record asks for the simpler alternative beside each choice, and says to reassess Composite, State and extra Strategies only when a trigger appears. The trigger here is third-party contributions arriving at run time.

| Job | Pattern | Simpler alternative, and when it is enough |
| --- | --- | --- |
| Navigation built from contributions | Composite | Today's flat place and group values, merged by a function. Enough unless places nest more than mode, group, place. Start here. |
| Creating a page for a place | Abstract Factory, one family per page kind | A dictionary from place ID to a view builder. Enough for system pages; the factory earns its place with declarative and web pages. |
| Themes, layouts, relay selection | Strategy | A theme is already a value; no pattern needed. Strategy applies to layouts and relay selection. |
| Plugin handler to MCP call; schema 1 read as schema 2 | Adapter | Already implemented for tools. |
| One supervised process per plugin | Service Activator | Already implemented. |
| Plugin lifecycle | State | An enum and a transition function. Use State only if behaviour per phase grows hard to verify. |
| Install, enable, disable, update | Control Bus with Command messages | Direct functions behind owner routes, as today. Control Bus applies once headless hosts take the same commands remotely. |
| Commands, shortcuts, open requests | Command | `CommanderOpenRequest` already is one. |
| Picking a result renderer | Chain of Responsibility | A lookup by tool ID, then today's heuristics. Start with the lookup. |
| Plugin-to-plugin calls | Mediator, Request-Reply, Correlation Identifier | None simpler keeps plugins from connecting directly. |
| Events to plugins | Publish-Subscribe Channel, Selective Consumer, Content Filter | None; today's empty signal carries no data to filter. |
| The contract | Canonical Data Model, Format Indicator | None; two SDKs and two host languages need one model. |
| SDK surface | Messaging Gateway | A thin wrapper is the gateway. |
| Remote plugin pages | Proxy | Deferred to phase 7. |
| Rollback to a pinned version | Memento | Keeping the previous version directory and pin, as the catalog does. Likely enough. |
| Hooks | Decorator to observe, Chain of Responsibility to veto | Event subscription covers observing. Veto needs the chain. |
| Audit of plugin calls | Wire Tap, Message History | A log line per call. Start there. |

## Order of work

Two tracks run in parallel: frontend (Fable) and backend (Codex or Claude).

| Phase | Frontend track | Backend track |
| --- | --- | --- |
| 0 | — | `plugin-api/` contract, manifest schema 2, generated types |
| 1 | Shell on the registry: nav, page router, commands. No visible change. | Service registry with live binding, snapshot stream, route auth classes, and plugin-owned extension points for system plugins |
| 2 | Themes and layouts as contributions | Theme validation; event bus |
| 3 | Declarative page renderer; MQTT panel rebuilt on it | `agentcommander/page/*`; Go and Node SDKs; conformance suite; the `adag.mqtt` change, delegated to its repository |
| 4 | Harnesses as a system plugin | Harness contributions, launcher and history reader per harness; GitHub release install, signing, rollback |
| 5 | Remaining system plugins: Agents and Projects, Needs you, Network and the tray, People, Teams, Hosts, Plugins, Appearance, Settings | Linear, companions, `mcpbridge` tools, CLI commands as contributions |
| 6 | Browse and update pages; web panels; transcript, wall, PiP and composer points | Index, update notices, write tools, hooks, third-party-defined extension points |
| 7 | Remote plugin pages | Headless plugins, workspace recommendations, relay registries |
| Later | — | Sandbox enforcement, source builds from Go repositories, third-party relay extensions, open relay kinds |

This plan supersedes increments 3 to 5 of [PLUGINS.md](PLUGINS.md): harness contributions land in phase 4, write tools in phase 6 and the sandbox profile in "Later".

## Open points for the implementation plan

Decided on 2026-11-29: private repositories install through `gh`; a third-party hook with the veto capability may block any hooked operation; third parties may add declarative navigation templates.

1. **Signing** (decided by the coordinator under the user's delegation, open to reversal). The ed25519 publisher signature only, with the key pinned on first install. GitHub artifact attestations are a later addition.
2. **Hook failure** (decided by the coordinator under the user's delegation, open to reversal). When a veto hook times out or its plugin has crashed, the operation is blocked (fail closed) and raised in Needs you with "Allow once" and "Disable this hook".
3. **Web panel engine.** `WKWebView` content rules and the exact MCP Apps profile.
4. **Console freeze.** Result renderers and tool kinds apply to Pretty only. A request to reach Console mode needs your approval first. (Console mode was removed in issue #371; Pretty is the only view.)
