package droplet

import (
	"context"
	"fmt"
	"sort"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"mcp-digitalocean/pkg/registry/common"
)

// Resource tools for the droplet package: the per-droplet collection and
// deletion-impact reads exposed by godo's DropletsService (snapshots, backups,
// actions, backup policies, associated resources). Handlers live on
// DropletTool and are registered via resourceTools, appended by Tools(), so
// the package keeps a single tool type per godo service.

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

// listBackupPolicies lists the backup policy currently applied to every
// droplet. The API returns a droplet-ID-keyed map; it is flattened into a
// stable, ordered list so the payload reflects cleanly into a schema.
func (d *DropletTool) listBackupPolicies(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	opt := paginationOpts(req.GetArguments(), defaultListPage, defaultListPerPage)

	client, err := d.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	policies, _, err := client.Droplets.ListBackupPolicies(ctx, opt)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}

	entries := make([]dropletBackupPolicyEntry, 0, len(policies))
	for dropletID, policy := range policies {
		entries = append(entries, dropletBackupPolicyEntry{DropletID: dropletID, Policy: policy})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].DropletID < entries[j].DropletID })

	return backupPoliciesOut.Result(entries)
}

// listSupportedBackupPolicies lists the backup policies the account can use.
func (d *DropletTool) listSupportedBackupPolicies(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	client, err := d.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	policies, _, err := client.Droplets.ListSupportedBackupPolicies(ctx)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}

	return supportedBackupPoliciesOut.Result(policies)
}

// listAssociatedResourcesForDeletion lists the billable resources that would
// be destroyed alongside a droplet.
func (d *DropletTool) listAssociatedResourcesForDeletion(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	dropletID, err := requiredPositiveInt(req.GetArguments(), "ID")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	client, err := d.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	resources, _, err := client.Droplets.ListAssociatedResourcesForDeletion(ctx, dropletID)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}

	return associatedResourcesOut.Result(resources)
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
		{
			Handler: d.listBackupPolicies,
			Tool: mcp.NewTool("droplet-list-backup-policies",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				backupPoliciesOut.Schema(),
				mcp.WithDescription("List the backup policy currently applied to each droplet. Supports pagination."),
				mcp.WithNumber("Page", mcp.DefaultNumber(defaultListPage), mcp.Description("Page number")),
				mcp.WithNumber("PerPage", mcp.DefaultNumber(defaultListPerPage), mcp.Description("Items per page (max 200)")),
			),
		},
		{
			Handler: d.listSupportedBackupPolicies,
			Tool: mcp.NewTool("droplet-list-supported-backup-policies",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				supportedBackupPoliciesOut.Schema(),
				mcp.WithDescription("List the backup policies available to the account."),
			),
		},
		{
			Handler: d.listAssociatedResourcesForDeletion,
			Tool: mcp.NewTool("droplet-list-associated-resources",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				associatedResourcesOut.Schema(),
				mcp.WithDescription("List the billable resources that would be destroyed if the droplet is deleted."),
				mcp.WithNumber("ID", mcp.Required(), mcp.Description("ID of the droplet")),
			),
		},
	}
}
