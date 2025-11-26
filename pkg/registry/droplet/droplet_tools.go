package droplet

import (
	"context"
	"fmt"
	"strings"

	"github.com/digitalocean/godo"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"mcp-digitalocean/pkg/registry/common"
)

// DropletTool provides droplet management tools
type DropletTool struct {
	client func(ctx context.Context) (*godo.Client, error)
}

// NewDropletTool creates a new droplet tool
func NewDropletTool(client func(ctx context.Context) (*godo.Client, error)) *DropletTool {
	return &DropletTool{
		client: client,
	}
}

const (
	defaultDropletKernelsPage    = 1
	defaultDropletKernelsPerPage = 100
)

// CreateDroplet creates a new droplet
func (d *DropletTool) createDroplet(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	dropletName, err := requiredString(args, "Name")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	size, err := requiredString(args, "Size")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	region, err := requiredString(args, "Region")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	gpuPartitionMode := strings.TrimSpace(stringArg(args, "GPUPartitionMode"))
	if gpuPartitionMode != "" && gpuPartitionMode != godo.GPUPartitionModeSPXNPS1 && gpuPartitionMode != godo.GPUPartitionModeDPXNPS2 {
		return mcp.NewToolResultError(fmt.Sprintf("GPUPartitionMode must be %s or %s", godo.GPUPartitionModeSPXNPS1, godo.GPUPartitionModeDPXNPS2)), nil
	}

	image, err := parseDropletCreateImage(args)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	sshKeys, err := parseSSHKeys(args["SSHKeys"])
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	tags, err := parseTags(args["Tags"])
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	volumes, err := parseVolumes(args["Volumes"])
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	withDropletAgent, err := optionalBool(args, "WithDropletAgent")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	publicNetworking, err := optionalBool(args, "PublicNetworking")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	backupPolicy, err := parseBackupPolicy(args["BackupPolicy"])
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	// Create the droplet
	dropletCreateRequest := &godo.DropletCreateRequest{
		Name:              dropletName,
		Size:              size,
		Image:             image,
		Region:            region,
		Backups:           boolArg(args, "Backup"),
		IPv6:              boolArg(args, "IPv6"),
		PrivateNetworking: boolArg(args, "PrivateNetworking"),
		Monitoring:        boolArg(args, "Monitoring"),
		UserData:          stringArg(args, "UserData"),
		Volumes:           volumes,
		SSHKeys:           sshKeys,
		Tags:              tags,
		VPCUUID:           stringArg(args, "VPCUUID"),
		SubnetUUID:        stringArg(args, "SubnetUUID"),
		WithDropletAgent:  withDropletAgent,
		BackupPolicy:      backupPolicy,
		PublicNetworking:  publicNetworking,
		GPUPartitionMode:  gpuPartitionMode,
	}

	client, err := d.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	droplet, _, err := client.Droplets.Create(ctx, dropletCreateRequest)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("droplet create", err), nil
	}
	return dropletOut.Result(droplet)
}

// deleteDroplet deletes a droplet
func (d *DropletTool) deleteDroplet(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	dropletID, err := requiredPositiveInt(req.GetArguments(), "ID")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	client, err := d.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	_, err = client.Droplets.Delete(ctx, dropletID)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}
	return mcp.NewToolResultText("Droplet deleted successfully"), nil
}

// getDropletNeighbors gets a droplet's neighbors
func (d *DropletTool) getDropletNeighbors(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	dropletID, err := requiredPositiveInt(req.GetArguments(), "ID")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	client, err := d.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	neighbors, _, err := client.Droplets.Neighbors(ctx, dropletID)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}

	return neighborsOut.Result(neighbors)
}

// enablePrivateNetworking enables private networking on a droplet
func (d *DropletTool) enablePrivateNetworking(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	dropletID, err := requiredPositiveInt(req.GetArguments(), "ID")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	client, err := d.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	action, _, err := client.DropletActions.EnablePrivateNetworking(ctx, dropletID)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}

	return actionOut.Result(action)
}

// getDropletKernels gets available kernels for a droplet
func (d *DropletTool) getDropletKernels(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	dropletID, err := requiredPositiveInt(args, "ID")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	opt := paginationOpts(args, defaultDropletKernelsPage, defaultDropletKernelsPerPage)

	client, err := d.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	kernels, _, err := client.Droplets.Kernels(ctx, dropletID, opt)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}

	return kernelsOut.Result(kernels)
}

// getDropletByID retrieves a droplet by its numeric ID.
func (d *DropletTool) getDropletByID(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	id, err := requiredPositiveInt(req.GetArguments(), "ID")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	client, err := d.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	droplet, _, err := client.Droplets.Get(ctx, id)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}
	return dropletOut.Result(droplet)
}

// getDropletBackupPolicy returns the backup policy for a droplet.
func (d *DropletTool) getDropletBackupPolicy(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	id, err := requiredPositiveInt(req.GetArguments(), "ID")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	client, err := d.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	policy, _, err := client.Droplets.GetBackupPolicy(ctx, id)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}

	return backupPolicyOut.Result(policy)
}

func (d *DropletTool) getDropletActionByID(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	dropletID, err := requiredPositiveInt(args, "DropletID")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	actionID, err := requiredPositiveInt(args, "ActionID")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	client, err := d.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	action, _, err := client.DropletActions.Get(ctx, dropletID, actionID)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}
	return actionOut.Result(action)
}

// getDroplets lists all droplets for a user
func (d *DropletTool) getDroplets(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	opt := paginationOpts(req.GetArguments(), defaultListPage, defaultListPerPage)

	client, err := d.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	droplets, _, err := client.Droplets.List(ctx, opt)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}

	summaries := make([]dropletSummary, len(droplets))
	for i, droplet := range droplets {
		summaries[i] = newDropletSummary(droplet)
	}

	return dropletSummariesOut.Result(summaries)
}

// createMultipleDroplets creates multiple droplets with a shared configuration.
func (d *DropletTool) createMultipleDroplets(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	names, err := parseStringArray(args["Names"], "Names")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	size, err := requiredString(args, "Size")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	region, err := requiredString(args, "Region")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	image, err := parseDropletCreateImage(args)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	sshKeys, err := parseSSHKeys(args["SSHKeys"])
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	tags, err := parseTags(args["Tags"])
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	createRequest := &godo.DropletMultiCreateRequest{
		Names:             names,
		Region:            region,
		Size:              size,
		Image:             image,
		SSHKeys:           sshKeys,
		Backups:           boolArg(args, "Backup"),
		IPv6:              boolArg(args, "IPv6"),
		PrivateNetworking: boolArg(args, "PrivateNetworking"),
		Monitoring:        boolArg(args, "Monitoring"),
		UserData:          stringArg(args, "UserData"),
		Tags:              tags,
		VPCUUID:           stringArg(args, "VPCUUID"),
	}

	client, err := d.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	droplets, _, err := client.Droplets.CreateMultiple(ctx, createRequest)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("droplet create-multiple", err), nil
	}
	return dropletsOut.Result(droplets)
}

// deleteDropletsByTag deletes every droplet matching a tag.
func (d *DropletTool) deleteDropletsByTag(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	tag, err := requiredString(req.GetArguments(), "Tag")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	client, err := d.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	_, err = client.Droplets.DeleteByTag(ctx, tag)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}
	return mcp.NewToolResultText(fmt.Sprintf("Droplets with tag %q deleted successfully", tag)), nil
}

// listDropletsWithGPUs lists droplets that have GPUs attached.
func (d *DropletTool) listDropletsWithGPUs(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	opt := paginationOpts(req.GetArguments(), defaultListPage, defaultListPerPage)

	client, err := d.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	droplets, _, err := client.Droplets.ListWithGPUs(ctx, opt)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}

	summaries := make([]dropletSummary, len(droplets))
	for i, droplet := range droplets {
		summaries[i] = newDropletSummary(droplet)
	}

	return dropletSummariesOut.Result(summaries)
}

// listDropletsByName lists droplets filtered by exact name.
func (d *DropletTool) listDropletsByName(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	name, err := requiredString(args, "Name")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	opt := paginationOpts(args, defaultListPage, defaultListPerPage)

	client, err := d.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	droplets, _, err := client.Droplets.ListByName(ctx, name, opt)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}

	summaries := make([]dropletSummary, len(droplets))
	for i, droplet := range droplets {
		summaries[i] = newDropletSummary(droplet)
	}

	return dropletSummariesOut.Result(summaries)
}

// listDropletsByTag lists droplets filtered by tag.
func (d *DropletTool) listDropletsByTag(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	tag, err := requiredString(args, "Tag")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	opt := paginationOpts(args, defaultListPage, defaultListPerPage)

	client, err := d.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	droplets, _, err := client.Droplets.ListByTag(ctx, tag, opt)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}

	summaries := make([]dropletSummary, len(droplets))
	for i, droplet := range droplets {
		summaries[i] = newDropletSummary(droplet)
	}

	return dropletSummariesOut.Result(summaries)
}

func (d *DropletTool) Tools() []server.ServerTool {
	tools := []server.ServerTool{
		{
			Handler: d.createDroplet,
			Tool: mcp.NewTool("droplet-create",
				common.WithHints(common.HintsCreate),
				common.WithRisk(common.RiskHigh),
				dropletOut.Schema(),
				mcp.WithDescription("Create a new droplet. Supports standard distribution images via ImageID and 1-click marketplace app images via ImageSlug. Exactly one of ImageID or ImageSlug must be provided."),
				mcp.WithString("Name", mcp.Required(), mcp.Description("Name of the droplet")),
				mcp.WithString("Size", mcp.Required(), mcp.Description("Slug of the droplet size (e.g., s-1vcpu-1gb)")),
				mcp.WithNumber("ImageID", mcp.Description("Numeric ID of the image to use. Mutually exclusive with ImageSlug.")),
				mcp.WithString("ImageSlug", mcp.Description("Slug of the image to use (e.g., ubuntu-22-04-x64, wordpress-20-04). Use this for 1-click marketplace app images; slugs can be discovered via the marketplace-1-click-list tool. Mutually exclusive with ImageID.")),
				mcp.WithString("Region", mcp.Required(), mcp.Description("Slug of the region (e.g., nyc3)")),
				mcp.WithBoolean("Backup", mcp.DefaultBool(false), mcp.Description("Whether to enable backups")),
				mcp.WithBoolean("IPv6", mcp.DefaultBool(false), mcp.Description("Whether to enable IPv6 networking")),
				mcp.WithBoolean("PrivateNetworking", mcp.DefaultBool(false), mcp.Description("Whether to enable legacy private networking (deprecated; prefer VPCUUID)")),
				mcp.WithBoolean("Monitoring", mcp.DefaultBool(false), mcp.Description("Whether to enable monitoring")),
				mcp.WithString("UserData", mcp.Description("Cloud-init user data script or configuration to run on first boot")),
				mcp.WithArray("Volumes", mcp.Description("Array of block storage volume IDs to attach to the droplet"), mcp.Items(map[string]any{"type": "string"})),
				mcp.WithArray("SSHKeys", mcp.Description("Array of SSH key IDs (e.g., \"12345\") or fingerprints (e.g., \"aa:bb:...\") to add to the droplet"), mcp.Items(map[string]any{"type": "string"})),
				mcp.WithArray("Tags", mcp.Description("Array of tag names to apply to the droplet"), mcp.Items(map[string]any{"type": "string"})),
				mcp.WithString("VPCUUID", mcp.Description("UUID of the VPC to create the droplet in")),
				mcp.WithString("SubnetUUID", mcp.Description("UUID of the subnet to create the droplet in")),
				mcp.WithBoolean("WithDropletAgent", mcp.Description("Whether to install the DigitalOcean agent for monitoring")),
				mcp.WithObject("BackupPolicy", mcp.Description("Backup policy configuration when Backup is enabled"),
					mcp.Properties(map[string]any{
						"plan":    map[string]any{"type": "string", "description": "Backup plan frequency (e.g., daily, weekly)"},
						"weekday": map[string]any{"type": "string", "description": "Day of week for weekly backups (e.g., SUN, MON, TUE, WED, THU, FRI, SAT)"},
						"hour":    map[string]any{"type": "integer", "description": "Hour of day (UTC, 0-23) to start the backup window"},
					})),
				mcp.WithBoolean("PublicNetworking", mcp.Description("Whether to enable public networking (set to false for private-only droplets)")),
				mcp.WithString("GPUPartitionMode", mcp.Enum(godo.GPUPartitionModeSPXNPS1, godo.GPUPartitionModeDPXNPS2), mcp.Description("GPU partition mode for GPU droplets (omit for full GPU)")),
			),
		},
		{
			Handler: d.deleteDroplet,
			Tool: mcp.NewTool("droplet-delete",
				common.WithHints(common.HintsDelete),
				common.WithRisk(common.RiskHigh),
				mcp.WithDescription("Delete a droplet"),
				mcp.WithNumber("ID", mcp.Required(), mcp.Description("ID of the droplet to delete")),
			),
		},
		{
			Handler: d.enablePrivateNetworking,
			Tool: mcp.NewTool("droplet-enable-private-net",
				common.WithHints(common.HintsToggle),
				common.WithRisk(common.RiskLow),
				actionOut.Schema(),
				mcp.WithDescription("Enable private networking on a droplet"),
				mcp.WithNumber("ID", mcp.Required(), mcp.Description("ID of the droplet")),
			),
		},
		{
			Handler: d.getDropletKernels,
			Tool: mcp.NewTool("droplet-kernels",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				kernelsOut.Schema(),
				mcp.WithDescription("Get available kernels for a droplet. Supports pagination."),
				mcp.WithNumber("ID", mcp.Required(), mcp.Description("ID of the droplet")),
				mcp.WithNumber("Page", mcp.DefaultNumber(defaultDropletKernelsPage), mcp.Description("Page number")),
				mcp.WithNumber("PerPage", mcp.DefaultNumber(defaultDropletKernelsPerPage), mcp.Description("Items per page (max 200)")),
			),
		},
		{
			Handler: d.getDropletByID,
			Tool: mcp.NewTool("droplet-get",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				dropletOut.Schema(),
				mcp.WithDescription("Get a droplet by its ID"),
				mcp.WithNumber("ID", mcp.Required(), mcp.Description("Droplet ID")),
			),
		},
		{
			Handler: d.getDropletBackupPolicy,
			Tool: mcp.NewTool("droplet-backup-policy",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				backupPolicyOut.Schema(),
				mcp.WithDescription("Get a droplet's backup policy"),
				mcp.WithNumber("ID", mcp.Required(), mcp.Description("Droplet ID")),
			),
		},
		{
			Handler: d.getDropletActionByID,
			Tool: mcp.NewTool("droplet-action",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				actionOut.Schema(),
				mcp.WithDescription("Get a droplet action by droplet ID and action ID"),
				mcp.WithNumber("DropletID", mcp.Required(), mcp.Description("Droplet ID")),
				mcp.WithNumber("ActionID", mcp.Required(), mcp.Description("Action ID")),
			),
		},
		{
			Handler: d.getDroplets,
			Tool: mcp.NewTool("droplet-list",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				dropletSummariesOut.Schema(),
				mcp.WithDescription("List all droplets for the user. Supports pagination."),
				mcp.WithNumber("Page", mcp.DefaultNumber(defaultListPage), mcp.Description("Page number")),
				mcp.WithNumber("PerPage", mcp.DefaultNumber(defaultListPerPage), mcp.Description("Items per page (max 200)")),
			),
		},
		{
			Handler: d.getDropletNeighbors,
			Tool: mcp.NewTool("droplet-neighbors",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				neighborsOut.Schema(),
				mcp.WithDescription("List a droplet's neighbors (droplets on the same physical host)"),
				mcp.WithNumber("ID", mcp.Required(), mcp.Description("ID of the droplet")),
			),
		},
		{
			Handler: d.createMultipleDroplets,
			Tool: mcp.NewTool("droplet-create-multiple",
				common.WithHints(common.HintsCreate),
				common.WithRisk(common.RiskHigh),
				dropletsOut.Schema(),
				mcp.WithDescription("Create multiple droplets with a shared configuration. Exactly one of ImageID or ImageSlug must be provided."),
				mcp.WithArray("Names", mcp.Required(), mcp.Description("Array of names for the droplets"), mcp.Items(map[string]any{"type": "string"})),
				mcp.WithString("Size", mcp.Required(), mcp.Description("Slug of the droplet size (e.g., s-1vcpu-1gb)")),
				mcp.WithNumber("ImageID", mcp.Description("Numeric ID of the image to use. Mutually exclusive with ImageSlug.")),
				mcp.WithString("ImageSlug", mcp.Description("Slug of the image to use (e.g., ubuntu-22-04-x64, wordpress-20-04). Mutually exclusive with ImageID.")),
				mcp.WithString("Region", mcp.Required(), mcp.Description("Slug of the region (e.g., nyc3)")),
				mcp.WithBoolean("Backup", mcp.DefaultBool(false), mcp.Description("Whether to enable backups")),
				mcp.WithBoolean("IPv6", mcp.DefaultBool(false), mcp.Description("Whether to enable IPv6 networking")),
				mcp.WithBoolean("PrivateNetworking", mcp.DefaultBool(false), mcp.Description("Whether to enable legacy private networking (deprecated; prefer VPCUUID)")),
				mcp.WithBoolean("Monitoring", mcp.DefaultBool(false), mcp.Description("Whether to enable monitoring")),
				mcp.WithString("UserData", mcp.Description("Cloud-init user data script or configuration to run on first boot")),
				mcp.WithArray("SSHKeys", mcp.Description("Array of SSH key IDs (e.g., \"12345\") or fingerprints (e.g., \"aa:bb:...\") to add to the droplets"), mcp.Items(map[string]any{"type": "string"})),
				mcp.WithArray("Tags", mcp.Description("Array of tag names to apply to the droplets"), mcp.Items(map[string]any{"type": "string"})),
				mcp.WithString("VPCUUID", mcp.Description("UUID of the VPC to create the droplets in")),
			),
		},
		{
			Handler: d.deleteDropletsByTag,
			Tool: mcp.NewTool("droplet-delete-by-tag",
				common.WithHints(common.HintsDelete),
				common.WithRisk(common.RiskHigh),
				mcp.WithDescription("Delete every droplet matching a tag"),
				mcp.WithString("Tag", mcp.Required(), mcp.Description("Tag of the droplets to delete")),
			),
		},
		{
			Handler: d.listDropletsWithGPUs,
			Tool: mcp.NewTool("droplet-list-gpus",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				dropletSummariesOut.Schema(),
				mcp.WithDescription("List all droplets with GPUs. Supports pagination."),
				mcp.WithNumber("Page", mcp.DefaultNumber(defaultListPage), mcp.Description("Page number")),
				mcp.WithNumber("PerPage", mcp.DefaultNumber(defaultListPerPage), mcp.Description("Items per page (max 200)")),
			),
		},
		{
			Handler: d.listDropletsByName,
			Tool: mcp.NewTool("droplet-list-by-name",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				dropletSummariesOut.Schema(),
				mcp.WithDescription("List droplets filtered by exact name. Supports pagination."),
				mcp.WithString("Name", mcp.Required(), mcp.Description("Exact name to filter by")),
				mcp.WithNumber("Page", mcp.DefaultNumber(defaultListPage), mcp.Description("Page number")),
				mcp.WithNumber("PerPage", mcp.DefaultNumber(defaultListPerPage), mcp.Description("Items per page (max 200)")),
			),
		},
		{
			Handler: d.listDropletsByTag,
			Tool: mcp.NewTool("droplet-list-by-tag",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				dropletSummariesOut.Schema(),
				mcp.WithDescription("List droplets filtered by tag. Supports pagination."),
				mcp.WithString("Tag", mcp.Required(), mcp.Description("Tag name to filter by")),
				mcp.WithNumber("Page", mcp.DefaultNumber(defaultListPage), mcp.Description("Page number")),
				mcp.WithNumber("PerPage", mcp.DefaultNumber(defaultListPerPage), mcp.Description("Items per page (max 200)")),
			),
		},
	}
	return append(tools, d.resourceTools()...)
}
