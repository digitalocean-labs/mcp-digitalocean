package sandbox

import (
	"context"
	"fmt"
	"net/http"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"mcp-digitalocean/pkg/registry/common"
)

// maxWorkspaceGiB is the largest workspace the API accepts.
const maxWorkspaceGiB = 100

func (t *Tool) createWorkspace(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	size, ok := argInt(args, "SizeLimitGiB")
	if !ok {
		return mcp.NewToolResultError("SizeLimitGiB is required"), nil
	}
	if size < 1 || size > maxWorkspaceGiB {
		return mcp.NewToolResultError(fmt.Sprintf("SizeLimitGiB must be between 1 and %d", maxWorkspaceGiB)), nil
	}

	body := workspaceCreateRequest{Name: argString(args, "Name"), SizeLimitGiB: size}
	var out workspaceResponse
	if err := t.doWithHeaders(ctx, http.MethodPost, sandboxPath("workspaces"), idempotencyHeader(args), body, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to create workspace", err), nil
	}
	return workspaceOut.Result(out)
}

func (t *Tool) listWorkspaces(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	q := pageQuery(args)
	if state := argString(args, "State"); state != "" {
		q.Set("state", state)
	}

	var out workspaceListResponse
	if err := t.do(ctx, http.MethodGet, withQuery(sandboxPath("workspaces"), q), nil, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to list workspaces", err), nil
	}
	if out.Workspaces == nil {
		out.Workspaces = []Workspace{}
	}
	return workspaceListOut.Result(out)
}

func (t *Tool) getWorkspace(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	id, errRes := requireString(req.GetArguments(), "WorkspaceID")
	if errRes != nil {
		return errRes, nil
	}

	var out workspaceResponse
	if err := t.do(ctx, http.MethodGet, sandboxPath("workspaces", id), nil, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to get workspace", err), nil
	}
	return workspaceOut.Result(out)
}

func (t *Tool) deleteWorkspace(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	id, errRes := requireString(req.GetArguments(), "WorkspaceID")
	if errRes != nil {
		return errRes, nil
	}

	if err := t.do(ctx, http.MethodDelete, sandboxPath("workspaces", id), nil, nil); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to delete workspace", err), nil
	}
	return mcp.NewToolResultText(fmt.Sprintf("Workspace %s deleted.", id)), nil
}

// workspaceTools returns the persistent workspace tools.
func (t *Tool) workspaceTools() []server.ServerTool {
	return []server.ServerTool{
		{
			Handler: t.createWorkspace,
			Tool: mcp.NewTool("sandbox-workspace-create",
				common.WithHints(common.HintsCreate),
				common.WithRisk(common.RiskMedium),
				workspaceOut.Schema(),
				mcp.WithDescription("Create a persistent workspace: a disk that outlives any one sandbox. Poll sandbox-workspace-get until it is WORKSPACE_STATE_AVAILABLE, then pass its workspace_id as WorkspaceID to sandbox-create. Requires the sandbox_workspaces:create scope."),
				mcp.WithNumber("SizeLimitGiB", mcp.Required(), mcp.Description("Size limit in GiB, 1 to 100")),
				mcp.WithString("Name", mcp.Description("Optional label for the workspace")),
				mcp.WithString("IdempotencyKey", mcp.Description("Optional key that makes a retry safe: within 24 hours, the same key and body return the workspace the first request created")),
			),
		},
		{
			Handler: t.listWorkspaces,
			Tool: mcp.NewTool("sandbox-workspace-list",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				workspaceListOut.Schema(),
				mcp.WithDescription("List the team's persistent workspaces. Keyset-paginated: pass next_page_token back as PageToken for the next page. Requires the sandbox_workspaces:read scope."),
				mcp.WithNumber("PageSize", mcp.Description("Page size")),
				mcp.WithString("PageToken", mcp.Description("Opaque cursor from the previous response's next_page_token")),
				mcp.WithString("State", mcp.Description("Optional state filter, e.g. WORKSPACE_STATE_AVAILABLE or WORKSPACE_STATE_ATTACHED")),
			),
		},
		{
			Handler: t.getWorkspace,
			Tool: mcp.NewTool("sandbox-workspace-get",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				workspaceOut.Schema(),
				mcp.WithDescription("Get one persistent workspace by ID, including its state and the sandbox it is attached to. Requires the sandbox_workspaces:read scope."),
				mcp.WithString("WorkspaceID", mcp.Required(), mcp.Description("The workspace ID")),
			),
		},
		{
			Handler: t.deleteWorkspace,
			Tool: mcp.NewTool("sandbox-workspace-delete",
				common.WithHints(common.HintsDelete),
				common.WithRisk(common.RiskHigh),
				mcp.WithDescription("Permanently delete a persistent workspace and its data. Only a workspace that is not attached to a sandbox can be deleted. Destructive. Requires the sandbox_workspaces:delete scope."),
				mcp.WithString("WorkspaceID", mcp.Required(), mcp.Description("The workspace ID to delete")),
			),
		},
	}
}
