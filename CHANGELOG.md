# Changelog

This file records user-facing changes in each Agent Commander release. Entries use [Semantic Versioning](https://semver.org/) and the [Keep a Changelog](https://keepachangelog.com/) format.

## [Unreleased]

### Added

- Managed workers can invoke an active follow-up's app tool with `agentctl call-frontend`.

- Managed workers can inspect and wait for run status with `agentctl status`.
- Managed coordinators can discover shared network resources with `agentctl network-discover`.
- Managed coordinators can read or wait for network inbox messages with `agentctl network-inbox`.
- Managed coordinators can list shared workspaces and their cards with `agentctl network-board-list`.
- Managed workers can list tools offered for their current frontend follow-up with `agentctl frontend-tools`.
- Managed coordinators can list contacts and their shared resources with `agentctl network-online`.
- Managed coordinators can retrieve network operation receipts with `agentctl network-receipt`.

- Managed workers can report findings and coding handoff evidence with `agentctl result`.
- Managed coding workers can commit selected paths with `agentctl commit`.

- Managed workers can ask retry-safe questions with `agentctl ask`.
- Managed workers can send retry-safe follow-ups with `agentctl send`.
- Managed workers can wait for an addressed question with `agentctl wait`.
- Choose a client, host, assignment kind and retry key when delegating with `agentctl`.
- Add your own tools as plugins. A plugin is a folder with a `plugin.json` manifest and a program that serves MCP over stdio, in any language. `agentctl plugin install` pins its files, and `agentctl plugin grant` makes a tool available to coordinators in one checkout. Plugins run as separate processes and never see Commander's credentials.
- Managed coordinators can discover scoped extension descriptors with `agentctl list-tools`.
- See the relays near you at the top of the network tray and in Add server: each relay found on your tailnet or local network, how it admits people, and a checklist that walks you through joining it. A new relay marks the menu bar icon and posts one notification, which you can turn off on the Network tab.
- Managed workers can withdraw their own pending questions with `agentctl withdraw-question`.
- Ask to join a relay that turned your sign-in away, with an optional note, and follow the request to its answer in the network tray. Relay admins approve or deny requests on the Admin page, and Hosting on this Mac can list your relay in the public directory under an https address.
- Managed coordinators can invoke scoped extensions with `agentctl call-tool`.

- Send a handoff to a paired workspace and see when the recipient stores it, when a coordinator accepts it, and when its result is verified. A workspace inbox keeps pending handoffs across restarts and can opt into starting a coordinator.
- Read a plugin index from an HTTPS URL or a local file with `agentctl plugin index`. The command prints validated JSON and leaves installed plugins and trust settings unchanged.

### Changed

- Native QA build and launch are temporarily unavailable while their state and signing-metadata placement is moved out of the checkout. Existing QA status and stop remain available.
- The Mac app uses the service route catalog for owner requests and event feeds, with the existing reconnect behavior and selected-host handling.
- Frontend tool calls reject ambiguous JSON arguments before they reach the app.
- In the Pretty transcript, the last line shows three circling coral dots while an agent works on its turn, and a soft band of light sweeps across its label. A running background job's label shimmers the same way. Both stand still with Reduce Motion.
- GitHub publishes pilot releases for public download. Source builds can fetch the pinned Go build inputs without a GitHub login.

### Fixed

- The headless installer, host deployment and SDK downloads now use `Helms-AI/agent-commander` directly.

- Managed MCP network submissions retain the precision and spelling of numbers in payloads. An earlier submission ID may conflict if the stored intent used a rounded or differently formatted number; inspect its existing receipt before taking further action.

- Workspace search moves focus to the first result when you press Down, so you can open it with Return.
- Remote thread reads and comments report unconfirmed or unsuccessful delivery instead of an empty success.
- `agentctl` preserves large JSON numbers when displaying API responses.
- Stopped worker credentials can no longer send, interrupt, stop, answer or reconcile replies on behalf of child workers.
- The worker question-read endpoint now requires the requesting worker's credential or the local owner.
- Managed MCP question waits now stop slow service requests at the requested timeout.
- The Needs Attention picture-in-picture sits over the cockpit's workspace, also in a smaller window, and no longer pushes worker tiles aside when it opens or closes.
- Commander starts when a project grants a tool that this build no longer supplies. The grant takes effect again when its tool version returns. If the service still exits during startup, `agentctl start` reports the failure.
- The Pretty transcript keeps the lines an agent wrote. A reply printed as separate lines is no longer run together into one paragraph, and a paragraph's indented lines keep their indentation. Headings, lists, tables, links and code blocks read as before.
- An opened file read keeps the file's blank lines at its end, and ends a line only at a line feed. Line numbers are taken off only for Claude Code's Read, so another tool's file that starts each line with a number and a tab is shown whole.
- Prevent a spurious command-publication error after a managed Codex turn completes.
- Reattach a stopped coordinator to its original local provider session. Commander keeps the same run and inbox and uses ACP session load or Claude Code’s native resume.
- Coordinator discovery identifies ended inboxes separately. An authorized message to an ended run gets a specific receipt, and reopening that run restores discovery under its existing grant.
- Switching a relay to Invite membership no longer locks out the people who joined while it was Open. Invite now decides only who may join; Allowlist and suspension still remove access.
- Coordinators can now see who is online, read request threads and work the shared task board. Commander registered these network tools but denied them to every managed coordinator.

### Removed

- Releases no longer request build attestations for the headless archives. Use `SHA256SUMS` to verify the downloads.

## [0.1.0-pilot.5] - 2026-11-26


### Fixed

- `install.sh` without a version now finds the newest release with older `gh` releases, such as 2.23 in Debian 12, and ignores the build-input releases.

## [0.1.0-pilot.4] - 2026-11-26


### Added

- Discover provider sessions in the current workspace, reattach verified inactive workers, and attach a file reference or snapshot to a follow-up.
- Provide a scoped live ACP source subscription with cursor expiration and recovery.
- Offer opt-in ACP v2, local peer reuse, negotiated system prompts, scoped MCP-over-ACP and ACP session activities for compatibility testing.
- Start and stop the relay on this Mac from the network tray's Hosting page, see its address and fingerprint, and add it as a server in one step. A Mac that has never hosted asks only for your email before the first start.
- Add a host menu to the main window's toolbar to start or stop hosting, copy the relay address, and connect to a server.
- Run the Commander service headless on a Linux server. `agentctl host install` installs it as a systemd user unit, keeps earlier versions and switches back when a new version does not report healthy. `agentctl host doctor` lists what the server still needs.
- Publish the headless service for Linux amd64 and arm64 with each release, with `install.sh` for a one-line install on the server: `gh release download TAG -R Helms-AI/agent-commander -p install.sh -O - | sh -s -- TAG`.
- Deploy, upgrade, check, roll back and remove the headless service from a Mac with `agentctl host releases|deploy|status|rollback|remove DESTINATION`. A deploy verifies the checksum and any build attestation, refuses an incompatible API version and rolls back a version that does not become healthy.
- `agentctl host connect DESTINATION` forwards a headless host's service socket to this Mac over SSH and reconnects after a drop. `agentctl host list` shows the hosts this Mac deployed to.
- A Hosts place in Agents › Workspace lists This Mac and each headless host. Choosing a host points the whole app at its service through `agentctl host connect`; Use This Mac returns to the local service.
- Add Restart Agent Commander to the app menu, and `make reload` and `make dev` to rebuild and reopen the app, and optionally restart the local service and relay, after a source change.

### Changed

- `commander-relay deploy` replaces `remote.py` for deploying a relay over SSH, with the same Docker, systemd and tailnet modes. `commander-relay host provision` replaces `systemd-install.sh`, and `go run ./deploy/remote/testhosts` replaces `rehearse.py`. The deploying Mac no longer needs Python or OpenSSL.
- `/v1/health` also reports the service's version and API version.
- Publish first structured ACP text promptly, wake workers when owner controls change, and build a single replay index for stopped conversations.
- Negotiate a windowed persistent SSH connection with compatible endpoints and preserve the legacy connection for older endpoints.

### Fixed

- Retire unanswered ACP permissions on interrupt and preserve the original session for explicit follow-ups after protocol stop outcomes.
- Verify the advertised Opus configuration before prompting managed Claude workers.

## [0.1.0-pilot.3] - 2026-11-24


### Added

- Show local Claude activity, availability, and recovery status in the cockpit.
- Resize the floating picture-in-picture panel and restore its last size.

### Changed

- Default to Pretty consoles and show ACP activity and pending approvals inline.
- Document the private multiplayer pilot deployment on Fabric GKE.

## [0.1.0-pilot.2] - 2026-11-24


### Added

- Added workspace-scoped Linear issue tools for authorized MCP actors through the connector registry.

### Fixed

- Google pilot sign-in uses operator-provisioned Desktop OAuth credentials for the PKCE exchange on the Mac.
- Relay sign-out clears a device's presence lease with its credentials, while pending work waits for its next sign-in.

## [0.1.0-pilot.1] - 2026-11-24


### Added

- Added a native macOS cockpit with independent console and formatted conversation views, harness accents, and a single-instance option.
- Added the multiplayer tray for Google sign-in, exact-handle discovery, friendship, presence, directional sharing grants, and revocation.
- Added the Go relay pilot with two edges, mutual TLS, and durable encrypted one-to-many delivery.
- Added coordinator messages, shared worker results, and scoped GitHub operations for pilot repositories.
- Added a private pilot build and release workflow with a universal macOS app, Linux relay downloads, checksums, and versioned release notes.
