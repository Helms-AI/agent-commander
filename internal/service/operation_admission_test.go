package service

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"agentcommander/internal/buildinfo"
	"agentcommander/internal/contributions"
	"agentcommander/internal/plugins"
	pluginapi "agentcommander/plugin-api"
)

func TestOperationAdmissionStateChangesDespiteEqualCompaction(t *testing.T) {
	reg := contributions.New()
	if err := registerOperationPoints(reg); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../plugin-api/examples/operation-entry-v2/valid/array.json")
	if err != nil {
		t.Fatal(err)
	}
	owner := contributions.Owner{ID: "acme.example", Version: "1"}
	put := func(v []byte) int {
		t.Helper()
		rev, err := reg.Put(owner, map[string][]json.RawMessage{plugins.OperationPointV2: {v}})
		if err != nil {
			t.Fatal(err)
		}
		return rev
	}
	wake, cancel := reg.Subscribe()
	defer cancel()
	a := put(raw)
	<-wake
	if s := reg.Snapshot(); len(s.Contributions) != 1 {
		t.Fatalf("valid not published: %+v", s)
	}
	b := put(append(append([]byte(nil), raw...), []byte(strings.Repeat(" ", 65537))...))
	<-wake
	if b != a+1 || len(reg.Snapshot().Contributions) != 0 || len(reg.Problems(owner.ID)) == 0 {
		t.Fatalf("oversize did not quarantine: %d %d %+v", a, b, reg.Problems(owner.ID))
	}
	c := put(raw)
	<-wake
	if c != b+1 || len(reg.Snapshot().Contributions) != 1 || len(reg.Problems(owner.ID)) != 0 {
		t.Fatalf("valid did not recover: %d %d %+v", b, c, reg.Problems(owner.ID))
	}
	if got := put(raw); got != c {
		t.Fatalf("unchanged revision advanced: %d %d", c, got)
	}
	select {
	case <-wake:
		t.Fatal("unchanged put woke subscriber")
	default:
	}
}

func TestOperationAdmissionServiceSnapshotAndStream(t *testing.T) {
	routes := testPluginRoutes(t, t.TempDir())
	mux := newRouteMux()
	routes.register(mux)
	server := httptest.NewServer(mux)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/v1/plugins/contributions/events", nil)
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	frames := bufio.NewScanner(response.Body)
	next := func() int {
		t.Helper()
		for frames.Scan() {
			if data, ok := strings.CutPrefix(frames.Text(), "data: "); ok {
				return len(thirdParty(decodeSnapshot(t, []byte(data))).Contributions)
			}
		}
		t.Fatalf("stream ended: %v", frames.Err())
		return -1
	}
	if next() != 0 {
		t.Fatal("unexpected initial contributions")
	}
	raw, err := os.ReadFile("../../plugin-api/examples/operation-entry-v2/valid/array.json")
	if err != nil {
		t.Fatal(err)
	}
	owner := contributions.Owner{ID: "acme.example", Version: "1"}
	put := func(v []byte) {
		t.Helper()
		if _, err := routes.contributions.Put(owner, map[string][]json.RawMessage{plugins.OperationPointV2: {v}}); err != nil {
			t.Fatal(err)
		}
	}
	put(raw)
	if next() != 1 {
		t.Fatal("valid entry missing from stream")
	}
	put(append(append([]byte(nil), raw...), []byte(strings.Repeat(" ", 65537))...))
	if next() != 0 {
		t.Fatal("rejected entry leaked in stream")
	}
	get, err := http.Get(server.URL + "/v1/plugins/contributions")
	if err != nil {
		t.Fatal(err)
	}
	defer get.Body.Close()
	var snapshot pluginapi.ContributionSnapshot
	if err := json.NewDecoder(get.Body).Decode(&snapshot); err != nil {
		t.Fatal(err)
	}
	if len(thirdParty(snapshot).Contributions) != 0 {
		t.Fatal("rejected entry leaked in GET")
	}
	put(raw)
	if next() != 1 {
		t.Fatal("restored entry missing from stream")
	}
}

func TestOperationAdmissionQuarantinesOverlappingNamespaces(t *testing.T) {
	reg := contributions.New()
	if err := registerOperationPoints(reg); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../plugin-api/examples/operation-entry/valid/delegate.json")
	if err != nil {
		t.Fatal(err)
	}
	owner := contributions.Owner{ID: "acme.foo.bar", Version: "1"}
	v1 := strings.Replace(string(raw), "commander.agents.delegate", "acme.foo.bar.task", 1)
	if _, err := reg.Put(owner, map[string][]json.RawMessage{plugins.OperationPoint: {json.RawMessage(v1)}}); err != nil {
		t.Fatal(err)
	}
	parent := contributions.Owner{ID: "acme.foo", Version: "1"}
	for _, tc := range []struct{ name, raw string }{
		{"exact invalid", `{"id":"acme.foo.bar.task","version":1,"bad":true}`},
		{"version unknown", `{"id":"acme.foo.bar.task","version":"bad"}`},
		{"id unknown", `{"id":"acme.foo.bar.task","id":"acme.foo.other","version":1}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := reg.Put(parent, map[string][]json.RawMessage{plugins.OperationPointV2: {json.RawMessage(tc.raw)}}); err != nil {
				t.Fatal(err)
			}
			if len(reg.Snapshot().Contributions) != 0 || len(reg.Problems(owner.ID)) == 0 || len(reg.Problems(parent.ID)) == 0 {
				t.Fatalf("collision not quarantined: %+v %+v %+v", reg.Snapshot(), reg.Problems(owner.ID), reg.Problems(parent.ID))
			}
		})
	}
	if _, removed := reg.Remove(parent.ID); !removed {
		t.Fatal("parent absent")
	}
	if len(reg.Snapshot().Contributions) != 1 || len(reg.Problems(owner.ID)) != 0 {
		t.Fatalf("v1 did not recover: %+v %+v", reg.Snapshot(), reg.Problems(owner.ID))
	}
	if _, err := reg.Put(parent, map[string][]json.RawMessage{plugins.OperationPointV2: {json.RawMessage(`{"id":"acme.foo.bar.task","version":2,"bad":true}`)}}); err != nil {
		t.Fatal(err)
	}
	if len(reg.Snapshot().Contributions) != 1 {
		t.Fatal("different operation version blocked v1")
	}
	reg.Remove(parent.ID)
	foreign := contributions.Owner{ID: "zeta.other", Version: "1"}
	if _, err := reg.Put(foreign, map[string][]json.RawMessage{plugins.OperationPointV2: {json.RawMessage(`{"id":"acme.foo.bar.task","version":1}`)}}); err != nil {
		t.Fatal(err)
	}
	if len(reg.Snapshot().Contributions) != 1 {
		t.Fatalf("out-of-namespace spoof blocked v1: %+v", reg.Snapshot())
	}
}

func TestOperationAdmissionWaitingPointAndRedeclaration(t *testing.T) {
	reg := contributions.New()
	if err := registerOperationPoints(reg); err != nil {
		t.Fatal(err)
	}
	raw1, err := os.ReadFile("../../plugin-api/examples/operation-entry/valid/delegate.json")
	if err != nil {
		t.Fatal(err)
	}
	raw2, err := os.ReadFile("../../plugin-api/examples/operation-entry-v2/valid/array.json")
	if err != nil {
		t.Fatal(err)
	}
	child := contributions.Owner{ID: "acme.foo.bar", Version: "1"}
	parent := contributions.Owner{ID: "acme.foo", Version: "1"}
	v1 := strings.Replace(string(raw1), "commander.agents.delegate", "acme.foo.bar.task", 1)
	v2 := strings.Replace(string(raw2), "acme.example.list", "acme.foo.bar.task", 1)
	if _, err := reg.Put(child, map[string][]json.RawMessage{plugins.OperationPoint: {json.RawMessage(v1)}}); err != nil {
		t.Fatal(err)
	}
	schema1, err := pluginapi.SchemaSource("operation-entry")
	if err != nil {
		t.Fatal(err)
	}
	schema2, err := pluginapi.SchemaSource("operation-entry-v2")
	if err != nil {
		t.Fatal(err)
	}
	pointOwner := contributions.Owner{ID: "commander.operations", Version: buildinfo.Current(), System: true}
	if _, err := reg.Declare(pointOwner, []contributions.Point{{ID: plugins.OperationPoint, Version: 1, Schema: schema1}}); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.PutRequiring(parent, map[string][]json.RawMessage{plugins.OperationPointV2: {json.RawMessage(v2)}}, nil); err != nil {
		t.Fatal(err)
	}
	if len(reg.Snapshot().Contributions) != 0 || len(reg.Problems(child.ID)) == 0 || !reg.Problems(parent.ID)[0].Waiting {
		t.Fatalf("waiting marker failed: %+v %+v", reg.Problems(child.ID), reg.Problems(parent.ID))
	}
	if _, err := reg.Declare(pointOwner, []contributions.Point{{ID: plugins.OperationPoint, Version: 1, Schema: schema1}, {ID: plugins.OperationPointV2, Version: 2, Schema: schema2}}); err != nil {
		t.Fatal(err)
	}
	if len(reg.Snapshot().Contributions) != 0 {
		t.Fatal("redeclare removed collision quarantine")
	}
	reg.Remove(parent.ID)
	if len(reg.Snapshot().Contributions) != 1 {
		t.Fatal("removing waiting owner did not restore v1")
	}
}

func TestOperationAdmissionConcurrentReplacement(t *testing.T) {
	reg := contributions.New()
	if err := registerOperationPoints(reg); err != nil {
		t.Fatal(err)
	}
	raw1, err := os.ReadFile("../../plugin-api/examples/operation-entry/valid/delegate.json")
	if err != nil {
		t.Fatal(err)
	}
	raw2, err := os.ReadFile("../../plugin-api/examples/operation-entry-v2/valid/array.json")
	if err != nil {
		t.Fatal(err)
	}
	owner := contributions.Owner{ID: "acme.example", Version: "1"}
	v1 := []byte(strings.Replace(string(raw1), "commander.agents.delegate", "acme.example.list", 1))
	put := func(v2 []byte) error {
		_, err := reg.Put(owner, map[string][]json.RawMessage{plugins.OperationPoint: {v1}, plugins.OperationPointV2: {v2}})
		return err
	}
	if err := put(raw2); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	bad := make(chan string, 8)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 100 {
				if len(reg.Snapshot().Contributions) != 0 {
					select {
					case bad <- "collision leaked":
					default:
					}
					return
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 40; i++ {
			v := raw2
			if i%2 == 0 {
				v = append(append([]byte(nil), raw2...), []byte(strings.Repeat(" ", 65537))...)
			}
			if err := put(v); err != nil {
				select {
				case bad <- err.Error():
				default:
				}
				return
			}
		}
	}()
	wg.Wait()
	close(bad)
	for msg := range bad {
		t.Error(msg)
	}
}

func TestOperationAdmissionKeepsOriginalEntryIndexes(t *testing.T) {
	reg := contributions.New()
	if err := registerOperationPoints(reg); err != nil {
		t.Fatal(err)
	}
	raw1, err := os.ReadFile("../../plugin-api/examples/operation-entry/valid/delegate.json")
	if err != nil {
		t.Fatal(err)
	}
	raw2, err := os.ReadFile("../../plugin-api/examples/operation-entry-v2/valid/array.json")
	if err != nil {
		t.Fatal(err)
	}
	owner := contributions.Owner{ID: "acme.example", Version: "1"}
	v1 := strings.Replace(string(raw1), "commander.agents.delegate", "acme.example.list", 1)
	if _, err := reg.Put(owner, map[string][]json.RawMessage{plugins.OperationPoint: {json.RawMessage(`{"bad":true}`), json.RawMessage(v1)}, plugins.OperationPointV2: {raw2}}); err != nil {
		t.Fatal(err)
	}
	problems := reg.Problems(owner.ID)
	found := false
	for _, p := range problems {
		if p.Point == plugins.OperationPoint && p.Entry == 1 && strings.Contains(p.Reason, "collide") {
			found = true
		}
	}
	if !found {
		t.Fatalf("source index lost: %+v", problems)
	}
}

func TestOperationAdmissionFoldedIdentityQuarantineAndRecovery(t *testing.T) {
	reg := contributions.New()
	if err := registerOperationPoints(reg); err != nil {
		t.Fatal(err)
	}
	raw1, err := os.ReadFile("../../plugin-api/examples/operation-entry/valid/delegate.json")
	if err != nil {
		t.Fatal(err)
	}
	raw2, err := os.ReadFile("../../plugin-api/examples/operation-entry-v2/valid/array.json")
	if err != nil {
		t.Fatal(err)
	}
	child := contributions.Owner{ID: "acme.foo.bar", Version: "1"}
	parent := contributions.Owner{ID: "acme.foo", Version: "1"}
	v1 := strings.Replace(string(raw1), "commander.agents.delegate", "acme.foo.bar.task", 1)
	validOther := strings.Replace(string(raw2), "acme.example.list", "acme.foo.safe", 1)
	if _, err := reg.Put(child, map[string][]json.RawMessage{plugins.OperationPoint: {json.RawMessage(v1)}}); err != nil {
		t.Fatal(err)
	}
	cases := []string{
		`{"id":"acme.foo.safe","ID":"acme.foo.bar.task","version":1}`,
		`{"ID":"acme.foo.bar.task","id":"acme.foo.safe","version":1}`,
		`{"id":"acme.foo.safe","\u0049D":"acme.foo.bar.task","version":1}`,
		`{"id":"acme.foo.bar.task","version":2,"Version":1}`,
		`{"id":"acme.foo.bar.task","Version":1,"version":2}`,
		`{"id":"acme.foo.bar.task","version":2,"ver\u017fion":1}`,
		`{"id":"acme.foo.bar.task","ver\u017fion":1,"version":2}`,
	}
	for _, raw := range cases {
		if _, err := reg.Put(parent, map[string][]json.RawMessage{plugins.OperationPointV2: {json.RawMessage(raw)}}); err != nil {
			t.Fatal(err)
		}
		if len(reg.Snapshot().Contributions) != 0 || len(reg.Problems(child.ID)) == 0 {
			t.Fatalf("folded ambiguity leaked: %s %+v", raw, reg.Snapshot())
		}
		if _, err := reg.Put(parent, map[string][]json.RawMessage{plugins.OperationPointV2: {json.RawMessage(validOther)}}); err != nil {
			t.Fatal(err)
		}
		if len(reg.Snapshot().Contributions) != 2 || len(reg.Problems(child.ID)) != 0 {
			t.Fatalf("replacement did not recover: %s %+v %+v", raw, reg.Snapshot(), reg.Problems(child.ID))
		}
		if _, removed := reg.Remove(parent.ID); !removed {
			t.Fatal("missing parent")
		}
		if len(reg.Snapshot().Contributions) != 1 {
			t.Fatal("removal did not preserve child")
		}
	}
}

func TestOperationAdmissionHeldV1QuarantinesV2(t *testing.T) {
	reg := contributions.New()
	if err := registerOperationPoints(reg); err != nil {
		t.Fatal(err)
	}
	raw2, err := os.ReadFile("../../plugin-api/examples/operation-entry-v2/valid/array.json")
	if err != nil {
		t.Fatal(err)
	}
	child := contributions.Owner{ID: "acme.foo.bar", Version: "1"}
	parent := contributions.Owner{ID: "acme.foo", Version: "1"}
	v2 := strings.Replace(string(raw2), "acme.example.list", "acme.foo.bar.task", 1)
	if _, err := reg.Put(child, map[string][]json.RawMessage{plugins.OperationPointV2: {json.RawMessage(v2)}}); err != nil {
		t.Fatal(err)
	}
	if len(reg.Snapshot().Contributions) != 1 {
		t.Fatal("valid v2 missing")
	}
	cases := []string{
		`{"id":"acme.foo.bar.task","version":1,"bad":true}`,
		`{"id":"acme.foo.bar.task","version":"ambiguous"}`,
		`{"id":"acme.foo.safe","ID":"acme.foo.bar.task","version":1}`,
	}
	for _, raw := range cases {
		if _, err := reg.Put(parent, map[string][]json.RawMessage{plugins.OperationPoint: {json.RawMessage(raw)}}); err != nil {
			t.Fatal(err)
		}
		if len(reg.Snapshot().Contributions) != 0 || len(reg.Problems(child.ID)) == 0 || len(reg.Problems(parent.ID)) == 0 {
			t.Fatalf("held v1 leaked v2: %s %+v %+v", raw, reg.Snapshot(), reg.Problems(child.ID))
		}
		if _, removed := reg.Remove(parent.ID); !removed {
			t.Fatal("missing v1 owner")
		}
		if len(reg.Snapshot().Contributions) != 1 || len(reg.Problems(child.ID)) != 0 {
			t.Fatalf("v2 did not recover: %+v", reg.Snapshot())
		}
	}
	raw1, err := os.ReadFile("../../plugin-api/examples/operation-entry/valid/delegate.json")
	if err != nil {
		t.Fatal(err)
	}
	v1 := strings.Replace(string(raw1), "commander.agents.delegate", "acme.foo.bar.task", 1)
	schema2, err := pluginapi.SchemaSource("operation-entry-v2")
	if err != nil {
		t.Fatal(err)
	}
	pointOwner := contributions.Owner{ID: "commander.operations", Version: buildinfo.Current(), System: true}
	if _, err := reg.Declare(pointOwner, []contributions.Point{{ID: plugins.OperationPointV2, Version: 2, Schema: schema2}}); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Put(parent, map[string][]json.RawMessage{plugins.OperationPoint: {json.RawMessage(v1)}}); err != nil {
		t.Fatal(err)
	}
	if len(reg.Snapshot().Contributions) != 0 || len(reg.Problems(parent.ID)) == 0 || !reg.Problems(parent.ID)[0].Waiting {
		t.Fatalf("waiting v1 leaked v2: %+v %+v", reg.Snapshot(), reg.Problems(parent.ID))
	}
	reg.Remove(parent.ID)
	if len(reg.Snapshot().Contributions) != 1 {
		t.Fatal("v2 did not recover after waiting v1 removal")
	}
}
