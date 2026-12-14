package mcpbridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"agentcommander/internal/localapi"
	"github.com/Helms-AI/mcp-kit-go/audit"
	"github.com/Helms-AI/mcp-kit-go/guards"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type operationSpecV1 struct {
	SpecVersion string               `json:"specVersion"`
	Service     operationServiceSpec `json:"service"`
	Operations  []operationEntrySpec `json:"operations"`
}

type operationServiceSpec struct {
	Name        string `json:"name"`
	ToolPrefix  string `json:"toolPrefix"`
	Version     string `json:"version"`
	Description string `json:"description,omitempty"`
}

type operationEntrySpec struct {
	ID           string              `json:"id"`
	CLI          operationCLISpec    `json:"cli"`
	MCP          operationMCPSpec    `json:"mcp"`
	Policy       operationPolicySpec `json:"policy"`
	InputSchema  json.RawMessage     `json:"inputSchema"`
	OutputSchema json.RawMessage     `json:"outputSchema"`
}

type operationCLISpec struct {
	Path    []string `json:"path"`
	Summary string   `json:"summary,omitempty"`
}

type operationMCPSpec struct {
	Name                string `json:"name"`
	Title               string `json:"title"`
	Description         string `json:"description"`
	ReadOnlyDescription string `json:"readOnlyDescription,omitempty"`
}

type operationPolicySpec struct {
	Access     string `json:"access"`
	Audit      bool   `json:"audit,omitempty"`
	Idempotent bool   `json:"idempotent,omitempty"`
}

func loadOperationSpec(t *testing.T) operationSpecV1 {
	t.Helper()
	path := filepath.Join("..", "..", "operations.spec.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var spec operationSpecV1
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return spec
}

func canonicalJSON(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		t.Fatalf("decode canonical json %s: %v", string(raw), err)
	}
	out, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal canonical json: %v", err)
	}
	return string(out)
}

func startMockLocalAPI(t *testing.T, handler http.HandlerFunc) *localapi.Client {
	t.Helper()
	dir, err := os.MkdirTemp("", "ac-tck-*")
	if err != nil {
		t.Fatalf("mkdirtemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "c.sock")
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatalf("listen unix %s: %v", socket, err)
	}
	srv := &http.Server{Handler: handler}
	go func() {
		_ = srv.Serve(ln)
	}()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	})
	return localapi.New(socket, "test-token")
}

func baseTestEnv(role string) map[string]string {
	return map[string]string{
		"AGENT_COMMANDER_WORKER_ID": "worker-1",
		"AGENT_COMMANDER_RUN_ID":    "run-1",
		"AGENT_COMMANDER_TOKEN":     "test-token",
		"AGENT_COMMANDER_ROLE":      role,
		"COMMANDER_NETWORK_SOCKET":  os.DevNull,
	}
}

// Layer 3: Black-box MCP TCK verifying initialize, tools/list, read-only gating
// (env + guards.ReadOnlyHeader), audit.Writer recording, and CLI <-> MCP parity.
func TestConformanceLayer3BlackBoxMCPTCK(t *testing.T) {
	spec := loadOperationSpec(t)

	t.Run("initialize_tools_list_and_audit_ok", func(t *testing.T) {
		apiClient := startMockLocalAPI(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/runs/run-1"):
				_, _ = w.Write([]byte(`{"run":{"id":"run-1","status":"running"},"workers":[]}`))
			default:
				_, _ = w.Write([]byte(`{"ok":true}`))
			}
		})

		auditor := audit.NewMemoryWriter()
		srv, err := buildServerWithConfig(t.Context(), apiClient, baseTestEnv("coordinator"), nil, ServerConfig{
			AuditWriter: auditor,
		})
		if err != nil {
			t.Fatalf("buildServerWithConfig: %v", err)
		}

		serverSide, clientSide := mcp.NewInMemoryTransports()
		session, err := srv.Connect(t.Context(), serverSide, nil)
		if err != nil {
			t.Fatalf("server connect: %v", err)
		}
		defer session.Close()

		client := mcp.NewClient(&mcp.Implementation{Name: "tck-client", Version: "1.0.0"}, nil)
		cs, err := client.Connect(t.Context(), clientSide, nil)
		if err != nil {
			t.Fatalf("client connect (initialize): %v", err)
		}
		defer cs.Close()

		if initRes := cs.InitializeResult(); initRes == nil || initRes.ServerInfo == nil || initRes.ServerInfo.Name != "agent-commander" {
			t.Fatalf("unexpected initialize result: %+v", initRes)
		}

		listRes, err := cs.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatalf("tools/list: %v", err)
		}
		if len(listRes.Tools) != len(spec.Operations) {
			t.Fatalf("tools/list count = %d, want %d", len(listRes.Tools), len(spec.Operations))
		}

		// Invoke a read tool and verify audit entry + generated RequestID.
		callRes, err := cs.CallTool(t.Context(), &mcp.CallToolParams{
			Name:      "commander_status",
			Arguments: map[string]any{},
		})
		if err != nil {
			t.Fatalf("tools/call commander_status: %v", err)
		}
		if callRes.IsError {
			t.Fatalf("expected non-error commander_status result, got error: %+v", callRes.Content)
		}

		entries := auditor.Entries()
		if len(entries) != 1 {
			t.Fatalf("audit entries = %d, want 1", len(entries))
		}
		if entries[0].Tool != "commander_status" || entries[0].Status != audit.StatusOK {
			t.Fatalf("unexpected audit entry: %+v", entries[0])
		}
		if entries[0].RequestID == "" || len(entries[0].RequestID) != 32 {
			t.Fatalf("expected 32-char hex request ID from guards.NewRequestID, got %q", entries[0].RequestID)
		}
		if entries[0].Write || entries[0].ReadOnly {
			t.Fatalf("expected read tool non-readonly server flags, got %+v", entries[0])
		}
	})

	t.Run("read_only_env_strips_write_tools_and_blocks_calls", func(t *testing.T) {
		apiClient := startMockLocalAPI(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true}`))
		})

		env := baseTestEnv("coordinator")
		env[ReadOnlyEnvVar] = "true"
		auditor := audit.NewMemoryWriter()
		srv, err := buildServerWithConfig(t.Context(), apiClient, env, nil, ServerConfig{
			ReadOnly:    isReadOnlyEnv(env[ReadOnlyEnvVar]),
			AuditWriter: auditor,
		})
		if err != nil {
			t.Fatalf("buildServerWithConfig(readonly): %v", err)
		}

		serverSide, clientSide := mcp.NewInMemoryTransports()
		session, err := srv.Connect(t.Context(), serverSide, nil)
		if err != nil {
			t.Fatalf("server connect: %v", err)
		}
		defer session.Close()

		cs, err := mcp.NewClient(&mcp.Implementation{Name: "tck-ro", Version: "1.0.0"}, nil).Connect(t.Context(), clientSide, nil)
		if err != nil {
			t.Fatalf("client connect: %v", err)
		}
		defer cs.Close()

		listRes, err := cs.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatalf("tools/list in read-only mode: %v", err)
		}
		var expectedRead []string
		for _, op := range spec.Operations {
			if op.Policy.Access == string(AccessRead) {
				expectedRead = append(expectedRead, op.MCP.Name)
			}
		}
		var gotNames []string
		for _, tool := range listRes.Tools {
			gotNames = append(gotNames, tool.Name)
			if ToolAccessFor(tool.Name) != AccessRead {
				t.Fatalf("mutating tool %q was exposed in read-only mode", tool.Name)
			}
		}
		slices.Sort(expectedRead)
		slices.Sort(gotNames)
		if !slices.Equal(gotNames, expectedRead) {
			t.Fatalf("read-only tools = %v, want %v", gotNames, expectedRead)
		}

		// Directly calling a stripped write tool must be blocked by governance middleware.
		res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{
			Name:      "commander_ask",
			Arguments: map[string]any{"question": "blocked?"},
		})
		if err != nil {
			t.Fatalf("expected tool-level error result, got transport error: %v", err)
		}
		if !res.IsError || !strings.Contains(firstTextContent(res.Content), ErrReadOnlyMode.Error()) {
			t.Fatalf("expected ErrReadOnlyMode tool error, got: %+v", res)
		}

		entries := auditor.Entries()
		if len(entries) != 1 || entries[0].Status != audit.StatusBlocked || !entries[0].ReadOnly || !entries[0].Write {
			t.Fatalf("expected blocked audit entry, got %+v", entries)
		}
	})

	t.Run("read_only_header_blocks_write_tool_and_preserves_request_id", func(t *testing.T) {
		auditor := audit.NewMemoryWriter()
		mw := newGovernanceMiddleware("worker-1", "coordinator", ServerConfig{AuditWriter: auditor})

		called := false
		handler := mw(func(ctx context.Context, _ string, _ mcp.Request) (mcp.Result, error) {
			called = true
			if RequestIDFromContext(ctx) == "" {
				return nil, errors.New("missing request id in context")
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: `{"ok":true}`}}}, nil
		})

		h := make(http.Header)
		h.Set(guards.ReadOnlyHeader, "true")
		h.Set(guards.RequestIDHeader, "req-header-123")
		req := &mcp.CallToolRequest{
			Params: &mcp.CallToolParamsRaw{Name: "commander_stop_worker"},
			Extra:  &mcp.RequestExtra{Header: h},
		}

		res, err := handler(t.Context(), "tools/call", req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if called {
			t.Fatal("next handler should not have been called when x-mcp-read-only header is set")
		}
		callRes, ok := res.(*mcp.CallToolResult)
		if !ok || !callRes.IsError {
			t.Fatalf("expected IsError CallToolResult, got %+v", res)
		}

		entries := auditor.Entries()
		if len(entries) != 1 || entries[0].RequestID != "req-header-123" || entries[0].Status != audit.StatusBlocked {
			t.Fatalf("unexpected header-gated audit entry: %+v", entries)
		}

		// Context-injected header also works when RequestExtra is nil.
		ctxWithHeaders := WithRequestHeaders(t.Context(), h)
		reqNoExtra := &mcp.CallToolRequest{
			Params: &mcp.CallToolParamsRaw{Name: "commander_delegate"},
		}
		res2, err := handler(ctxWithHeaders, "tools/call", reqNoExtra)
		if err != nil {
			t.Fatalf("unexpected error with context headers: %v", err)
		}
		if callRes2, ok := res2.(*mcp.CallToolResult); !ok || !callRes2.IsError {
			t.Fatalf("expected context-header read-only block, got %+v", res2)
		}

		// Read-only tool succeeds even with x-mcp-read-only header.
		readReq := &mcp.CallToolRequest{
			Params: &mcp.CallToolParamsRaw{Name: "commander_status"},
			Extra:  &mcp.RequestExtra{Header: h},
		}
		res3, err := handler(t.Context(), "tools/call", readReq)
		if err != nil {
			t.Fatalf("read tool under read-only header failed: %v", err)
		}
		if !called {
			t.Fatal("expected read tool handler to execute under read-only header")
		}
		if callRes3, ok := res3.(*mcp.CallToolResult); !ok || callRes3.IsError {
			t.Fatalf("expected successful read tool result, got %+v", res3)
		}
	})

	t.Run("middleware_edge_cases_and_core_tool_dispatch", func(t *testing.T) {
		if got := WithRequestHeaders(t.Context(), nil); got == nil {
			t.Fatal("WithRequestHeaders(ctx, nil) returned nil")
		}
		if got := ToolAccessFor("commander_unknown_future_tool"); got != AccessWrite {
			t.Fatalf("unknown tool access = %q, want fail-closed %q", got, AccessWrite)
		}
		if got := firstTextContent(nil); got != "tool call returned error" {
			t.Fatalf("firstTextContent(nil) = %q", got)
		}

		// Verify audit StatusError on handler error and on IsError CallToolResult.
		errAuditor := audit.NewMemoryWriter()
		errMW := newGovernanceMiddleware("worker-1", "coordinator", ServerConfig{AuditWriter: errAuditor})
		_, gotErr := errMW(func(context.Context, string, mcp.Request) (mcp.Result, error) {
			return nil, errors.New("boom")
		})(t.Context(), "tools/call", &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: "commander_status"}})
		if gotErr == nil {
			t.Fatal("expected error from downstream handler")
		}
		_, _ = errMW(func(context.Context, string, mcp.Request) (mcp.Result, error) {
			return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: "tool failed"}}}, nil
		})(t.Context(), "tools/call", &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: "commander_status"}})
		errEntries := errAuditor.Entries()
		if len(errEntries) != 2 || errEntries[0].Status != audit.StatusError || errEntries[1].Status != audit.StatusError || errEntries[1].Error != "tool failed" {
			t.Fatalf("unexpected error audit entries: %+v", errEntries)
		}

		// Exercise core, scoped, and frontend tool dispatch through the live MCP server.
		apiClient := startMockLocalAPI(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case strings.HasSuffix(r.URL.Path, "/frontend-tools/calls"):
				_, _ = w.Write([]byte(`{"id":"ft-1"}`))
			case strings.HasSuffix(r.URL.Path, "/frontend-tools/calls/ft-1"):
				_, _ = w.Write([]byte(`{"id":"ft-1","result":{"content":"done"}}`))
			default:
				_, _ = w.Write([]byte(`{"ok":true}`))
			}
		})
		auditor := audit.NewMemoryWriter()
		srv, err := buildServerWithConfig(t.Context(), apiClient, baseTestEnv("coordinator"), nil, ServerConfig{
			AuditWriter: auditor,
		})
		if err != nil {
			t.Fatalf("buildServerWithConfig: %v", err)
		}
		serverSide, clientSide := mcp.NewInMemoryTransports()
		session, err := srv.Connect(t.Context(), serverSide, nil)
		if err != nil {
			t.Fatalf("server connect: %v", err)
		}
		defer session.Close()
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "tck-dispatch", Version: "1.0.0"}, nil).Connect(t.Context(), clientSide, nil)
		if err != nil {
			t.Fatalf("client connect: %v", err)
		}
		defer cs.Close()

		calls := []mcp.CallToolParams{
			{Name: "commander_ask", Arguments: map[string]any{"question": "proceed?"}},
			{Name: "commander_reply", Arguments: map[string]any{"request_id": "req-1", "answer": "yes"}},
			{Name: "commander_reconcile_reply", Arguments: map[string]any{"request_id": "req-1"}},
			{Name: "commander_result", Arguments: map[string]any{"result": "all green"}},
			{Name: "commander_commit", Arguments: map[string]any{"files": []string{"a.go"}, "message": "commit"}},
			{Name: "commander_integrate", Arguments: map[string]any{"worker_ids": []string{"w1"}, "idempotency_key": "k1"}},
			{Name: "commander_send", Arguments: map[string]any{"worker_id": "w1", "text": "next"}},
			{Name: "commander_interrupt", Arguments: map[string]any{"worker_id": "w1"}},
			{Name: "commander_stop_worker", Arguments: map[string]any{"worker_id": "w1"}},
			{Name: "commander_list_tools", Arguments: map[string]any{}},
			{Name: "commander_call_tool", Arguments: map[string]any{"id": "ext.demo", "version": 1, "arguments": map[string]any{}}},
			{Name: "commander_frontend_tools", Arguments: map[string]any{}},
			{Name: "commander_call_frontend", Arguments: map[string]any{"name": "open_tab", "arguments": map[string]any{}}},
		}
		for _, params := range calls {
			res, err := cs.CallTool(t.Context(), &params)
			if err != nil || res.IsError {
				t.Fatalf("tool %s failed: res=%+v err=%v", params.Name, res, err)
			}
		}
		if got := len(auditor.Entries()); got != len(calls) {
			t.Fatalf("audit entries = %d, want %d", got, len(calls))
		}
	})

	t.Run("cli_mcp_parity_and_policy_invariants", func(t *testing.T) {
		idRe := regexp.MustCompile(`^[a-z][a-z0-9]*(?:\.[a-z][a-z0-9_-]*)*$`)
		cliSegRe := regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
		mcpNameRe := regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

		if spec.SpecVersion != "1.0.0" {
			t.Fatalf("specVersion = %q, want 1.0.0", spec.SpecVersion)
		}
		if spec.Service.Name != "agent-commander" || spec.Service.ToolPrefix != "commander" {
			t.Fatalf("unexpected service metadata: %+v", spec.Service)
		}

		prefix := spec.Service.ToolPrefix + "_"
		seenIDs := make(map[string]struct{}, len(spec.Operations))
		seenNames := make(map[string]struct{}, len(spec.Operations))
		for _, op := range spec.Operations {
			if !idRe.MatchString(op.ID) {
				t.Errorf("invalid operation id %q", op.ID)
			}
			if _, dup := seenIDs[op.ID]; dup {
				t.Errorf("duplicate operation id %q", op.ID)
			}
			seenIDs[op.ID] = struct{}{}

			if len(op.CLI.Path) == 0 {
				t.Errorf("operation %q missing CLI path", op.ID)
			}
			for _, seg := range op.CLI.Path {
				if !cliSegRe.MatchString(seg) {
					t.Errorf("operation %q invalid CLI segment %q", op.ID, seg)
				}
			}

			if !mcpNameRe.MatchString(op.MCP.Name) || !strings.HasPrefix(op.MCP.Name, prefix) {
				t.Errorf("operation %q invalid MCP name %q (prefix %q)", op.ID, op.MCP.Name, prefix)
			}
			if _, dup := seenNames[op.MCP.Name]; dup {
				t.Errorf("duplicate MCP name %q", op.MCP.Name)
			}
			seenNames[op.MCP.Name] = struct{}{}

			if strings.TrimSpace(op.MCP.Title) == "" || strings.TrimSpace(op.MCP.Description) == "" {
				t.Errorf("operation %q missing MCP title or description", op.ID)
			}
			if ToolAccessFor(op.MCP.Name) != ToolAccess(op.Policy.Access) {
				t.Errorf("operation %q policy.access=%q != ToolAccessFor(%q)=%q",
					op.ID, op.Policy.Access, op.MCP.Name, ToolAccessFor(op.MCP.Name))
			}
		}
	})
}

// Layer 4: Golden tool-schema parity test against operations.spec.json via ToolDescriptors.
func TestConformanceLayer4GoldenSchemaParity(t *testing.T) {
	spec := loadOperationSpec(t)
	descriptors, err := ToolDescriptors(t.Context())
	if err != nil {
		t.Fatalf("ToolDescriptors: %v", err)
	}

	byName := make(map[string]ToolDescriptor, len(descriptors))
	for _, d := range descriptors {
		byName[d.Name] = d
	}

	if len(descriptors) != len(spec.Operations) {
		t.Fatalf("live ToolDescriptors count = %d, operations.spec.json count = %d", len(descriptors), len(spec.Operations))
	}

	for _, op := range spec.Operations {
		desc, ok := byName[op.MCP.Name]
		if !ok {
			t.Errorf("operations.spec.json tool %q missing from live ToolDescriptors", op.MCP.Name)
			continue
		}
		wantInput := canonicalJSON(t, op.InputSchema)
		gotInput := canonicalJSON(t, desc.InputSchema)
		if gotInput != wantInput {
			t.Errorf("tool %q input schema mismatch:\ngot:  %s\nwant: %s", op.MCP.Name, gotInput, wantInput)
		}
		if len(desc.OutputSchema) > 0 {
			wantOutput := canonicalJSON(t, op.OutputSchema)
			gotOutput := canonicalJSON(t, desc.OutputSchema)
			if gotOutput != wantOutput {
				t.Errorf("tool %q output schema mismatch:\ngot:  %s\nwant: %s", op.MCP.Name, gotOutput, wantOutput)
			}
		}
	}
}

// Layer 5: Real mcpbridge IOTransport handshake + tool call + clean shutdown smoke test.
func TestConformanceLayer5RealTransportHandshakeAndShutdown(t *testing.T) {
	apiClient := startMockLocalAPI(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"run":{"id":"run-1","status":"running"},"workers":[]}`))
	})

	auditor := audit.NewMemoryWriter()
	srv, err := buildServerWithConfig(t.Context(), apiClient, baseTestEnv("worker"), nil, ServerConfig{
		AuditWriter: auditor,
	})
	if err != nil {
		t.Fatalf("buildServerWithConfig: %v", err)
	}

	// Wire real bidirectional pipes framed by mcp.IOTransport (same JSON-RPC framing as StdioTransport).
	clientToServerR, clientToServerW := io.Pipe()
	serverToClientR, serverToClientW := io.Pipe()

	serverTransport := &mcp.IOTransport{
		Reader: clientToServerR,
		Writer: serverToClientW,
	}
	clientTransport := &mcp.IOTransport{
		Reader: serverToClientR,
		Writer: clientToServerW,
	}

	serverCtx, cancelServer := context.WithCancel(t.Context())
	defer cancelServer()

	serverDone := make(chan error, 1)
	go func() {
		serverDone <- srv.Run(serverCtx, serverTransport)
	}()

	client := mcp.NewClient(&mcp.Implementation{Name: "smoke-client", Version: "1.0.0"}, nil)
	cs, err := client.Connect(t.Context(), clientTransport, nil)
	if err != nil {
		t.Fatalf("real IOTransport initialize handshake failed: %v", err)
	}

	if initRes := cs.InitializeResult(); initRes == nil || initRes.ServerInfo.Name != "agent-commander" {
		t.Fatalf("unexpected handshake server info: %+v", initRes)
	}

	toolsRes, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatalf("ListTools over IOTransport failed: %v", err)
	}
	if len(toolsRes.Tools) == 0 {
		t.Fatal("expected worker tools over IOTransport")
	}

	callRes, err := cs.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "commander_status",
		Arguments: map[string]any{},
	})
	if err != nil || callRes.IsError {
		t.Fatalf("commander_status over IOTransport failed: res=%+v err=%v", callRes, err)
	}

	// Clean shutdown: close client session and pipes, cancel server context, wait for clean exit.
	if err := cs.Close(); err != nil {
		t.Fatalf("client close: %v", err)
	}
	_ = clientToServerW.Close()
	_ = serverToClientR.Close()
	cancelServer()

	select {
	case runErr := <-serverDone:
		if runErr != nil && !errors.Is(runErr, context.Canceled) && !errors.Is(runErr, io.EOF) {
			t.Fatalf("server.Run exited with unexpected error: %v", runErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for mcpbridge server clean shutdown")
	}

	entries := auditor.Entries()
	if len(entries) != 1 || entries[0].Status != audit.StatusOK {
		t.Fatalf("expected 1 OK audit entry from smoke test, got %+v", entries)
	}
}
