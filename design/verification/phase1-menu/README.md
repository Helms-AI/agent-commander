# Phase 1 native menu verification

[#285](https://github.com/Helms-AI/agent-commander/issues/285) rechecked the App and Help menus in the signed canonical bundle built from `31641105dd88a70be0a5176804da05355dfced02`. The bundle name and display name both read **Agent Commander**.

The running app's accessibility tree showed **About Agent Commander**, **Settings…**, **Hide Agent Commander**, and **Restart Agent Commander** directly above **Quit Agent Commander**. The Help menu showed **Agent Commander Help**. The App menu tree also exposed **Quit and Keep Windows**. Apple documents that title as the Option-key alternate. Computer Use could read the native menus, but it could not photograph the open menu or hold Option while selecting it. [Apple menu guidance](https://developer.apple.com/design/human-interface-guidelines/the-menu-bar)

The earlier `c0a30c1` and `a92679f` revisions have identical bundle-name declarations, packaging, and app-menu command declarations. The original PR's checklist says the branch test build kept its display name. That makes inconsistent QA bundle naming the likely source of the reported title differences. The old test bundles are unavailable for confirmation. [Original comparison](https://github.com/Helms-AI/agent-commander/pull/360)

Computer Use captured the fixture's Agents, Network, People, Teams, Harnesses, Plugins, and Settings pages and verified their selected state with the keyboard. The integrated build also captured the new Inbox on ⌘7 and confirmed Settings on ⌘8. The previous mode and cockpit captures are in the [Phase 5 native baseline](../phase5-baseline/README.md). The current native captures are in the Phase 5 coordinator chat.
