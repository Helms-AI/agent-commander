# Plugin platform: phase 5 and the remaining work, in two lanes

Status: active. The original redesign was planned against `develop` at `30a8bd9`. Tracking: [#358](https://github.com/Helms-AI/agent-commander/issues/358). It replaces the "re-planning needed" steps in the [implementation plan](PLUGIN-PLATFORM-IMPLEMENTATION.md#phase-5-stopped-at-the-cockpit-screen-re-planning-needed-plan-only). The owner has authorized the redesign.

**One Codex coordinator owns both lanes.** Lane A owns the Mac app. Lane B owns the service, tools, relay, releases and verification. The coordinator assigns independent work to Codex engineering subagents and tmux sessions, and assigns UI and design to Claude sessions. Each issue starts in its own worktree from current `origin/develop`. The coordinator integrates completed items after the appropriate [verification gate](../.codex/rules/WORKFLOW.md#develop-verification), using one PR per issue. Apply fast develop verification to eligible remaining Phase 5 work and run the full gate on the final integrated revision. Section 4 defines exclusive file ownership and the coordinated exceptions.

The Phase 5 issues are linked below and in the [tracking checklist](https://github.com/Helms-AI/agent-commander/issues/358#phase-5-coordination).

## 1. Before the lanes start

Complete the preflight in order before either lane begins changes on shared surfaces. Independent research and coordination can start earlier.

| Order | What | Why | Who |
| --- | --- | --- | --- |
| 1 | **Record the split of PR [#241](https://github.com/Helms-AI/agent-commander/pull/241).** Complete. | Preserve the original draft as evidence and reapply only the missing behavior in independently scoped follow-ups. | Coordinator |
| 2 | **[#371](https://github.com/Helms-AI/agent-commander/issues/371) Make Pretty the only transcript view.** Remove Terminal and Console; keep views pluggable. | It deletes code the redesign would otherwise move, and edits the same files. | Merged in [#373](https://github.com/Helms-AI/agent-commander/pull/373) |
| 3 | **#374 Split the shared files by lane** (section 4). | Both lanes would otherwise edit the same allow-list. | Merged in [#405](https://github.com/Helms-AI/agent-commander/pull/405) |

After #371, #291 verifies Pretty and the retained harness sign-in sheet. Reconcile the legacy Console wording in implementation item 6.9 and architecture open point 4 with #371. The harness sign-in sheet, SwiftTerm, the read-only terminal service route and `agentctl terminal observe` stay.

### PR #241 follow-ups

[Draft PR #241](https://github.com/Helms-AI/agent-commander/pull/241) remains open as source evidence. Its split is tracked by [#237](https://github.com/Helms-AI/agent-commander/issues/237). The Pretty-only change for [#371](https://github.com/Helms-AI/agent-commander/issues/371) landed in [PR #373](https://github.com/Helms-AI/agent-commander/pull/373). No work from the broad draft must land before the redesign.

| Lane | Follow-up |
| --- | --- |
| A | [#390](https://github.com/Helms-AI/agent-commander/issues/390) approved Quiet rollout, and [#391](https://github.com/Helms-AI/agent-commander/issues/391) native review routing and focus. |
| A | [#72](https://github.com/Helms-AI/agent-commander/issues/72) retains native Pretty and request rendering. [#19](https://github.com/Helms-AI/agent-commander/issues/19) retains native tray triage and exact window links. |
| B | [#392](https://github.com/Helms-AI/agent-commander/issues/392) provider evidence, [#393](https://github.com/Helms-AI/agent-commander/issues/393) coordinator-operation receipts, and [#394](https://github.com/Helms-AI/agent-commander/issues/394) phone triage. The phone triage follow-up landed in [PR #424](https://github.com/Helms-AI/agent-commander/pull/424). |

## 2. The cockpit redesign

### Where phase 5 stopped

407 kernel references to features remained at the stop point. Most were in three files that shared one object graph: `CockpitView.swift`, `ShellLive.swift` and `CockpitModel.swift`. `CockpitScreen` (about 1,900 lines) holds the wall, the request drawer and stack, keyboard focus, key handling and the data reactions. `CockpitPresentationState` holds the selection and page state of every feature.

### Target

```
Kernel (names no feature)                 System plugins
┌──────────────────────────────┐          ┌───────────────────────────────┐
│ ServiceConnection            │          │ Agents: wall, zoom, groups,   │
│ WindowShell: frame, places,  │◄─────────│   runs model, composer        │
│   toolbar, page router       │ session  │ Needs you: drawer, stack, PiP │
│ one focus order              │ per      │ Network, People, Teams, Hosts │
│ overlay host                 │ window   │ Harnesses, Plugins, Settings  │
│ command dispatch             │          └───────────────────────────────┘
└──────────────────────────────┘
```

Plugins never import each other's screens. They meet through two kernel values: the existing open request (`CommanderOpenRequest`) and a new neutral attention entry (who asks, which target, urgency, verbs).

### Five seams, added in this order

Each step keeps the app working and shows no visible change.

| Step | Seam | What it replaces | Risk |
| --- | --- | --- | --- |
| 1 | A command carries its ID, handler and enablement. The kernel keeps only the mode keys. | Feature cases in `CockpitCommand`; the `perform` switch | Low to medium |
| 2 | `makeWindowSession(host)` on `CommanderSystemPlugin`: the session owns its selection, model, follow task, navigation figures, pages and fallback place. | Feature fields in `ShellContext`, `ShellNavigationState`, `CockpitPages`, `CockpitPresentationState` | Medium: restore and links can break silently |
| 3 | A session supplies its toolbar items, environment, sheets and link handlers. Scenes are listed in one root file, as `SystemPlugins.all` is, because SwiftUI scenes are static types. | `AgentCommander.swift` and `SingleInstanceLaunch.swift` naming features | Medium |
| 4 | An overlay host with layers (inline, drawer, floating, sheet, panel) and **one focus order the shell owns**. A focus target is (plugin ID, opaque key). | The drawer, stack and PiP inside `CockpitScreen`; three `@FocusState` values | High |
| 5 | The wall moves into the Agents session. | The rest of `CockpitScreen`; run types in `Components.swift` and `Organisms.swift` | High |

Rejected: marking `CockpitView.swift` as a feature file (the check forbids it, and nothing would move); a message bus between plugins (direct calls through the host are enough).

### Shared vocabulary decisions

- `AGUIValue`, `AGUIEventStreamParser`, `AGUIStreamError` and the stream's sleep are kernel types: a JSON value and an event-stream parser.
- The generic lamp, avatar, band, field and output-well components that the shell and page renderer draw join the kernel vocabulary under neutral names.
- The plugin settings form types the page renderer draws are kernel types.

### Service half

`Worker`, `Run`, `Question`, `LaunchSpec`, `database` and the `service` struct name features. Each built-in feature registers a **state section**. The kernel persists the sections under the existing top-level keys of `state.json`, with the same defaults, omitted fields and native-session output filtering. Preserve atomic writes, whole-state rollback across these sections, the HTTP API and the JSON feed. The existing plugin state store retains its independent persistence and rollback behavior. The workspace feed's `runs` member comes from the Agents section. The alternative, embedding feature structs in `database`, keeps the format but still names every feature, so it is rejected.

### Gate for steps 4 and 5

The [#377 baseline](verification/phase5-baseline/README.md) records the keyboard focus order and captures taken after #371 landed and before #378. Steps 4 and 5 merge only after a visual and keyboard check against it, in the running app. Do not use VoiceOver.

The kernel check misses feature concepts declared in kernel files. Verify the declarations and responsibilities named below in addition to pruning the corresponding allow-list entries.

## 3. Items

Roles: **UI** = Claude (loads `frontend-design`; SwiftUI views and design). **Eng** = Codex (everything else, including non-UI Swift). **Verify** = Codex through Computer Use, with an independent reviewer and a record of the revision tested.

"Check passes" means: `make test` and `make test-native` pass, and the allow-list entries the item names are deleted, not moved.

### Lane A: the Mac app

| Item | Role | After | Acceptance | Verification |
| --- | --- | --- | --- | --- |
| [#378](https://github.com/Helms-AI/agent-commander/issues/378) Shared vocabulary | UI + Eng | #374, #377 | The decisions above are applied; no entry for them remains in `PluginPage*`, `NetworkPageMolecules`, `ThemeAtoms`, `ContributionMirror`, `ServiceClient` | Check passes; gallery renders unchanged |
| [#379](https://github.com/Helms-AI/agent-commander/issues/379) Step 1: commands | Eng + UI | [#378](https://github.com/Helms-AI/agent-commander/issues/378) | `CockpitCommand` has no feature case; every key does what it did | Shortcut tests unchanged; each key pressed in the app |
| [#380](https://github.com/Helms-AI/agent-commander/issues/380) Step 2: window sessions | Eng + UI | [#379](https://github.com/Helms-AI/agent-commander/issues/379) | `ShellContext`, `ShellNavigationState` and `CockpitPages` have no feature member; follow tasks live in sessions | Selection restore and every `agentcommander://` link, cold and warm |
| [#381](https://github.com/Helms-AI/agent-commander/issues/381) Step 3: toolbar, scenes, environment, links | UI | [#380](https://github.com/Helms-AI/agent-commander/issues/380) | `AgentCommander.swift` and `SingleInstanceLaunch.swift` have no entry | Menu bar item, Settings, sheets and second-launch handoff |
| [#382](https://github.com/Helms-AI/agent-commander/issues/382) Step 4: overlay host and focus order | UI | #381, #377 | Drawer, stack and PiP are drawn by Needs you through the host; the shell holds the only focus order | Keyboard order and captures match #377, in both themes and at minimum width |
| [#383](https://github.com/Helms-AI/agent-commander/issues/383) Split the window model | Eng | [#380](https://github.com/Helms-AI/agent-commander/issues/380) | `CockpitModel`, `CockpitContent` and `CockpitActions` name no feature or are gone; `Run` and `Worker` leave `ServiceClient.swift` | Check passes; reconnect and host switch in the app |
| [#315](https://github.com/Helms-AI/agent-commander/issues/315) 5.2, step 5: the wall | UI | #382, #383 | No 5.2 entry (151 today) | Wall, zoom, groups, split, keyboard and captures match #377 |
| [#317](https://github.com/Helms-AI/agent-commander/issues/317) 5.4 Needs you | UI | [#382](https://github.com/Helms-AI/agent-commander/issues/382) | No 5.4 entry (23) | Drawer, queue, PiP, link to a request |
| [#319](https://github.com/Helms-AI/agent-commander/issues/319) 5.6 Network and tray | UI | [#382](https://github.com/Helms-AI/agent-commander/issues/382) | No 5.6 entry (72) | Network pages, tray, remote tiles on the wall |
| [#321](https://github.com/Helms-AI/agent-commander/issues/321) 5.8 People | UI | [#381](https://github.com/Helms-AI/agent-commander/issues/381) | No 5.8 entry (11) | Presence, admin, invite window |
| [#322](https://github.com/Helms-AI/agent-commander/issues/322) 5.9 Teams | UI | [#381](https://github.com/Helms-AI/agent-commander/issues/381) | No 5.9 entry (8) | Workspace pages and tray links |
| [#324](https://github.com/Helms-AI/agent-commander/issues/324) 5.11 Hosts | UI | [#381](https://github.com/Helms-AI/agent-commander/issues/381) | No 5.11 entry (3) | Host switch changes every request's service |
| [#326](https://github.com/Helms-AI/agent-commander/issues/326) 5.13 Plugins, Settings, Appearance | UI | [#382](https://github.com/Helms-AI/agent-commander/issues/382) | No 5.13 entry (38) | Install, consent, grant, enable, Preferences |
| [#384](https://github.com/Helms-AI/agent-commander/issues/384) Harness entries, app half | UI + Eng | [#381](https://github.com/Helms-AI/agent-commander/issues/381) | No Harnesses entry under `Sources/` | Sign-in sheet, accents, adapter updates |
| [#385](https://github.com/Helms-AI/agent-commander/issues/385) New Run offers Codex (defect) | UI + Eng | #315 | The New Run form uses the existing Codex launch and readiness contracts to offer a ready coordinator or explain why it is unavailable | Verify ready and unavailable profiles in the app |
| [#305](https://github.com/Helms-AI/agent-commander/issues/305) 3.14 remove MQTT panel | UI | [#304](https://github.com/Helms-AI/agent-commander/issues/304) | No `adag.mqtt` in `Sources/`; prune the 3.14 allow-list entries | Run the kernel check, then #306 |
| [#336](https://github.com/Helms-AI/agent-commander/issues/336) 6.5 request kinds | UI | #317, #335 | The drawer and PiP draw a tool approval as its call card and show the plugin request verbs and urgency | A write call from a fixture plugin |
| [#341](https://github.com/Helms-AI/agent-commander/issues/341) 6.10 wall tiles and work lists | UI | #315, approved mockup | Plugin tiles have their own group and focus; `wall.work_lists` draws; plugin tiles and PiP rows appear and update | Compare with the approved mockup using a fixture plugin on a run with workers |
| [#344](https://github.com/Helms-AI/agent-commander/issues/344) 6.13 search and onboarding | UI | #380, #326, approved mockup | The live window places search providers and onboarding steps. Toolbar readouts, open handlers and URL handlers continue to work | One fixture per point |
| [#72](https://github.com/Helms-AI/agent-commander/issues/72), [#19](https://github.com/Helms-AI/agent-commander/issues/19), [#51](https://github.com/Helms-AI/agent-commander/issues/51), #237 | UI + Eng | #315 | Their own criteria. #51's boxes are ticked: check and close it. Service work they need goes to lane B as a new issue | Their own |

Left out of 6.9 and 6.11 when they closed, and not planned here: the result symbol in a Pretty activity line, and keyboard selection in the slash command list.

### Lane B: service, tools, relay, releases and verification

| Item | Role | After | Acceptance | Verification |
| --- | --- | --- | --- | --- |
| [#374](https://github.com/Helms-AI/agent-commander/issues/374) Split shared files | Eng | #371 and the #241 preflight | Section 4 files exist. The checker classifies entries by inspected language and checks both ownership maps. Prune mode updates each changed list independently | `make test`, split/prune fixtures, and no cross-lane list changes |
| [#375](https://github.com/Helms-AI/agent-commander/issues/375) Managed Codex coding workers (defect) | Eng | [#374](https://github.com/Helms-AI/agent-commander/issues/374) | A Codex worker can edit, test and commit in its own worktree inside Commander, with the same limits as a Claude coding worker | A real coding assignment, with refusals for paths and network outside its limits |
| [#376](https://github.com/Helms-AI/agent-commander/issues/376) Built-in state sections | Eng | [#374](https://github.com/Helms-AI/agent-commander/issues/374) | Feature sections own `Worker`, `Run`, `Question` and `LaunchSpec`. Keep the existing JSON contract, native-session output filtering and atomic persistence | Load, mutate and reload a recorded older state; prove whole-state rollback on failure across sections |
| [#316](https://github.com/Helms-AI/agent-commander/issues/316) 5.3 Agents service | Eng | [#376](https://github.com/Helms-AI/agent-commander/issues/376) | No 5.3 entry (26) | Route table unchanged; run, reattach and restart |
| [#318](https://github.com/Helms-AI/agent-commander/issues/318) 5.5 Needs you service | Eng | [#376](https://github.com/Helms-AI/agent-commander/issues/376) | No 5.5 entry (1) | Elicitation tests |
| [#323](https://github.com/Helms-AI/agent-commander/issues/323) 5.10 Teams service | Eng | [#376](https://github.com/Helms-AI/agent-commander/issues/376) | No 5.10 entry (1) | Older state with a hand-off loads |
| [#386](https://github.com/Helms-AI/agent-commander/issues/386) Harness entries, service half | Eng | [#376](https://github.com/Helms-AI/agent-commander/issues/376) | No Harnesses entry under `internal/` | Claude, Codex and a plugin harness launch |
| [#327](https://github.com/Helms-AI/agent-commander/issues/327) 5.14 tools and companions | Eng | [#376](https://github.com/Helms-AI/agent-commander/issues/376) | No 5.14 entry (1); composition roots name no integration | Grants and companion probe |
| [#328](https://github.com/Helms-AI/agent-commander/issues/328) 5.15 `agentctl` start-up point | Eng | [#376](https://github.com/Helms-AI/agent-commander/issues/376) | No 5.15 entry (2) | `agentctl serve`, local and hosted |
| [#329](https://github.com/Helms-AI/agent-commander/issues/329) 5.16 one client | Eng | all lane A Phase 5 moves | Codex generates the Swift service client from the route table and adopts it in the same coordinated PR. Preserve the shared stream transport and remove the 5.16 entries | Run generation and both suites; verify stream reconnects |
| [#330](https://github.com/Helms-AI/agent-commander/issues/330) 5.17 close the check | Eng | all app and service extractions, including #329, #384, #386 and #305 | Allow-lists are empty and the test refuses a new entry | `make test` |
| [#387](https://github.com/Helms-AI/agent-commander/issues/387) Owner CLI board access (defect) | Eng | none | An owner can read the board through the CLI using existing owner authorization. Preserve the existing `tray handoffs` and `tray sent` receipt paths | Read the board and observe hand-off status using owner CLI commands |
| [#388](https://github.com/Helms-AI/agent-commander/issues/388) Terminal test leaves tmux servers (defect) | Eng | #371 | The opt-in native terminal observer test tears down the socket, tmux server and model processes owned by its fixture on success and failure | Run the opt-in test and induce a fixture failure. Check only fixture-owned processes and sockets |
| [#303](https://github.com/Helms-AI/agent-commander/issues/303) 3.12 plugin template | Eng, other repository | #301, #310 | A template plugin installs from its release | Install a signed release in Commander |
| [#333](https://github.com/Helms-AI/agent-commander/issues/333) 6.2 plugin index | Eng, other repository | #332 | The app lists the index | Open Browse in Commander |
| [#304](https://github.com/Helms-AI/agent-commander/issues/304) 3.13 | Eng, other repository | owner's word | Its own criteria | Conformance suite |
| [#347](https://github.com/Helms-AI/agent-commander/issues/347) 7.1 | Eng | none | A tool plugin runs on a Linux host and is called from the Mac | The SSH path on a lab host |
| [#354](https://github.com/Helms-AI/agent-commander/issues/354) to [#357](https://github.com/Helms-AI/agent-commander/issues/357) L.1 to L.4 | Eng | #330, and a decision each | Their own | Their own |
| [#370](https://github.com/Helms-AI/agent-commander/issues/370) automatic issue creation | Eng | Agentflow release with opt-in support | Its own criteria | Exercise the opt-in with the supported release |
| [#193](https://github.com/Helms-AI/agent-commander/issues/193), [#245](https://github.com/Helms-AI/agent-commander/issues/245), [#247](https://github.com/Helms-AI/agent-commander/issues/247), [#50](https://github.com/Helms-AI/agent-commander/issues/50), [#54](https://github.com/Helms-AI/agent-commander/issues/54), [#56](https://github.com/Helms-AI/agent-commander/issues/56), [#58](https://github.com/Helms-AI/agent-commander/issues/58), [#60](https://github.com/Helms-AI/agent-commander/issues/60) | Eng | none | Their own. App work they need goes to lane A | Their own |

Verification items, all lane B:

| Item | When | Open points it must settle |
| --- | --- | --- |
| [#377](https://github.com/Helms-AI/agent-commander/issues/377) Baseline record | after #371, before #378 | Record the build revision, keyboard focus order, and captures of every mode, tray and PiP |
| [#389](https://github.com/Helms-AI/agent-commander/issues/389) Commander-to-Commander coordination and defects | after kickoff approval and send | Set up section 6, verify both directions, and log every failure or workaround with its build revision and receipt state |
| [#285](https://github.com/Helms-AI/agent-commander/issues/285) 1.11 | complete | App-menu differences verified in [PR #415](https://github.com/Helms-AI/agent-commander/pull/415) |
| [#291](https://github.com/Helms-AI/agent-commander/issues/291) 2.6 | after #371 | Theme, layout and accessibility-setting matrix; tray |
| [#300](https://github.com/Helms-AI/agent-commander/issues/300) 3.9 | after mockup approval | Prior run passed. Confirm against the approved mockup before closing. |
| [#313](https://github.com/Helms-AI/agent-commander/issues/313) 4.7 | after [#303](https://github.com/Helms-AI/agent-commander/issues/303) | Signed release install |
| [#346](https://github.com/Helms-AI/agent-commander/issues/346) 6.15 | after lane A moves | The NOT CHECKED rows for 6.3, 6.4, 6.6, 6.8, 6.10, 6.11, 6.13 |
| [#353](https://github.com/Helms-AI/agent-commander/issues/353) 7.7 | after #347 | Two machines, including the recipient view of 7.4 |
| [#331](https://github.com/Helms-AI/agent-commander/issues/331) 5.18 | last | Every mode against #377 |
| [#306](https://github.com/Helms-AI/agent-commander/issues/306) 3.15 | after #305 | MQTT page |

Not planned and without issues, because each needs a new decision first: host enable, disable, update and remove; Linux release assets for host deploys; history for plugin harnesses; delivery of `publish` events; state sections for third parties; release attestations; use of agent packs and of version-control entries.

## 4. Files: one owner each

| Lane A only | Lane B only |
| --- | --- |
| `Sources/` except `*.generated.swift` | `cmd/`, `internal/` except the two app files below, `harness/`, `multiplayer/` |
| `Tests/AgentCommanderTests/`, `Package.swift` | `plugin-api/`, and `Sources/**/*.generated.swift` |
| `DESIGN.md`, `design/system/`, `design/mockups/`, `.codex/rules/DESIGN.md` | `go.mod`, `Makefile`, `.github/`, `packaging/`, `deploy/` |
| `internal/kernelcheck/allowlist.app.txt`, `internal/kernelcheck/owners.app.txt` | The rest of `internal/kernelcheck/` |
| `design/decisions/app.md` | `design/PATTERN-DECISIONS.md`, `design/PLUGIN-PLATFORM*.md`, `CHANGELOG.md`, `AGENTS.md`, other `.codex/rules/`, `README.md` |

- #371 lands before the split. The #241 split is complete. Schedule its follow-ups around the overlapping redesign work.
- #374 is the cross-lane setup PR. It creates the split allow-lists and owner maps, and links `design/decisions/app.md` from the canonical `design/PATTERN-DECISIONS.md` as its app chapter. Update the shared pattern rule and its AGENTS.md references as required to make the linked chapter part of the canonical record. App decisions then update that chapter in the same PR.
- #329 is one coordinated cross-lane PR after Lane A hands off the relevant client, stream and allow-list files. Lane B owns the generator, generated Swift and its adoption for that PR. Lane A pauses edits to the handed-off files until integration.

Rules at the boundary:

- **The contract is frozen for phase 5.** Lane B's refactors keep routes and JSON identical. A contract change is its own lane B PR, merged only with `make generate` and `make test-native` passing.
- **After the split, a lane follows the file ownership table and the documented handoff for #329.** It opens an issue, or states the exact text in its PR (changelog entries).

## 5. Merge order

| Wave | Lane A | Lane B |
| --- | --- | --- |
| 0 | #241 split recorded, then #371 | #374, post-preflight #377 |
| 1 | #378, #379 | #375, #376, #387, #388 |
| 2 | #380, #381 | #316, #318, #323, #386 |
| 3 | #382, #383 | #327, #328, #303, #333 |
| 4 | #315, #317, #319, #321, #322, #324, #326, #384 | #347, #353 |
| 5 | #305 when #304 is ready, then hand off client changes for #329 | #329, then #330 and #331; #346 when the phase 6 work is ready |

Dependencies across lanes: finish #371 and #374 before lane refactors. Capture #377 before #378. #330 needs both allow-lists empty, including the MQTT entries from #305; #305 needs #304. The declarative MQTT panel shipped in v1.0.1. Before integrating #305, verify that migrating an existing installation preserves its four legacy tool grants, their settings, and publisher trust. The published page-only release refuses an upgrade that would drop those grants. Complete #306 and the zero-entry closeout in #330 after the verified cutover. [Signed release](https://github.com/ryanhelms/agent-commander-plugin-mqtt/releases/tag/v1.0.1) · [Migration evidence](https://github.com/Helms-AI/agent-commander/issues/305#issuecomment-7352019976).

Run Lane A shell changes in dependency order. After #376, Lane B runs items in parallel where actual file scopes are disjoint. Serialize changes to shared service files and to each lane’s ownership map and allow-list.

## 6. Coordinate over Commander, and record what fails

The two-Mac Commander collaboration pilot is tracked in [#389](https://github.com/Helms-AI/agent-commander/issues/389). The Codex coordinator implements both lanes locally, while the pilot retains its own verification checklist. For the pilot, email starts coordination once, then requests travel Commander to Commander.

### Who runs where

- **Coordinator and workers are Codex**, except UI work, which is Claude.
- Managed Codex supports coding assignments through [#375](https://github.com/Helms-AI/agent-commander/issues/375). Use the configured profile and the assigned worktree. The Phase 5 coordinator also uses Codex subagents and Codex CLI in tmux for bounded engineering work.
- Start a Codex coordinator through the CLI until the native New Run flow is verified under #385.

```bash
agentctl run --client codex /path/to/checkout "Coordinate lane work and answer the other developer"
```

It needs the dedicated Codex profile in the README ("Opt in to managed Codex"), set before the service starts.

### Set up once, on both Macs

1. Agree on the same `develop` revision and coordinate native reload ownership on each Mac.
2. Share the repository-bound coordinator resource with the other developer for `agent.message` and `app.build`. Prove each direction using a message and a fresh build challenge with a nonce and issue time. Compare the returned revision and worktree status with the intended build.
3. Reuse a suitable repository-bound Teams workspace or create one, then offer the workspace resource and grant `agent.handoff`, `agent.status` and `agent.result` in each direction. Admit the other developer to the workspace and verify their recipient view. Add a board card per item through Teams and claim only confirmed assignments.
4. Run a smoke hand-off in each direction. Check the delivery receipt, report and retrieved result. Record the evidence and any blocked step on #389.

### For each pilot item

1. Take the card. Start the issue's worktree.
2. Open the PR into `develop`.
3. Send a workspace hand-off asking the other developer to verify, with the full PR commit as `expectedHead`. The receiving coordinator must be bound to a checkout at that exact commit. If its current profile cannot switch to the expected checkout, record it as a blocker under #389.
4. The recipient verifies and supplies a report. The sender reads status and retrieves the result by hand-off ID. For commit-bound work, record whether the receiving coordinator’s own checkout produced the expected-head proof.
5. Record the result on the PR. The authorized coordinator handles integration under the shared verification and merge rules. Record fixture evidence and physical two-Mac evidence separately.

### Record defects as they happen

Every refusal, missing control, stale state, unexplained delay or manual workaround gets an issue linked to the coordination tracking issue (#389), with: what you tried, what happened, the build revision, and the receipt state. Leave out names, handles, paths, hosts and addresses. If Commander cannot carry a message, post it on the PR and file that failure.

Findings recorded during the original planning review:

| Finding | Item |
| --- | --- |
| Managed Codex originally required a separate coding path | Fixed in [#375](https://github.com/Helms-AI/agent-commander/issues/375) |
| The New run form cannot start a Codex coordinator | [#385](https://github.com/Helms-AI/agent-commander/issues/385) |
| The owner CLI originally lacked a first-class board listing | Fixed in [#387](https://github.com/Helms-AI/agent-commander/issues/387) |
| Tmux servers from the opt-in terminal test remained after the run | Fixed in [#388](https://github.com/Helms-AI/agent-commander/issues/388) |
