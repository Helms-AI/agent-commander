package contributions

import (
	"encoding/json"
	"testing"
)

type testAdmission struct{ panicInspect, panicGroup bool }

func (p testAdmission) Inspect(_ Owner, _ string, _ json.RawMessage) (string, string) {
	if p.panicInspect {
		panic("inspect")
	}
	return "ok", ""
}
func (p testAdmission) Group(_ []AdmissionEntry) map[AdmissionRef]string {
	if p.panicGroup {
		panic("group")
	}
	return nil
}
func admissionTestRegistry(t *testing.T, p testAdmission) *Registry {
	t.Helper()
	r := New()
	owner := Owner{ID: "system.owner", Version: "1", System: true}
	if err := r.InstallSystemAdmission(owner, []string{"test.v1", "test.v2"}, "test.v2", p); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Declare(owner, []Point{{ID: "test.v1", Version: 1, Schema: json.RawMessage(`{"type":"object"}`)}, {ID: "test.v2", Version: 2, Schema: json.RawMessage(`{"type":"object"}`)}}); err != nil {
		t.Fatal(err)
	}
	return r
}
func TestAdmissionGroupPanicAndOverflowFailClosed(t *testing.T) {
	for _, tc := range []struct {
		name     string
		policy   testAdmission
		overflow bool
	}{{"inspect panic", testAdmission{panicInspect: true}, false}, {"group panic", testAdmission{panicGroup: true}, false}, {"group overflow", testAdmission{}, true}} {
		t.Run(tc.name, func(t *testing.T) {
			r := admissionTestRegistry(t, tc.policy)
			v1 := Owner{ID: "acme.one", Version: "1"}
			v2 := Owner{ID: "acme.two", Version: "1"}
			count := 1
			if tc.overflow {
				count = maxAdmissionGroupEntries
			}
			many := make([]json.RawMessage, count)
			for i := range many {
				many[i] = json.RawMessage(`{}`)
			}
			if _, err := r.Put(v1, map[string][]json.RawMessage{"test.v1": many}); err != nil {
				t.Fatal(err)
			}
			if len(r.Snapshot().Contributions) != count {
				t.Fatal("v1 changed before strict point")
			}
			if _, err := r.Put(v2, map[string][]json.RawMessage{"test.v2": {json.RawMessage(`{}`)}}); err != nil {
				t.Fatal(err)
			}
			if len(r.Snapshot().Contributions) != 0 || len(r.Problems(v1.ID)) == 0 || len(r.Problems(v2.ID)) == 0 {
				t.Fatalf("failure did not quarantine group: %+v %+v", r.Problems(v1.ID), r.Problems(v2.ID))
			}
			if _, removed := r.Remove(v2.ID); !removed {
				t.Fatal("missing v2 owner")
			}
			if len(r.Snapshot().Contributions) != count {
				t.Fatal("v1 did not recover after v2 removal")
			}
		})
	}
}
func TestAdmissionStrictEntryLimitFailsClosed(t *testing.T) {
	r := admissionTestRegistry(t, testAdmission{})
	owner := Owner{ID: "acme.one", Version: "1"}
	many := make([]json.RawMessage, maxAdmissionEntriesPerOwner+1)
	for i := range many {
		many[i] = json.RawMessage(`{}`)
	}
	if _, err := r.Put(owner, map[string][]json.RawMessage{"test.v1": {json.RawMessage(`{}`)}, "test.v2": many}); err != nil {
		t.Fatal(err)
	}
	if len(r.Snapshot().Contributions) != 0 || len(r.Problems(owner.ID)) == 0 {
		t.Fatalf("overflow published: %+v %+v", r.Snapshot(), r.Problems(owner.ID))
	}
}

type statelessAdmission struct{}

func (statelessAdmission) Inspect(_ Owner, _ string, _ json.RawMessage) (string, string) {
	return "ok", ""
}
func (statelessAdmission) Group(_ []AdmissionEntry) map[AdmissionRef]string { return nil }

type otherStatelessAdmission struct{}

func (otherStatelessAdmission) Inspect(_ Owner, _ string, _ json.RawMessage) (string, string) {
	return "ok", ""
}
func (otherStatelessAdmission) Group(_ []AdmissionEntry) map[AdmissionRef]string { return nil }

func TestAdmissionIdempotenceDoesNotReplacePolicy(t *testing.T) {
	r := New()
	owner := Owner{ID: "system.owner", Version: "1", System: true}
	scope := []string{"test.v1", "test.v2"}
	if err := r.InstallSystemAdmission(owner, scope, "test.v2", statelessAdmission{}); err != nil {
		t.Fatal(err)
	}
	revision := r.Revision()
	wake, cancel := r.Subscribe()
	defer cancel()
	if err := r.InstallSystemAdmission(owner, []string{"test.v2", "test.v1"}, "test.v2", statelessAdmission{}); err != nil {
		t.Fatal(err)
	}
	if r.Revision() != revision {
		t.Fatal("identical installation changed revision")
	}
	select {
	case <-wake:
		t.Fatal("identical installation woke subscribers")
	default:
	}
	for _, tc := range []struct {
		name   string
		owner  Owner
		points []string
		strict string
		policy AdmissionPolicy
	}{
		{"different type", owner, scope, "test.v2", otherStatelessAdmission{}},
		{"different owner", Owner{ID: "system.other", Version: "1", System: true}, scope, "test.v2", statelessAdmission{}},
		{"different owner version", Owner{ID: owner.ID, Version: "2", System: true}, scope, "test.v2", statelessAdmission{}},
		{"different scope", owner, []string{"test.v1", "test.v2", "test.v3"}, "test.v2", statelessAdmission{}},
		{"different strict point", owner, scope, "test.v1", statelessAdmission{}},
		{"stateful policy", owner, scope, "test.v2", testAdmission{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := r.InstallSystemAdmission(tc.owner, tc.points, tc.strict, tc.policy); err == nil {
				t.Fatal("replacement accepted")
			}
		})
	}
}
