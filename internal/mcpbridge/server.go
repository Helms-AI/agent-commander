// Package mcpbridge exposes actor-scoped service operations as MCP tools.
package mcpbridge

import (
	"context"
	"encoding/json"
	"errors"
	"os"

	"agentcommander/internal/agents"
	"agentcommander/internal/agentsoperations"
	"agentcommander/internal/localapi"
	"agentcommander/internal/needsyou"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type delegate = agentsoperations.DelegateInput
type ask struct {
	Question string `json:"question"`
	Key      string `json:"idempotency_key,omitempty" jsonschema:"reuse this key when retrying the same question"`
}
type waitInput struct {
	Request string `json:"request_id"`
	Seconds int    `json:"timeout_seconds,omitempty" jsonschema:"maximum wait up to 45 seconds"`
}
type withdrawInput struct {
	Request string `json:"request_id"`
}
type reply struct {
	Request string `json:"request_id"`
	Answer  string `json:"answer"`
}
type reconcile struct {
	Request string `json:"request_id"`
}
type finding struct {
	Result   string `json:"result"`
	Revision string `json:"revision,omitempty" jsonschema:"committed revision from the assigned coding worktree"`
	Tests    []struct {
		Command string `json:"command"`
		Outcome string `json:"outcome"`
	} `json:"tests,omitempty"`
}

type codingCommit struct {
	Files   []string `json:"files"`
	Message string   `json:"message"`
}

type integrate struct {
	Workers []string `json:"worker_ids"`
	Key     string   `json:"idempotency_key"`
}

type workerTarget struct {
	Worker string `json:"worker_id"`
}

type followUp struct {
	Worker string `json:"worker_id"`
	Text   string `json:"text"`
	Key    string `json:"idempotency_key,omitempty" jsonschema:"reuse this key when retrying the same follow-up"`
}

func register[T any](s *mcp.Server, name, desc string, handle func(context.Context, T) (json.RawMessage, error)) {
	mcp.AddTool(s, &mcp.Tool{Name: name, Description: desc}, func(ctx context.Context, _ *mcp.CallToolRequest, in T) (*mcp.CallToolResult, any, error) {
		return textResult(handle(ctx, in))
	})
}

func textResult(data json.RawMessage, err error) (*mcp.CallToolResult, any, error) {
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(data)}}}, nil, nil
}

func Run(ctx context.Context, c *localapi.Client) error {
	env := make(map[string]string)
	for _, key := range []string{"AGENT_COMMANDER_WORKER_ID", "AGENT_COMMANDER_RUN_ID", "AGENT_COMMANDER_TOKEN",
		"AGENT_COMMANDER_ROLE", "AGENT_COMMANDER_PERSISTENT_SSH_WAIT", "COMMANDER_NETWORK_SOCKET",
		ReadOnlyEnvVar} {
		env[key] = os.Getenv(key)
	}
	server, err := buildServer(ctx, c, env, nil)
	if err != nil {
		return err
	}
	return server.Run(ctx, &mcp.StdioTransport{})
}

func buildServer(ctx context.Context, c *localapi.Client, env map[string]string, options *mcp.ServerOptions) (*mcp.Server, error) {
	return buildServerWithConfig(ctx, c, env, options, ServerConfig{
		ReadOnly: isReadOnlyEnv(env[ReadOnlyEnvVar]),
	})
}

func buildServerWithConfig(ctx context.Context, c *localapi.Client, env map[string]string, options *mcp.ServerOptions, cfg ServerConfig) (*mcp.Server, error) {
	actor, err := localapi.Segment(env["AGENT_COMMANDER_WORKER_ID"])
	if err != nil {
		return nil, errors.New("start MCP from a Commander-managed session with a worker identity")
	}
	run, err := localapi.Segment(env["AGENT_COMMANDER_RUN_ID"])
	if err != nil || env["AGENT_COMMANDER_TOKEN"] == "" {
		return nil, errors.New("missing Commander run identity or scoped credential")
	}
	runPath := "/v1/runs/" + run
	workerPath := "/v1/workers/" + actor
	s := mcp.NewServer(&mcp.Implementation{Name: "agent-commander", Version: "0.1.0"}, options)
	s.AddReceivingMiddleware(newGovernanceMiddleware(actor, env["AGENT_COMMANDER_ROLE"], cfg))
	registerCoreTools(s, c, runPath, workerPath, actor, env["AGENT_COMMANDER_PERSISTENT_SSH_WAIT"] == "1")
	if env["AGENT_COMMANDER_ROLE"] == "coordinator" {
		registerScopedTools(s, c, runPath+"/workers/"+actor+"/tools")
		if err := registerNetworkTools(s, run, actor, env["AGENT_COMMANDER_TOKEN"], env["COMMANDER_NETWORK_SOCKET"]); err != nil {
			return nil, err
		}
	}
	registerFrontendTools(ctx, s, c, workerPath)
	if cfg.ReadOnly {
		s.RemoveTools(mutatingToolNames()...)
	}
	return s, nil
}

// registerCoreTools contributes the operations shared by all managed roles.
func registerCoreTools(s *mcp.Server, c *localapi.Client, runPath, workerPath, actor string, persistentWait bool) {
	register(s, agentsoperations.DelegateMCPName, agentsoperations.DelegateMCPDescription, func(ctx context.Context, in delegate) (json.RawMessage, error) {
		return agentsoperations.Delegate(ctx, c, runPath, actor, in)
	})
	register(s, "commander_ask", "Ask for a developer decision or action you need. Do not use this for progress updates or to wait for a peer. Use commander_wait for the answer.", func(ctx context.Context, in ask) (json.RawMessage, error) {
		return c.Do(ctx, "POST", workerPath+"/questions", in)
	})
	register(s, "commander_wait", "Wait for your question to be answered or cancelled. A pending result means it is still open.", func(ctx context.Context, in waitInput) (json.RawMessage, error) {
		return needsyou.WaitQuestion(ctx, c, workerPath, in.Request, in.Seconds, persistentWait)
	})
	register(s, "commander_withdraw_question", "Withdraw your own pending ordinary question when developer input is no longer needed. Keeps the original question in history.", func(ctx context.Context, in withdrawInput) (json.RawMessage, error) {
		id, err := localapi.Segment(in.Request)
		if err != nil {
			return nil, err
		}
		return c.Do(ctx, "POST", workerPath+"/questions/"+id+"/withdraw", nil)
	})
	register(s, "commander_reply", "Answer a specific question from a worker you control.", func(ctx context.Context, in reply) (json.RawMessage, error) {
		id, err := localapi.Segment(in.Request)
		if err != nil {
			return nil, err
		}
		return c.Do(ctx, "POST", "/v1/requests/"+id+"/reply", map[string]string{"answer": in.Answer})
	})
	register(s, "commander_reconcile_reply", "Check the original native history for an ambiguous SSH reply. Does not resend the answer.", func(ctx context.Context, in reconcile) (json.RawMessage, error) {
		id, err := localapi.Segment(in.Request)
		if err != nil {
			return nil, err
		}
		return c.Do(ctx, "POST", "/v1/requests/"+id+"/reconcile", struct{}{})
	})
	register(s, "commander_result", "Report findings and test results to your coordinator.", func(ctx context.Context, in finding) (json.RawMessage, error) {
		return c.Do(ctx, "POST", workerPath+"/result", in)
	})
	register(s, "commander_commit", "Commit selected changed files in your assigned coding worktree.", func(ctx context.Context, in codingCommit) (json.RawMessage, error) {
		return c.Do(ctx, "POST", workerPath+"/coding/commit", in)
	})
	register(s, "commander_integrate", "Prepare selected coding handoffs, run the configured combined tests, and advance the coordinator branch when safe.", func(ctx context.Context, in integrate) (json.RawMessage, error) {
		return c.Do(ctx, "POST", runPath+"/integrations", in)
	})
	register(s, "commander_send", "Queue a follow-up for a managed worker you control. It runs when the worker is ready for a new turn.", func(ctx context.Context, in followUp) (json.RawMessage, error) {
		id, err := localapi.Segment(in.Worker)
		if err != nil {
			return nil, err
		}
		return c.Do(ctx, "POST", "/v1/workers/"+id+"/messages", map[string]string{"text": in.Text, "idempotency_key": in.Key})
	})
	register(s, "commander_interrupt", "Interrupt a worker's current turn and keep its conversation available for follow-up.", workerCommand(c, "interrupt"))
	register(s, "commander_stop_worker", "Stop one managed worker you control without stopping the run.", workerCommand(c, "stop"))
	register(s, "commander_status", "Read worker assignments, findings and questions. Set wait_seconds to wait for a change. When waiting for your delegated workers, also set wait_for_workers to skip the wait if their current turns have already ended.", func(ctx context.Context, in agents.StatusInput) (json.RawMessage, error) {
		return agents.RunStatus(ctx, c, runPath, actor, in)
	})
}

func workerCommand(c *localapi.Client, action string) func(context.Context, workerTarget) (json.RawMessage, error) {
	return func(ctx context.Context, in workerTarget) (json.RawMessage, error) {
		id, err := localapi.Segment(in.Worker)
		if err != nil {
			return nil, err
		}
		return c.Do(ctx, "POST", "/v1/workers/"+id+"/"+action, struct{}{})
	}
}
