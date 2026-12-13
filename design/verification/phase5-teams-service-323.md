# Phase 5 Teams service verification

[#323](https://github.com/Helms-AI/agent-commander/issues/323) verifies the Teams-owned handoff state on the integrated `07f7d0616be3d0e7d32004f568eea8871423d0eb` base.

The state split in [PR #413](https://github.com/Helms-AI/agent-commander/pull/413) removed the sole Teams service reference from the kernel allow-list. Teams registers the existing `workspace_handoffs` key before state loads and owns the existing GET and POST routes. The Agents workspace feed retains its existing projection. [Service allow-list](../../internal/kernelcheck/allowlist.service.txt) · [Teams registration](../../internal/service/teams_plugin.go)

The integrated build exposed one lookup in the [AC Chat retry change](https://github.com/Helms-AI/agent-commander/pull/412) that still named the removed shared field. The lookup now reads from Teams state. It still records the provider-throttled failure only on the failed reply handoff assigned to the same coordinator.

The focused service race run passed with the actual source change. It loaded the pre-split fixture, checked existing receipt and authorization behavior, exercised state rollback after a failed write, and verified restart replay without a second launch. It also tested the managed coordinator reply and the provider throttle receipt. [Pre-split fixture and rollback](../../internal/service/built_in_state_test.go) · [Throttle receipt](../../internal/service/chat_throttle_test.go)

```sh
make test
go test -race ./internal/service -run 'BuiltInState|WorkspaceHandoff|ReplyOnlyHandoff|Chat.*Throttl|ManagedCodexCoordinator' -count=1
```
