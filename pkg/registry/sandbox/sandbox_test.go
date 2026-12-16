package sandbox

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/digitalocean/godo"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/require"
)

// newTestTool points the tools at an httptest server running handler.
func newTestTool(t *testing.T, handler http.HandlerFunc) *Tool {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	base, err := url.Parse(srv.URL)
	require.NoError(t, err)
	return NewTool(func(context.Context) (*godo.Client, error) {
		c := godo.NewFromToken("test")
		c.BaseURL = base
		return c, nil
	})
}

// findTool returns the registered tool with the given name.
func findTool(t *testing.T, tool *Tool, name string) server.ServerTool {
	t.Helper()
	for _, st := range tool.Tools() {
		if st.Tool.Name == name {
			return st
		}
	}
	t.Fatalf("tool %q not registered", name)
	return server.ServerTool{}
}

func call(t *testing.T, tool *Tool, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	res, err := findTool(t, tool, name).Handler(context.Background(), request(args))
	require.NoError(t, err)
	return res
}

func callText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	require.NotEmpty(t, res.Content)
	text, ok := res.Content[0].(mcp.TextContent)
	require.True(t, ok)
	return text.Text
}

func request(args map[string]any) mcp.CallToolRequest {
	return mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: args}}
}

// okJSON answers every request with an empty JSON object.
func okJSON(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{}`))
}

func TestToolsRegistered(t *testing.T) {
	tool := NewTool(nil)
	seen := map[string]bool{}
	for _, st := range tool.Tools() {
		name := st.Tool.Name
		require.True(t, strings.HasPrefix(name, "sandbox-"), "tool %q must use the sandbox- prefix", name)
		require.False(t, seen[name], "duplicate tool %q", name)
		seen[name] = true
	}
	// Exec resize and stdin are left out: they need a long-lived interactive
	// exec session. The agent event stream backs sandbox-agent-wait and
	// sandbox-agent-history, and the staged-transfer operations back the
	// download and upload tools.
	require.Len(t, seen, 43)
}

// routeCase drives one tool and checks the HTTP request it produces.
type routeCase struct {
	tool     string
	args     map[string]any
	method   string
	uri      string // path plus query
	bodyPart string // substring the JSON body must contain, if non-empty
}

func TestToolRouting(t *testing.T) {
	cases := []routeCase{
		{tool: "sandbox-list", args: map[string]any{"PageSize": float64(10), "State": "SANDBOX_STATE_RUNNING"},
			method: http.MethodGet, uri: "/v2/sandboxes?page_size=10&state=SANDBOX_STATE_RUNNING"},
		{tool: "sandbox-create", args: map[string]any{"Template": "codex-base", "SizeSlug": "s-1vcpu", "AllowInternetAccess": false},
			method: http.MethodPost, uri: "/v2/sandboxes", bodyPart: `"allow_internet_access":false`},
		{tool: "sandbox-get", args: map[string]any{"SandboxID": "sb1"},
			method: http.MethodGet, uri: "/v2/sandboxes/sb1"},
		{tool: "sandbox-delete", args: map[string]any{"SandboxID": "sb1"},
			method: http.MethodDelete, uri: "/v2/sandboxes/sb1"},
		{tool: "sandbox-pause", args: map[string]any{"SandboxID": "sb1"},
			method: http.MethodPost, uri: "/v2/sandboxes/sb1/pause"},
		{tool: "sandbox-resume", args: map[string]any{"SandboxID": "sb1"},
			method: http.MethodPost, uri: "/v2/sandboxes/sb1/resume"},
		{tool: "sandbox-update", args: map[string]any{"SandboxID": "sb1", "MaxTimeoutSeconds": float64(3600)},
			method: http.MethodPatch, uri: "/v2/sandboxes/sb1", bodyPart: `"max_timeout_seconds":3600`},
		{tool: "sandbox-fork", args: map[string]any{"SandboxID": "sb1", "Count": float64(2)},
			method: http.MethodPost, uri: "/v2/sandboxes/sb1/fork", bodyPart: `"count":2`},
		{tool: "sandbox-rollback", args: map[string]any{"SandboxID": "sb1", "SnapshotID": "snap1"},
			method: http.MethodPost, uri: "/v2/sandboxes/sb1/rollback", bodyPart: `"snapshot_id":"snap1"`},
		{tool: "sandbox-ingress-get", args: map[string]any{"SandboxID": "sb1", "Port": float64(8080)},
			method: http.MethodGet, uri: "/v2/sandboxes/sb1/ingress?port=8080"},

		{tool: "sandbox-workspace-create", args: map[string]any{"Name": "data", "SizeLimitGiB": float64(10)},
			method: http.MethodPost, uri: "/v2/sandboxes/workspaces", bodyPart: `"size_limit_gib":10`},
		{tool: "sandbox-workspace-list", args: map[string]any{"PageSize": float64(5), "State": "WORKSPACE_STATE_AVAILABLE"},
			method: http.MethodGet, uri: "/v2/sandboxes/workspaces?page_size=5&state=WORKSPACE_STATE_AVAILABLE"},
		{tool: "sandbox-workspace-get", args: map[string]any{"WorkspaceID": "ws1"},
			method: http.MethodGet, uri: "/v2/sandboxes/workspaces/ws1"},
		{tool: "sandbox-workspace-delete", args: map[string]any{"WorkspaceID": "ws1"},
			method: http.MethodDelete, uri: "/v2/sandboxes/workspaces/ws1"},

		{tool: "sandbox-agent-approve", args: map[string]any{"SandboxID": "sb1", "RequestID": "h1", "Decision": "reject", "Reason": "no"},
			method: http.MethodPost, uri: "/v2/sandboxes/sb1/agent/approvals/h1", bodyPart: `"outcome":"HITL_OUTCOME_REJECT"`},
		{tool: "sandbox-agent-cancel", args: map[string]any{"SandboxID": "sb1", "RunID": "r1"},
			method: http.MethodPost, uri: "/v2/sandboxes/sb1/agent/cancel", bodyPart: `"run_id":"r1"`},

		{tool: "sandbox-snapshot-create", args: map[string]any{"SandboxID": "sb1", "Name": "before"},
			method: http.MethodPost, uri: "/v2/sandboxes/sb1/snapshots", bodyPart: `"name":"before"`},
		{tool: "sandbox-snapshot-list", args: map[string]any{"SandboxID": "sb1"},
			method: http.MethodGet, uri: "/v2/sandboxes/snapshots?sandbox_id=sb1"},
		{tool: "sandbox-snapshot-get", args: map[string]any{"SnapshotID": "snap1"},
			method: http.MethodGet, uri: "/v2/sandboxes/snapshots/snap1"},
		{tool: "sandbox-snapshot-delete", args: map[string]any{"SnapshotID": "snap1"},
			method: http.MethodDelete, uri: "/v2/sandboxes/snapshots/snap1"},

		{tool: "sandbox-template-list", args: map[string]any{},
			method: http.MethodGet, uri: "/v2/sandboxes/templates"},
		{tool: "sandbox-template-get", args: map[string]any{"TemplateID": "t1"},
			method: http.MethodGet, uri: "/v2/sandboxes/templates/t1"},
		{tool: "sandbox-template-create", args: map[string]any{"Name": "py", "BaseTemplate": "codex-base", "SourceOCIRef": "reg/img:1"},
			method: http.MethodPost, uri: "/v2/sandboxes/templates", bodyPart: `"source_oci_ref":"reg/img:1"`},
		{tool: "sandbox-template-update", args: map[string]any{"TemplateID": "t1", "SourceOCIRef": "reg/img:2"},
			method: http.MethodPut, uri: "/v2/sandboxes/templates/t1", bodyPart: `"source_oci_ref":"reg/img:2"`},
		{tool: "sandbox-template-delete", args: map[string]any{"TemplateID": "t1"},
			method: http.MethodDelete, uri: "/v2/sandboxes/templates/t1"},
		{tool: "sandbox-template-build-list", args: map[string]any{"TemplateID": "t1"},
			method: http.MethodGet, uri: "/v2/sandboxes/templates/t1/builds"},
		{tool: "sandbox-template-build-get", args: map[string]any{"TemplateID": "t1", "BuildID": "b1"},
			method: http.MethodGet, uri: "/v2/sandboxes/templates/t1/builds/b1"},

		{tool: "sandbox-command-list", args: map[string]any{"SandboxID": "sb1"},
			method: http.MethodGet, uri: "/v2/sandboxes/sb1/commands"},
		{tool: "sandbox-command-start", args: map[string]any{"SandboxID": "sb1", "Cmd": "sleep", "Args": []any{"100"}, "Stdin": true},
			method: http.MethodPost, uri: "/v2/sandboxes/sb1/commands", bodyPart: `"stdin":true`},
		{tool: "sandbox-command-signal", args: map[string]any{"SandboxID": "sb1", "PID": float64(42), "Signal": "SIGTERM"},
			method: http.MethodPost, uri: "/v2/sandboxes/sb1/commands/42/signal", bodyPart: "SANDBOX_COMMAND_SIGNAL_SIGTERM"},
		{tool: "sandbox-command-stdin", args: map[string]any{"SandboxID": "sb1", "PID": float64(42), "Data": "aGkK", "EOF": true},
			method: http.MethodPost, uri: "/v2/sandboxes/sb1/commands/42/stdin", bodyPart: `"eof":true`},

		{tool: "sandbox-file-list", args: map[string]any{"SandboxID": "sb1", "Path": "/workspace", "Depth": float64(2)},
			method: http.MethodGet, uri: "/v2/sandboxes/sb1/files/list?depth=2&path=%2Fworkspace"},
		{tool: "sandbox-file-info", args: map[string]any{"SandboxID": "sb1", "Path": "/workspace/a.txt"},
			method: http.MethodGet, uri: "/v2/sandboxes/sb1/files/info?path=%2Fworkspace%2Fa.txt"},
		{tool: "sandbox-file-exists", args: map[string]any{"SandboxID": "sb1", "Path": "/workspace/a.txt"},
			method: http.MethodGet, uri: "/v2/sandboxes/sb1/files/exists?path=%2Fworkspace%2Fa.txt"},
		{tool: "sandbox-file-make-directory", args: map[string]any{"SandboxID": "sb1", "Path": "/workspace/d"},
			method: http.MethodPost, uri: "/v2/sandboxes/sb1/files/make-directory", bodyPart: `"path":"/workspace/d"`},
		{tool: "sandbox-file-move", args: map[string]any{"SandboxID": "sb1", "Source": "/a", "Destination": "/b"},
			method: http.MethodPost, uri: "/v2/sandboxes/sb1/files/move", bodyPart: `"destination":"/b"`},
		{tool: "sandbox-file-remove", args: map[string]any{"SandboxID": "sb1", "Path": "/workspace/a.txt"},
			method: http.MethodPost, uri: "/v2/sandboxes/sb1/files/remove", bodyPart: `"path":"/workspace/a.txt"`},
	}

	for _, c := range cases {
		t.Run(c.tool, func(t *testing.T) {
			var gotMethod, gotURI, gotBody string
			tool := newTestTool(t, func(w http.ResponseWriter, r *http.Request) {
				gotMethod = r.Method
				gotURI = r.URL.RequestURI()
				b, _ := io.ReadAll(r.Body)
				gotBody = string(b)
				okJSON(w, r)
			})

			res := call(t, tool, c.tool, c.args)
			require.False(t, res.IsError, callText(t, res))
			require.Equal(t, c.method, gotMethod)
			require.Equal(t, c.uri, gotURI)
			if c.bodyPart != "" {
				require.Contains(t, gotBody, c.bodyPart)
			}
		})
	}
}

func TestMissingRequiredArgumentsAreToolErrors(t *testing.T) {
	tool := newTestTool(t, okJSON)
	cases := map[string]map[string]any{
		"sandbox-get":              {},
		"sandbox-create":           {"SizeSlug": "s"},
		"sandbox-command-signal":   {"SandboxID": "sb1", "PID": float64(1), "Signal": "SIGHUP"},
		"sandbox-command-stdin":    {"SandboxID": "sb1", "PID": float64(0)},
		"sandbox-template-update":  {"TemplateID": "t1"},
		"sandbox-file-move":        {"SandboxID": "sb1", "Source": "/a"},
		"sandbox-update":           {"SandboxID": "sb1"},
		"sandbox-rollback":         {"SandboxID": "sb1"},
		"sandbox-ingress-get":      {"SandboxID": "sb1"},
		"sandbox-workspace-create": {"Name": "x"},
		"sandbox-workspace-get":    {},
		"sandbox-agent-run":        {"SandboxID": "sb1"},
		"sandbox-agent-wait":       {"SandboxID": "sb1"},
		"sandbox-agent-approve":    {"SandboxID": "sb1", "RequestID": "h1"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			res := call(t, tool, name, args)
			require.True(t, res.IsError)
		})
	}
}

func TestCreateSandboxSendsRestoreAndNetwork(t *testing.T) {
	var got map[string]any
	tool := newTestTool(t, func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		okJSON(w, r)
	})

	res := call(t, tool, "sandbox-create", map[string]any{
		"Template":              "coding-base",
		"SizeSlug":              "s-1vcpu",
		"RestoreFromSnapshotID": "snap1",
		"AllowHosts":            []any{"api.github.com", "*.example.com"},
		"AllowIPs":              []any{"203.0.113.10"},
		"VPCUUID":               "vpc1",
		"SubnetUUID":            "sub1",
	})
	require.False(t, res.IsError, callText(t, res))
	require.Equal(t, map[string]any{
		"template":                 "coding-base",
		"size_slug":                "s-1vcpu",
		"restore_from_snapshot_id": "snap1",
		"network": map[string]any{
			"allow_hosts": []any{"api.github.com", "*.example.com"},
			"allow_ips":   []any{"203.0.113.10"},
			"vpc_uuid":    "vpc1",
			"subnet_uuid": "sub1",
		},
	}, got)
}

func TestCreateSandboxOmitsNetworkWhenUnset(t *testing.T) {
	var got map[string]any
	tool := newTestTool(t, func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		okJSON(w, r)
	})

	res := call(t, tool, "sandbox-create", map[string]any{"Template": "coding-base", "SizeSlug": "s-1vcpu", "AllowInternetAccess": false})
	require.False(t, res.IsError, callText(t, res))
	require.NotContains(t, got, "network")
	require.NotContains(t, got, "restore_from_snapshot_id")
	require.Equal(t, false, got["allow_internet_access"])
}

func TestCreateSandboxRejectsInvalidCombinations(t *testing.T) {
	cases := map[string]map[string]any{
		"env vars with restore":  {"RestoreFromSnapshotID": "snap1", "EnvVars": map[string]any{"K": "v"}},
		"subnet without vpc":     {"SubnetUUID": "sub1"},
		"no internet with hosts": {"AllowInternetAccess": false, "AllowHosts": []any{"api.github.com"}},
		"no internet with ips":   {"AllowInternetAccess": false, "AllowIPs": []any{"203.0.113.10"}},
		"no internet with vpc":   {"AllowInternetAccess": false, "VPCUUID": "vpc1"},
		"restore with agent":     {"RestoreFromSnapshotID": "snap1", "Agent": map[string]any{"harness": "opencode"}},
		"restore with workspace": {"RestoreFromSnapshotID": "snap1", "WorkspaceID": "ws1"},
		"restore with mounts":    {"RestoreFromSnapshotID": "snap1", "Mounts": []any{map[string]any{"path": "/workspace/m"}}},
		"agent with mounts":      {"Agent": map[string]any{"harness": "opencode"}, "Mounts": []any{map[string]any{"path": "/workspace/m"}}},
		"agent with ports":       {"Agent": map[string]any{"harness": "opencode"}, "IngressPorts": []any{float64(8080)}},
		"agent with timeout":     {"Agent": map[string]any{"harness": "opencode"}, "MaxTimeoutSeconds": float64(600)},
		"agent without harness":  {"Agent": map[string]any{"model": "m"}},
		"timeout too short":      {"MaxTimeoutSeconds": float64(59)},
		"timeout too long":       {"MaxTimeoutSeconds": float64(86401)},
		"too many ports":         {"IngressPorts": []any{float64(2000), float64(2001), float64(2002), float64(2003), float64(2004), float64(2005)}},
		"privileged port":        {"IngressPorts": []any{float64(80)}},
	}
	for name, extra := range cases {
		t.Run(name, func(t *testing.T) {
			called := false
			tool := newTestTool(t, func(w http.ResponseWriter, r *http.Request) {
				called = true
				okJSON(w, r)
			})
			args := map[string]any{"Template": "coding-base", "SizeSlug": "s-1vcpu"}
			for k, v := range extra {
				args[k] = v
			}
			res := call(t, tool, "sandbox-create", args)
			require.True(t, res.IsError)
			require.False(t, called, "an invalid combination must not reach the API")
		})
	}
}

func TestCreateSandboxSendsAgentWorkspacePortsMountsAndTimeout(t *testing.T) {
	var got map[string]any
	tool := newTestTool(t, func(w http.ResponseWriter, r *http.Request) {
		got = nil
		require.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		okJSON(w, r)
	})

	agent := map[string]any{
		"harness":     "opencode",
		"model":       "openai-gpt-oss-120b",
		"permissions": map[string]any{"default": "ask"},
	}
	res := call(t, tool, "sandbox-create", map[string]any{
		"Template":    "coding-opencode",
		"SizeSlug":    "s-1vcpu",
		"Agent":       agent,
		"WorkspaceID": "ws1",
	})
	require.False(t, res.IsError, callText(t, res))
	require.Equal(t, agent, got["agent"])
	require.Equal(t, "ws1", got["workspace_id"])
	require.NotContains(t, got, "ingress_ports")
	require.NotContains(t, got, "mounts")
	require.NotContains(t, got, "max_timeout_seconds")

	mount := map[string]any{"path": "/workspace/data", "bucket": "b", "endpoint": "https://nyc3.digitaloceanspaces.com", "read_only": true}
	res = call(t, tool, "sandbox-create", map[string]any{
		"Template":          "coding-base",
		"SizeSlug":          "s-1vcpu",
		"Mounts":            []any{mount},
		"IngressPorts":      []any{float64(8080), float64(3000)},
		"MaxTimeoutSeconds": float64(600),
	})
	require.False(t, res.IsError, callText(t, res))
	require.Equal(t, []any{mount}, got["mounts"])
	require.Equal(t, []any{float64(8080), float64(3000)}, got["ingress_ports"])
	require.Equal(t, float64(600), got["max_timeout_seconds"])
	require.NotContains(t, got, "agent")
}

func TestLifecycleArgumentRanges(t *testing.T) {
	cases := map[string]map[string]any{
		"sandbox-update":           {"SandboxID": "sb1", "MaxTimeoutSeconds": float64(30)},
		"sandbox-fork":             {"SandboxID": "sb1", "Count": float64(5)},
		"sandbox-ingress-get":      {"SandboxID": "sb1", "Port": float64(443)},
		"sandbox-workspace-create": {"SizeLimitGiB": float64(101)},
		"sandbox-agent-approve":    {"SandboxID": "sb1", "RequestID": "h1", "Decision": "maybe"},
		"sandbox-agent-run":        {"SandboxID": "sb1", "Text": "hi", "TimeoutSeconds": float64(601)},
		"sandbox-agent-history":    {"SandboxID": "sb1", "Limit": float64(501)},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			called := false
			tool := newTestTool(t, func(w http.ResponseWriter, r *http.Request) {
				called = true
				okJSON(w, r)
			})
			res := call(t, tool, name, args)
			require.True(t, res.IsError)
			require.False(t, called, "an out-of-range argument must not reach the API")
		})
	}
}

func TestIdempotencyKeyHeader(t *testing.T) {
	cases := map[string]map[string]any{
		"sandbox-fork":             {"SandboxID": "sb1"},
		"sandbox-rollback":         {"SandboxID": "sb1", "SnapshotID": "snap1"},
		"sandbox-workspace-create": {"SizeLimitGiB": float64(1)},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			var got []string
			tool := newTestTool(t, func(w http.ResponseWriter, r *http.Request) {
				got = append(got, r.Header.Get("Idempotency-Key"))
				okJSON(w, r)
			})
			require.False(t, call(t, tool, name, args).IsError)
			args["IdempotencyKey"] = "key-1"
			require.False(t, call(t, tool, name, args).IsError)
			require.Equal(t, []string{"", "key-1"}, got)
		})
	}
}

func TestForkReturnsPerForkResults(t *testing.T) {
	tool := newTestTool(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusCreated, map[string]any{"forks": []any{
			map[string]any{"sandbox": map[string]any{"sandbox_id": "f1", "state": "SANDBOX_STATE_RUNNING", "snapshot_id": "snap9"}},
			map[string]any{"error": map[string]any{"id": "unprocessable_entity", "message": "no capacity"}},
		}})
	})

	res := call(t, tool, "sandbox-fork", map[string]any{"SandboxID": "sb1", "Count": float64(2)})
	require.False(t, res.IsError, callText(t, res))
	var got forkResponse
	decodeText(t, res, &got)
	require.Len(t, got.Forks, 2)
	require.Equal(t, "f1", got.Forks[0].Sandbox.SandboxID)
	require.Equal(t, "snap9", got.Forks[0].Sandbox.SnapshotID)
	require.Equal(t, "no capacity", got.Forks[1].Error.Message)
}

func TestAPIErrorsBecomeToolErrors(t *testing.T) {
	tool := newTestTool(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"id":"not_found","message":"sandbox not found"}`))
	})

	res := call(t, tool, "sandbox-get", map[string]any{"SandboxID": "missing"})
	require.True(t, res.IsError)
	require.Contains(t, callText(t, res), "Failed to get sandbox")
}

// decodeText unmarshals a tool's JSON text result into v.
func decodeText(t *testing.T, res *mcp.CallToolResult, v any) {
	t.Helper()
	require.NoError(t, json.Unmarshal([]byte(callText(t, res)), v))
}

func TestListSandboxesEmptyArrayNotNull(t *testing.T) {
	tool := newTestTool(t, okJSON)
	res := call(t, tool, "sandbox-list", map[string]any{})
	require.False(t, res.IsError)

	var got sandboxListResponse
	decodeText(t, res, &got)
	require.NotNil(t, got.Sandboxes, "empty list must serialize as [] rather than null")
}

// ---- Exec stream ----

const (
	b64Hello = "aGVsbG8K" // "hello\n"
	b64Err   = "ZXJy"     // "err"
)

func execStream() string {
	return `{"result":{"started":{"exec_id":"e1"}}}` + "\n" +
		`{"result":{"stdout":"` + b64Hello + `"}}` + "\n" +
		`{"result":{"stderr":"` + b64Err + `"}}` + "\n" +
		`{"result":{"exit":{"exit_code":3,"duration_ms":"120","status":"exited"}}}` + "\n"
}

func TestExecStartParsesStream(t *testing.T) {
	var gotPath, gotAccept string
	tool := newTestTool(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAccept = r.Header.Get("Accept")
		_, _ = w.Write([]byte(execStream()))
	})

	res := call(t, tool, "sandbox-exec-start", map[string]any{
		"SandboxID": "sb1",
		"Argv":      []any{"sh", "-c", "echo hello"},
	})
	require.False(t, res.IsError, callText(t, res))
	require.Equal(t, "/v2/sandboxes/sb1/exec", gotPath)
	require.Equal(t, "application/json", gotAccept, "text/event-stream makes the API send SSE frames instead of the envelope")

	var got ExecResult
	decodeText(t, res, &got)
	require.Equal(t, "e1", got.ExecID)
	require.Equal(t, int32(3), got.ExitCode)
	require.Equal(t, "hello\n", got.Stdout)
	require.Equal(t, "err", got.Stderr)
	require.Equal(t, int64(120), got.DurationMS)
	require.Equal(t, "exited", got.Status)
}

// The live API omits exit_code when it is 0, so the exit event can be
// {"exit":{"duration_ms":"2"}}. Captured from production on 2026-12-02.
func TestExecStartZeroExitCodeIsOmitted(t *testing.T) {
	tool := newTestTool(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"result":{"stdout":"aGVsbG8K"}}` + "\n" + `{"result":{"exit":{"duration_ms":"2"}}}` + "\n"))
	})

	res := call(t, tool, "sandbox-exec-start", map[string]any{"SandboxID": "sb1", "Argv": []any{"echo", "hello"}})
	require.False(t, res.IsError, callText(t, res))

	var got ExecResult
	decodeText(t, res, &got)
	require.Equal(t, int32(0), got.ExitCode)
	require.Equal(t, "hello\n", got.Stdout)
	require.Equal(t, int64(2), got.DurationMS)
}

func TestExecStreamWithoutExitIsAnError(t *testing.T) {
	tool := newTestTool(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"result":{"stdout":"` + b64Hello + `"}}` + "\n"))
	})

	res := call(t, tool, "sandbox-exec-start", map[string]any{"SandboxID": "sb1", "Argv": []any{"ls"}})
	require.True(t, res.IsError)
	require.Contains(t, callText(t, res), "ended before the process exited")
}

func TestExecStreamErrorEnvelopeIsAnError(t *testing.T) {
	tool := newTestTool(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"error":{"message":"guest unreachable"}}` + "\n"))
	})

	res := call(t, tool, "sandbox-exec-start", map[string]any{"SandboxID": "sb1", "Argv": []any{"ls"}})
	require.True(t, res.IsError)
	require.Contains(t, callText(t, res), "guest unreachable")
}

func TestExecRequiresArgv(t *testing.T) {
	tool := newTestTool(t, okJSON)
	res := call(t, tool, "sandbox-exec-start", map[string]any{"SandboxID": "sb1"})
	require.True(t, res.IsError)
	require.Contains(t, callText(t, res), "Argv is required")
}

func TestExecOutputIsCapped(t *testing.T) {
	var b outputBuffer
	chunk := make([]byte, 600*1024)
	b.write(chunk)
	b.write(chunk) // second write exceeds the 1 MiB cap
	require.True(t, b.truncated)
	require.Equal(t, maxExecOutputBytes, b.buf.Len())
}

// ---- File transfer ----

// fastTransfers makes the transfer poll loop quick for one test.
func fastTransfers(t *testing.T) {
	t.Helper()
	interval, timeout := transferPollInterval, transferTimeout
	transferPollInterval, transferTimeout = time.Millisecond, 5*time.Second
	t.Cleanup(func() { transferPollInterval, transferTimeout = interval, timeout })
}

func hexSHA(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// transferLog records what a fake staged-transfer server was sent.
type transferLog struct {
	startBody  map[string]any
	commitBody map[string]any
	polls      int
	stored     []byte // bytes PUT to the presigned URL
	storageReq bool   // the presigned URL was requested
	storageAut string // Authorization header seen by the presigned URL
	cancelled  bool
}

// downloadFake serves a staged download: one in_progress poll, then
// completed with size and sha, and payload behind the presigned URL.
// downloadURL overrides the presigned URL when non-empty.
func downloadFake(t *testing.T, payload []byte, size int, sha, downloadURL string) (*Tool, *transferLog) {
	t.Helper()
	fastTransfers(t)
	log := &transferLog{}
	tool := newTestTool(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v2/sandboxes/sb1/files/download":
			_ = json.NewDecoder(r.Body).Decode(&log.startBody)
			writeJSON(w, http.StatusAccepted, map[string]any{"transfer_id": "tr1", "status": "pending"})
		case r.Method == http.MethodGet && r.URL.Path == "/v2/sandboxes/sb1/files/download/tr1":
			log.polls++
			if log.polls == 1 {
				writeJSON(w, http.StatusOK, map[string]any{"transfer_id": "tr1", "status": "in_progress"})
				return
			}
			u := downloadURL
			if u == "" {
				u = "http://" + r.Host + "/storage/obj?X-Amz-Signature=sig"
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"transfer_id": "tr1", "status": "completed", "bytes_written": strconv.Itoa(size),
				"sha256": sha, "download_url": u, "expires_at": "2026-12-16T12:00:00Z",
			})
		case r.URL.Path == "/v2/sandboxes/sb1/files/download/tr1/cancel":
			log.cancelled = true
			writeJSON(w, http.StatusOK, map[string]any{})
		case r.Method == http.MethodGet && r.URL.Path == "/storage/obj":
			log.storageReq = true
			log.storageAut = r.Header.Get("Authorization")
			_, _ = w.Write(payload)
		default:
			http.Error(w, "unexpected "+r.Method+" "+r.URL.Path, http.StatusNotFound)
		}
	})
	return tool, log
}

func TestDownloadTextFile(t *testing.T) {
	payload := []byte("hello world")
	tool, log := downloadFake(t, payload, len(payload), hexSHA(payload), "")

	res := call(t, tool, "sandbox-file-download", map[string]any{"SandboxID": "sb1", "Path": "/workspace/a.txt"})
	require.False(t, res.IsError, callText(t, res))
	require.Equal(t, map[string]any{"path": "/workspace/a.txt"}, log.startBody)
	require.Equal(t, 2, log.polls, "the tool must poll until completed")
	require.True(t, log.storageReq)
	require.Empty(t, log.storageAut, "the DigitalOcean token must not be sent to object storage")

	var got FileDownloadResult
	decodeText(t, res, &got)
	require.Equal(t, "hello world", got.Content)
	require.Equal(t, "utf-8", got.Encoding)
	require.Equal(t, int64(len(payload)), got.SizeBytes)
	require.Equal(t, hexSHA(payload), got.SHA256)
	require.Empty(t, got.DownloadURL)
}

func TestDownloadArchiveSendsAsArchive(t *testing.T) {
	payload := []byte("tar")
	tool, log := downloadFake(t, payload, len(payload), hexSHA(payload), "")

	res := call(t, tool, "sandbox-file-download", map[string]any{"SandboxID": "sb1", "Path": "/workspace/d", "AsArchive": true})
	require.False(t, res.IsError, callText(t, res))
	require.Equal(t, true, log.startBody["as_archive"])
}

func TestDownloadBinaryFileIsBase64(t *testing.T) {
	payload := []byte{0xff, 0x00, 0x10}
	tool, _ := downloadFake(t, payload, len(payload), hexSHA(payload), "")

	res := call(t, tool, "sandbox-file-download", map[string]any{"SandboxID": "sb1", "Path": "/workspace/x"})
	require.False(t, res.IsError, callText(t, res))
	var got FileDownloadResult
	decodeText(t, res, &got)
	require.Equal(t, "base64", got.Encoding)
	require.Equal(t, base64.StdEncoding.EncodeToString(payload), got.Content)
}

func TestDownloadRejectsChecksumMismatch(t *testing.T) {
	payload := []byte("hello")
	tool, _ := downloadFake(t, payload, len(payload), hexSHA([]byte("other")), "")

	res := call(t, tool, "sandbox-file-download", map[string]any{"SandboxID": "sb1", "Path": "/workspace/a"})
	require.True(t, res.IsError)
	require.Contains(t, callText(t, res), "SHA-256")
}

func TestDownloadOverInlineLimitReturnsURL(t *testing.T) {
	tool, log := downloadFake(t, nil, maxInlineFileBytes+1, "abc", "")

	res := call(t, tool, "sandbox-file-download", map[string]any{"SandboxID": "sb1", "Path": "/workspace/big"})
	require.False(t, res.IsError, callText(t, res))
	require.False(t, log.storageReq, "a file over the inline limit must not be fetched")

	var got FileDownloadResult
	decodeText(t, res, &got)
	require.Empty(t, got.Content)
	require.Equal(t, int64(maxInlineFileBytes+1), got.SizeBytes)
	require.Contains(t, got.DownloadURL, "/storage/obj")
	require.Equal(t, "2026-12-16T12:00:00Z", got.ExpiresAt)
}

func TestDownloadRejectsNonHTTPURL(t *testing.T) {
	tool, _ := downloadFake(t, nil, 3, "abc", "file:///etc/passwd")

	res := call(t, tool, "sandbox-file-download", map[string]any{"SandboxID": "sb1", "Path": "/workspace/a"})
	require.True(t, res.IsError)
	require.Contains(t, callText(t, res), "not an HTTP URL")
}

func TestDownloadFailedTransferIsAnError(t *testing.T) {
	fastTransfers(t)
	tool := newTestTool(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/sandboxes/sb1/files/download":
			writeJSON(w, http.StatusAccepted, map[string]any{"transfer_id": "tr1", "status": "pending"})
		case "/v2/sandboxes/sb1/files/download/tr1":
			writeJSON(w, http.StatusOK, map[string]any{"status": "failed", "error_message": "no such file"})
		default:
			writeJSON(w, http.StatusOK, map[string]any{})
		}
	})

	res := call(t, tool, "sandbox-file-download", map[string]any{"SandboxID": "sb1", "Path": "/workspace/missing"})
	require.True(t, res.IsError)
	require.Contains(t, callText(t, res), "no such file")
}

// uploadFake serves a staged upload. putStatus is what the presigned URL
// answers.
func uploadFake(t *testing.T, putStatus int) (*Tool, *transferLog) {
	t.Helper()
	fastTransfers(t)
	log := &transferLog{}
	tool := newTestTool(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v2/sandboxes/sb1/files/upload":
			_ = json.NewDecoder(r.Body).Decode(&log.startBody)
			writeJSON(w, http.StatusCreated, map[string]any{
				"transfer_id": "tr1", "status": "pending", "part_size": "16777216",
				"part_urls": []map[string]any{{"part_number": 1, "upload_url": "http://" + r.Host + "/storage/part1?X-Amz-Signature=sig"}},
			})
		case r.Method == http.MethodPut && r.URL.Path == "/storage/part1":
			log.storageReq = true
			log.storageAut = r.Header.Get("Authorization")
			log.stored, _ = io.ReadAll(r.Body)
			w.WriteHeader(putStatus)
		case r.Method == http.MethodPost && r.URL.Path == "/v2/sandboxes/sb1/files/upload/tr1/commit":
			_ = json.NewDecoder(r.Body).Decode(&log.commitBody)
			writeJSON(w, http.StatusAccepted, map[string]any{"transfer_id": "tr1", "status": "in_progress"})
		case r.Method == http.MethodGet && r.URL.Path == "/v2/sandboxes/sb1/files/upload/tr1":
			log.polls++
			if log.polls == 1 {
				writeJSON(w, http.StatusOK, map[string]any{"transfer_id": "tr1", "status": "in_progress"})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"transfer_id": "tr1", "status": "completed",
				"bytes_written": strconv.Itoa(len(log.stored)), "sha256": hexSHA(log.stored),
			})
		case r.URL.Path == "/v2/sandboxes/sb1/files/upload/tr1/cancel":
			log.cancelled = true
			writeJSON(w, http.StatusOK, map[string]any{})
		default:
			http.Error(w, "unexpected "+r.Method+" "+r.URL.Path, http.StatusNotFound)
		}
	})
	return tool, log
}

func TestUploadTextUsesStagedTransfer(t *testing.T) {
	content := "hi there " // trailing space must survive
	tool, log := uploadFake(t, http.StatusOK)

	res := call(t, tool, "sandbox-file-upload", map[string]any{
		"SandboxID": "sb1",
		"Path":      "/workspace/a.txt",
		"Content":   content,
	})
	require.False(t, res.IsError, callText(t, res))

	sum := hexSHA([]byte(content))
	require.Equal(t, map[string]any{"path": "/workspace/a.txt", "size_bytes": float64(len(content)), "sha256": sum}, log.startBody)
	require.Equal(t, content, string(log.stored))
	require.Empty(t, log.storageAut, "the DigitalOcean token must not be sent to object storage")
	require.Equal(t, map[string]any{"sha256": sum}, log.commitBody)
	require.Equal(t, 2, log.polls, "the tool must poll until completed")

	var got FileUploadResult
	decodeText(t, res, &got)
	require.Equal(t, FileUploadResult{Path: "/workspace/a.txt", BytesWritten: int64(len(content)), SHA256: sum}, got)
}

func TestUploadBase64ContentAndArchive(t *testing.T) {
	raw := []byte{0x00, 0xff, 0x7f}
	tool, log := uploadFake(t, http.StatusOK)

	res := call(t, tool, "sandbox-file-upload", map[string]any{
		"SandboxID":     "sb1",
		"Path":          "/workspace/d",
		"ContentBase64": base64.StdEncoding.EncodeToString(raw),
		"IsArchive":     true,
	})
	require.False(t, res.IsError, callText(t, res))
	require.Equal(t, raw, log.stored)
	require.Equal(t, true, log.startBody["is_archive"])
}

func TestUploadCancelsWhenStorageRefusesPart(t *testing.T) {
	tool, log := uploadFake(t, http.StatusForbidden)

	res := call(t, tool, "sandbox-file-upload", map[string]any{"SandboxID": "sb1", "Path": "/workspace/a", "Content": "x"})
	require.True(t, res.IsError)
	require.Contains(t, callText(t, res), "403")
	require.NotContains(t, callText(t, res), "X-Amz-Signature", "errors must not leak the presigned URL")
	require.True(t, log.cancelled)
	require.Nil(t, log.commitBody)
}

func TestUploadArgumentValidation(t *testing.T) {
	tool := newTestTool(t, okJSON)
	base := map[string]any{"SandboxID": "sb1", "Path": "/a"}

	both := map[string]any{"SandboxID": "sb1", "Path": "/a", "Content": "x", "ContentBase64": "eA=="}
	require.True(t, call(t, tool, "sandbox-file-upload", both).IsError)

	require.True(t, call(t, tool, "sandbox-file-upload", base).IsError)

	bad := map[string]any{"SandboxID": "sb1", "Path": "/a", "ContentBase64": "!!not-base64!!"}
	res := call(t, tool, "sandbox-file-upload", bad)
	require.True(t, res.IsError)
	require.Contains(t, callText(t, res), "valid base64")
}

func TestUploadRejectsOversizedContentBeforeSending(t *testing.T) {
	sent := false
	tool := newTestTool(t, func(w http.ResponseWriter, r *http.Request) {
		sent = true
		okJSON(w, r)
	})

	res := call(t, tool, "sandbox-file-upload", map[string]any{
		"SandboxID": "sb1",
		"Path":      "/big",
		"Content":   strings.Repeat("a", maxInlineFileBytes+1),
	})
	require.True(t, res.IsError)
	require.Contains(t, callText(t, res), "inline limit")
	require.False(t, sent, "oversized content must not reach the API")
}
