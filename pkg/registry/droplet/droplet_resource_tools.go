package droplet

import (
	"context"
	"fmt"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"mcp-digitalocean/pkg/registry/common"
)

// Resource tools for the droplet package: the per-droplet collection reads
// exposed by godo's DropletsService (snapshots, backups, actions). Handlers
// live on DropletTool and are registered via resourceTools, appended by
// Tools(), so the package keeps a single tool type per godo service.

// listDropletSnapshots lists snapshots taken of a droplet.
func (d *DropletTool) listDropletSnapshots(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	dropletID, err := requiredPositiveInt(args, "ID")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	opt := paginationOpts(args, defaultListPage, defaultListPerPage)

	client, err := d.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	snapshots, _, err := client.Droplets.Snapshots(ctx, dropletID, opt)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}

	summaries := make([]imageSummary, len(snapshots))
	for i, snapshot := range snapshots {
		summaries[i] = newImageSummary(snapshot)
	}

	return snapshotsOut.Result(summaries)
}

// listDropletBackups lists backups of a droplet.
func (d *DropletTool) listDropletBackups(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	dropletID, err := requiredPositiveInt(args, "ID")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	opt := paginationOpts(args, defaultListPage, defaultListPerPage)

	client, err := d.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	backups, _, err := client.Droplets.Backups(ctx, dropletID, opt)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}

	summaries := make([]imageSummary, len(backups))
	for i, backup := range backups {
		summaries[i] = newImageSummary(backup)
	}

	return backupsOut.Result(summaries)
}

// listDropletActions lists the actions that have been executed on a droplet.
func (d *DropletTool) listDropletActions(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	dropletID, err := requiredPositiveInt(args, "ID")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	opt := paginationOpts(args, defaultListPage, defaultListPerPage)

	client, err := d.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	actions, _, err := client.Droplets.Actions(ctx, dropletID, opt)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}

	return actionsOut.Result(actions)
}

// resourceTools returns the resource collection tools registered by this
// package; Tools() appends them.
func (d *DropletTool) resourceTools() []server.ServerTool {
	return []server.ServerTool{
		{
			Handler: d.listDropletSnapshots,
			Tool: mcp.NewTool("droplet-snapshots",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				snapshotsOut.Schema(),
				mcp.WithDescription("List snapshots taken of a droplet. Supports pagination."),
				mcp.WithNumber("ID", mcp.Required(), mcp.Description("ID of the droplet")),
				mcp.WithNumber("Page", mcp.DefaultNumber(defaultListPage), mcp.Description("Page number")),
				mcp.WithNumber("PerPage", mcp.DefaultNumber(defaultListPerPage), mcp.Description("Items per page (max 200)")),
			),
		},
		{
			Handler: d.listDropletBackups,
			Tool: mcp.NewTool("droplet-backups",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				backupsOut.Schema(),
				mcp.WithDescription("List backups of a droplet. Supports pagination."),
				mcp.WithNumber("ID", mcp.Required(), mcp.Description("ID of the droplet")),
				mcp.WithNumber("Page", mcp.DefaultNumber(defaultListPage), mcp.Description("Page number")),
				mcp.WithNumber("PerPage", mcp.DefaultNumber(defaultListPerPage), mcp.Description("Items per page (max 200)")),
			),
		},
		{
			Handler: d.listDropletActions,
			Tool: mcp.NewTool("droplet-actions-list",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				actionsOut.Schema(),
				mcp.WithDescription("List all actions that have been executed on a droplet. Supports pagination."),
				mcp.WithNumber("ID", mcp.Required(), mcp.Description("ID of the droplet")),
				mcp.WithNumber("Page", mcp.DefaultNumber(defaultListPage), mcp.Description("Page number")),
				mcp.WithNumber("PerPage", mcp.DefaultNumber(defaultListPerPage), mcp.Description("Items per page (max 200)")),
			),
		},
	}
}
