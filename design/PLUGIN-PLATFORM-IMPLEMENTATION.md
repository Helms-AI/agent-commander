# Plugin platform: implementation plan

Status: proposed, 2026-11-29. [Issue #269](https://github.com/Helms-AI/agent-commander/issues/269). Tracking: [#358](https://github.com/Helms-AI/agent-commander/issues/358). This plan implements the [plugin platform architecture](PLUGIN-PLATFORM.md). Read that first; this document does not repeat its reasoning.

## How the work runs

- **Two tracks per phase.** Frontend items go to Claude Fable and load the `frontend-design` skill first. Backend items go to Codex. The tracks run in parallel subagents.
- **One issue, one worktree, one PR per item.** Each item below links to its GitHub issue. Start it with `agentflow start <issue> --worktree`.
- **New surfaces need an approved mockup first.** Items 3.2, 3.6, 4.6, 6.3, 6.7, 6.8, 6.10 and 7.4 start with a mockup that the owner approves; verification compares with it.
- **Verification closes each phase.** Codex drives the running app through Computer Use and compares each state with its approved screenshot. A phase is done when its verification item passes.
- **Each phase ships.** The app works after every phase. Until a feature moves, its old code path stays.
- **Pattern check per item.** Before coding, read the item's row in the architecture plan's pattern table. Start with the simpler alternative it names. Record the choice in `design/PATTERN-DECISIONS.md` with source and test evidence in the same PR.
- **Design rules per frontend item.** Update `DESIGN.md`, `design/system/ATOMIC-DESIGN.md` and `design/system/tokens.json` in the same commit as any new component, token or motion.

Owner codes: **F** frontend (Claude Fable), **B** backend (Codex or Claude), **V** verification (Codex), **X** another repository, delegated with `agentflow delegate`.

## Phase 0: contract

Goal: One source of truth that Go, Swift and both SDKs are generated from. No behaviour changes.

| Item | Owner | Work | Done when | After |
| --- | --- | --- | --- | --- |
| [0.1](https://github.com/Helms-AI/agent-commander/issues/270) | B | **Write the plugin contract.** JSON Schema for manifest schema 2 and for each kernel extension point's contribution: navigation, pages, themes, layouts, commands, routes, events, tools, state. Include the `mcpbridge` tool list and the tray verbs, which 0.4 generates from. | Every schema validates its example files in a Go test | — |
| [0.2](https://github.com/Helms-AI/agent-commander/issues/271) | B | **Generate Go and Swift types from the contract.** `make generate`, and a CI check that fails on drift. | CI fails when a schema changes without regenerated code | 0.1 |
| [0.3](https://github.com/Helms-AI/agent-commander/issues/272) | B | **Read manifest schema 2.** Optional `runtime`, plus `capabilities`, `requires` and `extension_points`. Read schema 1 through an adapter and migrate `installed.json`. | A theme-only manifest installs; the schema 1 example plugin still installs and runs | 0.2 |
| [0.4](https://github.com/Helms-AI/agent-commander/issues/273) | F | **Generate the tool and tray verb enums.** Replace the hand-copied `CommanderTool` and `MultiplayerVerb` enums with generated ones. | A tool added in Go appears in Swift after `make generate`; existing tests pass | 0.2 |
| [0.5](https://github.com/Helms-AI/agent-commander/issues/274) | B | **Describe the service routes in the contract.** One entry per route: path, method, request and response shape, and the auth class it should have. This is the input to 1.2 and 5.16. | A test fails when a registered route has no entry | 0.1 |

Each issue also names its main files.

## Phase 1: kernel and registry

The shell and the service build themselves from contributions. Nothing looks different.

| Item | Owner | Work | Done when | After |
| --- | --- | --- | --- | --- |
| [1.1](https://github.com/Helms-AI/agent-commander/issues/275) | B | **Service contribution registry.** Typed points, an owner and version per contribution, add and remove while running, a snapshot and an owner-only change stream. | A test adds and removes a contribution and a connected stream sees both | 0.2 |
| [1.2](https://github.com/Helms-AI/agent-commander/issues/276) | B | **Declare an auth class on every route.** Owner, worker, device or plugin. Remove the inline `actor != ""` checks. | A table test lists every route with its class; a worker token is refused on every owner route | 0.5 |
| [1.3](https://github.com/Helms-AI/agent-commander/issues/277) | B | **Bind plugins and grants live.** No restart. A running worker keeps the tool versions it started with. | Grant a tool with the service running; the next worker sees it | 1.1 |
| [1.4](https://github.com/Helms-AI/agent-commander/issues/278) | B | **Plugin-owned extension points for system plugins.** A system plugin declares a point with a schema; the registry validates contributions against it. | An invalid contribution is refused with the schema error | 1.1 |
| [1.5](https://github.com/Helms-AI/agent-commander/issues/279) | B | **Enable and disable a third-party plugin.** Lifecycle states (installed, consented, enabled, running, degraded, disabled, removed) and owner routes to enable and disable. Disabling withdraws contributions, stops the process and keeps the data. | Disable removes the plugin's tools from the next worker; enable restores them | 1.3 |
| [1.6](https://github.com/Helms-AI/agent-commander/issues/280) | F | **Build navigation from contributions.** App registry and a system plugin protocol in Swift. `CommanderNavigation` comes from contributions, with the ordering rule and stable ⌘-numbers. | `ShellNavigationTests` and `ShellLiveTests` pass unchanged | 0.2 |
| [1.7](https://github.com/Helms-AI/agent-commander/issues/281) | F | **Page router on the registry.** A place ID resolves to a page builder, replacing the if/else chain. | Every existing place opens the same page | 1.6 |
| [1.8](https://github.com/Helms-AI/agent-commander/issues/282) | F | **Commands and shortcuts on the registry.**  | `CockpitShortcutTests` pass unchanged | 1.6 |
| [1.9](https://github.com/Helms-AI/agent-commander/issues/283) | F | **Mirror the service registry in the app.** Follow the change stream and cache the last third-party snapshot for offline use. | With the service stopped, the shell and every system page still draw | 1.1, 1.6 |
| [1.10](https://github.com/Helms-AI/agent-commander/issues/284) | F | **Plugins page: live changes, enable and disable.** Remove the restart-required notice. Add enable and disable to a plugin's row. | A grant or a disable shows as applied at once | 1.3, 1.5 |
| [1.11](https://github.com/Helms-AI/agent-commander/issues/285) | V | **Verify phase 1: no visible change.** Compare every mode with its approved capture. | Captures match for Agents, Network, People, Teams, Harnesses, Plugins and Settings | 1.7, 1.8, 1.10 |

## Phase 2: themes and layouts

A theme or layout arrives as a contribution, including from a plugin with no process.

| Item | Owner | Work | Done when | After |
| --- | --- | --- | --- | --- |
| [2.1](https://github.com/Helms-AI/agent-commander/issues/286) | B | **Topic-based event bus.** Per-subscriber filters and redaction, replacing the empty `signalConsole` signal. | A subscriber to one topic receives only that topic; existing streams behave as before | 1.1 |
| [2.2](https://github.com/Helms-AI/agent-commander/issues/287) | B | **Validate theme and layout contributions.** Check a theme against the role set. Install plugins that have no runtime. | A theme missing a role is refused at install with the role's name | 0.3, 1.1 |
| [2.3](https://github.com/Helms-AI/agent-commander/issues/288) | F | **Themes as contributions.** Open the `ThemeID` enum. Black glass and Console become contributions of an Appearance system plugin; Preferences lists whatever is registered. | `ThemeTests` pass; an example theme plugin appears in Preferences and applies live | 1.6, 1.9, 2.2 |
| [2.4](https://github.com/Helms-AI/agent-commander/issues/289) | F | **Layouts as contributions.** Navigation template and density. Bring the grouped sidebar and Needs you first templates to live quality. | Each host template can be chosen in Preferences and passes verification | 2.3 |
| [2.5](https://github.com/Helms-AI/agent-commander/issues/290) | B | **Example theme and layout plugin.**  | Installs from the folder with no process started | 2.2 |
| [2.6](https://github.com/Helms-AI/agent-commander/issues/291) | V | **Verify phase 2: themes and layouts.** Each theme and layout in the window, tray and PiP, with Increase Contrast and Reduce Transparency on and off. | Captures recorded; Console, Terminal and Pretty unchanged | 2.3, 2.4 |

## Phase 3: declarative pages and SDKs

A third-party plugin shows a native page with no host code written for it. The phase closes on a fixture plugin in this repository. Items 3.10 to 3.15 depend on other repositories and float.

| Item | Owner | Work | Done when | After |
| --- | --- | --- | --- | --- |
| [3.1](https://github.com/Helms-AI/agent-commander/issues/292) | B | **Page protocol.** `agentcommander/page/*` methods, the page vocabulary schema, the plugin principal for host calls over the MCP pipe, and data-source notifications with a rate and size budget. | A fixture plugin renders a page and pushes updates; an oversized or too-frequent update is dropped and logged | 1.3, 2.1 |
| [3.2](https://github.com/Helms-AI/agent-commander/issues/293) | F | **Declarative page renderer.** Map the vocabulary to existing atoms and molecules. Add tree, live list and inspector components. | Every vocabulary element renders in the design preview in both themes | 3.1 |
| [3.3](https://github.com/Helms-AI/agent-commander/issues/294) | F | **Third-party places and pages in the Plugins mode.** With an offline note when the service is down. | The fixture plugin's place appears on enable and goes on disable, with no restart | 1.10, 3.2 |
| [3.4](https://github.com/Helms-AI/agent-commander/issues/295) | B | **Conformance suite.** Runs any plugin binary through handshake, version negotiation, deadlines, cancellation, size limits and undeclared capabilities. | The fixture plugin passes; a deliberately broken fixture fails each check | 3.1 |
| [3.5](https://github.com/Helms-AI/agent-commander/issues/296) | B | **Third-party routes and event subscriptions.** A plugin contributes routes under `/v1/plugins/{id}/…` with the plugin auth class, and subscribes to event topics its capabilities allow. | A fixture route answers its owner; an event outside the plugin's capabilities never reaches it | 1.2, 2.1, 3.1 |
| [3.6](https://github.com/Helms-AI/agent-commander/issues/297) | F | **Declarative navigation templates.** A third-party layout arranges the host's navigation components. Propose the description format in `DESIGN.md` first. | An example template draws the same places and emits the same navigation actions | 2.4, 3.2 |
| [3.7](https://github.com/Helms-AI/agent-commander/issues/298) | B | **Fixture page plugin.** A dependency-free example with a page, a live list and an action. | Passes the conformance suite | 3.1 |
| [3.8](https://github.com/Helms-AI/agent-commander/issues/299) | B | **Plugin author guide.** How to write, test and release a plugin against the contract. | A reader can build the fixture plugin from the guide alone | 3.4, 3.7 |
| [3.9](https://github.com/Helms-AI/agent-commander/issues/300) | V | **Verify phase 3: fixture plugin page.**  | Captures match the approved mockups | 3.3, 3.6 |
| [3.10](https://github.com/Helms-AI/agent-commander/issues/301) | X | **Go SDK (public repository).** Generated from the contract. | Its example plugin passes the conformance suite | 3.4 |
| [3.11](https://github.com/Helms-AI/agent-commander/issues/302) | X | **Node SDK (public repository).** Generated from the contract. The repository does not exist yet. | Its example plugin passes the conformance suite | 3.4 |
| [3.12](https://github.com/Helms-AI/agent-commander/issues/303) | X | **Plugin template (public repository).** A starter plugin with a release workflow that produces the assets 4.4 expects. | A plugin made from the template installs from its release | 3.10, 4.4 |
| [3.13](https://github.com/Helms-AI/agent-commander/issues/304) | X | **`adag.mqtt` serves its panel as a declarative page.** Move the bridge's data behind the plugin. Delegated to that plugin's repository. | The plugin passes conformance and shows figures, topic tree, live list and inspector | 3.4 |
| [3.14](https://github.com/Helms-AI/agent-commander/issues/305) | F | **Remove the MQTT panel from the host.**  | No reference to `adag.mqtt` remains in `Sources/` | 3.13 |
| [3.15](https://github.com/Helms-AI/agent-commander/issues/306) | V | **Verify the MQTT page.** Compare with the approved MQTT panel capture. | Differences recorded and accepted or fixed | 3.14 |

## Phase 4: Harnesses and GitHub install

The first full system plugin, and the first plugin installed from a release. 4.1 is the hardest item and can start as soon as phase 1 is done. 4.4 to 4.6 need only phase 0.

| Item | Owner | Work | Done when | After |
| --- | --- | --- | --- | --- |
| [4.1](https://github.com/Helms-AI/agent-commander/issues/307) | B | **Harness contribution point.** Each harness supplies its launcher and its history reader. Break up the launch chain and the `HarnessInstance` prefix switches. Claude and Codex become contributions. Move one harness at a time, Claude first, keeping the old chain as fallback. | Claude, Codex, SSH and reattach runs pass their existing tests through the new point | 1.1, 1.4 |
| [4.2](https://github.com/Helms-AI/agent-commander/issues/308) | B | **Harnesses system plugin, service half.** Routes, events and settings through the registry. A third-party plugin may contribute an ACP adapter. | A fixture plugin's harness appears under Available and starts a session | 4.1 |
| [4.3](https://github.com/Helms-AI/agent-commander/issues/309) | F | **Harnesses system plugin, app half.** Mode, places and pages through the registry; harness identity and accent from contributions. | The Harnesses mode is unchanged; a contributed harness shows its own name and accent | 1.7, 4.2 |
| [4.4](https://github.com/Helms-AI/agent-commander/issues/310) | B | **Install from a GitHub release.** `agentctl plugin install owner/repo[@tag]` through `gh`: platform asset choice, checksum, publisher signature, key pinned on first install, rollback. Decide how much of `internal/catalog` to share. | Install, update and rollback pass against a fixture release; a changed key stops the update | 0.3 |
| [4.5](https://github.com/Helms-AI/agent-commander/issues/311) | B | **Capabilities and consent.** Record what was consented to. Ask again when an update adds a capability. | An update with a new capability stays staged until consent | 0.3 |
| [4.6](https://github.com/Helms-AI/agent-commander/issues/312) | F | **Install consent sheet.** Capabilities, source repository and publisher key. | The sheet shows every declared capability before anything is enabled | 4.5 |
| [4.7](https://github.com/Helms-AI/agent-commander/issues/313) | V | **Verify phase 4: Harnesses and a release install.**  | Captures match; the installed plugin runs | 4.3, 4.4, 4.6 |

## Phase 5: the remaining system plugins

The kernel names no feature. Each item moves one feature's navigation, pages, routes, events or models behind its system plugin. Items are independent of each other after 5.1.

| Item | Owner | Work | Done when | After |
| --- | --- | --- | --- | --- |
| [5.1](https://github.com/Helms-AI/agent-commander/issues/314) | B | **Per-plugin state sections.** Outside the whole-state rollback, with migrations, and a projection section per plugin. | A plugin's state survives a failed core mutation | 1.1 |
| [5.2](https://github.com/Helms-AI/agent-commander/issues/315) | F | **Agents and Projects, app half.**  | The kernel check (5.17) passes for this feature | 4.3 |
| [5.3](https://github.com/Helms-AI/agent-commander/issues/316) | B | **Agents and Projects, service half.** Run and worker routes, AG-UI streams. | The kernel check (5.17) passes for this feature | 4.2, 5.1 |
| [5.4](https://github.com/Helms-AI/agent-commander/issues/317) | F | **Needs you, app half.**  | The kernel check (5.17) passes for this feature | 4.3 |
| [5.5](https://github.com/Helms-AI/agent-commander/issues/318) | B | **Needs you, service half.** Request and elicitation routes. | The kernel check (5.17) passes for this feature | 4.2, 5.1 |
| [5.6](https://github.com/Helms-AI/agent-commander/issues/319) | F | **Network and the tray, app half.**  | The kernel check (5.17) passes for this feature | 4.3 |
| [5.7](https://github.com/Helms-AI/agent-commander/issues/320) | B | **Network, service half.** Network coordinator routes and the network tools. | The kernel check (5.17) passes for this feature | 4.2, 5.1 |
| [5.8](https://github.com/Helms-AI/agent-commander/issues/321) | F | **People.**  | The kernel check (5.17) passes for this feature | 4.3 |
| [5.9](https://github.com/Helms-AI/agent-commander/issues/322) | F | **Teams, app half.**  | The kernel check (5.17) passes for this feature | 4.3 |
| [5.10](https://github.com/Helms-AI/agent-commander/issues/323) | B | **Teams, service half.** Workspace hand-off routes. | The kernel check (5.17) passes for this feature | 4.2, 5.1 |
| [5.11](https://github.com/Helms-AI/agent-commander/issues/324) | F | **Hosts, app half.**  | The kernel check (5.17) passes for this feature | 4.3 |
| [5.12](https://github.com/Helms-AI/agent-commander/issues/325) | B | **Hosts, service half.**  | The kernel check (5.17) passes for this feature | 4.2 |
| [5.13](https://github.com/Helms-AI/agent-commander/issues/326) | F | **Plugins, Settings and Appearance.** Preference sections become a point. | A system plugin adds a preference section without editing `SetupPages.swift` | 4.3 |
| [5.14](https://github.com/Helms-AI/agent-commander/issues/327) | B | **Linear, companions and core tools as contributions.** The composition root reads the registry. | `main.go` names no integration | 4.2 |
| [5.15](https://github.com/Helms-AI/agent-commander/issues/328) | B | **`agentctl` subcommands as contributions.**  | Usage text is built from the registry | 1.1 |
| [5.16](https://github.com/Helms-AI/agent-commander/issues/329) | F | **One generated service client and one stream client.**  | The three copied stream clients are gone | 0.5 |
| [5.17](https://github.com/Helms-AI/agent-commander/issues/330) | B | **Kernel check.** A test that fails when a kernel package or file imports or names a feature. It holds an allow-list that shrinks as features move. | The allow-list is empty when phase 5 ends | 1.1, 1.6 |
| [5.18](https://github.com/Helms-AI/agent-commander/issues/331) | V | **Verify phase 5: every mode.**  | Captures match | 5.2 to 5.16 |

## Phase 6: the wider extension surface

Independent of phase 7.

| Item | Owner | Work | Done when | After |
| --- | --- | --- | --- | --- |
| [6.1](https://github.com/Helms-AI/agent-commander/issues/332) | B | **Plugin index format, update checks and a notice bus.** A general notice bus replaces catalog-only notices. | An update to an installed fixture plugin raises a notice | 4.4 |
| [6.2](https://github.com/Helms-AI/agent-commander/issues/333) | X | **Plugin index (public repository).** The list the Browse page reads. The repository does not exist yet. | The app reads the index and lists its entries | 6.1 |
| [6.3](https://github.com/Helms-AI/agent-commander/issues/334) | F | **Browse and Updates pages.**  | A plugin installs from Browse through the consent sheet; an update can be approved or rolled back | 4.6, 6.1 |
| [6.4](https://github.com/Helms-AI/agent-commander/issues/335) | B | **Write tools.** Each call approved through Needs you. | A write call waits for approval; a refusal reaches the agent as data | 5.5 |
| [6.5](https://github.com/Helms-AI/agent-commander/issues/336) | F | **Needs you request kinds from contributions.** Including write-tool approval. | A plugin's request shows its own verbs and urgency | 5.4, 6.4 |
| [6.6](https://github.com/Helms-AI/agent-commander/issues/337) | B | **Hooks: observe and veto.** A plugin holding the veto capability may block any hooked operation: run start, tool call, hand-off, commit. | A veto blocks each operation in tests, and each names the plugin and reason | 3.5 |
| [6.7](https://github.com/Helms-AI/agent-commander/issues/338) | F | **Show a blocked operation.** In the transcript and in Needs you. | The person sees which plugin blocked what, and why | 6.6 |
| [6.8](https://github.com/Helms-AI/agent-commander/issues/339) | F | **Web panel host.** Sandboxed web view, theme tokens as CSS variables, host bridge, no network unless declared. Check alignment with MCP Apps `ui://` resources. | A fixture panel draws themed and cannot reach an undeclared host | 3.3 |
| [6.9](https://github.com/Helms-AI/agent-commander/issues/340) | F | **Pretty result renderers and tool kinds from contributions.** Pretty is the only transcript view after #371. | A plugin tool's result draws in its declared shape | 5.2 |
| [6.10](https://github.com/Helms-AI/agent-commander/issues/341) | F | **Wall tiles and PiP rows.**  | A fixture plugin's tile and row appear and update | 5.2 |
| [6.11](https://github.com/Helms-AI/agent-commander/issues/342) | F | **Composer attachments, slash commands and context actions.**  | A fixture attachment source resolves into a prompt | 5.2 |
| [6.12](https://github.com/Helms-AI/agent-commander/issues/343) | B | **Third-party extension points and dependencies.** `requires` resolution and host-routed calls between plugins. | Plugin B contributes to plugin A's point; removing A disables B's entry and says so | 1.4, 3.5 |
| [6.13](https://github.com/Helms-AI/agent-commander/issues/344) | F | **Remaining shell points.** Search providers, onboarding steps, toolbar readouts, open and URL handlers. | One fixture contribution per point works | 5.13 |
| [6.14](https://github.com/Helms-AI/agent-commander/issues/345) | B | **Remaining backend points.** Agent packs, task and version-control integrations. | Linear is re-expressed as a task integration | 5.14 |
| [6.15](https://github.com/Helms-AI/agent-commander/issues/346) | V | **Verify phase 6.**  | Captures match the approved mockups | 6.3 to 6.13 |

## Phase 7: hosts, teams and the relay

Independent of phase 6.

| Item | Owner | Work | Done when | After |
| --- | --- | --- | --- | --- |
| [7.1](https://github.com/Helms-AI/agent-commander/issues/347) | B | **Headless hosts load backend plugins.** Plugins with no UI. The Mac deploys them through the host deploy path. | A tool plugin runs on a Linux host and its tool is callable from the Mac | 4.4, 5.12 |
| [7.2](https://github.com/Helms-AI/agent-commander/issues/348) | B | **Relay named registries.** Selection, transport, delivery, discovery, identity and device actions. | Startup rejects a duplicate name and an incompatible version | — |
| [7.3](https://github.com/Helms-AI/agent-commander/issues/349) | B | **Workspace plugin recommendations.** In the relay and the device agent. | A member's device learns a workspace's list | 5.10 |
| [7.4](https://github.com/Helms-AI/agent-commander/issues/350) | F | **Recommendation prompt.** Leads to the same consent sheet. | Nothing installs without consent | 4.6, 7.3 |
| [7.5](https://github.com/Helms-AI/agent-commander/issues/351) | B | **Declarative pages over the relay.** Behind a device auth class and the Watch and Control grants. | A remote plugin page is refused without a grant and served with one | 3.1, 1.2 |
| [7.6](https://github.com/Helms-AI/agent-commander/issues/352) | F | **Remote plugin pages in the cockpit.** Web panels are not offered remotely. | The page draws and updates | 3.3, 7.5 |
| [7.7](https://github.com/Helms-AI/agent-commander/issues/353) | V | **Verify phase 7 across two machines.**  | Captures recorded | 7.4, 7.6 |

## Later

Not scheduled. Each needs its own decision before it starts.

| Item | Owner | Work | Done when | After |
| --- | --- | --- | --- | --- |
| [L.1](https://github.com/Helms-AI/agent-commander/issues/354) | B | **Sandbox enforcement of declared capabilities.** Network and file access, enforced per plugin. | A plugin cannot reach an undeclared host or path | 4.5 |
| [L.2](https://github.com/Helms-AI/agent-commander/issues/355) | B | **Install by building a Go repository from source.** At a pinned commit, with the local Go toolchain. | A tagged Go plugin repository installs without a release | 4.4 |
| [L.3](https://github.com/Helms-AI/agent-commander/issues/356) | B | **Third-party relay extensions.** Out of process, with their conformance suite. | A fixture extension passes the suite | 7.2 |
| [L.4](https://github.com/Helms-AI/agent-commander/issues/357) | B | **Open relay resource, knowledge and claim kinds.** Replace the Postgres CHECK constraints with registered kinds, working with peers on mixed versions. | A new kind registers without a schema migration | 7.2 |

## Decisions taken for the single-branch build

The user asked on 2026-11-29 for the whole plan in one pull request ([#360](https://github.com/Helms-AI/agent-commander/pull/360)), with a coordinator session making the decisions it needs. That replaces "one issue, one worktree, one PR per item" above for this build. Each decision below was decided by the coordinator under the user's delegation, open to reversal. The second machine for 7.7 is the user's own permission.

| Item | Decision |
| --- | --- |
| 4.4 | Releases are signed with the ed25519 publisher signature only, with the key pinned on first install. GitHub artifact attestations are a later addition. |
| 4.4, 4.5 | Decided during the build: install stages first and runs nothing; consent names the key fingerprint and the staged digest, and only then does the install probe start the plugin. The consent items are the manifest's `capabilities` plus the runtime itself and each `env_allow` variable, so an update that adds a process or reads a new variable asks again. An update with the pinned key and nothing new installs at once. A changed key stops the update; there is no key rotation, so the person removes the plugin, which forgets the pin, and installs again. A local folder cannot replace a plugin installed from a release. Rollback swaps the current and kept previous versions, and refuses to return from a release to a local folder version, which would drop the pin. Archives may not contain links. `internal/catalog` is not shared. |
| 6.6 | A veto hook that times out or has crashed blocks the operation (fail closed) and raises it in Needs you with "Allow once" and "Disable this hook". |
| 6.4 | Decided during the build: a write call waits in its own HTTP request for up to five minutes, as a `tool_approval` request in the run with the choices `allow` and `deny`. Only the local owner's reply approves it, and only for that one call; a timeout, the caller leaving or a restart cancels it and writes nothing. A refusal is the call's result, `{"refused": {...}}`. A plugin write tool is a consent item (`write`), so an update that adds one asks again. Schema 1 stays read only. An MCP client whose tool call timeout is shorter than the wait, such as a 60 second default, ends the call first; nothing is written. A hosted observer of the worker sees the request and its arguments, as it sees a provider permission today, and cannot answer it. After approval the tool keeps its five second run deadline; a write that misses it has an unknown effect and is not retried. |
| 6.6 | Decided during the build: the point is `hooks.operations`, a kernel point. The capabilities `observe` and `veto` list operations and are consent items. The hooked operations are `run.start` (`POST /v1/runs`), `tool.call` (a coordinator's scoped tool call, asked before any write approval), `handoff` (a workspace hand-off reaching this Mac) and `commit` (a worker's `coding/commit`). Integration into the target branch, worker delegation and provider-native tool permissions are not hooked. A veto hook has five seconds, including a process start; a deadline miss stops the plugin's process, as for any contract call. "Allow once" lets the next identical operation through that one hook, once, within ten minutes, and is forgotten at restart; it applies to a failure only, not to a hook's own block. A hook sees the subject in `hook-check.schema.json`: run start's task, a tool call's arguments, a hand-off's text and a commit's message and paths, each cut to 4 KiB. |
| 3.10, 3.11, 3.12, 6.2 | Published on 2026-11-30. 3.10 and 3.11 are met. 3.12 is not: no plugin made from the template has been released and installed. 6.2 is published empty; the app reading it is not checked. Before that: The user authorized creating public repositories `agent-commander-sdk-go`, `agent-commander-sdk-node`, `agent-commander-plugin-template` and `agent-commander-plugin-index`, under this repository's owner. Create each only when its content is ready and passes conformance. Before the first push, check every file for secrets, personal data, internal host names, local paths and code beyond the contract and SDK, and confirm with the user. They use the MIT license, named in each README and in package metadata; that does not license this repository. |
| 3.13, 3.14, 3.15 | Left undone: `adag.mqtt` lives in another repository, and delegating to it needs the user's word. |
| 3.2, 3.6, 4.6, 6.3, 6.7, 6.8, 6.10, 7.4 | The mockup is committed and built on as provisional; each goes in the demo for the user's approval. |
| 6.9, 6.10, 6.11, 6.13 | Built as provisional, with pictures for the user's approval, as far as stands without the cockpit-screen move; see "Items 6.9 to 6.11 and 6.13" below. An attachment source and a slash command are offered only for a plugin with a tool granted in the run's project. A link to a plugin never opens anything before the person chooses Open. |
| 1.2 | Decided during the build: `/v1/health` is an owner route and refuses a worker token. `agentctl start` probes without one. |
| 3.5 | Decided during the build: the plugin auth class needs no token. The local owner calls a contributed route and the kernel forwards it over the plugin's pipe; a bearer or relayed request is refused. Install accepts only `auth: plugin` on a contributed route, refuses kernel segments and routes that match the same request, and forwards no headers. Only `workspace.changed` reaches a plugin, with no payload; `workspace.output` stays inside the service because its timing describes terminal activity. A delivery starts the plugin's process. `publish` entries are accepted and not delivered. |
| 1.5 | Decided during the build: `installed`, `consented` and `removed` cannot occur yet, `loaded` means the record is applied as written, and `degraded` does not cover a crashed process. A build older than this one cannot read an `installed.json` that holds a disabled plugin. |
| 1.10 | Decided during the build, open to the user's review: each plugin row has an enable switch, the list's minimum width rises from 392 to 445 pt, a load error gets its own callout, and an unknown state keeps the older wording. |
| 3.3 | Decided during the build, open to the user's review: a window on a place whose plugin is disabled goes to Installed; a place ID that a system page draws is refused even while the system doesn't list it; one plugin page is held at a time, so coming back to a place reads it again; a web panel place is listed and shows a placeholder until 6.8. |
| 2.2 | Decided during the build: a layout with `template_file` is refused until 3.6; a theme token file is limited to 32 KiB and a manifest to 16 themes. |
| 3.6 | Decided during the build, open to the user's review: the template format (`format`, one or two `columns` of `parts`, `folds_groups`) and its seven parts; no part for Settings, which the host always draws; a pinned inbox takes the Needs you row out of the mode's list too; a template file is limited to 4 KiB and a manifest to 16 declarative layouts; the snapshot's layouts entry carries the file's contents in `arrangement`. The host templates stay compiled in and are not drawn through the arrangement renderer. |
| 4.1 | Decided during the build: a plugin-defined extension point needs a dotted ID, and the registry refuses a single-word one, because manifest schema 2 accepts no undotted `contributes` key outside the kernel's. The Harnesses points become `harnesses.entries` and `harnesses.providers`. The harness point is a Go contract inside the provider package for now; the Harnesses system plugin publishes it through the registry in 4.2. Built-in adapters and registered ACP profiles stay on the old launch chain. |
| 4.2 | Decided during the build: `harnesses.providers` is not a separate point, because a harness entry carries its ACP adapter. The Harnesses system plugin declares only `harnesses.entries`, and its routes stay on the service's own paths: the kernel's `routes` point places a plugin's routes under `/v1/plugins/{id}`. A third-party entry carries identity, accent, models, CLI names to look up and the adapter, and no install, sign-in or status command. Its ID starts with the plugin's ID and a dot. Its adapter gets a plugin process's environment, so `HOME` is the plugin's data directory. A plugin's harness starts only from an owner launch on this Mac and has no history reader yet. The contribution snapshot starts at revision 1, because the point's declaration is its first change. |
| 4.4, 4.5 | Decided during the build: an update to an older version waits for consent even with the pinned key, and a plugin that ships a harness adapter asks for process consent. |
| 5.1 | Decided during the build: sections live in `plugin-state/` beside `state.json`, one file per section and one per project for a project section, so a rollback of the run state never reaches them. A read migrates in memory and writes nothing; the first write keeps the older version's file as a backup. A value from a newer version, or one the section does not migrate from, is kept unread and never overwritten. A plugin's projection section is the workspace feed's `plugins` member, absent until a plugin projects. Removing a plugin keeps its sections, as disabling does. Only system plugins reach sections for now, from Go; a third-party plugin's access needs routes under `/v1/plugins/{id}` and its migrations run in its own process, both later. |
| 6.1 | Decided during the build, open to the user's review: update checks run only when asked, through `POST /v1/plugins/updates/check` or `agentctl plugin updates --check`; nothing checks on a timer, at service start or when a stream connects, and reading notices never runs `gh`. A check reads the newest release's signed statement, signature and key, at most 73 KiB per plugin, and stages and installs nothing; the person takes the update through the existing stage and consent steps. A newest release signed by another key raises a failure notice and is not offered; a failed `gh` call raises none. The release's `publisher.pem` supplies the key, as before. The index's optional `publisher_key_fingerprint` can only refuse a release signed by another key (`plugins.CheckIndexEntry`); it never stands in for consent. The index lists no versions, and has no trust, verification or URL field. `GET /v1/catalog/notices/events` stays unchanged for the app's adapter item; the notice bus, `GET /v1/notices/events`, carries the same notices beside plugin ones. |
| 6.12 | Decided during the build: a third-party point's ID starts with its plugin's ID. An entry to another third party's point needs that owner in `requires.plugins` at a version in range; the range forms are `*`, `1.2.3`, `^1.2`, `~1.2` and `>=1.2.3`. Entries are held back, not refused at install, so a contributor installs before its owner. Removing, disabling, refusing or downgrading the owner makes the entry the contributor's problem on the Plugins page, naming the needed plugin, and the plugin shows as degraded. A callee lists its requests in a new manifest field, `methods`. A call needs the callee in `requires.plugins`, in range, with the new consent kind `requires`; it is at most 16 KiB each way, has five seconds, may nest 4 deep through `parent`, and each plugin has at most 4 calls in flight. A plugin cannot call its own method through the host. |
| 6.14 | Decided during the build, open to the user's review: the Agents system plugin (`commander.agents`) declares `integrations.tasks` and `integrations.vcs`, and the Teams system plugin (`commander.teams`) declares `agent.packs`. An entry's ID is its plugin's ID or starts with it and a dot, for system plugins too. Linear is the system plugin `commander.linear`, and its one `integrations.tasks` entry names `linear.issue.read`. The tool, its grant settings (`credential`, `team_ids`), `tool-grants.json` and the key files in `linear-credentials/` are unchanged, and agentctl's composition root still binds the tool by name; binding from the registry stays with 5.14. Closed defaults: no entry of the three points has a credential field, and Commander passes no key it holds to a plugin; a third-party tracker gets its own secrets only through `env_allow`, which is already a consent item. A third-party task entry is kept only when `read_issue` is a published read tool of the same plugin, so it cannot name Linear's tool or another plugin's. `integrations.vcs` entries are listed only: run worktrees, commits and integration keep calling Git (`internal/worktrees`), and Git is the Agents plugin's own entry. A per-project choice of version control would move `Worker` and `LaunchSpec` out of `store.go`, which phase 5 has not done. `agent.packs` entries are listed only: no run, prompt or agent receives a pack's files, because anything an agent reaches needs a per-project grant and packs have none. No new consent kind; a headless host still refuses the three points. A pack's `file` is checked by pattern only, not for presence in the package, while packs are listed only. A plugin installed under a system plugin's ID is refused at every sync and no longer withdraws that system plugin's entries and points (before, a refused `commander.harnesses` record removed the Harnesses point at the first sync and took it at the next). Each system plugin's declaration and entry takes a revision at start-up, so the contribution snapshot no longer starts at revision 1, and it now carries the system plugins' own entries, which the app already skips. |
| 7.5 | Decided by the coordinator, beyond the plan: a plugin's pages travel only after the owner turns on "share its pages with people" for that plugin on this device, with `POST /v1/plugins/{id}/sharing` (`{"share_pages": bool}`) or `agentctl plugin share-pages ID on\|off`. It is off by default, for installed and system plugins too. A manifest, install, update, bearer, plugin, device or hosted request cannot set it. An update that adds consent items or changes the publisher key, and a remove, turn it off; turning it off ends held reads. The choice is per plugin, not per person: a shared plugin's pages are visible to anyone with a Watch grant on any one of the owner's shared workers. It is stored in `plugins/page-sharing.json`; `installed.json` is unchanged, and an older build ignores the new file. |
| 7.5 | Decided during the build, open to the user's review: pages travel as a payload variant of `agent.watch`, so the Watch grant on one of the owner's shared workers lets the friend list and read the declarative pages of the owner's shared plugins. A press needs the Watch grant and a current Control hand-over of that worker. The device class is the owner socket with an `Agent-Commander-Device` header; the device agent, not the service, checks the grant, because grants live on the owner's device. Pages are polled: each read is a relay request that spends a Watch use, needs approval when the Watch grant asks for it, and keeps the page open for 30 seconds. A read is at most 128 KiB. |
| 7.1 | Decided during the build, open to the user's review: `agentctl host plugin-deploy DESTINATION --plugin ID` sends a plugin installed on this Mac to the host, and the host's `agentctl host plugin-install` installs it only when the package's ID, version, digest and consent items equal the statement of what the owner consented to on the Mac, and a release's key equals the host's pin. A plugin with no recorded consent, a turned-off plugin and a plugin whose files changed are refused on the Mac. A headless host takes only `tools`, `routes`, `events`, `hooks.operations` and `state.sections`; a UI capability, harness entries, plugin-defined points and declared extension points are refused. The Mac's package is sent as is, not rebuilt for the host, so a package holding a macOS binary fails the host's install probe; staging a Linux release asset for a host is a later addition, because consent would then name another digest. The deploy grants nothing; a tool needs a project grant on the host. Only install travels: enable, disable, update and remove on a host are later. |
| 7.3 | Decided during the build, open to the user's review: only the workspace's owner sets its recommendation list; group owners and relay admins cannot. An entry has the plugin index entry's fields and no tag, so a member installs the newest release through staging and the consent sheet, and `publisher_key_fingerprint` can only refuse a release signed by another key. A list holds at most 32 entries; names and descriptions are plain text. Devices learn the list by reading it (`workspace-plugins`); no relay event announces a change. The relay table is new and additive. |
| 5.2, 5.3, 5.17 | Decided by the coordinator, open to reversal: an entry leaves the allow-list only by a real move behind a system plugin. What cannot move without a rewrite or a behaviour change is listed as remaining. 5.2, 5.4, 5.6 and 5.13 stay open where they hit the cockpit screen. |
| L.1 to L.4 | Out of this build. |
| 7.1, 7.7 | Verify across two machines. The user authorized using a machine on their private network. Prefer a lab or idle one; install only under a user account in its own directory; do not stop or change services already running there; remove what was installed. This repository is public, so describe the machine generically, such as "a Linux lab host", never by name or address. |

## Phase 5 stopped at the cockpit screen: re-planning needed (plan only)

Re-planned: [phase 5 and the remaining work, in two lanes](PLUGIN-PLATFORM-PHASE5.md). Its order and owners replace the steps below. The rest of this section records where the work stopped.

Remaining kernel check entries: 407. Item 5.17 ([#330](https://github.com/Helms-AI/agent-commander/issues/330)) stays open. The MQTT entries are a named exception until 3.13 to 3.15 happen; the Harnesses entries are assigned to 5.2 and 5.3.

The check now also counts a member that a feature file adds with a Swift `extension` (of a kernel, feature or framework type) when a kernel file uses it. Before, a client route could leave the list by moving into `extension ServiceClient` in a plugin's file while the window model still called it. The rule revealed 68 entries; they are added below as honest counts, and the list only shrinks from here. The entry an item places it under follows the kernel file that makes the call, as before: a plugin route that `CockpitModel.swift` calls is under 5.13, not 5.16.

| Allow-list section | Entries left | Before the extension rule |
| --- | --- | --- |
| 5.2 | 151 | 129 |
| 5.3 | 26 | 26 |
| 5.4 | 23 | 21 |
| 5.5 | 1 | 1 |
| 5.6 | 72 | 65 |
| 5.7 | 0 | 0 |
| 5.8 | 11 | 7 |
| 5.9 | 8 | 7 |
| 5.10 | 1 | 1 |
| 5.11 | 3 | 3 |
| 5.12 | 0 | 0 |
| 5.13 | 38 | 24 |
| 5.14 | 1 | 1 |
| 5.15 | 2 | 2 |
| 5.16 | 16 | 9 |
| Harnesses (assigned to 5.2 and 5.3) | 49 | 39 |
| MQTT (3.14, on hold) | 5 | 5 |

How the 176 entries cleared since the check was added were cleared, compared with git history from the first allow-list to the current branch. No existing kernel file was turned into a feature file. Every Go entry left by a real move: the Go rule already counted a method that a feature file declares on a kernel type.

| Item | Cleared | Moved into an extension the kernel still calls | Moved behind a plugin |
| --- | --- | --- | --- |
| 5.3 | 80 | 0 | 80 |
| 5.5 | 10 | 0 | 10 |
| 5.7 | 1 | 0 | 1 |
| 5.8 | 1 | 1 (`HarnessFeed.notifyOutsideWindow`) | 0 |
| 5.9 | 2 | 1 (`LiveShell.isTeamsPlace`) | 1 |
| 5.10 | 8 | 0 | 8 |
| 5.11 | 1 | 0 | 1 |
| 5.12 | 1 | 0 | 1 |
| 5.13 | 4 | 1 (`PluginPlace.afterWithdrawal`) | 3 |
| 5.14 | 5 | 0 | 5 |
| 5.15 | 25 | 0 | 25 |
| 5.16 | 24 | 20 (the plugin, harness, adapter update, transcript, tool detail, project and run routes of `ServiceClient`) | 4 (the provider session and elicitation routes, which only their features call) |
| Harnesses | 13 | 0 | 13 |
| MQTT | 1 | 0 | 1 |

One of the 23 extension moves is still not counted: `CockpitModel` calls `ServiceClient.interruptWorker`, which moved into `InterruptReceipt.swift`, but `CockpitModel` declares an `interruptWorker` of its own, so the word is ambiguous and the rule skips it. The rule also skips `sortedKeys` and `isNull`, which Foundation and CoreGraphics declare too.

Item 5.2 could not move as a plain refactor. `CockpitScreen` (about 1,900 lines) shares focus, the request drawer and stack, key handling and its change reactions between the shell and the wall. Every run component is used by that screen, so moving one would make the screen name a feature. Items 5.4, 5.6 and 5.13 edit the same files. None of the work below has started; the user decides whether it should.

The app halves of 5.8, 5.9, 5.11, 5.13 and 5.16 moved what a plain refactor can. The six plugin values, their pages and commands are in their features' files. Preference sections are a point, so 5.13's own criterion is met. Every event stream uses one transport, so 5.16's criterion is met. Each feature's routes left `ServiceClient.swift`, but most moved into `extension ServiceClient` in the feature's file and the window model still calls them; those calls are now counted under the item of the calling file. What is left needs the steps below or a decision:

| Item | Entries left | What they need |
| --- | --- | --- |
| 5.8 | 11 | Four calls from the shell and the launch delegate into the people model's extensions (presence, admin, activity watch). Step 2 for the presence types in the shell's profile row (5 entries). Step 3 and the URL handler point of 6.13 for the link window, which the cockpit and the launch delegate open (2) |
| 5.9 | 8 | `LiveShell.isTeamsPlace`, which the shell calls from its own extension in a Teams file (1). Step 2 for the Teams page state and the workspace list (3). A destination point for the window router, which names Teams places and keys (3). A decision on `MultiplayerOutputWell`, a Teams molecule the page renderer draws: whether it joins the shared vocabulary (1) |
| 5.11 | 3 | Step 2. The window model owns the hosts model, because that model chooses the service every request goes to |
| 5.13 | 38 | The window model's calls to the plugin routes in `extension ServiceClient` (13) and the window's call to `PluginPlace.afterWithdrawal` (1): step 2, so the Plugins plugin owns its feeds and calls its own routes. Step 2 for the plugin feeds, tallies and contexts (14). Step 4 for the consent and grant sheets and the Plugins page's selection (3). Step 3 for the Settings scene and the launch preference (2). A decision on the settings form types the page renderer draws, and on the plugin names the registry mirror reads (5) |
| 5.16 | 16 | The client reads AG-UI values and JSON dictionaries through helpers that feature files add with `extension` (7 of these). The run and worker types the client declares name the AG-UI value types, the interrupt receipt and the prompt capabilities: the decision on kernel types below, and the service-side question about `Worker` and `Run`. The client is not generated from the route table yet |

Add the extension points in this order. Each step is useful by itself and keeps the app working.

| Step | Extension point | What it unblocks | Risk |
| --- | --- | --- | --- |
| 1 | Plugin-owned command handlers: a command carries its own action and enablement | Agents cases leave `CockpitCommand`; shell key handling stops naming features | Low to medium. Shortcut tests exist; key routing with focus is checked only by hand |
| 2 | Plugin-owned navigation state and context: each system plugin keeps its selection and reads its own model | `ShellContext` and `ShellNavigationState` lose `wall`, `projects` and `harnesses` | Medium. Selection restore and deep links can break silently |
| 3 | Toolbar items and scenes from plugins, with their environment stores | `AgentCommander.swift` stops declaring the native terminal scene and injecting feature stores | Medium. Window and scene behaviour is not covered by tests |
| 4 | Overlays and sheets from plugins, with one focus order the shell owns | The request drawer and stack leave the screen; the wall can move | High. They draw over every page, and focus order affects keyboard and assistive use |
| 5 | Move the wall and its components behind the Agents plugin | The 5.2 entries clear | High until a visual and keyboard check of the running app exists |

Two smaller questions need a decision first: whether the JSON value and stream parser types the page renderer uses (`AGUIValue`, `AGUIEventStreamParser`, `AGUIStreamError`) become kernel types, and the same for `AdapterUpdateFeed.sleep`.

On the service side, `Worker`, `Run`, `Question`, `LaunchSpec` and `database` stay in `store.go`, and the workspace feed builds its `runs` member itself. Moving them touches the state file's types and the rollback path, so it needs its own design. The kernel check does not see types declared inside kernel files.

The service halves of 5.5, 5.7, 5.10 and 5.12 and the agentctl items 5.14 and 5.15 moved the same way: each plugin's routes or subcommands sit in its own files, and a root file lists them. 5.7 and 5.12 are done. What remains needs the same kind of rewrite:

| Item | Entries left | Why it stays |
| --- | --- | --- |
| 5.5 | 1 | `activeElicitation` types a field of the `service` struct in `store.go` |
| 5.10 | 1 | `workspaceHandoff` is a state file type: `database.WorkspaceHandoffs` in `store.go` |
| 5.14 | 1 | `toolregistry.Registry` keeps its companions in a field typed `[]Companion`. Both composition roots still list tools and companions by name; reading the registry is open |
| 5.15 | 2 | `serve` builds the launcher (`provider.NewWithToolRegistry`) and the hosted access (`prepareHosted`) and serves with them. Moving them needs a start-up contribution point |

### Items 6.9 to 6.11 and 6.13: what was built without the cockpit-screen move

These items rest on 5.2 and 5.13, which stopped at the cockpit screen. They were built as far as stands without that move, and the kernel check's allow-list did not grow. Every surface is provisional until its picture is approved, and none has been checked in the running app. The shell's five points are declared by the owner `commander.shell` and are not kernel manifest keys (decided during the build, open to reversal).

| Item | Point | Built | Does not stand yet, and why |
| --- | --- | --- | --- |
| 6.9 | `transcript.result_renderers` | A plugin tool's result draws as a table, key-value list, diff, image, link list or tree, in Pretty only | Nothing. Console and Terminal are frozen and do not read it |
| 6.9 | `transcript.tool_kinds` | The call's line uses the plugin's kind and sentences, and a closed group counts it under the kind | The entry's symbol is not drawn: a Pretty activity line has no symbol, and adding one changes every line. The background job line and a console's call title keep "Called extension" |
| 6.10 | `wall.tiles` | The "From plugins" group, last in the Agents wall's scroll, following its data sources while the wall shows. A tile that opens a place is a keyboard stop (`WallContributedBand`, [approved mockup](mockups/phase6-wall-and-pip.md)) | Native capture and keyboard walkthrough against the mockup are pending. The opened place leads with a "Back to (run)" button; it and Return to wall (⌘[) return to that run's wall and the pressed control. Focused command and presentation tests passed |
| 6.10 | `wall.work_lists` | Each list with a row is a group of its own after "Reviews and fan-outs" and before "From plugins": title, row count, plugin name, then up to twenty wall work rows read from the list's page source. A row opens only a listed place of its own plugin | Native capture and keyboard walkthrough are pending. A row has no symbol or action of its own: the contract has neither |
| 6.10 | `pip.rows` | Up to three rows under the request in the PiP. A row that opens a place is one keyboard stop after the request's controls | The PiP shows only while a request waits, so the rows do too. Opening a place leaves the request and its draft; Back from that place returns the keyboard to the row, or to the coordinator when the row is gone. Focused tests passed. The running-app keyboard walkthrough still needs to verify that the floating PiP becomes key on Back |
| 6.11 | `composer.attachments` | A source in the Pretty message box: a picker, then text the person reads, removes or sends | The Terminal composer does not offer it. The grant check uses the selected run's project, which the window model supplies |
| 6.11 | `composer.commands` | Slash commands in the Pretty message box, by press | No keyboard selection in the list: the box's key handling belongs to the cockpit screen's focus order (step 4) |
| 6.11 | `context.actions` | Menu items on a run, a worker, a place and a plugin tool's result | A worker's and a run's menus are kernel organisms, so the items are a kernel component placed in them. No failure is shown when a plugin does not answer a press |
| 6.13 | `toolbar.readouts` | Up to three cells in the toolbar | Nothing |
| 6.13 | `open.handlers`, `url.handlers` | A link shows what it would open and waits for Open; a handler shows a place and sends the item | The plugin's page must select the item itself: the window keeps no plugin selection (step 2) |
| 6.13 | `search.providers` | Read, asked on a press, results drawn | Not placed: the live window has no search surface. Search history is a gallery page only |
| 6.13 | `onboarding.steps` | Read, with the completion check, and drawn | Not placed: the live window has no first-run flow. The first-run page is a gallery page only |

## Visual checks so far

Codex, through Computer Use. Verdicts as Codex wrote them. 1.11 and 2.6 stay open.

### On `007a7e4`, `develop` at `da9c561` as the baseline

| Check | Verdict | Not checked or open |
|---|---|---|
| 1.11 | PASS: equal size and mode shortcuts, common sidebar places and built-in toolbar; NOT CHECKED in full: page and approved-capture parity, menu-bar comparison | Only the app menu of the develop build was read: its accessibility tree lists "Quit and Keep Windows" after a plain click; on-screen visibility is unverified. The `a92679f` FAIL below is still open. |
| 2.6 | **FAIL: transcript parity**; PASS on recheck (`37423cd` against `aae4780`): Terminal attach and Terminal under Harbor | Pretty lists each plan step and status, Console and Terminal show only the count, the same in both builds. The earlier attach failure is fixed by #368 on `develop`. Still not checked: the full theme, layout and accessibility-setting matrix, pixel parity, and the menu-bar tray. |
| 3.9 | PASS | |
| 6.3 | PASS for local Browse and read-only Updates | Publisher-key wording; release staging, consent, update and rollback. |
| 6.4, 6.5 | PASS: review before approval, drawer and PiP before approval, Allow, Refuse | The drawer and PiP show the call as text, not as the call card. |
| 6.6 | PASS: inspector and log, Allow once and Disable hook; NOT CHECKED: operation retries | Same-run retries, single use, and a fresh start with the hook disabled. |
| 6.7 | PASS | |
| 6.8 | PASS: panel and bridge, boundaries; NOT CHECKED: theme change and declared-host fetch | A refused undeclared command only says "The plugin didn't answer the command." |
| 6.9 | PASS | |
| 6.10 | PASS: PiP queue and navigation; NOT CHECKED: wall tiles, PiP lifetime | The test data has no worker, so there was no wall. |
| 6.11 | PASS: run, result and place actions; NOT CHECKED: worker action, attachment, slash commands | The test data has no worker or message box. |
| 6.13 | **FAIL: toolbar readouts**, fixed in `6c36a23` and **PASS** on recheck; PASS: local URL handlers; NOT CHECKED: minimum width, search provider and onboarding | The live window never put the readouts in its native toolbar. |
| 7.4 | PASS: inspector; NOT CHECKED: service field and recipient view | The recipient view needs a relay and a second account or machine. |

### On `a92679f`, `develop` at `c0a30c1` as the baseline

| Check | Verdict | Open points |
|---|---|---|
| 1.11 | **FAIL**: unexpected app-menu differences | About, Hide, Quit and Help names differ; "Quit and Keep Windows" appears only in the branch build. The cause is not confirmed. Open. |
| 2.6 | **FAIL**: main window passed, transcript coverage incomplete | Superseded by the `007a7e4` result above. |
| 3.9 | PASS | The Installed list needed Refresh; fixed, and passed on `007a7e4`. |
| 4.7 | PASS for Harnesses | A signed release install was not checked. Not repeated. |

Both builds also differ from some approved captures (Preferences, New run). That predates this work.

## Returning to an older build

Only `plugins/installed.json` in the data folder changes to a format an older build refuses. This build writes it as schema 2 at the first install, removal, enable or disable. Before that write it keeps the old file as `plugins/installed.json.schema1.bak`, and never overwrites that copy.

To return to a build that reads only schema 1:

1. Quit the app and stop the service.
2. In the data folder, copy `plugins/installed.json.schema1.bak` over `plugins/installed.json`. With no backup there was no older file: delete `plugins/installed.json`.
3. Reinstall any plugin installed, upgraded or removed since the backup. The restored list does not know about newer installs, and an entry whose files are gone is refused.

A release install stages into `plugins/.releases/`, which an older build ignores; delete it after returning. A plugin installed from a release keeps its `source`, `consent` and `previous` fields only in schema 2, so the restored schema 1 file does not list it.

Update checks are saved in `plugins/.updates.json`, which an older build ignores; deleting it only forgets the last check.

A plugin write tool records `"action": "write"` in `plugins/installed.json`, and a hook plugin records `capabilities.observe` or `capabilities.veto` there. A build older than items 6.4 and 6.6 refuses the whole file when any installed plugin has either, so it never binds a write tool as a read tool. Remove those plugins before returning, or follow the steps above. Disabled hooks are saved in `plugins/hooks.json`, which an older build ignores. A write tool request in `state.json` carries `kind` and `tool_call`, which an older build ignores: it shows a cancelled request, or after a crash a pending one whose answer runs nothing.

Other state: `tool-grants.json` keeps its format, and an older build skips a grant for a tool it does not have. The service's run state keeps its format. `app/plugin-contributions.json` is a new cache that an older build ignores.

Plugin state sections live in `plugin-state/` in the data folder, outside `state.json`, and an older build ignores the folder. When a build carries an older version of a plugin than the one that last wrote a section, it keeps that section unread and never overwrites it. Before a newer version first writes a section, it keeps the older value as `<section file>.v<N>.bak`. To give a returned build the value it wrote, copy that backup over the section file. Deleting `plugin-state/` resets every plugin's sections.

## Order

- Phase 0 first. Items 4.4 and 4.5 need only phase 0 and can start early.
- Phase 1: the service items (1.1 to 1.5) and app items (1.6 to 1.8) run in parallel.
- Item 4.1, the hardest, starts as soon as phase 1 is done; it does not wait for phases 2 and 3.
- Phases 2 and 3 follow phase 1. Items that depend on other repositories (3.10 to 3.15) do not hold up phase 4.
- Phase 5 follows phase 4; 5.1 (state sections) and 5.17 (kernel check) go first; the other items are measured against them.
- Phases 6 and 7 are independent of each other.

The `After` column is the authority for each item.

## Risks

| Risk | What we do |
| --- | --- |
| 4.1 is the hardest item: launch, reattach and history are woven together | Move one harness at a time behind the point, Claude first, keeping the old chain as fallback until each passes |
| The declarative vocabulary proves too small for real pages | The MQTT panel sets the first bar; web panels in 6.8 are the escape hatch |
| A veto hook stalls all work | 6.6 must ship with a deadline and a stated failure policy before any third-party veto is enabled |
| "No visible change" phases regress pixels | Each ends with a verification item against approved captures |
| Work in other repositories (3.10 to 3.13) lags | The fixture plugins in this repository keep phases 3 and 4 unblocked |
