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

const (
	defaultImagesPageSize = 50
	defaultImagesPage     = 1
)

// ImageTool provides tool-based handlers for DigitalOcean images.
type ImageTool struct {
	client func(ctx context.Context) (*godo.Client, error)
}

// NewImageTool creates a new ImageTool instance.
func NewImageTool(client func(ctx context.Context) (*godo.Client, error)) *ImageTool {
	return &ImageTool{client: client}
}

// listImages lists images with pagination and optional type filtering.
func (i *ImageTool) listImages(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	opt := paginationOpts(args, defaultImagesPage, defaultImagesPageSize)
	imageType := stringArg(args, "Type")

	if imageType != "" && imageType != "distribution" && imageType != "application" && imageType != "user" {
		return mcp.NewToolResultError("Type must be one of: distribution, application, user"), nil
	}

	client, err := i.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	var images []godo.Image
	var apiErr error

	// Dispatch based on requested image type
	switch imageType {
	case "distribution":
		images, _, apiErr = client.Images.ListDistribution(ctx, opt)
	case "application":
		images, _, apiErr = client.Images.ListApplication(ctx, opt)
	case "user":
		images, _, apiErr = client.Images.ListUser(ctx, opt)
	default:
		// Default to listing all if unspecified
		images, _, apiErr = client.Images.List(ctx, opt)
	}

	if apiErr != nil {
		return mcp.NewToolResultErrorFromErr("api error", apiErr), nil
	}

	summaries := make([]imageSummary, len(images))
	for idx, image := range images {
		summaries[idx] = newImageSummary(image)
	}

	return imageSummariesOut.Result(summaries)
}

// getImageByID retrieves a specific image by its numeric ID.
func (i *ImageTool) getImageByID(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	id, err := requiredPositiveInt(req.GetArguments(), "ID")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	client, err := i.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	image, _, err := client.Images.GetByID(ctx, id)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}

	return imageOut.Result(image)
}

// createImage creates a new custom image from a URL.
func (i *ImageTool) createImage(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	name, err := requiredString(args, "Name")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	url, err := requiredString(args, "Url")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	region, err := requiredString(args, "Region")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	tags, err := parseTags(args["Tags"])
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	createRequest := &godo.CustomImageCreateRequest{
		Name:         name,
		Url:          url,
		Region:       region,
		Distribution: stringArg(args, "Distribution"),
		Description:  stringArg(args, "Description"),
		Tags:         tags,
	}

	client, err := i.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	image, _, err := client.Images.Create(ctx, createRequest)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}

	return imageOut.Result(image)
}

// updateImage updates an image's name, distribution, or description.
func (i *ImageTool) updateImage(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	id, err := requiredPositiveInt(args, "ID")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	name := strings.TrimSpace(stringArg(args, "Name"))
	distribution := strings.TrimSpace(stringArg(args, "Distribution"))
	description := strings.TrimSpace(stringArg(args, "Description"))
	if name == "" && distribution == "" && description == "" {
		return mcp.NewToolResultError("at least one of Name, Distribution, or Description must be provided"), nil
	}

	client, err := i.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	updateReq := &godo.ImageUpdateRequest{
		Name:         name,
		Distribution: distribution,
		Description:  description,
	}

	image, _, err := client.Images.Update(ctx, id, updateReq)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}

	return imageOut.Result(image)
}

// deleteImage deletes an image/snapshot by its numeric ID.
func (i *ImageTool) deleteImage(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	id, err := requiredPositiveInt(req.GetArguments(), "ID")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	client, err := i.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	_, err = client.Images.Delete(ctx, id)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}

	return mcp.NewToolResultText("Image deleted successfully"), nil
}

// Tools returns the list of server tools for images.
func (i *ImageTool) Tools() []server.ServerTool {
	return []server.ServerTool{
		{
			Handler: i.listImages,
			Tool: mcp.NewTool(
				"image-list",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				imageSummariesOut.Schema(),
				mcp.WithDescription("List available images (snapshots, backups, distributions, applications)."),
				mcp.WithNumber("Page", mcp.DefaultNumber(defaultImagesPage), mcp.Description("Page number")),
				mcp.WithNumber("PerPage", mcp.DefaultNumber(defaultImagesPageSize), mcp.Description("Items per page (max 200)")),
				mcp.WithString("Type", mcp.Enum("distribution", "application", "user"), mcp.Description("Filter by type: 'distribution', 'application', 'user' (snapshots/backups). If omitted, lists all.")),
			),
		},
		{
			Handler: i.getImageByID,
			Tool: mcp.NewTool(
				"image-get",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				imageOut.Schema(),
				mcp.WithDescription("Get a specific image by its numeric ID."),
				mcp.WithNumber("ID", mcp.Required(), mcp.Description("Image ID")),
			),
		},
		{
			Handler: i.createImage,
			Tool: mcp.NewTool(
				"image-create",
				common.WithHints(common.HintsCreate.OpenWorld()),
				common.WithRisk(common.RiskMedium),
				imageOut.Schema(),
				mcp.WithDescription("Create a custom image from a URL (e.g. QCOW2, ISO)."),
				mcp.WithString("Name", mcp.Required(), mcp.Description("Name of the new image")),
				mcp.WithString("Url", mcp.Required(), mcp.Description("URL to import the image from")),
				mcp.WithString("Region", mcp.Required(), mcp.Description("Region slug (e.g. nyc3)")),
				mcp.WithString("Distribution", mcp.Description("Distribution name (e.g. Ubuntu)")),
				mcp.WithString("Description", mcp.Description("Description of the image")),
				mcp.WithArray("Tags", mcp.Description("Tags to apply"), mcp.Items(map[string]any{"type": "string"})),
			),
		},
		{
			Handler: i.updateImage,
			Tool: mcp.NewTool(
				"image-update",
				common.WithHints(common.HintsToggle),
				common.WithRisk(common.RiskLow),
				imageOut.Schema(),
				mcp.WithDescription("Update an image's name, distribution, or description."),
				mcp.WithNumber("ID", mcp.Required(), mcp.Description("Image ID")),
				mcp.WithString("Name", mcp.Description("New name for the image")),
				mcp.WithString("Distribution", mcp.Description("Distribution name for the image (e.g., Ubuntu)")),
				mcp.WithString("Description", mcp.Description("New description for the image")),
			),
		},
		{
			Handler: i.deleteImage,
			Tool: mcp.NewTool(
				"image-delete",
				common.WithHints(common.HintsDelete),
				common.WithRisk(common.RiskHigh),
				mcp.WithDescription("Delete an image or snapshot."),
				mcp.WithNumber("ID", mcp.Required(), mcp.Description("ID of the image to delete")),
			),
		},
	}
}
