package account

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strconv"

	"github.com/digitalocean/godo"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"mcp-digitalocean/pkg/registry/common"
)

const maxSpendAlertMilestones = 10

// SpendAlertTools provides tool-based handlers for DigitalOcean spend alerts.
type SpendAlertTools struct {
	client func(ctx context.Context) (*godo.Client, error)
}

// NewSpendAlertTools creates a new SpendAlertTools instance.
func NewSpendAlertTools(client func(ctx context.Context) (*godo.Client, error)) *SpendAlertTools {
	return &SpendAlertTools{client: client}
}

// spendAlertPath returns the path of the spend alert named by the SpendAlertID argument.
// The API returns IDs as strings but routes on integers, so both forms are accepted.
func spendAlertPath(args map[string]any) (string, error) {
	var id int64
	switch v := args["SpendAlertID"].(type) {
	case string:
		parsed, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return "", fmt.Errorf("SpendAlertID must be a positive integer")
		}
		id = parsed
	case float64:
		if v != math.Trunc(v) {
			return "", fmt.Errorf("SpendAlertID must be a positive integer")
		}
		id = int64(v)
	default:
		return "", fmt.Errorf("SpendAlertID is required")
	}
	if id < 1 {
		return "", fmt.Errorf("SpendAlertID must be a positive integer")
	}
	return spendAlertsPath + "/" + strconv.FormatInt(id, 10), nil
}

// spendAlertRequest builds the create/update body. Only account-scoped alerts can be
// written through the API, so the scope is fixed.
func spendAlertRequest(args map[string]any) (map[string]any, error) {
	name, _ := args["Name"].(string)
	if name == "" {
		return nil, fmt.Errorf("Name is required")
	}
	threshold, _ := args["ThresholdAmount"].(string)
	if threshold == "" {
		return nil, fmt.Errorf("ThresholdAmount is required")
	}
	raw, ok := args["MilestonesPercentages"].([]any)
	if !ok || len(raw) == 0 || len(raw) > maxSpendAlertMilestones {
		return nil, fmt.Errorf("MilestonesPercentages must have between 1 and %d values", maxSpendAlertMilestones)
	}
	milestones := make([]int, 0, len(raw))
	for _, m := range raw {
		pct, ok := m.(float64)
		if !ok || pct != math.Trunc(pct) || pct < 1 || pct > 100 {
			return nil, fmt.Errorf("MilestonesPercentages values must be integers from 1 to 100")
		}
		milestones = append(milestones, int(pct))
	}
	return map[string]any{
		"name":                   name,
		"threshold_amount":       threshold,
		"milestones_percentages": milestones,
		"scope":                  map[string]string{"type": "account"},
	}, nil
}

// listSpendAlerts lists the account's spend alerts.
func (s *SpendAlertTools) listSpendAlerts(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	client, err := s.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	var out spendAlertsResponse
	if err := doBillingRequest(ctx, client, http.MethodGet, spendAlertsPath, nil, nil, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}
	if out.SpendAlerts == nil {
		out.SpendAlerts = []SpendAlert{}
	}
	return spendAlertsOut.Result(out.SpendAlerts)
}

// getSpendAlert retrieves a spend alert by ID.
func (s *SpendAlertTools) getSpendAlert(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	path, err := spendAlertPath(req.GetArguments())
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	client, err := s.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	var out spendAlertResponse
	if err := doBillingRequest(ctx, client, http.MethodGet, path, nil, nil, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}
	return spendAlertOut.Result(out.SpendAlert)
}

// createSpendAlert creates an account-scoped spend alert.
func (s *SpendAlertTools) createSpendAlert(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	body, err := spendAlertRequest(req.GetArguments())
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	client, err := s.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	var out spendAlertResponse
	if err := doBillingRequest(ctx, client, http.MethodPost, spendAlertsPath, nil, body, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}
	return spendAlertOut.Result(out.SpendAlert)
}

// updateSpendAlert replaces every field of a spend alert.
func (s *SpendAlertTools) updateSpendAlert(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	path, err := spendAlertPath(args)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	body, err := spendAlertRequest(args)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	client, err := s.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	var out spendAlertResponse
	if err := doBillingRequest(ctx, client, http.MethodPut, path, nil, body, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}
	return spendAlertOut.Result(out.SpendAlert)
}

// deleteSpendAlert deletes a spend alert by ID.
func (s *SpendAlertTools) deleteSpendAlert(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	path, err := spendAlertPath(req.GetArguments())
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	client, err := s.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	if err := doBillingRequest(ctx, client, http.MethodDelete, path, nil, nil, nil); err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}
	return mcp.NewToolResultText("Spend alert deleted successfully"), nil
}

// Tools returns the list of server tools for spend alerts.
func (s *SpendAlertTools) Tools() []server.ServerTool {
	spendAlertID := mcp.WithString("SpendAlertID", mcp.Required(),
		mcp.Description("The ID of the spend alert, as returned by billing-spend-alert-list."))
	alertFields := []mcp.ToolOption{
		mcp.WithString("Name", mcp.Required(), mcp.Description("The name of the spend alert, up to 255 characters.")),
		mcp.WithString("ThresholdAmount", mcp.Required(),
			mcp.Description("Spend amount the milestones are measured against, in USD (e.g. '250.00'). Must be more than 0, with at most 2 decimal places.")),
		mcp.WithArray("MilestonesPercentages", mcp.Required(),
			mcp.Items(map[string]any{"type": "integer", "minimum": 1, "maximum": 100}),
			mcp.Description("Percentages of ThresholdAmount that send a notification (e.g. [50, 90, 100]). Between 1 and 10 unique values, each from 1 to 100.")),
	}

	return []server.ServerTool{
		{
			Handler: s.listSpendAlerts,
			Tool: mcp.NewTool("billing-spend-alert-list",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				spendAlertsOut.Schema(),
				mcp.WithDescription("List the account's spend alerts."),
			),
		},
		{
			Handler: s.getSpendAlert,
			Tool: mcp.NewTool("billing-spend-alert-get",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				spendAlertOut.Schema(),
				mcp.WithDescription("Get a spend alert by ID."),
				spendAlertID,
			),
		},
		{
			Handler: s.createSpendAlert,
			Tool: mcp.NewTool("billing-spend-alert-create",
				append([]mcp.ToolOption{
					common.WithHints(common.HintsCreate),
					common.WithRisk(common.RiskLow),
					spendAlertOut.Schema(),
					mcp.WithDescription("Create a spend alert that covers all spend on the account. A notification is sent " +
						"each time spend reaches one of the MilestonesPercentages of ThresholdAmount. " +
						"An account can have up to 50 spend alerts."),
				}, alertFields...)...,
			),
		},
		{
			Handler: s.updateSpendAlert,
			Tool: mcp.NewTool("billing-spend-alert-update",
				append([]mcp.ToolOption{
					common.WithHints(common.HintsOverwrite),
					common.WithRisk(common.RiskMedium),
					spendAlertOut.Schema(),
					mcp.WithDescription("Replace every field of a spend alert. Fields not sent are not preserved, so pass the " +
						"current values for anything that should stay the same. Alerts scoped to a model access key " +
						"can't be updated through the API."),
					spendAlertID,
				}, alertFields...)...,
			),
		},
		{
			Handler: s.deleteSpendAlert,
			Tool: mcp.NewTool("billing-spend-alert-delete",
				common.WithHints(common.HintsDelete),
				common.WithRisk(common.RiskMedium),
				mcp.WithDescription("Delete a spend alert by ID. Deleting a model access key alert that paused its key "+
					"resumes the key."),
				spendAlertID,
			),
		},
	}
}
