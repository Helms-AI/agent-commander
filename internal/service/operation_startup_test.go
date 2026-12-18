package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"agentcommander/internal/contributions"
	"agentcommander/internal/plugins"
	pluginapi "agentcommander/plugin-api"
)

type conflictingStartupAdmission struct{}

func (conflictingStartupAdmission) Inspect(contributions.Owner, string, json.RawMessage) (string, string) {
	return "", ""
}
func (conflictingStartupAdmission) Group([]contributions.AdmissionEntry) map[contributions.AdmissionRef]string {
	return nil
}

type startupLauncher struct{ calls atomic.Int32 }

func (l *startupLauncher) Launch(context.Context, LaunchSpec) error { l.calls.Add(1); return nil }
func (l *startupLauncher) Stop(context.Context, string) error       { l.calls.Add(1); return nil }

func TestOperationsRegistrationGatesServiceStartup(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*testing.T, *contributions.Registry) func() *contributions.Registry
	}{
		{"admission conflict", func(t *testing.T, registry *contributions.Registry) func() *contributions.Registry {
			owner := contributions.Owner{ID: "system.conflict", Version: "1", System: true}
			if err := registry.InstallSystemAdmission(owner, []string{"conflict.entries"}, "conflict.entries", conflictingStartupAdmission{}); err != nil {
				t.Fatal(err)
			}
			// The installed policy is immutable. Recovery requires a fresh registry.
			return contributions.New
		}},
		{"declaration conflict", func(t *testing.T, registry *contributions.Registry) func() *contributions.Registry {
			schema, err := pluginapi.SchemaSource("operation-entry")
			if err != nil {
				t.Fatal(err)
			}
			owner := contributions.Owner{ID: "system.conflict", Version: "1", System: true}
			if _, err := registry.Declare(owner, []contributions.Point{{ID: plugins.OperationPoint, Version: 1, Schema: schema}}); err != nil {
				t.Fatal(err)
			}
			return func() *contributions.Registry {
				if _, removed := registry.Remove(owner.ID); !removed {
					t.Fatal("conflict not removed")
				}
				return registry
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registry := contributions.New()
			recoverRegistry := tc.setup(t, registry)
			dir := t.TempDir()
			path := filepath.Join(dir, "state.json")
			before := []byte("deliberately invalid state: must not be read or changed")
			if err := os.WriteFile(path, before, 0600); err != nil {
				t.Fatal(err)
			}
			launcher := &startupLauncher{}
			handler, err := newWithContributions(dir, launcher, ToolSource{}, registry)
			var registration *operationRegistrationError
			if handler != nil || !errors.As(err, &registration) {
				t.Fatalf("handler=%v error=%v", handler, err)
			}
			got, err := os.ReadFile(path)
			if err != nil || string(got) != string(before) {
				t.Fatalf("state changed: %q %v", got, err)
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 1 || entries[0].Name() != "state.json" {
				t.Fatalf("unexpected startup files: %v %v", entries, err)
			}
			if launcher.calls.Load() != 0 {
				t.Fatal("launcher was invoked on failed startup")
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			handler, err = newWithContributions(dir, launcher, ToolSource{}, recoverRegistry())
			if err != nil {
				t.Fatalf("retry: %v", err)
			}
			assertStartupHealthy(t, handler)
		})
	}
}

func assertStartupHealthy(t *testing.T, handler http.Handler) {
	t.Helper()
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/health", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"status":"ok"`) {
		t.Fatalf("health: %d %s", w.Code, w.Body.String())
	}
}

func TestStartupWithNormalAndUnrelatedPointRegistration(t *testing.T) {
	t.Run("public constructor", func(t *testing.T) {
		handler, err := New(t.TempDir(), nil)
		if err != nil {
			t.Fatal(err)
		}
		assertStartupHealthy(t, handler)
	})
	t.Run("unrelated point conflict remains nonfatal", func(t *testing.T) {
		registry := contributions.New()
		schema, err := pluginapi.SchemaSource("harness-entry")
		if err != nil {
			t.Fatal(err)
		}
		owner := contributions.Owner{ID: "system.conflict", Version: "1", System: true}
		if _, err := registry.Declare(owner, []contributions.Point{{ID: plugins.HarnessPoint, Version: 1, Schema: schema}}); err != nil {
			t.Fatal(err)
		}
		handler, err := newWithContributions(t.TempDir(), nil, ToolSource{}, registry)
		if err != nil {
			t.Fatalf("unrelated failure blocked startup: %v", err)
		}
		assertStartupHealthy(t, handler)
		if _, problems := OperationBindings(handler); len(problems) != 0 {
			t.Fatalf("operations unavailable: %v", problems)
		}
	})
}
