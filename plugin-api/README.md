# Plugin contract

JSON Schema (draft 2020-12) for the [plugin platform](../design/PLUGIN-PLATFORM.md). Go and Swift types are generated from these files; SDK types will be. The host validates a schema 2 `plugin.json` against `manifest-v2.schema.json`, then applies the rules below in [`internal/plugins`](../internal/plugins/schema2.go). Schema 1 keeps its Go validator.

To write, test and release a plugin, follow the [plugin author guide](GUIDE.md).

```bash
go test ./plugin-api
```

## Generated types

```bash
make generate
```

[`gen`](gen/main.go) writes [`contract_gen.go`](contract_gen.go) and [`PluginContract.generated.swift`](../Sources/AgentCommander/PluginContract.generated.swift). Commit both with the schema change; `TestGeneratedTypesAreCurrent` fails in CI otherwise. Shapes with `anyOf` or `oneOf` stay raw JSON, and the types check no patterns or conditions: validate against the schema first.

## Generated tool and tray verb enums

`make generate` also writes [`ContractCatalog.generated.swift`](../Sources/AgentCommander/ContractCatalog.generated.swift), which holds the app's `CommanderTool` and `MultiplayerVerb` enums ([`gen/catalog.go`](gen/catalog.go)). The same drift test covers it.

To add an MCP tool:

1. Register it in `internal/mcpbridge`.
2. Run `make generate`. It asks the bridge which tools each role gets, rewrites `catalog/mcp-tools.json` to match, and writes the enum. A new tool goes last, with a case name made from its name (`commander_stop_worker` becomes `stopWorker`). Edit `case` in the catalog to choose another; later runs keep it.
3. Give the tool its label, symbol, domain and sentences in `CommanderToolCatalog.swift` and `ActivitySentence.swift`. The app does not compile until you do, so no tool reaches Pretty with words nobody chose.
4. Commit the Go change, the catalog and the generated file together.

A tool the bridge no longer registers leaves the catalog and the enum the same way.

To add a tray verb, add its entry to `catalog/tray-verbs.json` by hand in the same change as the helper code, then run `make generate`. Only entries with `"app": true` become `MultiplayerVerb` cases. `doc` is the case's documentation comment.

Behaviour stays hand-written, in extensions: `CommanderToolCatalog.swift` and `MultiplayerContract.swift`.

## Files

| File | Describes |
| --- | --- |
| `manifest.schema.json` | `plugin.json`, either version |
| `manifest-v1.schema.json` | Schema 1, as the host reads it today |
| `manifest-v2.schema.json` | Schema 2 |
| `common.schema.json` | Shared definitions |
| `nav-mode`, `nav-group`, `nav-place` | One entry of `nav.modes`, `nav.groups`, `nav.places` |
| `page`, `theme`, `layout`, `command`, `route`, `event`, `tool`, `state-section` | One entry of `pages`, `themes`, `layouts`, `commands`, `routes`, `events`, `tools`, `state.sections` |
| `layout-arrangement.schema.json` | A declarative navigation template: the file a layouts entry names in `template_file` (provisional) |
| `theme-tokens.schema.json` | The token file a theme points at |
| `contribution.schema.json`, `contribution-snapshot.schema.json` | One registry entry, and the snapshot `GET /v1/plugins/contributions` and its event stream carry |
| `mcp-tools.schema.json`, `catalog/mcp-tools.json` | The `mcpbridge` tools and the roles that get each. `make generate` rewrites the catalog |
| `tray-verbs.schema.json`, `catalog/tray-verbs.json` | The verbs `commander-network tray` serves; `app` marks those the app sends |
| `page-tree`, `page-node`, `page-action`, `page-data`, `page-tree-node` | The declarative page vocabulary: a tree of host components and the data they draw |
| `page-request`, `page-render-result`, `page-command`, `page-data-update` | The `agentcommander/page/*` messages |
| `route-request`, `event-message` | The `agentcommander/route/request` and `agentcommander/event` messages |
| `hook-entry` | One entry of `hooks.operations`: an observe or veto hook on `run.start`, `tool.call`, `handoff` or `commit` |
| `hook-check`, `hook-decision`, `hook-observation` | The `agentcommander/hook/check` request and its answer, and the `agentcommander/hook/observed` notification |
| `figure-entry` | One entry of `wall.tiles`, `pip.rows` and `toolbar.readouts`: a titled figure, an optional data source and the place a press opens |
| `wall-work-list` | One entry of `wall.work_lists`: a titled list and the page source it follows |
| `wall-work-list-data` | The page source's `value`: a replacement snapshot of up to 20 work rows |
| `result-renderer`, `tool-kind` | One entry of `transcript.result_renderers` and `transcript.tool_kinds`: how Pretty draws and words a call of one of the plugin's own tools |
| `request-kind` | One entry of `needs_you.request_kinds`: optional urgency and labels for the approval choices of a plugin's own write tool |
| `composer-attachment`, `composer-command`, `context-action` | One entry of `composer.attachments`, `composer.commands` and `context.actions` |
| `search-provider`, `onboarding-step`, `open-handler`, `url-handler` | One entry of `search.providers`, `onboarding.steps`, `open.handlers` and `url.handlers` |
| `page-view`, `page-source` | The page and data frames the owner routes send the app |
| `service-routes.schema.json`, `catalog/service-routes.json` | Every service route: shapes, the auth classes the service enforces at registration, what its handler checks after that (`today`), and where that is still looser than the class (`gap`) |
| `operation-entry.schema.json` | Versioned operation metadata contributed to the `operations.entries` system extension point |
| `operation-entry-v2.schema.json` | Operation metadata for `operations.entries_v2`, allowing object or array result schemas |

The `commander.operations` system owner declares `operations.entries`. A system
or third-party plugin can contribute a descriptor there. The entry names an
operation version, input, result and error object schemas, an authority action,
and retry and progress behavior. Defaults belong in the input schema. These
entries are descriptive: registration does not install a handler or authorize a
call. `plugins.Operations` treats registry snapshots as untrusted and validates
the descriptor, owner namespace, nested schemas, and duplicate ID and version.
The installed-plugin report includes problems from that validation alongside
other contribution problems. A future consumer must validate the handler
binding, and the handler must enforce the caller's actual authority. CLI and MCP
general generation from these entries is not implemented yet.

The separate `operations.entries_v2` point preserves the v1 contract. Its
entry's `version` still identifies the operation, not the point contract. A v2
result is an object schema or an array schema with an `items` schema. Before
registry compaction, a compiled Operations policy limits v2 input at `Put` to
64 KiB, 32 levels and 2048 JSON tokens; number tokens are bounded to 128 bytes
and exponents to magnitude 308. Upstream steps may already have decoded or
re-encoded the input, so this does not bound original manifest bytes. The policy
rejects duplicate decoded keys and invalid Unicode and checks the three schemas
against a locally pinned draft 2020-12 metaschema and restricted keyword profile.
Unknown schema keywords, case aliases, unsupported dialects and non-local refs
are refused; property and definition names and literal data remain case-sensitive.
The library treats `format` as an annotation. These checks do not claim complete
JSON Schema implementation.
For metadata validation only, exact bounded number sign and integrality are
mapped to a temporary metaschema shape; literal data and the contributed schema
bytes are retained. The shape is never published or executed. The library's
resolved form can round numeric constants and constraints (for example,
`9007199254740993`), so numeric consumer fidelity remains unverified. Its
decoder also rejects some valid JSON Schema numbers, including `minItems: 1e0`,
`minItems: 2147483648` and `maximum: 2e308`.

The registry withholds invalid v2 entries before publishing snapshots and
compares the operation identities across both points. A held v2 with a known
ID and version quarantines that key; an unknown version quarantines the ID,
and an unknown ID quarantines the contributor's namespace. Plugin namespaces
can overlap, so a parent's ambiguous entry can also withhold a child's entry.
When v2 entries are present, held or waiting v1 entries are also considered
for collisions. A v1-only registration retains the prior behavior. Case-folded
aliases of identity keys make the corresponding identity field ambiguous.
Overflow or a policy panic withholds the whole group. Registrations admit at
most 32 v2 entries per owner and the group is limited to 512 entries. Older
hosts hold an undeclared point as waiting. If the policy is installed after v2
values were already normalized, those entries require resubmission. The point
declaration can be retried after a conflict is removed: reinstalling the same
stateless compiled policy, owner and scope is a no-op and does not re-admit
historical values. A different policy or scope cannot replace it. Snapshots and
diagnostics are committed together per registry mutation, not across an
entire plugin-generation sync; separate reads may observe different revisions.
V2 descriptors are metadata only: no v2 executable binding is advertised until
the binding and inventory contracts carry and verify point identity. This work
must be integrated with the separate device-transport binding work (#569).

`service.OperationBindings` supplies an in-process view of descriptions that
match a system feature's route registration. It reports missing, duplicate or
incompatible bindings and omits them from that view. This view does not call a
handler or authorize anyone. Third-party descriptions remain visible as
metadata but have no executable operation binding yet; their scoped tools keep
using the existing grant and host path. There is no external binding catalog.

For delegation only, Agents owns `internal/agentsoperations/delegate_bindings.json`,
which contains its versioned operation descriptor and explicit CLI/MCP compatibility
mapping. `make generate` produces the Agents adapter and managed MCP input from
that source; the generator rejects unsupported mapping and input schema changes.
If the generated Go file is absent, recover it without the MCP bridge with
`GOWORK=off go run ./plugin-api/delegategen -repo .`.
The service still authenticates and authorizes the actual call. These generated
bindings do not implement external-client enrollment or general plugin parity.

For the contributed delegation operation, focused checks compare the managed
MCP input fields to the descriptor, exercise each advertised field through the
registered MCP handler, and check the CLI registration, actual route and worker receipt. The MCP
schema currently advertises `kind` as a string rather than the descriptor's
enum; option types and requiredness checks do not cover that difference. The
CLI still has documented option gaps. These checks are not a complete binding
catalog or a parity guarantee for other operations or plugins.

## Changing the contract

- Every schema has `examples/<name>/valid/` and `examples/<name>/invalid/`. The test needs at least one of each.
- Run `make generate` in the same change as a new or removed tool. Add a tray verb to its catalog in the same change as the helper code. The tests fail otherwise.
- Register a service route and add its entry to `catalog/service-routes.json` in the same change.
- Add a theme role to `theme-tokens.schema.json` in the same change as `design/system/tokens.json`.

## Rules the host checks, not these schemas

- A third-party contribution ID, tool ID and extension point ID starts with its plugin ID.
- IDs are unique, and referenced places, pages, modes and data sources exist.
- A plugin-defined contribution matches its owner's schema, and the owner is in `requires`, unless a system plugin declares the point.
- Size limits in bytes, and that a package path stays inside the package.
- Only system plugins use `native` pages and `order` on a mode.
- A `write` tool needs schema 2. Each call waits for the local owner's approval in Needs you, and the tool is a consent item.
- An `integrations.tasks`, `integrations.vcs` or `agent.packs` entry's ID is its plugin's ID or starts with it and a dot. A task entry's `read_issue` is a read tool its own plugin contributes. A pack repeats no item ID. These points carry no credential, and their entries are listed only: no run uses a version control entry, and no agent receives a pack's files.
- A `hooks.operations` entry starts with its plugin ID, needs a `runtime`, and needs its operation in `capabilities.observe` or `capabilities.veto` for its mode. A manifest has at most 16 hooks.
- A theme's token file matches `theme-tokens.schema.json`. Install refuses a file that misses a role and names each missing role, such as `color.live`. A token file is at most 32 KiB, and a manifest has at most 16 themes. A manifest leaves a theme's `tokens` out; the contribution snapshot fills it with the file's contents.
- A declarative page declares `capabilities.ui` `page` and a panel `panel`; a declarative page without a `source` file has a `runtime`; a static tree file matches `page-tree.schema.json` at install. Every node's `source` is one its page declares.
- A layout names a host `template` or a `template_file`. The file matches `layout-arrangement.schema.json` (provisional) and is at most 4 KiB; a manifest has at most 16 layouts with a file. Install also refuses a file that names a part twice, puts `mode-rail` in a column with other parts, has no list column or two, has no place list or both, uses `mode-places` or `mode-title` without `mode-rail`, or sets `folds_groups` without `all-places`. A manifest leaves a layout's `arrangement` out; the contribution snapshot fills it with the file's contents.

## Declarative pages

A `declarative` pages entry is drawn by Commander from a page tree (`page-tree.schema.json`). The tree is a static `source` file in the package, checked at install, or the plugin renders it. Either way the plugin declares `capabilities.ui: ["page"]` and lists the data sources the page binds in the entry's `sources`; each source ID starts with the plugin ID. A page without a `source` file needs a `runtime`.

### Messages on the MCP pipe

The messages share the plugin's stdio connection with MCP. The host advertises `"experimental": {"agentcommander": {"api": "1"}}` in `initialize`.

| Method | Direction | Kind | Params | Result |
| --- | --- | --- | --- | --- |
| `agentcommander/page/render` | host to plugin | request | `page-request` | `page-render-result`: the tree, and the current value of sources it binds |
| `agentcommander/page/command` | host to plugin | request | `page-command` | any JSON object |
| `agentcommander/page/open`, `page/close` | host to plugin | notification | `page-request` | — |
| `agentcommander/page/data` | plugin to host | notification | `page-data-update` | — |
| `agentcommander/page/changed` | plugin to host | notification | `page-request` | — |

- **Principal.** The pipe is the plugin's identity; it holds no credential. A call from the plugin acts as the plugin, limited to what its manifest declared. A method that does not exist is refused with `-32601`, a notification sent as a request with `-32600`, and a method whose capability the plugin lacks with `-32003`. Each refusal is logged.
- **Commands.** The host sends only a command the rendered tree names: an action's, a control's, a submit's or a node's `command`. Args are at most 16 KiB. A web panel has no tree: it may send only a `contributes.commands` entry of its own plugin that has no `opens`, as `agentcommander/page/command` with the panel's ID as `page`.
- **Data.** A `page/data` value replaces the source's value. The host keeps the last value of each source for the app.
- **Budget.** An update is dropped when its params exceed 64 KiB, when its source has no token left (10 a second, bursts of 20, per source), when no page declares the source, or when the value is not valid `page-data`. Each drop is counted in the source's `dropped` and written to the service log, at most one line per source a second, with a count of the lines held back.
- **Limits.** A render result or static tree is at most 256 KiB and 256 nodes; an aside holds no aside. Render and command each have five seconds. A process restart clears the data and raises the page's `revision`.

### Components

Every node has a `kind`. Data comes inline in `data`, or from the source named by `source`. Once the source has a value, that value replaces `data` whole: a field it leaves out is empty, never the inline one. The service may leave out an empty array, so read a missing `items` as no items. Until the source's first value, `data` draws.

| `kind` | Reads | A press sends |
| --- | --- | --- |
| `page_header` | `kicker`, `title`, `subtitle`, `actions` | each action's `command` with its `args` |
| `data_table` | `columns`, data `rows`, `selection`, `empty` | `command` with `{"id"}` of the row |
| `fact_column` | data `facts`, drawn as a strip of label and value columns | — |
| `callout` | `symbol`, `title`, `detail`, `tone` | — |
| `setting_row` | `title`, `detail`, `control` (`toggle`, `button` or `menu` with `options`), data `value` | the control's `command` with `{"value"}` |
| `filter_chips` | `chips`, data `value` (option by chip ID) | `command` with `{"chip", "option"}` |
| `schema_form` | `schema`, `submit`, data `value` | the submit's `command` with `{"value"}` of the form |
| `tree` | data `nodes` (`page-tree-node`), `selection` | `command` with `{"id"}` of the node |
| `live_list` | data `items`, `selection`, `empty` | `command` with `{"id"}` of the item |
| `inspector` | data `fields` and `text`, `format` | — |
| `log_tail` | data `lines`, `format` | — |
| `aside` | `title`, `children` | — |

Data `title`, `detail` and `tone` update a header or callout while it is shown.

## Routes and events

A plugin with a `runtime` contributes routes under `/v1/plugins/{id}/` and subscribes to event topics.

- **Who calls a route.** `auth` is `plugin`: the local owner calls the route, and the host forwards it to the plugin over its pipe. A plugin holds no credential and never calls the service over HTTP. A bearer or relayed request gets 403 before any lookup. Install refuses `owner`, `worker` and `device` on a contributed route for now.
- **Paths.** A route may not start with a segment the kernel uses under `/v1/plugins/{id}/`: `log`, `enable`, `disable`, `rollback`, `pages`, `contributions`, `grants`, `releases`, `staged`, `updates` or `sharing`. Two routes with the same method may not match the same request, as `/items/new` and `/items/{item}` would, and a parameter appears once per path.
- **Request.** `agentcommander/route/request`, host to plugin, with `route-request` params: the method, the path as declared, each `{name}` value, the query, and the body. The body is a JSON object of at most 256 KiB and must match the route's `request_schema`. No header is forwarded.
- **Response.** The result is a JSON object of at most 256 KiB that matches `response_schema`. The caller receives it with status 200. A JSON-RPC error or an invalid result is 502, and no answer within five seconds is 504. The plugin sets no headers.
- **Subscriptions.** A `subscribe` entry needs a `capabilities.events` pattern that covers it, and the person's consent to that pattern. The host sends `agentcommander/event` notifications with `event-message` params, the topic only; every payload is removed. A delivery starts the plugin's process if it is not running. A plugin that reads slowly misses events.
- **Topics.** Only `workspace.changed`, sent after each durable change to the workspace, reaches a plugin today. Other kernel topics stay inside the service. `publish` entries are accepted and not yet delivered.

## Write tools and hooks

- **Write tools.** A `tools` entry with `action: write` waits for the local owner on every call. The call becomes a `tool_approval` request in its run, shown in Needs you with the choices `allow` and `deny`. Only the owner's reply counts, and it approves that one call: the same tool, version, project and arguments. After five minutes without an answer, when the agent stops waiting, or after a service restart, the call does not run. A call that did not run returns `{"refused": {"by", "reason", ...}}` as its result.
- **Hooks.** A `hooks.operations` entry observes or vetoes `run.start`, `tool.call`, `handoff` or `commit`. A veto hook receives `agentcommander/hook/check` (`hook-check`) before the operation and answers `hook-decision`: `allow`, or `block` with a reason the caller and Needs you show beside the plugin's name. An observe hook receives `agentcommander/hook/observed` (`hook-observation`) after the operation ends.
- **Deadline.** A veto hook has five seconds, including a process start. A late answer, a crashed process or an answer outside `hook-decision` blocks the operation. The person may allow it once or disable the hook. A missed deadline stops the plugin's process, as for any contract call.
- **Subject.** A hook receives what the operation acts on: run start's project, harness and task; a tool call's tool and arguments; a hand-off's title and text; a commit's message and paths. Text is cut to 4 KiB. The capabilities `observe` and `veto` show this at consent.
- **What a hook cannot block.** Disabling or removing a plugin, and disabling a hook, are never hooked.

## Extension points and calls between plugins

A plugin declares `extension_points`, each ID starting with its plugin ID. Another plugin contributes by using the ID as a `contributes` key and naming the owner in `requires.plugins` with a version range.

- **Ranges.** `*`, an exact `1.2.3`, `^1.2`, `~1.2` or `>=1.2.3`, on dotted numbers. A `-` or `+` suffix on the installed version is ignored. Install refuses any other form and a plugin that requires itself.
- **Consent.** Each `requires.plugins` entry is a consent item, kind `requires`, value the plugin ID.
- **Publishing.** An entry is published while the owner is enabled at a version in range and the entry matches the owner's schema. Otherwise the Plugins page names the entry and why: the owner is disabled, not installed, refused or at another version, or `requires.plugins` does not name it. The entry returns when the owner does.
- **Reading.** The owner calls `agentcommander/extensions/list` (plugin to host, request, no params) and gets `{"revision", "contributions"}` with the published entries of its own points. A running owner receives `agentcommander/extensions/changed` (`{"revision"}`) after each registry change.
- **Methods.** A plugin with a `runtime` lists the requests it answers in `methods`, each name starting with its plugin ID.
- **Calling.** The caller sends `agentcommander/plugins/call` with `{"method", "params"?, "parent"?}`. The host forwards it to the declaring plugin as `agentcommander/plugins/handle` with `{"call", "method", "caller": {"id", "version"}, "depth", "params"?}` and returns its result. The host sets `caller` from the pipe the call came on.
- **Refusals.** A call is refused with `-32003` when `requires.plugins` does not name the callee, the callee's version is out of range, or the person did not consent; `-32601` when no enabled plugin declares the method; `-32600` for a plugin's own method; and `-32004` when it breaks a bound. A callee that errs, misses the deadline or is down gives `-32005`.
- **Bounds.** Params and result are each at most 16 KiB. A call has five seconds. A nested call passes the call ID it is answering as `parent`, inherits that deadline and may be at most 4 calls deep. Each plugin has at most 4 calls in flight, which also bounds a chain whose plugins leave `parent` out.

## App points: the transcript, the wall, the message box and the shell

Items 6.9 to 6.11 and 6.13. The Agents system plugin declares `transcript.result_renderers`, `transcript.tool_kinds`, `wall.tiles`, `wall.work_lists`, `pip.rows`, `composer.attachments`, `composer.commands` and `context.actions`. The shell declares `toolbar.readouts`, `search.providers`, `onboarding.steps`, `open.handlers` and `url.handlers` as the owner `commander.shell`; they are not manifest keys of the kernel, so `manifest-v2.schema.json` is unchanged and a manifest carries them as dotted keys. Each schema is self-contained and has no generated type: the app reads the entries from the registry's stream and checks them again.

- The service checks an entry against its schema and publishes it. It runs nothing for these points. A headless host refuses them.
- Every entry's `id` starts with the plugin's ID. A `page`, a `source`, a `place`, an `opens` and a `tool` name the same plugin's own entries; the app leaves out one that does not.
- A press reaches the plugin as `agentcommander/page/command` on the page the entry names, through the owner route `POST /v1/plugins/{id}/pages/{page}/commands`. The args are fixed per point: `{"query"}` or `{"choice"}` for an attachment source, `{"text"}` for a slash command, the subject's ID for a context action, `{"query"}` for a search, `{"item"}` for an open handler. The answer is read as data and cut to the bounds in each schema's description.
- A figure's value comes from a data source of one of the plugin's pages: the value's `title` is the figure, its `detail` the line and its `tone` the tone. An onboarding step is done when its source's `value` is `true`.
- While visible, a wall work list follows a source declared on its plugin's own page through the same page stream used by figures. It reads `value.rows` as a replacement snapshot in array order. Each row needs a stable `id` unique within its list and a `title`. Optional `detail` describes the target, and optional `state` and `tone` show its status. An empty array hides the group. A row opens only an enabled same-plugin `nav.places` destination named by its optional `opens`; a row without a valid target is text. Opening the destination sends no plugin command. A figure and list can read the same source by including both the top-level figure fields and `value.rows` in a snapshot.
- A link is `agentcommander://plugin/<plugin ID>/<name>?item=<text>`. The app shows what it would open and waits for the person.
- An attachment source and a slash command are offered only in a project where one of the plugin's tools is granted.

## Declarative pages over the relay

A friend's Commander can read a declarative page through the relay (plan item 7.5). The request is a variant of the `agent.watch` device action on one of the owner's shared workers, so it needs the friend's current Watch grant on that worker. A press also needs the owner's current Control hand-over of that worker. The owner's device checks both before each request and asks its service on the device-class routes, `/v1/device/plugins/…`. They serve declarative pages only, at most 128 KiB, with fixed error words. Web panels, native pages and plugin routes never travel.

Nothing is shared until the owner turns on sharing for a plugin on this device: `POST /v1/plugins/{id}/sharing` with `{"share_pages": true}` or `agentctl plugin share-pages ID on`. The plugin list's `share_pages` shows the choice. An unshared plugin is absent from the list and its pages are refused by ID. An update that asks for more consent or is signed by another key, and a remove, turn sharing off. A shared plugin's pages are visible to every friend with a Watch grant on any one of the owner's shared workers.

## Conformance suite

Run a plugin folder through the suite before you release it:

```bash
agentctl plugin conformance path/to/plugin
agentctl plugin conformance --press path/to/plugin
```

The suite copies the folder as install does and runs the copy, with a scratch data folder and the environment the host gives a plugin. It installs nothing. Each check starts a fresh process and drives it with the host's own MCP client and page rules ([`conformance.go`](../internal/plugins/conformance.go)). It prints a line per check on stderr and a JSON report on stdout, and exits 1 when any check fails. An SDK's CI runs it against its example plugin and checks the exit code.

| Check | Passes when |
| --- | --- |
| `handshake` | The manifest and its files pass install's checks, and the folder copies as install copies it. Install's probe connects and finds every contributed tool with an object input schema. The plugin answers `ping`. The host's client sends `server/discover` first, so answer an unknown request with `-32601`. |
| `version` | Offered the host's MCP version, or the earlier `2025-06-18`, the plugin answers with a version the host accepts. If `initialize` advertises `experimental.agentcommander.api`, it is `"1"`. |
| `deadlines` | `tools/list`, every page render and every pressed command answer within five seconds. |
| `cancellation` | The plugin still answers `ping` after `notifications/cancelled` for a request it was just sent. It exits on its own within two seconds of its stdin closing. |
| `limits` | Each render result is within 256 KiB and 256 nodes and matches the vocabulary. The host drops none of the `page/data` updates sent while each page is open (64 KiB, 10 a second, bursts of 20). Each pressed command's result is a JSON object of at most 16 KiB. |
| `capabilities` | The host refuses nothing the plugin sends: no unknown `agentcommander/*` method, no method whose capability the manifest leaves out, no notification sent as a request, and no update to a source no page declares. |

- A failed `handshake` skips the other checks. A plugin with no runtime passes `handshake` on its manifest alone and skips the rest.
- The suite opens each runtime page, watches its data for a second, then closes it.
- `--press` also sends each page header action and button control with the args its tree gives. A press can change the plugin's state, so it is off by default. Commands that need a row, item or form value are never pressed.
- The report has `plugin`, `version`, `passed`, and per check `name`, `status` (`pass`, `fail` or `skip`), `problems` and `notes`. On a failure, `stderr` holds the end of the plugin's stderr.
- [`examples/plugins/pages`](../examples/plugins/pages) passes every check with `--press`.

## Not here yet

| Part | Plan item |
| --- | --- |
| Worker- and device-class contributed routes; plugin event publishing; topics with payloads | not planned yet |
| Pages over the relay (device auth class) | 7.5 |
| Veto and plugin-to-plugin call capabilities | 6.6, 6.12 |
