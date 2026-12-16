package sandbox

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"mcp-digitalocean/pkg/registry/common"
)

// Limits the API documents for create, update, fork, and preview URLs.
const (
	minTimeoutSeconds = 60
	maxTimeoutSeconds = 86400
	maxIngressPorts   = 5
	minIngressPort    = 1024
	maxIngressPort    = 65535
	maxForkCount      = 4
)

// ---- Sandboxes ----

func (t *Tool) listSandboxes(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	q := pageQuery(args)
	if state := argString(args, "State"); state != "" {
		q.Set("state", state)
	}

	var out sandboxListResponse
	if err := t.do(ctx, http.MethodGet, withQuery(sandboxesPath, q), nil, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to list sandboxes", err), nil
	}
	if out.Sandboxes == nil {
		out.Sandboxes = []Sandbox{}
	}
	return sandboxListOut.Result(out)
}

func (t *Tool) createSandbox(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	template, errRes := requireString(args, "Template")
	if errRes != nil {
		return errRes, nil
	}
	sizeSlug, errRes := requireString(args, "SizeSlug")
	if errRes != nil {
		return errRes, nil
	}

	body := createSandboxRequest{
		Template:              template,
		SizeSlug:              sizeSlug,
		EnvVars:               argStringMap(args, "EnvVars"),
		RestoreFromSnapshotID: argString(args, "RestoreFromSnapshotID"),
	}
	if v, ok := args["AllowInternetAccess"].(bool); ok {
		body.AllowInternetAccess = &v
	}
	if body.RestoreFromSnapshotID != "" && len(body.EnvVars) > 0 {
		return mcp.NewToolResultError("EnvVars must be empty with RestoreFromSnapshotID: the sandbox keeps the snapshot's environment"), nil
	}

	network := sandboxNetwork{
		AllowHosts: argStringSlice(args, "AllowHosts"),
		AllowIPs:   argStringSlice(args, "AllowIPs"),
		VPCUUID:    argString(args, "VPCUUID"),
		SubnetUUID: argString(args, "SubnetUUID"),
	}
	restricted := len(network.AllowHosts) > 0 || len(network.AllowIPs) > 0 || network.VPCUUID != ""
	if network.SubnetUUID != "" && network.VPCUUID == "" {
		return mcp.NewToolResultError("SubnetUUID requires VPCUUID"), nil
	}
	if restricted && body.AllowInternetAccess != nil && !*body.AllowInternetAccess {
		return mcp.NewToolResultError("AllowInternetAccess cannot be false when AllowHosts, AllowIPs, or VPCUUID is set"), nil
	}
	if restricted {
		body.Network = &network
	}

	body.WorkspaceID = argString(args, "WorkspaceID")
	body.IngressPorts = argIntSlice(args, "IngressPorts")
	body.Mounts = argObjectSlice(args, "Mounts")
	if agent, ok := args["Agent"].(map[string]any); ok && len(agent) > 0 {
		if harness, _ := agent["harness"].(string); strings.TrimSpace(harness) == "" {
			return mcp.NewToolResultError("Agent.harness is required when Agent is set"), nil
		}
		body.Agent = agent
	}
	if n, ok := argInt(args, "MaxTimeoutSeconds"); ok {
		if n < minTimeoutSeconds || n > maxTimeoutSeconds {
			return mcp.NewToolResultError(fmt.Sprintf("MaxTimeoutSeconds must be between %d and %d", minTimeoutSeconds, maxTimeoutSeconds)), nil
		}
		body.MaxTimeoutSeconds = n
	}
	if len(body.IngressPorts) > maxIngressPorts {
		return mcp.NewToolResultError(fmt.Sprintf("IngressPorts takes at most %d ports", maxIngressPorts)), nil
	}
	for _, p := range body.IngressPorts {
		if p < minIngressPort || p > maxIngressPort {
			return mcp.NewToolResultError(fmt.Sprintf("IngressPorts must be between %d and %d, got %d", minIngressPort, maxIngressPort, p)), nil
		}
	}
	if body.RestoreFromSnapshotID != "" && (body.Agent != nil || body.WorkspaceID != "" || len(body.Mounts) > 0) {
		return mcp.NewToolResultError("RestoreFromSnapshotID cannot be combined with Agent, WorkspaceID, or Mounts"), nil
	}
	if body.Agent != nil && (len(body.Mounts) > 0 || len(body.IngressPorts) > 0 || body.MaxTimeoutSeconds != 0) {
		return mcp.NewToolResultError("Agent cannot be combined with Mounts, IngressPorts, or MaxTimeoutSeconds; set the auto-delete timer with sandbox-update once the sandbox is running"), nil
	}

	var out sandboxResponse
	if err := t.do(ctx, http.MethodPost, sandboxesPath, body, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to create sandbox", err), nil
	}
	return sandboxOut.Result(out)
}

func (t *Tool) updateSandbox(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	id, errRes := requireString(args, "SandboxID")
	if errRes != nil {
		return errRes, nil
	}
	n, ok := argInt(args, "MaxTimeoutSeconds")
	if !ok {
		return mcp.NewToolResultError("MaxTimeoutSeconds is required"), nil
	}
	if n < minTimeoutSeconds || n > maxTimeoutSeconds {
		return mcp.NewToolResultError(fmt.Sprintf("MaxTimeoutSeconds must be between %d and %d", minTimeoutSeconds, maxTimeoutSeconds)), nil
	}

	var out sandboxResponse
	if err := t.do(ctx, http.MethodPatch, sandboxPath(id), updateSandboxRequest{MaxTimeoutSeconds: n}, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to update sandbox", err), nil
	}
	return sandboxOut.Result(out)
}

func (t *Tool) forkSandbox(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	id, errRes := requireString(args, "SandboxID")
	if errRes != nil {
		return errRes, nil
	}
	count := int64(1)
	if n, ok := argInt(args, "Count"); ok {
		count = n
	}
	if count < 1 || count > maxForkCount {
		return mcp.NewToolResultError(fmt.Sprintf("Count must be between 1 and %d", maxForkCount)), nil
	}

	var out forkResponse
	if err := t.doWithHeaders(ctx, http.MethodPost, sandboxPath(id, "fork"), idempotencyHeader(args), forkSandboxRequest{Count: count}, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to fork sandbox", err), nil
	}
	if out.Forks == nil {
		out.Forks = []ForkResult{}
	}
	return forkOut.Result(out)
}

func (t *Tool) rollbackSandbox(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	id, errRes := requireString(args, "SandboxID")
	if errRes != nil {
		return errRes, nil
	}
	snapshotID, errRes := requireString(args, "SnapshotID")
	if errRes != nil {
		return errRes, nil
	}

	var out sandboxResponse
	if err := t.doWithHeaders(ctx, http.MethodPost, sandboxPath(id, "rollback"), idempotencyHeader(args), rollbackSandboxRequest{SnapshotID: snapshotID}, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to roll back sandbox", err), nil
	}
	return sandboxOut.Result(out)
}

func (t *Tool) getIngressURL(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	id, errRes := requireString(args, "SandboxID")
	if errRes != nil {
		return errRes, nil
	}
	port, ok := argInt(args, "Port")
	if !ok {
		return mcp.NewToolResultError("Port is required"), nil
	}
	if port < minIngressPort || port > maxIngressPort {
		return mcp.NewToolResultError(fmt.Sprintf("Port must be between %d and %d", minIngressPort, maxIngressPort)), nil
	}

	q := url.Values{"port": {strconv.FormatInt(port, 10)}}
	var out ingressURLResponse
	if err := t.do(ctx, http.MethodGet, withQuery(sandboxPath(id, "ingress"), q), nil, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to get preview URL", err), nil
	}
	return ingressURLOut.Result(out)
}

func (t *Tool) getSandbox(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	id, errRes := requireString(req.GetArguments(), "SandboxID")
	if errRes != nil {
		return errRes, nil
	}

	var out sandboxResponse
	if err := t.do(ctx, http.MethodGet, sandboxPath(id), nil, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to get sandbox", err), nil
	}
	return sandboxOut.Result(out)
}

func (t *Tool) deleteSandbox(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	id, errRes := requireString(req.GetArguments(), "SandboxID")
	if errRes != nil {
		return errRes, nil
	}

	if err := t.do(ctx, http.MethodDelete, sandboxPath(id), nil, nil); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to delete sandbox", err), nil
	}
	return mcp.NewToolResultText(fmt.Sprintf("Sandbox %s deleted.", id)), nil
}

func (t *Tool) pauseSandbox(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return t.sandboxStateChange(ctx, req, "pause", "Failed to pause sandbox")
}

func (t *Tool) resumeSandbox(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return t.sandboxStateChange(ctx, req, "resume", "Failed to resume sandbox")
}

// sandboxStateChange posts to /v2/sandboxes/{id}/{action} and returns the
// sandbox in its new state.
func (t *Tool) sandboxStateChange(ctx context.Context, req mcp.CallToolRequest, action, failure string) (*mcp.CallToolResult, error) {
	id, errRes := requireString(req.GetArguments(), "SandboxID")
	if errRes != nil {
		return errRes, nil
	}

	var out sandboxResponse
	if err := t.do(ctx, http.MethodPost, sandboxPath(id, action), nil, &out); err != nil {
		return mcp.NewToolResultErrorFromErr(failure, err), nil
	}
	return sandboxOut.Result(out)
}

// sandboxTools returns the sandbox lifecycle tools.
func (t *Tool) sandboxTools() []server.ServerTool {
	return []server.ServerTool{
		{
			Handler: t.listSandboxes,
			Tool: mcp.NewTool("sandbox-list",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				sandboxListOut.Schema(),
				mcp.WithDescription("List sandboxes for the team. Keyset-paginated: pass next_page_token back as PageToken for the next page. Requires the sandbox:read scope."),
				mcp.WithNumber("PageSize", mcp.Description("Page size")),
				mcp.WithString("PageToken", mcp.Description("Opaque cursor from the previous response's next_page_token")),
				mcp.WithString("State", mcp.Description("Optional state filter: SANDBOX_STATE_RUNNING, SANDBOX_STATE_PAUSED, SANDBOX_STATE_CREATING")),
			),
		},
		{
			Handler: t.createSandbox,
			Tool: mcp.NewTool("sandbox-create",
				common.WithHints(common.HintsCreate),
				common.WithRisk(common.RiskMedium),
				sandboxOut.Schema(),
				mcp.WithDescription("Create a sandbox from a template, or restore one from a snapshot with RestoreFromSnapshotID. If the returned sandbox is in SANDBOX_STATE_CREATING, poll sandbox-get until it is SANDBOX_STATE_RUNNING. Network settings (AllowHosts, AllowIPs, VPCUUID, SubnetUUID) apply only at create time and cannot be changed later. Requires the sandbox:create scope."),
				mcp.WithString("Template", mcp.Required(), mcp.Description("Name of the template to create the sandbox from. Built-in templates include coding-base (use it when unsure), coding-claude-code and coding-codex; sandbox-template-list lists the team's own templates only.")),
				mcp.WithString("SizeSlug", mcp.Required(), mcp.Description("Size slug, e.g. mars-2vcpu-4gb (use it when unsure). It must be an enabled size. With RestoreFromSnapshotID, it must match the snapshot's source sandbox.")),
				mcp.WithBoolean("AllowInternetAccess", mcp.Description("Let the sandbox reach the internet. Unset or true with no network settings: unrestricted egress. False with no network settings: only the platform file-transfer host is reachable. Cannot be false when AllowHosts, AllowIPs, or VPCUUID is set.")),
				mcp.WithObject("EnvVars", mcp.Description("Environment variables for the sandbox, as a string-to-string object. Values are treated as secrets. Must be empty with RestoreFromSnapshotID.")),
				mcp.WithString("RestoreFromSnapshotID", mcp.Description("Start the sandbox from a SNAPSHOT_STATE_COMPLETE snapshot of your team. The sandbox resumes the captured memory and boot disk.")),
				mcp.WithArray("AllowHosts", mcp.Description("Domains allowed through a default-deny forward proxy, e.g. [\"api.github.com\", \"*.example.com\"]. No IPs, URLs, or host:port."), mcp.Items(map[string]any{"type": "string"})),
				mcp.WithArray("AllowIPs", mcp.Description("Exact IPv4 or IPv6 addresses allowed through the proxy. No CIDRs or hostnames."), mcp.Items(map[string]any{"type": "string"})),
				mcp.WithString("VPCUUID", mcp.Description("ID of a VPC in your team and the sandbox's region to route egress through")),
				mcp.WithString("SubnetUUID", mcp.Description("ID of a subnet within VPCUUID. Defaults to the VPC's default subnet. Requires VPCUUID.")),
				mcp.WithObject("Agent", mcp.Description("Start the sandbox with a managed coding agent, then talk to it with sandbox-agent-run. Uses the API's snake_case keys: harness (required: claude-code, opencode, codex, cursor, hermes, openhands, crewai, langgraph, or codex-agentapi), model (an inference catalog model ID, e.g. openai-gpt-oss-120b), secrets (e.g. {\"ANTHROPIC_API_KEY\": {\"value\": \"...\"}}), permissions (e.g. {\"default\": \"ask\"} to require approval for every tool call), system_prompt, skills ([{name, description, instructions}]), tools, and framework ({repo, repo_sha}, required for crewai and langgraph). Template must carry the agent: coding-<harness>, e.g. coding-claude-code for claude-code. Cannot be combined with RestoreFromSnapshotID, Mounts, IngressPorts, or MaxTimeoutSeconds; the agent gets the default preview ports, and the auto-delete timer is set afterwards with sandbox-update.")),
				mcp.WithString("WorkspaceID", mcp.Description("Attach a WORKSPACE_STATE_AVAILABLE persistent workspace (see sandbox-workspace-create). Its data outlives the sandbox.")),
				mcp.WithArray("IngressPorts", mcp.Description("Guest ports the sandbox may publish as preview URLs with sandbox-ingress-get. At most 5, each 1024-65535. Omit for the defaults 8642, 8080, 9090, 8000 and 9000. Fixed for the life of the sandbox. Cannot be combined with Agent."), mcp.Items(map[string]any{"type": "integer"})),
				mcp.WithArray("Mounts", mcp.Description("Spaces/S3 buckets to mount, at most 8: [{path, bucket, endpoint, access_key, secret_key, prefix, read_only}]. path must be below /workspace. The keys are stored outside the sandbox and never returned. Cannot be combined with Agent or RestoreFromSnapshotID."), mcp.Items(map[string]any{"type": "object"})),
				mcp.WithNumber("MaxTimeoutSeconds", mcp.Description("Delete the sandbox automatically this many seconds after it becomes ready, running or paused (60-86400). Omit for no limit. Change it later with sandbox-update. Cannot be combined with Agent: set it with sandbox-update once the sandbox is running.")),
			),
		},
		{
			Handler: t.updateSandbox,
			Tool: mcp.NewTool("sandbox-update",
				common.WithHints(common.HintsAction),
				common.WithRisk(common.RiskMedium),
				sandboxOut.Schema(),
				mcp.WithDescription("Set a running or paused sandbox's auto-delete timer: the sandbox is deleted MaxTimeoutSeconds from now (expires_at in the result). Works for sandboxes with an agent too. Requires the sandbox:update scope."),
				mcp.WithString("SandboxID", mcp.Required(), mcp.Description("The sandbox ID")),
				mcp.WithNumber("MaxTimeoutSeconds", mcp.Required(), mcp.Description("Seconds from now until the sandbox is deleted, 60-86400")),
			),
		},
		{
			Handler: t.forkSandbox,
			Tool: mcp.NewTool("sandbox-fork",
				common.WithHints(common.HintsCreate),
				common.WithRisk(common.RiskMedium),
				forkOut.Schema(),
				mcp.WithDescription("Start 1 to 4 new sandboxes from the current state of a ready or paused sandbox. Each entry in forks is a new sandbox or the error that stopped it. The forks start from a new snapshot (snapshot_id) that you own: delete it with sandbox-snapshot-delete when no longer needed. A sandbox with a workspace cannot be forked. Requires the sandbox:read, sandbox:update and sandbox:create scopes."),
				mcp.WithString("SandboxID", mcp.Required(), mcp.Description("The sandbox to fork")),
				mcp.WithNumber("Count", mcp.Description("How many forks to start, 1 to 4 (default 1)")),
				mcp.WithString("IdempotencyKey", mcp.Description("Optional key that makes a retry safe: within 24 hours, the same key and body return the first request's forks instead of forking again")),
			),
		},
		{
			Handler: t.rollbackSandbox,
			Tool: mcp.NewTool("sandbox-rollback",
				common.WithHints(common.HintsReplace),
				common.WithRisk(common.RiskHigh),
				sandboxOut.Schema(),
				mcp.WithDescription("Restore a ready or paused sandbox to one of its own SNAPSHOT_STATE_COMPLETE snapshots. The sandbox keeps its ID and is running afterwards. Its boot disk and memory are replaced, running commands end, and in-flight file transfers are cancelled. Destructive. A sandbox with a workspace cannot be rolled back. Requires the sandbox:update scope."),
				mcp.WithString("SandboxID", mcp.Required(), mcp.Description("The sandbox to roll back")),
				mcp.WithString("SnapshotID", mcp.Required(), mcp.Description("A complete snapshot taken from this sandbox (see sandbox-snapshot-list)")),
				mcp.WithString("IdempotencyKey", mcp.Description("Optional key that makes a retry safe: within 24 hours, the same key and body return the rolled-back sandbox instead of rolling back again")),
			),
		},
		{
			Handler: t.getIngressURL,
			Tool: mcp.NewTool("sandbox-ingress-get",
				common.WithHints(common.HintsToggle),
				common.WithRisk(common.RiskLow),
				ingressURLOut.Schema(),
				mcp.WithDescription("Get the HTTPS preview URL for one port of a running sandbox, publishing it on the first call; every call for the same port returns the same URL. Call again until state is INGRESS_URL_STATE_READY. The service must listen on 0.0.0.0 on that port. Requests to the URL need a DigitalOcean token with access to the sandbox as a Bearer header; it is not a public link. Requires the sandbox:read scope."),
				mcp.WithString("SandboxID", mcp.Required(), mcp.Description("The sandbox ID")),
				mcp.WithNumber("Port", mcp.Required(), mcp.Description("One of the sandbox's ingress_ports (see sandbox-get), e.g. 8080")),
			),
		},
		{
			Handler: t.getSandbox,
			Tool: mcp.NewTool("sandbox-get",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				sandboxOut.Schema(),
				mcp.WithDescription("Get one sandbox by ID, including its state and size. Requires the sandbox:read scope."),
				mcp.WithString("SandboxID", mcp.Required(), mcp.Description("The sandbox ID")),
			),
		},
		{
			Handler: t.deleteSandbox,
			Tool: mcp.NewTool("sandbox-delete",
				common.WithHints(common.HintsDelete),
				common.WithRisk(common.RiskHigh),
				mcp.WithDescription("Permanently delete a sandbox. Destructive. Requires the sandbox:delete scope."),
				mcp.WithString("SandboxID", mcp.Required(), mcp.Description("The sandbox ID to delete")),
			),
		},
		{
			Handler: t.pauseSandbox,
			Tool: mcp.NewTool("sandbox-pause",
				common.WithHints(common.HintsToggle),
				common.WithRisk(common.RiskLow),
				sandboxOut.Schema(),
				mcp.WithDescription("Pause a running sandbox. Requires the sandbox:update scope."),
				mcp.WithString("SandboxID", mcp.Required(), mcp.Description("The sandbox ID")),
			),
		},
		{
			Handler: t.resumeSandbox,
			Tool: mcp.NewTool("sandbox-resume",
				common.WithHints(common.HintsToggle),
				common.WithRisk(common.RiskLow),
				sandboxOut.Schema(),
				mcp.WithDescription("Resume a paused sandbox. Requires the sandbox:update scope."),
				mcp.WithString("SandboxID", mcp.Required(), mcp.Description("The sandbox ID")),
			),
		},
	}
}

// ---- Snapshots ----

func (t *Tool) createSnapshot(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	id, errRes := requireString(args, "SandboxID")
	if errRes != nil {
		return errRes, nil
	}

	body := createSnapshotRequest{
		Name: argString(args, "Name"),
		TTL:  argString(args, "TTL"),
	}
	var out snapshotResponse
	if err := t.do(ctx, http.MethodPost, sandboxPath(id, "snapshots"), body, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to create snapshot", err), nil
	}
	return snapshotOut.Result(out)
}

func (t *Tool) listSnapshots(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	q := pageQuery(args)
	if id := argString(args, "SandboxID"); id != "" {
		q.Set("sandbox_id", id)
	}

	var out snapshotListResponse
	if err := t.do(ctx, http.MethodGet, withQuery(sandboxPath("snapshots"), q), nil, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to list snapshots", err), nil
	}
	if out.Snapshots == nil {
		out.Snapshots = []Snapshot{}
	}
	return snapshotListOut.Result(out)
}

func (t *Tool) getSnapshot(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	id, errRes := requireString(req.GetArguments(), "SnapshotID")
	if errRes != nil {
		return errRes, nil
	}

	var out snapshotResponse
	if err := t.do(ctx, http.MethodGet, sandboxPath("snapshots", id), nil, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to get snapshot", err), nil
	}
	return snapshotOut.Result(out)
}

func (t *Tool) deleteSnapshot(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	id, errRes := requireString(req.GetArguments(), "SnapshotID")
	if errRes != nil {
		return errRes, nil
	}

	if err := t.do(ctx, http.MethodDelete, sandboxPath("snapshots", id), nil, nil); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to delete snapshot", err), nil
	}
	return mcp.NewToolResultText(fmt.Sprintf("Snapshot %s deleted.", id)), nil
}

// snapshotTools returns the snapshot tools.
func (t *Tool) snapshotTools() []server.ServerTool {
	return []server.ServerTool{
		{
			Handler: t.createSnapshot,
			Tool: mcp.NewTool("sandbox-snapshot-create",
				common.WithHints(common.HintsCreate),
				common.WithRisk(common.RiskMedium),
				snapshotOut.Schema(),
				mcp.WithDescription("Snapshot a running or paused sandbox. The snapshot captures the boot disk and memory, not the workspace data disk. Returns 202 with the snapshot in SNAPSHOT_STATE_CREATING; poll sandbox-snapshot-get until it is SNAPSHOT_STATE_COMPLETE or SNAPSHOT_STATE_FAILED. Pass a complete snapshot to sandbox-create as RestoreFromSnapshotID. Requires the sandbox:update scope."),
				mcp.WithString("SandboxID", mcp.Required(), mcp.Description("The sandbox to snapshot")),
				mcp.WithString("Name", mcp.Description("Optional snapshot name: 1 to 63 lowercase letters, digits and hyphens")),
				mcp.WithString("TTL", mcp.Description("Optional time to keep the snapshot, e.g. 168h. Omit for the platform default.")),
			),
		},
		{
			Handler: t.listSnapshots,
			Tool: mcp.NewTool("sandbox-snapshot-list",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				snapshotListOut.Schema(),
				mcp.WithDescription("List sandbox snapshots, optionally filtered to one sandbox. Keyset-paginated. Requires the sandbox:read scope."),
				mcp.WithString("SandboxID", mcp.Description("Only list snapshots of this sandbox")),
				mcp.WithNumber("PageSize", mcp.Description("Page size")),
				mcp.WithString("PageToken", mcp.Description("Opaque cursor from the previous response's next_page_token")),
			),
		},
		{
			Handler: t.getSnapshot,
			Tool: mcp.NewTool("sandbox-snapshot-get",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				snapshotOut.Schema(),
				mcp.WithDescription("Get one sandbox snapshot by ID, including its state and size. Requires the sandbox:read scope."),
				mcp.WithString("SnapshotID", mcp.Required(), mcp.Description("The snapshot ID")),
			),
		},
		{
			Handler: t.deleteSnapshot,
			Tool: mcp.NewTool("sandbox-snapshot-delete",
				common.WithHints(common.HintsDelete),
				common.WithRisk(common.RiskMedium),
				mcp.WithDescription("Permanently delete a sandbox snapshot. Destructive. Requires the sandbox:update scope."),
				mcp.WithString("SnapshotID", mcp.Required(), mcp.Description("The snapshot ID to delete")),
			),
		},
	}
}
