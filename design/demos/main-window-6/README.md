# Main window increment 6: the router, and the increment 5 defects

This increment adds the open-in-window router the triage tray will call, fixes the 11 defects the [running-window check of increment 5](../main-window-5/verify/REPORT.md) found, and adopts the Teams reads and calls from PRs #22 and #24.

The tray's "Open in Agent Commander" rows now use the window router. The [running-window report](verify/FINAL-REPORT.md) records the destination and selected item for each exercised link, both with the cockpit already open and when the link reopened it. The [menu bar retest](verify/MENU-BAR-REOPEN.md) verified that the first click opens the tray after a link dismisses it. The earlier checks used the network fixture.

On `develop` at `22fcc93`, all 46 tests in `MultiplayerOpenInWindowTests` and `CommanderWindowRouterTests` passed. The router test covers the exact remote worker and server.

In the signed isolated app at `5d0a913`, the separate Commander network window opened Watch for the fixture's `sam-agent` on `ryan-mac`. Open Runs in Agent Commander closed that panel and zoomed to the same read-only worker inside the active run. Command+[ returned to its wall.

On signed integration revision `7a058ea2`, the physical Commander menu-bar item opened the same Watch view from macOS menu-bar overflow. Open Runs in Agent Commander dismissed the tray and zoomed to the exact fixture worker on `ryan-mac`. The wall had two hand-offs for that worker, and the route opened its first matching tile. The other `sam-agent` on Studio Relay stayed out of the zoom. The check used the local Network fixture and did not submit a grant or suggestion. [Tray verification checklist](https://github.com/Helms-AI/agent-commander/pull/461)

## Draw the pictures again

```sh
MAIN_WINDOW_6_RENDER_DIR=design/demos/main-window-6 swift test --filter MainWindow6Render
```

Each state is drawn at 1440 × 900 (`<name>-console.png`) and at 1280 × 800 (`fit-1280-<name>-console.png`).

| File | Shows |
|---|---|
| `teams-integration-merge-confirm` | A long queue. The Run merge confirmation was under the fold and is scrolled into view. |
| `network-approvals-grant` | The Review grant sheet, scrolled to its top edge. |
| `network-shared-revoke-confirm` | The Revoke confirmation, scrolled into view. |
| `teams-workspace`, `teams-hosts` | Breadcrumbs that lead with Teams. The workspace's owner as a fact, and Edit… for the owner. |
| `teams-board` | The Board tab's figure matches the heading. A Done card has no claim note. |
| `teams-workspace-edit-confirm` | The owner's edit, and the confirmation that names each change. |
| `teams-workspace-leave-confirm` | A member's Leave…, and its confirmation. |
| `teams-claims-refused` | A refusal that names the holder, the agent and the claim, with the claim's row marked. |
| `teams-knowledge`, `teams-knowledge-share` | Owners by handle, "you shared" counted, and the server's widest scope in the share form. |
| `teams-groups-delete-confirm` | "Its 1 member loses every grant made to the group." |
| `teams-admin`, `teams-admin-suspend-confirm` | Members and devices as the relay lists them: a member with no handle, devices by ID, online or last seen. |

## Original running-window checklist

- The three confirmations scroll into view at 1280 × 800 against the fixture.
- Presence shows one chevron. The pull-down's own arrow is turned off; the picture can't show a toolbar.
- A second answer pressed while the first is in flight goes through after it.
- A page's message is gone on the next page, and Admin shows one "Policy set" band.
- The sidebar wraps "Relay reconnect" to two lines.
- `CommanderWindowRouter.open` from the tray, with the window open and with it closed.

See the [running-window report](verify/FINAL-REPORT.md) for results.

Requests to the network session are in [TRAY-REQUESTS.md](TRAY-REQUESTS.md).
