package service

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentcommander/internal/contributions"
	"agentcommander/internal/events"
	"agentcommander/internal/plugins"
	pluginapi "agentcommander/plugin-api"
)

func newPluginRoutes(stateDir string, binding *toolBinding, sync func(), bus *events.Bus) *pluginRoutes {
	registry := contributions.New()
	if err := registerSystemPluginPoints(registry); err != nil {
		panic(err)
	}
	return bindPluginRoutes(stateDir, binding, sync, bus, registry, systemContributionProblems)
}

func decodeSnapshot(t *testing.T, raw []byte) pluginapi.ContributionSnapshot {
	t.Helper()
	var s pluginapi.ContributionSnapshot
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return s
}

// thirdParty leaves out the system plugins' own entries, which every
// service registers before its first plugin sync.
func thirdParty(s pluginapi.ContributionSnapshot) pluginapi.ContributionSnapshot {
	kept := s.Contributions[:0:0]
	for _, c := range s.Contributions {
		if !c.System {
			kept = append(kept, c)
		}
	}
	s.Contributions = kept
	return s
}

// systemRevision is the registry's revision once the system plugins have
// declared their points and put their own entries.
func systemRevision(t *testing.T) int {
	t.Helper()
	registry := contributions.New()
	if err := registerSystemPluginPoints(registry); err != nil {
		t.Fatal(err)
	}
	return registry.Revision()
}

// testPluginRoutes serves the Plugins routes over a binding of the files as
// they are now, without a service.
func testPluginRoutes(t *testing.T, dir string) *pluginRoutes {
	t.Helper()
	binding, err := newToolBinding(dir, ToolSource{})
	if err != nil {
		t.Fatal(err)
	}
	return newPluginRoutes(dir, binding, binding.refresh, nil)
}

func TestContributionRoutesServeOnlyTheOwner(t *testing.T) {
	f := newFixture(t)
	worker := f.run()
	for _, path := range []string{"/v1/plugins/contributions", "/v1/plugins/contributions/events"} {
		f.call(http.MethodGet, path, worker.Token, nil, http.StatusForbidden, "")
	}
	// The plugin log route next to them still resolves to its own handler.
	f.call(http.MethodGet, "/v1/plugins/acme.mqtt/log", "", nil, http.StatusNotFound, "")
}

func TestContributionsFilledFromInstalledPlugins(t *testing.T) {
	f := newFixture(t)
	// The system plugins declaring their points and putting their own
	// entries take the first revisions.
	base := systemRevision(t)
	if s := thirdParty(decodeSnapshot(t, f.call(http.MethodGet, "/v1/plugins/contributions", "", nil, http.StatusOK, ""))); len(s.Contributions) != 0 || s.Revision != base {
		t.Fatalf("nothing installed: %+v", s)
	}
	dir := t.TempDir()
	installFakePlugin(t, dir)
	api, err := New(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	api.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/plugins/contributions", nil))
	schema, err := pluginapi.Schema("contribution-snapshot")
	if err != nil {
		t.Fatal(err)
	}
	var document any
	if err := json.Unmarshal(w.Body.Bytes(), &document); err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(document); err != nil {
		t.Fatalf("the snapshot does not match its contract schema: %v", err)
	}
	s := thirdParty(decodeSnapshot(t, w.Body.Bytes()))
	if len(s.Contributions) != 2 || s.Revision != base+1 {
		t.Fatalf("snapshot %s", w.Body.Bytes())
	}
	for i, id := range []string{"acme.mqtt.list_topics", "acme.mqtt.read_messages"} {
		c := s.Contributions[i]
		var tool pluginapi.Tool
		if err := json.Unmarshal(c.Value, &tool); err != nil || c.Point != "tools" || c.Owner != "acme.mqtt" || c.OwnerVersion != "1.0.0" || c.System || tool.ID != id {
			t.Fatalf("entry %d: %+v (%v)", i, c, err)
		}
	}
}

func TestTamperedPluginContributesNothing(t *testing.T) {
	dir := t.TempDir()
	record := installFakePlugin(t, dir)
	if err := os.WriteFile(filepath.Join(record.Dir(dir), "bin", "server"), []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if s := thirdParty(testPluginRoutes(t, dir).contributions.Snapshot()); len(s.Contributions) != 0 {
		t.Fatalf("a tampered plugin contributed %+v", s)
	}
}

// The plan's acceptance check for item 1.1: a connected stream sees a
// contribution added and then removed while the service runs.
func TestContributionStreamSeesAddAndRemove(t *testing.T) {
	routes := testPluginRoutes(t, t.TempDir())
	mux := newRouteMux()
	routes.register(mux)
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/v1/plugins/contributions/events", nil)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("stream: %d %s", response.StatusCode, response.Header.Get("Content-Type"))
	}
	frames := bufio.NewScanner(response.Body)
	next := func() pluginapi.ContributionSnapshot {
		t.Helper()
		for frames.Scan() {
			if data, ok := strings.CutPrefix(frames.Text(), "data: "); ok {
				return thirdParty(decodeSnapshot(t, []byte(data)))
			}
		}
		t.Fatalf("stream ended: %v", frames.Err())
		return pluginapi.ContributionSnapshot{}
	}

	base := systemRevision(t)
	if first := next(); first.Revision != base || len(first.Contributions) != 0 {
		t.Fatalf("first frame %+v", first)
	}
	owner := contributions.Owner{ID: "acme.dusk", Version: "1.0.0"}
	theme := json.RawMessage(`{"id":"acme.dusk.theme","title":"Dusk","file":"themes/dusk.json"}`)
	if _, err := routes.contributions.Put(owner, map[string][]json.RawMessage{"themes": {theme}}); err != nil {
		t.Fatal(err)
	}
	added := next()
	if added.Revision != base+1 || len(added.Contributions) != 1 {
		t.Fatalf("after add %+v", added)
	}
	if c := added.Contributions[0]; c.Point != "themes" || c.Owner != owner.ID || c.OwnerVersion != owner.Version || string(c.Value) != string(theme) {
		t.Fatalf("added entry %+v", c)
	}
	if _, removed := routes.contributions.Remove(owner.ID); !removed {
		t.Fatal("remove found nothing")
	}
	if gone := next(); gone.Revision != base+2 || len(gone.Contributions) != 0 {
		t.Fatalf("after remove %+v", gone)
	}
}

// A theme's snapshot entry carries its token file, so the app can draw it
// from the snapshot alone (plan items 2.2 and 2.3).
func TestThemeContributionCarriesItsTokens(t *testing.T) {
	src := t.TempDir()
	tokens, err := os.ReadFile(filepath.Join("..", "..", "plugin-api", "examples", "theme-tokens", "valid", "console.json"))
	if err != nil {
		t.Fatal(err)
	}
	manifest := `{"schema":2,"id":"acme.paper","version":"1.0.0","api":"1","name":"Paper",
"contributes":{"themes":[{"id":"acme.paper","title":"Paper","file":"themes/paper.json"}],
"layouts":[{"id":"acme.paper.compact","title":"Compact","template":"mode-rail","density":"compact"}]}}`
	for name, content := range map[string][]byte{"plugin.json": []byte(manifest), "themes/paper.json": tokens} {
		path := filepath.Join(src, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	if _, err := plugins.Install(context.Background(), dir, src, plugins.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	snapshot := testPluginRoutes(t, dir).contributions.Snapshot()
	raw, _ := json.Marshal(snapshot)
	snapshot = thirdParty(snapshot)
	var document any
	_ = json.Unmarshal(raw, &document)
	if schema, err := pluginapi.Schema("contribution-snapshot"); err != nil || schema.Validate(document) != nil {
		t.Fatalf("the snapshot does not match its contract schema: %v", err)
	}
	if len(snapshot.Contributions) != 2 {
		t.Fatalf("snapshot %s", raw)
	}
	var layout pluginapi.Layout
	var theme pluginapi.Theme
	if err := json.Unmarshal(snapshot.Contributions[0].Value, &layout); err != nil || snapshot.Contributions[0].Point != "layouts" ||
		layout.Template != pluginapi.LayoutTemplateModeRail || layout.Density != pluginapi.LayoutDensityCompact {
		t.Fatalf("layouts entry %s (%v)", snapshot.Contributions[0].Value, err)
	}
	if err := json.Unmarshal(snapshot.Contributions[1].Value, &theme); err != nil || theme.Tokens == nil ||
		theme.Tokens.Name != "Console" || theme.Tokens.Color.Live == "" {
		t.Fatalf("themes entry %s (%v)", snapshot.Contributions[1].Value, err)
	}
}
