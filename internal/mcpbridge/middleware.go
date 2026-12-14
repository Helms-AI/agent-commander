package mcpbridge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Helms-AI/mcp-kit-go/audit"
	"github.com/Helms-AI/mcp-kit-go/guards"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ReadOnlyEnvVar enables read-only mode on the Commander MCP server when set
// to a truthy value ("1", "true", or "yes", case-insensitive).
const ReadOnlyEnvVar = "AGENT_COMMANDER_READ_ONLY"

// ErrReadOnlyMode is returned when a mutating MCP tool is invoked while
// read-only mode is active via ReadOnlyEnvVar or guards.ReadOnlyHeader.
var ErrReadOnlyMode = errors.New("tool call blocked: agent-commander MCP server is in read-only mode")

// ToolAccess classifies the mutation level of a Commander MCP tool.
type ToolAccess string

const (
	AccessRead        ToolAccess = "read"
	AccessWrite       ToolAccess = "write"
	AccessDestructive ToolAccess = "destructive"
)

// ServerConfig configures mcp-kit-go runtime guards and audit hooks for an
// agent-commander MCP server instance.
type ServerConfig struct {
	// ReadOnly strips mutating tools from registration and rejects any
	// mutating tools/call invocation.
	ReadOnly bool
	// AuditWriter receives one structured audit.Entry per tools/call
	// invocation. Defaults to audit.NopWriter{} when nil.
	AuditWriter audit.Writer
}

type requestContextKey int

const (
	requestHeadersKey requestContextKey = iota
	requestIDKey
)

// WithRequestHeaders attaches transport HTTP headers (such as
// guards.ReadOnlyHeader and guards.RequestIDHeader) to ctx for governance
// middleware inspection when a transport does not populate RequestExtra.Header.
func WithRequestHeaders(ctx context.Context, h http.Header) context.Context {
	if h == nil {
		return ctx
	}
	return context.WithValue(ctx, requestHeadersKey, h.Clone())
}

// RequestIDFromContext returns the correlation request ID bound to ctx by the
// governance middleware, or "" if none is present.
func RequestIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

var toolAccessPolicy = map[string]ToolAccess{
	"commander_delegate":          AccessWrite,
	"commander_ask":               AccessWrite,
	"commander_wait":              AccessRead,
	"commander_withdraw_question": AccessWrite,
	"commander_reply":             AccessWrite,
	"commander_reconcile_reply":   AccessRead,
	"commander_result":            AccessWrite,
	"commander_commit":            AccessWrite,
	"commander_integrate":         AccessWrite,
	"commander_send":              AccessWrite,
	"commander_interrupt":         AccessWrite,
	"commander_stop_worker":       AccessDestructive,
	"commander_status":            AccessRead,
	"commander_list_tools":        AccessRead,
	"commander_call_tool":         AccessWrite,
	"commander_network_inbox":     AccessRead,
	"commander_network_discover":  AccessRead,
	"commander_network_submit":    AccessWrite,
	"commander_network_receipt":   AccessRead,
	"commander_network_online":    AccessRead,
	"commander_network_thread":    AccessWrite,
	"commander_network_board":     AccessWrite,
	"commander_frontend_tools":    AccessRead,
	"commander_call_frontend":     AccessWrite,
}

// ToolAccessFor returns the configured access level for name. Unknown tools
// default to AccessWrite (fail-closed for read-only enforcement).
func ToolAccessFor(name string) ToolAccess {
	if access, ok := toolAccessPolicy[name]; ok {
		return access
	}
	return AccessWrite
}

func isReadOnlyEnv(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	h := make(http.Header, 1)
	h.Set(guards.ReadOnlyHeader, trimmed)
	return guards.IsReadOnlyRequest(h)
}

func mutatingToolNames() []string {
	names := make([]string, 0, len(toolAccessPolicy))
	for name, access := range toolAccessPolicy {
		if access != AccessRead {
			names = append(names, name)
		}
	}
	return names
}

func mergedRequestHeaders(ctx context.Context, req mcp.Request) http.Header {
	var out http.Header
	if ctxHeaders, ok := ctx.Value(requestHeadersKey).(http.Header); ok && len(ctxHeaders) > 0 {
		out = ctxHeaders.Clone()
	}
	if req != nil {
		if extra := req.GetExtra(); extra != nil && len(extra.Header) > 0 {
			if out == nil {
				out = make(http.Header, len(extra.Header))
			}
			for k, vals := range extra.Header {
				out[k] = append([]string(nil), vals...)
			}
		}
	}
	return out
}

func newGovernanceMiddleware(actor, role string, cfg ServerConfig) mcp.Middleware {
	writer := cfg.AuditWriter
	if writer == nil {
		writer = audit.NopWriter{}
	}
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			if method != "tools/call" {
				return next(ctx, method, req)
			}

			toolName := ""
			if params, ok := req.GetParams().(*mcp.CallToolParamsRaw); ok && params != nil {
				toolName = params.Name
			}

			headers := mergedRequestHeaders(ctx, req)
			requestID := guards.RequestIDFromHeader(headers)
			if requestID == "" {
				requestID = guards.NewRequestID()
			}
			ctx = context.WithValue(ctx, requestIDKey, requestID)

			readOnly := cfg.ReadOnly || guards.IsReadOnlyRequest(headers)
			access := ToolAccessFor(toolName)
			isWrite := access != AccessRead

			meta := map[string]string{
				"access": string(access),
			}
			if role != "" {
				meta["role"] = role
			}

			start := time.Now()
			if readOnly && isWrite {
				blockMsg := fmt.Sprintf("%s: %s", ErrReadOnlyMode.Error(), toolName)
				_ = writer.Write(ctx, audit.Entry{
					Timestamp:  time.Now().UTC(),
					RequestID:  requestID,
					Tool:       toolName,
					Operation:  toolName,
					Caller:     actor,
					ReadOnly:   true,
					Write:      true,
					Status:     audit.StatusBlocked,
					DurationMS: time.Since(start).Milliseconds(),
					Error:      blockMsg,
					Metadata:   meta,
				})
				return &mcp.CallToolResult{
					Content: []mcp.Content{&mcp.TextContent{Text: blockMsg}},
					IsError: true,
				}, nil
			}

			res, err := next(ctx, method, req)
			entry := audit.Entry{
				Timestamp:  time.Now().UTC(),
				RequestID:  requestID,
				Tool:       toolName,
				Operation:  toolName,
				Caller:     actor,
				ReadOnly:   readOnly,
				Write:      isWrite,
				Status:     audit.StatusOK,
				DurationMS: time.Since(start).Milliseconds(),
				Metadata:   meta,
			}
			if err != nil {
				entry.Status = audit.StatusError
				entry.Error = err.Error()
			} else if callRes, ok := res.(*mcp.CallToolResult); ok && callRes != nil && callRes.IsError {
				entry.Status = audit.StatusError
				entry.Error = firstTextContent(callRes.Content)
			}
			_ = writer.Write(ctx, entry)
			return res, err
		}
	}
}

func firstTextContent(content []mcp.Content) string {
	for _, item := range content {
		if text, ok := item.(*mcp.TextContent); ok && text != nil && text.Text != "" {
			return text.Text
		}
	}
	return "tool call returned error"
}
