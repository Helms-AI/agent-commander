package provider

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"agentcommander/internal/service"
	"agentcommander/internal/worktrees"
)

func TestManagedCodexPolicyReplacesAdapterToolAndTurnOverrides(t *testing.T) {
	checkout, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	policy := codexPolicy{Checkout: checkout, Server: mcpServer{Command: "/fixture/agentctl", Args: []string{"mcp"}}, Tools: []string{"commander_result"}}
	start := codexRPC{Method: "thread/start", Params: map[string]json.RawMessage{
		"cwd": rpcValue(checkout), "approvalPolicy": rpcValue("on-request"),
		"config":       rpcValue(map[string]any{"mcp_servers": map[string]any{"ambient": map[string]any{"enabled": true}}}),
		"dynamicTools": rpcValue([]string{"ambient"}),
	}}
	if err := policy.apply(&start, ""); err != nil {
		t.Fatal(err)
	}
	var native struct {
		Features   map[string]bool
		WebSearch  string `json:"web_search"`
		MCPServers map[string]struct {
			Command      string
			EnabledTools []string `json:"enabled_tools"`
			Tools        map[string]struct {
				ApprovalMode string `json:"approval_mode"`
			}
		} `json:"mcp_servers"`
		Projects map[string]struct {
			TrustLevel string `json:"trust_level"`
		}
	}
	if err := json.Unmarshal(start.Params["config"], &native); err != nil {
		t.Fatal(err)
	}
	server := native.MCPServers["commander"]
	if len(native.MCPServers) != 1 || server.Command != policy.Server.Command ||
		len(server.EnabledTools) != 1 || server.EnabledTools[0] != "commander_result" ||
		len(server.Tools) != 1 || server.Tools["commander_result"].ApprovalMode != "approve" ||
		native.Projects[checkout].TrustLevel != "untrusted" || start.Params["dynamicTools"] != nil {
		t.Fatal("managed session accepted adapter-supplied tool configuration")
	}
	for _, name := range []string{"shell_tool", "goals", "view_image", "image_generation", "request_permissions_tool", "skill_mcp_dependency_install", "plugins", "apps", "multi_agent"} {
		if enabled, configured := native.Features[name]; !configured || enabled {
			t.Errorf("managed Codex did not disable %s", name)
		}
	}
	if native.WebSearch != "disabled" {
		t.Error("managed Codex did not disable web search")
	}
	turn := codexRPC{Method: "turn/start", Params: map[string]json.RawMessage{
		"threadId": rpcValue("assigned"), "sandboxPolicy": rpcValue(map[string]string{"type": "dangerFullAccess"}),
		"permissions": rpcValue("custom"), "approvalPolicy": rpcValue("on-request"),
		"input": rpcValue([]map[string]string{{"type": "text", "text": "Line one\n$HOME"}}),
	}}
	if err := policy.apply(&turn, "assigned"); err != nil {
		t.Fatal(err)
	}
	if string(turn.Params["approvalPolicy"]) != `"never"` || string(turn.Params["sandboxPolicy"]) != `{"networkAccess":false,"type":"readOnly"}` ||
		turn.Params["permissions"] != nil || string(turn.Params["input"]) != `[{"text":"Line one\n$HOME","type":"text"}]` {
		t.Fatalf("unexpected native turn parameters: %v", turn.Params)
	}
	for _, method := range []string{"thread/resume", "turn/start", "turn/interrupt", "thread/read"} {
		if err := policy.apply(&codexRPC{Method: method, Params: map[string]json.RawMessage{"threadId": rpcValue("neighbor")}}, "assigned"); err == nil {
			t.Fatalf("%s allowed on a different worker thread", method)
		}
	}
	if err := validateCodexEffectiveConfig(json.RawMessage(`{"config":{"mcp_servers":{"ambient":{}}}}`), false); err == nil {
		t.Fatal("managed Codex accepted inherited MCP configuration")
	}
}

func TestManagedCodexPolicyRejectsStandaloneToolOutput(t *testing.T) {
	for _, fixture := range []struct {
		name   string
		policy codexPolicy
	}{
		{name: "read-only"},
		{name: "coding", policy: codexPolicy{Coding: &codexCodingBinding{}}},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			turn := codexRPC{Method: "turn/start", Params: map[string]json.RawMessage{
				"threadId": rpcValue("assigned"),
				"input":    rpcValue([]any{}),
				"toolOutput": rpcValue(map[string]string{
					"name": "ac_chat_incoming", "output": "fixture peer message",
				}),
			}}
			if err := fixture.policy.apply(&turn, "assigned"); err == nil {
				t.Fatal("standalone output passed the managed bridge")
			}
			turn.Params["toolOutput"] = rpcValue(nil)
			turn.Params["input"] = rpcValue([]map[string]string{{"type": "text", "text": "Fixture owner turn."}})
			if err := fixture.policy.apply(&turn, "assigned"); err != nil {
				t.Fatalf("ordinary input with no tool output was refused: %v", err)
			}
		})
	}
}

func TestManagedCodexCodingPolicyPinsStartResumeAndTurn(t *testing.T) {
	checkout, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	policy := codexPolicy{Checkout: checkout, Coding: &codexCodingBinding{
		GitDir: providerFileIdentity{Path: "/git/worktrees/assigned"}, CommonDir: providerFileIdentity{Path: "/git"},
	}}
	for _, method := range []string{"thread/start", "thread/resume", "turn/start"} {
		t.Run(method, func(t *testing.T) {
			p := policy
			var activeThread string
			switch method {
			case "thread/resume":
				p.ResumeThread = "assigned"
			case "turn/start":
				activeThread = "assigned"
			}
			request := codexRPC{Method: method, Params: map[string]json.RawMessage{
				"threadId": rpcValue("assigned"), "approvalPolicy": rpcValue("on-request"), "permissions": rpcValue("custom"),
				"runtimeWorkspaceRoots": rpcValue([]string{"/elsewhere"}), "environments": rpcValue([]string{"remote"}),
				"sandbox": rpcValue("danger-full-access"), "sandboxPolicy": rpcValue(map[string]string{"type": "dangerFullAccess"}),
			}}
			if method == "turn/start" {
				request.Params["cwd"] = rpcValue("/elsewhere")
				request.Params["config"] = rpcValue(map[string]string{"default_permissions": ":danger-full-access"})
			}
			if err := p.apply(&request, activeThread); err != nil {
				t.Fatal(err)
			}
			params := request.Params
			if string(params["approvalPolicy"]) != `"never"` || params["environments"] != nil ||
				params["sandbox"] != nil || params["sandboxPolicy"] != nil {
				t.Fatalf("unexpected workspace or approval policy: %v", params)
			}
			if method == "turn/start" {
				if params["config"] != nil || params["permissions"] != nil || params["cwd"] != nil || params["runtimeWorkspaceRoots"] != nil {
					t.Fatal("turn overrides attested thread settings")
				}
				return
			}
			if string(params["cwd"]) != string(rpcValue(checkout)) || string(params["runtimeWorkspaceRoots"]) != string(rpcValue([]string{checkout})) ||
				string(params["permissions"]) != string(rpcValue(codexCodingProfile)) {
				t.Fatalf("session did not pin the workspace and permission profile: %v", params)
			}
			var config struct {
				DefaultPermissions string `json:"default_permissions"`
				Permissions        map[string]struct {
					Filesystem map[string]json.RawMessage
					Network    map[string]bool
				}
				Features map[string]bool
			}
			if err := json.Unmarshal(params["config"], &config); err != nil {
				t.Fatal(err)
			}
			profile := config.Permissions[codexCodingProfile]
			if config.DefaultPermissions != codexCodingProfile || len(config.Permissions) != 1 || !config.Features["shell_tool"] || config.Features["request_permissions_tool"] ||
				config.Features["network_proxy"] || len(profile.Network) != 1 || profile.Network["enabled"] || len(profile.Filesystem) != 4 ||
				string(profile.Filesystem[":root"]) != `"read"` || string(profile.Filesystem[policy.Coding.GitDir.Path]) != `"read"` ||
				string(profile.Filesystem[policy.Coding.CommonDir.Path]) != `"read"` ||
				string(profile.Filesystem[":workspace_roots"]) != `{".":"write",".agents":"read",".aws":"read",".codex":"read",".git":"read"}` {
				t.Fatalf("unexpected session sandbox: %s", params["config"])
			}
		})
	}
	policy.ResumeThread = "assigned"
	for method, target := range map[string]string{"thread/start": "", "turn/start": "assigned", "thread/resume": "neighbor"} {
		r := codexRPC{Method: method, Params: map[string]json.RawMessage{"threadId": rpcValue(target)}}
		if err := policy.apply(&r, ""); err == nil {
			t.Fatalf("accepted %s before the assigned thread was attested", method)
		}
	}
	for _, target := range []string{"assigned", "neighbor"} {
		r := codexRPC{Method: "thread/items/list", Params: map[string]json.RawMessage{"threadId": rpcValue(target)}}
		if err := policy.apply(&r, "assigned"); (err == nil) != (target == "assigned") {
			t.Fatalf("unexpected history access for %s: %v", target, err)
		}
	}
	sandbox := map[string]any{"type": "workspaceWrite", "excludeSlashTmp": true, "excludeTmpdirEnvVar": true,
		"networkAccess": false, "writableRoots": []string{}}
	result := map[string]any{"thread": map[string]string{"id": "assigned"}, "cwd": checkout, "approvalPolicy": "never", "sandbox": sandbox,
		"activePermissionProfile": map[string]string{"id": codexCodingProfile}, "runtimeWorkspaceRoots": []string{checkout}}
	if id, err := policy.attestSession(rpcValue(result), "assigned"); id != "assigned" || err != nil {
		t.Fatalf("rejected the assigned sandbox: %q, %v", id, err)
	}
	if _, err := policy.attestSession(rpcValue(result), "neighbor"); err == nil {
		t.Fatal("attested an unrelated thread")
	}
	for field, malformed := range map[string]any{"networkAccess": "false", "writableRoots": map[string]any{}} {
		original := sandbox[field]
		delete(sandbox, field)
		if _, err := policy.attestSession(rpcValue(result), "assigned"); err == nil {
			t.Errorf("attested a sandbox without %s", field)
		}
		for _, value := range []any{nil, malformed} {
			sandbox[field] = value
			if _, err := policy.attestSession(rpcValue(result), "assigned"); err == nil {
				t.Errorf("attested malformed %s value %#v", field, value)
			}
		}
		sandbox[field] = original
	}
	for key, value := range map[string]any{
		"type": "readOnly", "networkAccess": true, "excludeSlashTmp": false,
		"excludeTmpdirEnvVar": false, "writableRoots": []string{"/elsewhere"},
	} {
		original := sandbox[key]
		sandbox[key] = value
		if _, err := policy.attestSession(rpcValue(result), "assigned"); err == nil {
			t.Errorf("attested unexpected sandbox field %s", key)
		}
		delete(sandbox, key)
		if original != nil {
			sandbox[key] = original
		}
	}
	for key, value := range map[string]any{"activePermissionProfile": map[string]string{"id": ":workspace"},
		"runtimeWorkspaceRoots": []string{checkout, "/elsewhere"}} {
		original := result[key]
		result[key] = value
		if _, err := policy.attestSession(rpcValue(result), "assigned"); err == nil {
			t.Errorf("attested unexpected session field %s", key)
		}
		result[key] = original
	}
	for _, raw := range []string{`{"config":{"permissions":{"commander-coding":{}}}}`, `{"config":{"sandbox_mode":"workspace-write"}}`} {
		if err := validateCodexEffectiveConfig(json.RawMessage(raw), true); err == nil {
			t.Errorf("accepted conflicting ambient settings: %s", raw)
		}
	}
}

func TestManagedCodexUsesCodexFromConfiguredHarness(t *testing.T) {
	profile := t.TempDir()
	if err := os.Chmod(profile, 0700); err != nil {
		t.Fatal(err)
	}
	harness := t.TempDir()
	bin := filepath.Join(harness, "node_modules", ".bin")
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	pathBin := t.TempDir()
	alternate := filepath.Join(pathBin, "codex")
	if err := os.WriteFile(alternate, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENT_COMMANDER_CODEX_PROFILE", profile)
	t.Setenv("AGENT_COMMANDER_CODEX", "")
	t.Setenv("AGENT_ACP_HARNESS_DIR", harness)
	t.Setenv("PATH", pathBin)

	if _, err := configuredManagedCodex(); err == nil {
		t.Fatal("a missing harness executable must not select another Codex from PATH")
	}
	pinned := filepath.Join(bin, "codex")
	if err := os.WriteFile(pinned, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	selected, err := configuredManagedCodex()
	if err != nil || selected.Executable != pinned {
		t.Fatalf("configured harness selected %q, %v; want %q", selected.Executable, err, pinned)
	}
	t.Setenv("AGENT_COMMANDER_CODEX", alternate)
	selected, err = configuredManagedCodex()
	if err != nil || selected.Executable != alternate {
		t.Fatalf("explicit override selected %q, %v; want %q", selected.Executable, err, alternate)
	}
}

func TestManagedCodexAvailabilityUsesDedicatedProfileLogin(t *testing.T) {
	profile := t.TempDir()
	if err := os.Chmod(profile, 0700); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(t.TempDir(), "codex")
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo " + codexCodingVersion + "; exit 0; fi\n" +
		"[ \"$1\" = login ] && [ \"$2\" = status ] && [ -f \"$CODEX_HOME/signed-in\" ]\n"
	if err := os.WriteFile(binary, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENT_COMMANDER_RUNTIME", "acp")
	t.Setenv("AGENT_COMMANDER_FOCUSED_PROOF", "")
	t.Setenv("AGENT_COMMANDER_CODEX_PROFILE", profile)
	t.Setenv("AGENT_COMMANDER_CODEX", binary)
	t.Setenv("AGENT_COMMANDER_CODEX_ACP", binary)
	launcher := &Local{}
	checks := []func(string) error{launcher.CheckClient, launcher.CheckCodingClient}
	for _, check := range checks {
		if err := check("codex"); err == nil || !strings.Contains(err.Error(), "signed out") {
			t.Fatalf("expected the signed-out profile to be unavailable, got %v", err)
		}
	}
	if err := os.WriteFile(filepath.Join(profile, "signed-in"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, check := range checks {
		if err := check("codex"); err != nil {
			t.Fatalf("expected the signed-in dedicated profile to be available: %v", err)
		}
	}
	if err := os.WriteFile(binary, []byte(strings.Replace(script, codexCodingVersion, "codex-cli 0.166.0", 1)), 0700); err != nil {
		t.Fatal(err)
	}
	if err := launcher.CheckCodingClient("codex"); err == nil || !strings.Contains(err.Error(), codexCodingVersion) {
		t.Fatalf("unsupported runtime received coding admission: %v", err)
	}
	if err := launcher.CheckClient("codex"); err != nil {
		t.Fatalf("unsupported coding runtime lost read-only admission: %v", err)
	}
	launcher.acpProfiles = map[string]acpProfile{"codex": {Command: binary}}
	if err := launcher.CheckCodingClient("codex"); err == nil || !strings.Contains(err.Error(), "registered ACP") {
		t.Fatalf("registered Codex profile received coding admission: %v", err)
	}
}

func TestManagedCodexCodingRequiresAssignedLinkedWorktree(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	repository := filepath.Join(dir, "source")
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "core.hooksPath=/dev/null"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q", repository)
	git("-C", repository, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "-qm", "parent", "--allow-empty", "--no-gpg-sign")
	git("-C", repository, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "-qm", "base", "--allow-empty", "--no-gpg-sign")
	source, err := worktrees.Source(t.Context(), repository)
	if err != nil {
		t.Fatal(err)
	}
	manager, err := worktrees.New()
	if err != nil {
		t.Fatal(err)
	}
	assigned, err := manager.Create(t.Context(), source, "w-fixture")
	if err != nil {
		t.Fatal(err)
	}
	profile := filepath.Join(dir, "profile")
	if err := os.Mkdir(profile, 0700); err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	m := managedCodex{Profile: profile, Executable: executable}
	w := service.LaunchSpec{ID: "w-fixture", Role: "worker", Host: "localhost", Path: assigned.Path, Worktree: assigned.Path, CodingSource: &source}
	launch := job{Worker: w, Executable: executable, Adapter: executable, Harness: "codex", Codex: &m}
	fingerprint, err := providerBindingFingerprint(launch)
	if err != nil {
		t.Fatal(err)
	}
	launch.ProviderBinding = fingerprint
	config := func(worker service.LaunchSpec) (codexBridgeConfig, error) {
		runtime, err := m.config(job{Worker: worker, Executable: "/fixture/agentctl"})
		if err != nil {
			return codexBridgeConfig{}, err
		}
		var bridge codexBridgeConfig
		err = json.Unmarshal([]byte(runtime.Env[codexBridgeEnv]), &bridge)
		return bridge, err
	}
	bridge, err := config(w)
	if err != nil || bridge.Policy.Coding == nil || !slices.Contains(bridge.Policy.Tools, "commander_commit") ||
		!slices.Contains(bridge.Policy.Tools, "commander_result") || slices.Contains(bridge.Policy.Tools, "commander_integrate") {
		t.Fatalf("unexpected coding policy: %+v; %v", bridge.Policy, err)
	}
	matches := func() bool { return bridge.Policy.Coding.matchesCheckout(t.Context(), bridge.Policy.Checkout) }
	if !matches() {
		t.Fatal("assigned worktree at its base did not match")
	}
	git("-C", assigned.Path, "switch", "-qc", "other-branch")
	if matches() {
		t.Fatal("worktree on another branch at the recorded base still matched")
	}
	git("-C", assigned.Path, "switch", "-q", "--detach", assigned.Base)
	if matches() {
		t.Fatal("worktree with a detached HEAD at the recorded base still matched")
	}
	git("-C", assigned.Path, "switch", "-q", assigned.Branch)
	git("-C", assigned.Path, "reset", "--soft", "HEAD^")
	if matches() {
		t.Fatal("assigned branch before the recorded base still matched")
	}
	git("-C", assigned.Path, "reset", "--soft", assigned.Base)
	for name, mutate := range map[string]func(*service.LaunchSpec){
		"coordinator":      func(w *service.LaunchSpec) { w.Role = "coordinator" },
		"remote":           func(w *service.LaunchSpec) { w.Host = "remote" },
		"primary path":     func(w *service.LaunchSpec) { w.Path = repository },
		"primary checkout": func(w *service.LaunchSpec) { w.Path, w.Worktree = repository, repository },
		"different branch": func(w *service.LaunchSpec) { w.ID = "w-neighbor" },
	} {
		t.Run(name, func(t *testing.T) {
			other := w
			mutate(&other)
			if _, err := config(other); err == nil {
				t.Fatal("unassigned checkout received a coding policy")
			}
		})
	}
	git("-C", assigned.Path, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "-qm", "worker revision", "--allow-empty", "--no-gpg-sign")
	if !matches() {
		t.Fatal("authorized descendant commit changed the checkout binding")
	}
	w.CodingSource = &assigned
	w.Reattach = &service.ReattachSpec{Ref: service.NativeSession{HarnessInstance: m.instance(), SessionID: "known-thread"}}
	bridge, err = config(w)
	if err != nil || bridge.Policy.Coding == nil || bridge.Policy.ResumeThread != "known-thread" {
		t.Fatalf("coding reattachment lost its assignment: %+v; %v", bridge.Policy, err)
	}
	launch.Worker = w
	if next, err := providerBindingFingerprint(launch); err != nil || next != fingerprint {
		t.Fatalf("coding commit changed the provider binding: %v", err)
	}
	if err := verifyProviderBinding(launch, w.Reattach.Ref, fingerprint); err != nil {
		t.Fatalf("resume of original coding binding failed: %v", err)
	}
	passive := launch
	passive.Worker.Reattach = nil
	if next, err := providerBindingFingerprint(passive); err != nil || next != fingerprint {
		t.Fatalf("passive session lookup changed coding fingerprint: %v", err)
	}
	gitFile := bridge.Policy.Coding.GitFile.Path
	contents, err := os.ReadFile(gitFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(gitFile, gitFile+"-original"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(gitFile, contents, 0600); err != nil {
		t.Fatal(err)
	}
	if matches() {
		t.Fatal("replaced linked worktree pointer still matched the original binding")
	}
	if _, err := m.config(launch); err == nil || !strings.Contains(err.Error(), "binding changed") {
		t.Fatalf("existing launch accepted replacement Git metadata: %v", err)
	}
	if next, err := providerBindingFingerprint(launch); err != nil || next == fingerprint {
		t.Fatalf("replacement Git metadata retained old provider fingerprint: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bridge.Policy.Coding.GitDir.Path, "gitdir"), []byte(filepath.Join(repository, ".git")+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := config(w); err == nil || !strings.Contains(err.Error(), "different worktree") {
		t.Fatalf("accepted mismatched linked Git backlink: %v", err)
	}
}

func TestChatReplyAdmissionUsesTheDirectCodexCLI(t *testing.T) {
	profile := t.TempDir()
	if err := os.Chmod(profile, 0700); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(t.TempDir(), "codex")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\n[ \"$1\" = login ] && [ \"$2\" = status ] && [ -f \"$CODEX_HOME/signed-in\" ]\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENT_COMMANDER_RUNTIME", "acp")
	t.Setenv("AGENT_COMMANDER_FOCUSED_PROOF", "")
	t.Setenv("AGENT_COMMANDER_CODEX_PROFILE", profile)
	t.Setenv("AGENT_COMMANDER_CODEX", binary)
	t.Setenv("AGENT_COMMANDER_CODEX_ACP", filepath.Join(t.TempDir(), "missing-codex-acp"))
	launcher := &Local{}
	if err := launcher.CheckChatReplyClient("codex"); err == nil || !strings.Contains(err.Error(), "signed out") {
		t.Fatalf("reply admission did not require a signed-in profile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(profile, "signed-in"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := launcher.CheckChatReplyClient("codex"); err != nil {
		t.Fatalf("signed-in direct CLI could not answer without ACP: %v", err)
	}
	if err := launcher.CheckClient("codex"); err == nil {
		t.Fatal("regular coordinator admission accepted a missing ACP adapter")
	}
	t.Setenv("AGENT_COMMANDER_RUNTIME", "legacy")
	if err := launcher.CheckChatReplyClient("codex"); err == nil {
		t.Fatal("direct Codex reply was admitted in legacy runtime mode")
	}
}

func TestManagedCodexRemovesInheritedAdapterOverrides(t *testing.T) {
	profile := t.TempDir()
	if err := os.Chmod(profile, 0700); err != nil {
		t.Fatal(err)
	}
	codex := managedCodex{Profile: profile, Executable: "/fixture/codex"}
	config, err := codex.config(job{
		Worker:  service.LaunchSpec{Path: t.TempDir(), Role: "worker"},
		Adapter: "/fixture/codex-acp", Executable: "/fixture/agentctl",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-u", "CODEX_CONFIG", "-u", "DEFAULT_AUTH_REQUEST", "-u", "MODEL_PROVIDER", "/fixture/codex-acp"}
	if config.Command != "/usr/bin/env" || !slices.Equal(config.Args, want) {
		t.Fatalf("launcher does not unset adapter overrides before exec: %s %v", config.Command, config.Args)
	}
}
