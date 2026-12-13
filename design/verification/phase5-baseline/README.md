# Phase 5 native cockpit baseline

[#377](https://github.com/Helms-AI/agent-commander/issues/377) used the signed canonical macOS app built from `1330971f58c3fa4340b3835053c2696e2c0ac954`, after [Pretty became the terminal view](https://github.com/Helms-AI/agent-commander/pull/373). The ownership split and terminal fixture cleanup changed no cockpit sources or network device code through `29fa1f4`.

## Mode rail and keyboard

Computer Use captured each page of the seven-mode rail in the signed app, with the native preview and its activity paused. The accessibility tree confirmed the selected mode after each shortcut. The window remained the accessibility focus while the page selection changed.

| Key | Selected mode | Capture |
| --- | --- | --- |
| ⌘1 | Agents | All agents, filters and live console grid |
| ⌘2 | Network | Server list and selected server detail in the Servers preview |
| ⌘3 | People | People mode and friend list |
| ⌘4 | Teams | Workspace list and selected workspace detail |
| ⌘5 | Harnesses | Installed harness list and details |
| ⌘6 | Plugins | Installed plugins and selected plugin details |
| ⌘7 | Settings | Settings page in the same shell |

The coordinator wall showed all five worker containers and the Pretty console. Tab moved from Retry telemetry to API compatibility. ⌥⌘→ selected Focused worker and continued through the gallery. In the inline PiP preview, the accessible reply field addressed request Q-021 from Field ownership. Tab from that field moved to Failure paths and then Timeout cases. [Approved wall](../../concepts/coordinator-wall.png) · [Approved focused worker](../../concepts/focused-worker.png)

## Picture-in-picture

Launching the `attention-pip` preview with the floating PiP fixture and pressing ⇧⌘A brought forward the separate **Needs attention** window. The image showed keyboard focus in the prefilled Q-021 reply field and the Reply button beside it. Accessibility exposed the reveal-in-run control, hide control, console options, addressed reply and send control in that order. Tab and Shift-Tab kept the accessible window on the floating panel. [Approved PiP](../../concepts/attention-pip.png)

## Tray

The native network panel review window used the repository's isolated helper fixture. It showed two of three servers online. Captures covered Agents with its approvals and live work, Network with the server list, and People with the People tab selected. Under the current keyboard settings, three Tab presses from the panel's initial state left accessibility focus on the window. [Earlier native tray comparison](../multiplayer-tray/README.md)

The native capture record is in the Phase 5 coordinator chat. To repeat it, use the canonical signed bundle with a dedicated fixture home, service socket and `Tests/Fixtures/commander-network-fixture.py`. Launch `--design-preview shell-b` for the mode rail, `--design-preview attention-pip` with `AGENT_COMMANDER_PREVIEW_FLOATING_PIP=1` for the floating panel, and set `AGENT_COMMANDER_NETWORK_PANEL=1` in a separate launch for the tray. Follow the [canonical app and relaunch rule](../README.md#computer-use-app-identity).
