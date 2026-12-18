package service

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"agentcommander/internal/buildinfo"
	"agentcommander/internal/contributions"
	"agentcommander/internal/plugins"
	pluginapi "agentcommander/plugin-api"
)

func TestOperationV2OldHostWaitsAndNewHostPublishes(t *testing.T) {
	raw, err := os.ReadFile("../../plugin-api/examples/operation-entry-v2/valid/array.json")
	if err != nil {
		t.Fatal(err)
	}
	reg := contributions.New()
	v1, err := pluginapi.SchemaSource("operation-entry")
	if err != nil {
		t.Fatal(err)
	}
	owner := contributions.Owner{ID: "commander.operations", Version: "1.0.0", System: true}
	if _, err := reg.Declare(owner, []contributions.Point{{ID: plugins.OperationPoint, Version: 1, Schema: v1}}); err != nil {
		t.Fatal(err)
	}
	contributor := contributions.Owner{ID: "acme.example", Version: "1.0.0"}
	if _, err := reg.Put(contributor, map[string][]json.RawMessage{plugins.OperationPointV2: {raw}}); err != nil {
		t.Fatal(err)
	}
	if p := reg.Problems(contributor.ID); len(p) != 1 || !p[0].Waiting || len(reg.Snapshot().Contributions) != 0 {
		t.Fatalf("old host: %+v %+v", p, reg.Snapshot())
	}
	if err := registerOperationPoints(reg); err != nil {
		t.Fatal(err)
	}
	if p := reg.Problems(contributor.ID); len(p) != 1 || !strings.Contains(p[0].Reason, "resubmit") {
		t.Fatalf("normalized historical input not held: %+v", p)
	}
	if _, err := reg.Put(contributor, map[string][]json.RawMessage{plugins.OperationPointV2: {raw}}); err != nil {
		t.Fatal(err)
	}
	got, problems := plugins.Operations(reg.Snapshot())
	if len(problems) != 0 || len(got) != 1 || got[0].Point != plugins.OperationPointV2 {
		t.Fatalf("new host: %+v %+v", got, problems)
	}
}

func TestOperationV2NeverBindsAndHeldCollisionLimitation(t *testing.T) {
	raw, err := os.ReadFile("../../plugin-api/examples/operation-entry-v2/valid/array.json")
	if err != nil {
		t.Fatal(err)
	}
	v2 := strings.Replace(string(raw), "acme.example.list", "commander.agents.delegate", 1)
	validV2 := json.RawMessage(v2)
	invalidV2 := json.RawMessage(strings.Replace(v2, `"type": "array"`, `"type": "string"`, 1))
	owner := contributions.Owner{ID: agentsPluginID, Version: "1.0.0", System: true}
	route := operationRoute{owner: owner, id: "commander.agents.delegate", version: 1, pattern: "POST /v1/runs/{run}/workers"}
	t.Run("v2 only", func(t *testing.T) {
		reg := contributions.New()
		if err := registerOperationPoints(reg); err != nil {
			t.Fatal(err)
		}
		if _, err := reg.Put(owner, map[string][]json.RawMessage{plugins.OperationPointV2: {validV2}}); err != nil {
			t.Fatal(err)
		}
		bindings, problems := (&operationRoutes{routes: []operationRoute{route}}).verified(reg.Snapshot())
		if len(bindings) != 0 || !strings.Contains(strings.Join(problems[owner.ID], " "), "v2 binding is not supported") {
			t.Fatalf("v2 bound: %+v %+v", bindings, problems)
		}
	})
	t.Run("published collision", func(t *testing.T) {
		reg := contributions.New()
		if err := registerOperationPoints(reg); err != nil {
			t.Fatal(err)
		}
		if _, err := reg.Put(owner, map[string][]json.RawMessage{plugins.OperationPoint: {delegateOperation}, plugins.OperationPointV2: {validV2}}); err != nil {
			t.Fatal(err)
		}
		bindings, problems := (&operationRoutes{routes: []operationRoute{route}}).verified(reg.Snapshot())
		if len(bindings) != 0 || len(problems[owner.ID]) == 0 || len(reg.Problems(owner.ID)) == 0 {
			t.Fatalf("collision bound: %+v %+v", bindings, problems)
		}
	})
	t.Run("held invalid v2 is not in snapshot", func(t *testing.T) {
		f := newFixture(t)
		h := f.api.(*operationHandler)
		realOwner := contributions.Owner{ID: agentsPluginID, Version: buildinfo.Current(), System: true}
		if _, err := h.contributions.Put(realOwner, map[string][]json.RawMessage{plugins.OperationPoint: {delegateOperation}, plugins.OperationPointV2: {invalidV2}}); err != nil {
			t.Fatal(err)
		}
		p := h.contributions.Problems(realOwner.ID)
		if len(p) != 2 {
			t.Fatalf("unexpected held entry: %+v", p)
		}
		bindings, problems := OperationBindings(f.api)
		if len(bindings) != 0 || len(problems) == 0 {
			t.Fatalf("unexpected legacy behavior: %+v %+v", bindings, problems)
		}
	})
	t.Run("published v2 failing reader validation", func(t *testing.T) {
		var descriptor map[string]json.RawMessage
		if err := json.Unmarshal(validV2, &descriptor); err != nil {
			t.Fatal(err)
		}
		descriptor["result_schema"] = json.RawMessage(`{"type":"array","items":{"type":"nonsense"}}`)
		bad, err := json.Marshal(descriptor)
		if err != nil {
			t.Fatal(err)
		}
		f := newFixture(t)
		h := f.api.(*operationHandler)
		realOwner := contributions.Owner{ID: agentsPluginID, Version: buildinfo.Current(), System: true}
		if _, err := h.contributions.Put(realOwner, map[string][]json.RawMessage{plugins.OperationPoint: {delegateOperation}, plugins.OperationPointV2: {bad}}); err != nil {
			t.Fatal(err)
		}
		if p := h.contributions.Problems(realOwner.ID); len(p) < 1 {
			t.Fatalf("registry should hold invalid entry: %+v", p)
		}
		found := false
		for _, c := range h.contributions.Snapshot().Contributions {
			found = found || c.Owner == realOwner.ID && c.Point == plugins.OperationPointV2
		}
		if found {
			t.Fatal("semantically invalid v2 entry was published")
		}
		bindings, problems := OperationBindings(f.api)
		if len(bindings) != 0 || len(problems[realOwner.ID]) == 0 {
			t.Fatalf("unexpected existing binding behavior: %+v %+v", bindings, problems)
		}
	})
}

func TestOperationPointRegistrationRecoversAfterConflict(t *testing.T) {
	reg := contributions.New()
	schema, err := pluginapi.SchemaSource("operation-entry")
	if err != nil {
		t.Fatal(err)
	}
	conflict := contributions.Owner{ID: "system.conflict", Version: "1", System: true}
	if _, err := reg.Declare(conflict, []contributions.Point{{ID: plugins.OperationPoint, Version: 1, Schema: schema}}); err != nil {
		t.Fatal(err)
	}
	contributor := contributions.Owner{ID: "acme.example", Version: "1"}
	raw, err := os.ReadFile("../../plugin-api/examples/operation-entry-v2/valid/array.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Put(contributor, map[string][]json.RawMessage{plugins.OperationPointV2: {raw}}); err != nil {
		t.Fatal(err)
	}
	if err := registerOperationPoints(reg); err == nil {
		t.Fatal("conflicting declaration succeeded")
	}
	if p := reg.Problems(contributor.ID); len(p) != 1 || !strings.Contains(p[0].Reason, "resubmit") {
		t.Fatalf("historical input not held after failed declaration: %+v", p)
	}
	if _, removed := reg.Remove(conflict.ID); !removed {
		t.Fatal("missing conflict")
	}
	if err := registerOperationPoints(reg); err != nil {
		t.Fatalf("retry failed: %v", err)
	}
	if p := reg.Problems(contributor.ID); len(p) != 1 || !strings.Contains(p[0].Reason, "resubmit") {
		t.Fatalf("retry re-admitted historical input: %+v", p)
	}
	revision := reg.Revision()
	wake, cancel := reg.Subscribe()
	defer cancel()
	if err := registerOperationPoints(reg); err != nil {
		t.Fatalf("repeat failed: %v", err)
	}
	if reg.Revision() != revision {
		t.Fatal("repeat registration changed revision")
	}
	select {
	case <-wake:
		t.Fatal("repeat registration woke subscriber")
	default:
	}
	if p := reg.Problems(contributor.ID); len(p) != 1 || !strings.Contains(p[0].Reason, "resubmit") {
		t.Fatalf("repeat re-admitted historical input: %+v", p)
	}
	if _, err := reg.Put(contributor, map[string][]json.RawMessage{plugins.OperationPointV2: {raw}}); err != nil {
		t.Fatal(err)
	}
	if len(reg.Snapshot().Contributions) != 1 {
		t.Fatalf("resubmitted valid input not published: %+v", reg.Snapshot())
	}
}
