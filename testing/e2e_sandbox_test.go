//go:build integration

package testing

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/require"
)

const (
	sandboxRunningTimeout = 5 * time.Minute
	sandboxStateRunning   = "SANDBOX_STATE_RUNNING"
)

// skipIfSandboxUnavailable skips when the Sandboxes API is not reachable or
// not enabled for the test token.
func skipIfSandboxUnavailable(t *testing.T, resp *mcp.CallToolResult) {
	t.Helper()
	if resp == nil || !resp.IsError {
		return
	}
	text := callToolResultText(resp)
	lower := strings.ToLower(text)
	if strings.Contains(lower, "401") ||
		strings.Contains(lower, "403") ||
		strings.Contains(lower, "404") ||
		strings.Contains(lower, "forbidden") ||
		strings.Contains(lower, "unauthorized") ||
		strings.Contains(lower, "not enabled") {
		t.Skipf("sandboxes not available for this token: %s", text)
	}
}

// callSandboxTool calls a sandbox tool, skips when the API is unavailable, and
// fails on any other tool error.
func callSandboxTool(ctx context.Context, t *testing.T, c *client.Client, name string, args map[string]any) string {
	t.Helper()
	resp, err := c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{Name: name, Arguments: args},
	})
	require.NoError(t, err)
	skipIfSandboxUnavailable(t, resp)
	require.False(t, resp.IsError, "%s: %s", name, callToolResultText(resp))
	return callToolResultText(resp)
}

// requireSandboxTool calls a sandbox tool and fails on any tool error. Use it
// once access is proven: a 403 then is a real failure, not missing access.
func requireSandboxTool(ctx context.Context, t *testing.T, c *client.Client, name string, args map[string]any) string {
	t.Helper()
	resp, err := c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{Name: name, Arguments: args},
	})
	require.NoError(t, err)
	require.False(t, resp.IsError, "%s: %s", name, callToolResultText(resp))
	return callToolResultText(resp)
}

func TestSandboxList(t *testing.T) {
	ctx, c := getTestClient(t)

	text := callSandboxTool(ctx, t, c, "sandbox-list", map[string]any{"PageSize": float64(5)})
	var list struct {
		Sandboxes []struct {
			SandboxID string `json:"sandbox_id"`
		} `json:"sandboxes"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &list))
	require.NotNil(t, list.Sandboxes, "sandboxes must be an array, not null")
	t.Logf("listed %d sandboxes", len(list.Sandboxes))

	if len(list.Sandboxes) == 0 {
		return
	}
	id := list.Sandboxes[0].SandboxID
	require.NotEmpty(t, id)
	require.Contains(t, callSandboxTool(ctx, t, c, "sandbox-get", map[string]any{"SandboxID": id}), id)
}

func TestSandboxSnapshotList(t *testing.T) {
	ctx, c := getTestClient(t)

	text := callSandboxTool(ctx, t, c, "sandbox-snapshot-list", map[string]any{"PageSize": float64(5)})
	require.Contains(t, text, "snapshots")
}

func TestSandboxTemplateList(t *testing.T) {
	ctx, c := getTestClient(t)

	text := callSandboxTool(ctx, t, c, "sandbox-template-list", map[string]any{"PageSize": float64(5)})
	require.Contains(t, text, "templates")
}

func TestSandboxGetUnknownID(t *testing.T) {
	ctx, c := getTestClient(t)

	// Without access every call errors, so prove access before trusting the error.
	callSandboxTool(ctx, t, c, "sandbox-list", map[string]any{"PageSize": float64(1)})

	resp, err := c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "sandbox-get",
			Arguments: map[string]any{"SandboxID": "00000000-0000-0000-0000-000000000000"},
		},
	})
	require.NoError(t, err)
	require.True(t, resp.IsError)
}

// TestSandboxLifecycle creates a sandbox, runs a command, writes and reads a
// file, and deletes the sandbox. It creates a billable sandbox, so it runs only
// when SANDBOX_E2E_TEMPLATE and SANDBOX_E2E_SIZE are set.
func TestSandboxLifecycle(t *testing.T) {
	template := os.Getenv("SANDBOX_E2E_TEMPLATE")
	size := os.Getenv("SANDBOX_E2E_SIZE")
	if template == "" || size == "" {
		t.Skip("SANDBOX_E2E_TEMPLATE and SANDBOX_E2E_SIZE not set")
	}

	ctx, c := getTestClient(t)

	text := callSandboxTool(ctx, t, c, "sandbox-create", map[string]any{
		"Template": template,
		"SizeSlug": size,
	})
	var created struct {
		Sandbox struct {
			SandboxID string `json:"sandbox_id"`
			State     string `json:"state"`
		} `json:"sandbox"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &created))
	id := created.Sandbox.SandboxID
	require.NotEmpty(t, id, "create response missing sandbox.sandbox_id")
	t.Logf("[Created] sandbox %s: State=%s", id, created.Sandbox.State)

	t.Cleanup(func() {
		resp, err := c.CallTool(context.Background(), mcp.CallToolRequest{
			Params: mcp.CallToolParams{Name: "sandbox-delete", Arguments: map[string]any{"SandboxID": id}},
		})
		LogResourceDeleted(t, "sandbox", id, err, resp)
	})

	waitForSandboxRunning(ctx, t, c, id)

	marker := fmt.Sprintf("mcp-e2e-%d", time.Now().Unix())
	exec := sandboxExec(ctx, t, c, id, "echo", marker)
	require.Equal(t, int32(0), exec.ExitCode)
	require.Contains(t, exec.Stdout, marker)

	path := "/workspace/" + marker + ".txt"
	requireSandboxTool(ctx, t, c, "sandbox-file-upload", map[string]any{
		"SandboxID": id,
		"Path":      path,
		"Content":   marker + "\n",
	})
	require.True(t, sandboxFileExists(ctx, t, c, id, path), "uploaded file %s not found", path)

	text = requireSandboxTool(ctx, t, c, "sandbox-file-list", map[string]any{"SandboxID": id, "Path": "/workspace"})
	require.Contains(t, text, marker+".txt")

	exec = sandboxExec(ctx, t, c, id, "cat", path)
	require.Equal(t, int32(0), exec.ExitCode)
	require.Equal(t, marker+"\n", exec.Stdout, "exec and file upload must see the same workspace")

	text = requireSandboxTool(ctx, t, c, "sandbox-file-download", map[string]any{"SandboxID": id, "Path": path})
	var downloaded struct {
		Encoding string `json:"encoding"`
		Content  string `json:"content"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &downloaded))
	require.Equal(t, "utf-8", downloaded.Encoding)
	require.Equal(t, marker+"\n", downloaded.Content)

	requireSandboxTool(ctx, t, c, "sandbox-file-remove", map[string]any{"SandboxID": id, "Path": path})
	require.False(t, sandboxFileExists(ctx, t, c, id, path), "removed file %s still exists", path)

	// Binary content round-trips through the staged transfer byte for byte.
	raw := []byte{0x00, 0xff, 0x10, 0x80, '\n'}
	binPath := "/workspace/" + marker + ".bin"
	requireSandboxTool(ctx, t, c, "sandbox-file-upload", map[string]any{
		"SandboxID":     id,
		"Path":          binPath,
		"ContentBase64": base64.StdEncoding.EncodeToString(raw),
	})
	text = requireSandboxTool(ctx, t, c, "sandbox-file-download", map[string]any{"SandboxID": id, "Path": binPath})
	require.NoError(t, json.Unmarshal([]byte(text), &downloaded))
	require.Equal(t, "base64", downloaded.Encoding)
	require.Equal(t, base64.StdEncoding.EncodeToString(raw), downloaded.Content)

	text = requireSandboxTool(ctx, t, c, "sandbox-update", map[string]any{"SandboxID": id, "MaxTimeoutSeconds": float64(3600)})
	var updated struct {
		Sandbox struct {
			MaxTimeoutSeconds int32  `json:"max_timeout_seconds"`
			ExpiresAt         string `json:"expires_at"`
		} `json:"sandbox"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &updated))
	require.Equal(t, int32(3600), updated.Sandbox.MaxTimeoutSeconds)
	require.NotEmpty(t, updated.Sandbox.ExpiresAt)

	text = requireSandboxTool(ctx, t, c, "sandbox-ingress-get", map[string]any{"SandboxID": id, "Port": float64(8080)})
	var ingress struct {
		IngressURL struct {
			Port int    `json:"port"`
			URL  string `json:"url"`
		} `json:"ingress_url"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &ingress))
	require.Equal(t, 8080, ingress.IngressURL.Port)
	require.True(t, strings.HasPrefix(ingress.IngressURL.URL, "https://"), "preview URL must be https")
}

// TestSandboxForkAndRollback snapshots a sandbox, changes a file, rolls back to
// the snapshot, and forks the sandbox. Both the rolled-back sandbox and the
// fork must see the file as it was at the snapshot. It creates billable
// sandboxes and snapshots, so it runs only when SANDBOX_E2E_TEMPLATE and
// SANDBOX_E2E_SIZE are set.
func TestSandboxForkAndRollback(t *testing.T) {
	template := os.Getenv("SANDBOX_E2E_TEMPLATE")
	size := os.Getenv("SANDBOX_E2E_SIZE")
	if template == "" || size == "" {
		t.Skip("SANDBOX_E2E_TEMPLATE and SANDBOX_E2E_SIZE not set")
	}
	ctx, c := getTestClient(t)

	id := createSandboxForTest(ctx, t, c, template, size)
	waitForSandboxRunning(ctx, t, c, id)

	path := "/workspace/state.txt"
	writeState := func(sandboxID, value string) {
		exec := sandboxExec(ctx, t, c, sandboxID, "sh", "-c", "echo "+value+" > "+path)
		require.Equal(t, int32(0), exec.ExitCode, exec.Stderr)
	}
	readState := func(sandboxID string) string {
		exec := sandboxExec(ctx, t, c, sandboxID, "cat", path)
		require.Equal(t, int32(0), exec.ExitCode, exec.Stderr)
		return strings.TrimSpace(exec.Stdout)
	}

	writeState(id, "before")
	text := requireSandboxTool(ctx, t, c, "sandbox-snapshot-create", map[string]any{"SandboxID": id, "Name": "mcp-e2e"})
	var snap struct {
		Snapshot struct {
			SnapshotID string `json:"snapshot_id"`
		} `json:"snapshot"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &snap))
	snapshotID := snap.Snapshot.SnapshotID
	require.NotEmpty(t, snapshotID)
	t.Logf("[Created] snapshot %s", snapshotID)
	t.Cleanup(func() { deleteSnapshotForTest(t, c, snapshotID) })
	waitForSnapshotComplete(ctx, t, c, snapshotID)

	waitForSandboxRunning(ctx, t, c, id)
	writeState(id, "after")
	require.Equal(t, "after", readState(id))

	text = requireSandboxTool(ctx, t, c, "sandbox-rollback", map[string]any{"SandboxID": id, "SnapshotID": snapshotID})
	require.Contains(t, text, id, "rollback keeps the sandbox ID")
	waitForSandboxRunning(ctx, t, c, id)
	require.Equal(t, "before", readState(id), "rollback must restore the file as it was at the snapshot")

	text = requireSandboxTool(ctx, t, c, "sandbox-fork", map[string]any{"SandboxID": id, "Count": float64(1)})
	var forked struct {
		Forks []struct {
			Sandbox *struct {
				SandboxID  string `json:"sandbox_id"`
				SnapshotID string `json:"snapshot_id"`
			} `json:"sandbox"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		} `json:"forks"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &forked))
	require.Len(t, forked.Forks, 1)
	require.Nil(t, forked.Forks[0].Error, "fork failed: %+v", forked.Forks[0].Error)
	require.NotNil(t, forked.Forks[0].Sandbox)
	forkID, forkSnapshotID := forked.Forks[0].Sandbox.SandboxID, forked.Forks[0].Sandbox.SnapshotID
	require.NotEmpty(t, forkID)
	t.Logf("[Created] sandbox %s (fork), snapshot %s", forkID, forkSnapshotID)
	// Cleanups run last-in first-out: the fork is deleted before its snapshot.
	if forkSnapshotID != "" {
		t.Cleanup(func() { deleteSnapshotForTest(t, c, forkSnapshotID) })
	}
	t.Cleanup(func() { deleteSandboxForTest(t, c, forkID) })

	waitForSandboxRunning(ctx, t, c, forkID)
	require.Equal(t, "before", readState(forkID), "a fork starts from the sandbox's current state")
}

func createSandboxForTest(ctx context.Context, t *testing.T, c *client.Client, template, size string) string {
	t.Helper()
	text := callSandboxTool(ctx, t, c, "sandbox-create", map[string]any{"Template": template, "SizeSlug": size})
	var created struct {
		Sandbox struct {
			SandboxID string `json:"sandbox_id"`
		} `json:"sandbox"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &created))
	id := created.Sandbox.SandboxID
	require.NotEmpty(t, id, "create response missing sandbox.sandbox_id")
	t.Logf("[Created] sandbox %s", id)
	t.Cleanup(func() { deleteSandboxForTest(t, c, id) })
	return id
}

func deleteSandboxForTest(t *testing.T, c *client.Client, id string) {
	resp, err := c.CallTool(context.Background(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{Name: "sandbox-delete", Arguments: map[string]any{"SandboxID": id}},
	})
	LogResourceDeleted(t, "sandbox", id, err, resp)
}

func deleteSnapshotForTest(t *testing.T, c *client.Client, id string) {
	resp, err := c.CallTool(context.Background(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{Name: "sandbox-snapshot-delete", Arguments: map[string]any{"SnapshotID": id}},
	})
	LogResourceDeleted(t, "snapshot", id, err, resp)
}

// waitForSnapshotComplete polls sandbox-snapshot-get until the snapshot is
// complete. It reports failures by returning false, as waitForSandboxRunning
// does.
func waitForSnapshotComplete(ctx context.Context, t *testing.T, c *client.Client, id string) {
	t.Helper()
	var state string
	require.Eventually(t, func() bool {
		resp, err := c.CallTool(ctx, mcp.CallToolRequest{
			Params: mcp.CallToolParams{Name: "sandbox-snapshot-get", Arguments: map[string]any{"SnapshotID": id}},
		})
		if err != nil || resp.IsError {
			return false
		}
		var got struct {
			Snapshot struct {
				State string `json:"state"`
			} `json:"snapshot"`
		}
		if json.Unmarshal([]byte(callToolResultText(resp)), &got) != nil {
			return false
		}
		if got.Snapshot.State != state {
			t.Logf("snapshot %s state: %s", id, got.Snapshot.State)
			state = got.Snapshot.State
		}
		return state == "SNAPSHOT_STATE_COMPLETE"
	}, sandboxRunningTimeout, resourcePollInterval, "snapshot %s did not complete", id)
}

func TestSandboxWorkspaceList(t *testing.T) {
	ctx, c := getTestClient(t)

	text := callSandboxTool(ctx, t, c, "sandbox-workspace-list", map[string]any{"PageSize": float64(5)})
	var list struct {
		Workspaces []json.RawMessage `json:"workspaces"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &list))
	require.NotNil(t, list.Workspaces, "workspaces must be an array, not null")
}

// TestSandboxWorkspaceLifecycle creates, reads, and deletes a 1 GiB persistent
// workspace. It runs only when SANDBOX_E2E_WORKSPACE is set.
func TestSandboxWorkspaceLifecycle(t *testing.T) {
	if os.Getenv("SANDBOX_E2E_WORKSPACE") == "" {
		t.Skip("SANDBOX_E2E_WORKSPACE not set")
	}
	ctx, c := getTestClient(t)

	name := fmt.Sprintf("mcp-e2e-%d", time.Now().Unix())
	text := callSandboxTool(ctx, t, c, "sandbox-workspace-create", map[string]any{"Name": name, "SizeLimitGiB": float64(1)})
	var created struct {
		Workspace struct {
			WorkspaceID string `json:"workspace_id"`
			Name        string `json:"name"`
		} `json:"workspace"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &created))
	id := created.Workspace.WorkspaceID
	require.NotEmpty(t, id)
	require.Equal(t, name, created.Workspace.Name)
	deleted := false
	t.Cleanup(func() {
		if deleted {
			return
		}
		resp, err := c.CallTool(context.Background(), mcp.CallToolRequest{
			Params: mcp.CallToolParams{Name: "sandbox-workspace-delete", Arguments: map[string]any{"WorkspaceID": id}},
		})
		LogResourceDeleted(t, "workspace", id, err, resp)
	})

	require.Contains(t, requireSandboxTool(ctx, t, c, "sandbox-workspace-get", map[string]any{"WorkspaceID": id}), id)
	requireSandboxTool(ctx, t, c, "sandbox-workspace-delete", map[string]any{"WorkspaceID": id})
	deleted = true
}

type agentRunResult struct {
	RunID    string `json:"run_id"`
	Status   string `json:"status"`
	Output   string `json:"output"`
	Approval *struct {
		RequestID string `json:"request_id"`
	} `json:"approval"`
	LastEventID string `json:"last_event_id"`
}

// TestSandboxAgentRun creates a sandbox with an agent that must ask before
// each tool call, asks it to write a file, approves, and checks the file. It
// creates a billable sandbox and uses inference, so it runs only when
// SANDBOX_E2E_AGENT_SIZE is set. SANDBOX_E2E_AGENT_HARNESS (default opencode),
// SANDBOX_E2E_AGENT_MODEL (default openai-gpt-oss-120b) and
// SANDBOX_E2E_AGENT_TEMPLATE (default coding-<harness>) pick the agent.
func TestSandboxAgentRun(t *testing.T) {
	size := os.Getenv("SANDBOX_E2E_AGENT_SIZE")
	if size == "" {
		t.Skip("SANDBOX_E2E_AGENT_SIZE not set")
	}
	harness := envOr("SANDBOX_E2E_AGENT_HARNESS", "opencode")
	model := envOr("SANDBOX_E2E_AGENT_MODEL", "openai-gpt-oss-120b")
	template := envOr("SANDBOX_E2E_AGENT_TEMPLATE", "coding-"+harness)

	ctx, c := getTestClient(t)
	text := callSandboxTool(ctx, t, c, "sandbox-create", map[string]any{
		"Template": template,
		"SizeSlug": size,
		"Agent": map[string]any{
			"harness":     harness,
			"model":       model,
			"permissions": map[string]any{"default": "ask"},
		},
	})
	var created struct {
		Sandbox struct {
			SandboxID string `json:"sandbox_id"`
		} `json:"sandbox"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &created))
	id := created.Sandbox.SandboxID
	require.NotEmpty(t, id)
	t.Logf("[Created] agent sandbox %s (%s, %s)", id, harness, model)
	t.Cleanup(func() {
		resp, err := c.CallTool(context.Background(), mcp.CallToolRequest{
			Params: mcp.CallToolParams{Name: "sandbox-delete", Arguments: map[string]any{"SandboxID": id}},
		})
		LogResourceDeleted(t, "sandbox", id, err, resp)
	})
	waitForSandboxRunning(ctx, t, c, id)

	// A model can answer in prose without calling a tool, so give it more
	// than one turn before calling the tool path broken.
	path := fmt.Sprintf("/workspace/mcp-agent-%d.txt", time.Now().Unix())
	prompt := fmt.Sprintf("Use a tool to create the file %s containing the word hi. Then reply done.", path)
	approvals := 0
	for turn := 1; turn <= 3 && !sandboxFileExists(ctx, t, c, id, path); turn++ {
		res := agentCall(ctx, t, c, "sandbox-agent-run", map[string]any{"SandboxID": id, "Text": prompt, "TimeoutSeconds": float64(300)})
		require.NotEmpty(t, res.RunID)
		for res.Status == "waiting_for_approval" {
			require.NotNil(t, res.Approval)
			approvals++
			requireSandboxTool(ctx, t, c, "sandbox-agent-approve", map[string]any{
				"SandboxID": id, "RequestID": res.Approval.RequestID, "Decision": "approve",
			})
			res = agentCall(ctx, t, c, "sandbox-agent-wait", map[string]any{
				"SandboxID": id, "RunID": res.RunID, "After": res.LastEventID, "TimeoutSeconds": float64(300),
			})
		}
		t.Logf("turn %d: status=%s approvals=%d output=%q", turn, res.Status, approvals, res.Output)
		require.Equal(t, "completed", res.Status)
	}
	require.True(t, sandboxFileExists(ctx, t, c, id, path), "the agent did not create %s in 3 turns", path)
	require.Positive(t, approvals, "a tool call under permissions.default=ask must ask for approval")

	text = requireSandboxTool(ctx, t, c, "sandbox-agent-history", map[string]any{"SandboxID": id})
	require.Contains(t, text, "run.started")
	require.Contains(t, text, "run.completed")

	// Paging: the second page starts after the first page's last event.
	type historyPage struct {
		Events []struct {
			EventID string `json:"event_id"`
		} `json:"events"`
		HasMore     bool   `json:"has_more"`
		LastEventID string `json:"last_event_id"`
	}
	var page1, page2 historyPage
	text = requireSandboxTool(ctx, t, c, "sandbox-agent-history", map[string]any{"SandboxID": id, "Limit": float64(2)})
	require.NoError(t, json.Unmarshal([]byte(text), &page1))
	require.Len(t, page1.Events, 2)
	require.True(t, page1.HasMore)
	require.NotEmpty(t, page1.LastEventID)
	text = requireSandboxTool(ctx, t, c, "sandbox-agent-history", map[string]any{"SandboxID": id, "After": page1.LastEventID, "Limit": float64(2)})
	require.NoError(t, json.Unmarshal([]byte(text), &page2))
	require.NotEmpty(t, page2.Events)
	for _, e := range page2.Events {
		for _, seen := range page1.Events {
			require.NotEqual(t, seen.EventID, e.EventID, "page 2 repeats an event from page 1")
		}
	}

	text = requireSandboxTool(ctx, t, c, "sandbox-agent-cancel", map[string]any{"SandboxID": id})
	require.Contains(t, text, "outcome")
}

func agentCall(ctx context.Context, t *testing.T, c *client.Client, name string, args map[string]any) agentRunResult {
	t.Helper()
	var res agentRunResult
	require.NoError(t, json.Unmarshal([]byte(requireSandboxTool(ctx, t, c, name, args)), &res))
	return res
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

type sandboxExecResult struct {
	ExitCode int32  `json:"exit_code"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
}

func sandboxExec(ctx context.Context, t *testing.T, c *client.Client, id string, argv ...string) sandboxExecResult {
	t.Helper()
	args := make([]any, len(argv))
	for i, a := range argv {
		args[i] = a
	}
	text := requireSandboxTool(ctx, t, c, "sandbox-exec-start", map[string]any{"SandboxID": id, "Argv": args})
	var res sandboxExecResult
	require.NoError(t, json.Unmarshal([]byte(text), &res))
	return res
}

func sandboxFileExists(ctx context.Context, t *testing.T, c *client.Client, id, path string) bool {
	t.Helper()
	text := requireSandboxTool(ctx, t, c, "sandbox-file-exists", map[string]any{"SandboxID": id, "Path": path})
	var res struct {
		Exists bool `json:"exists"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &res))
	return res.Exists
}

// waitForSandboxRunning polls sandbox-get until the sandbox is running. The
// condition runs on another goroutine, so it reports failures by returning
// false rather than through require.
func waitForSandboxRunning(ctx context.Context, t *testing.T, c *client.Client, id string) {
	t.Helper()
	var state string
	require.Eventually(t, func() bool {
		resp, err := c.CallTool(ctx, mcp.CallToolRequest{
			Params: mcp.CallToolParams{Name: "sandbox-get", Arguments: map[string]any{"SandboxID": id}},
		})
		if err != nil || resp.IsError {
			return false
		}
		var got struct {
			Sandbox struct {
				State string `json:"state"`
			} `json:"sandbox"`
		}
		if json.Unmarshal([]byte(callToolResultText(resp)), &got) != nil {
			return false
		}
		if got.Sandbox.State != state {
			t.Logf("sandbox %s state: %s", id, got.Sandbox.State)
			state = got.Sandbox.State
		}
		return state == sandboxStateRunning
	}, sandboxRunningTimeout, resourcePollInterval, "sandbox %s did not reach %s", id, sandboxStateRunning)
}
