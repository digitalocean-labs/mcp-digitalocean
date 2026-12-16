package account

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/digitalocean/godo"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"mcp-digitalocean/pkg/registry/common"
)

const maxCostFilters = 10

// CostTools provides tool-based handlers for DigitalOcean billing costs.
type CostTools struct {
	client func(ctx context.Context) (*godo.Client, error)
}

// NewCostTools creates a new CostTools instance.
func NewCostTools(client func(ctx context.Context) (*godo.Client, error)) *CostTools {
	return &CostTools{client: client}
}

// dateRange reads the required StartDate and EndDate arguments into query.
func dateRange(args map[string]any, query url.Values) error {
	startDate, _ := args["StartDate"].(string)
	if startDate == "" {
		return fmt.Errorf("StartDate is required")
	}
	endDate, _ := args["EndDate"].(string)
	if endDate == "" {
		return fmt.Errorf("EndDate is required")
	}
	query.Set("start_date", startDate)
	query.Set("end_date", endDate)
	return nil
}

// listCosts lists the account's costs for a date range, grouped by a dimension.
func (c *CostTools) listCosts(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	query := url.Values{}
	if err := dateRange(args, query); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if granularity, _ := args["Granularity"].(string); granularity != "" {
		query.Set("granularity", granularity)
	}
	if groupBy, _ := args["GroupBy"].(string); groupBy != "" {
		query.Set("group_by", groupBy)
	}
	if filters, ok := args["Filter"].([]any); ok {
		if len(filters) > maxCostFilters {
			return mcp.NewToolResultError(fmt.Sprintf("Filter accepts at most %d values", maxCostFilters)), nil
		}
		for _, f := range filters {
			value, ok := f.(string)
			if !ok || value == "" {
				return mcp.NewToolResultError("Filter values must be non-empty strings"), nil
			}
			query.Add("filter", value)
		}
	}

	client, err := c.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	var costs BillingCosts
	if err := doBillingRequest(ctx, client, http.MethodGet, billingCostsPath, query, nil, &costs); err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}
	if costs.Periods == nil {
		costs.Periods = []BillingCostPeriod{}
	}
	return billingCostsOut.Result(costs.Periods)
}

// listCostDimensions lists the values of a dimension that had costs in a date range.
func (c *CostTools) listCostDimensions(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	dimension, _ := args["Type"].(string)
	if dimension == "" {
		return mcp.NewToolResultError("Type is required"), nil
	}
	query := url.Values{}
	if err := dateRange(args, query); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	client, err := c.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	var dimensions BillingCostDimensions
	path := billingCostsPath + "/dimensions/" + url.PathEscape(dimension)
	if err := doBillingRequest(ctx, client, http.MethodGet, path, query, nil, &dimensions); err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}
	if dimensions.Values == nil {
		dimensions.Values = []string{}
	}
	return billingCostDimensionsOut.Result(&dimensions)
}

// Tools returns the list of server tools for billing costs.
func (c *CostTools) Tools() []server.ServerTool {
	startDate := mcp.WithString("StartDate", mcp.Required(),
		mcp.Description("First day of the range, in YYYY-MM-DD format (UTC). Can't be earlier than 2025-12-01."))
	endDate := mcp.WithString("EndDate", mcp.Required(),
		mcp.Description("Last day of the range, inclusive, in YYYY-MM-DD format (UTC). Can't be before StartDate."))

	return []server.ServerTool{
		{
			Handler: c.listCosts,
			Tool: mcp.NewTool("billing-cost-list",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				billingCostsOut.Schema(),
				mcp.WithDescription("List the account's costs for a date range. Each period is broken down by GroupBy, "+
					"with gross, discount, credit, and net amounts in USD. Periods are 'final' once invoiced and "+
					"'estimated' while usage can still change. Data starts on 2025-12-01; daily granularity covers "+
					"at most 31 days per request."),
				startDate,
				endDate,
				mcp.WithString("Granularity",
					mcp.DefaultString("monthly"),
					mcp.Enum("daily", "weekly", "monthly", "yearly"),
					mcp.Description("Size of each period in the response.")),
				mcp.WithString("GroupBy",
					mcp.DefaultString("product"),
					mcp.Enum("product", "tag", "project", "model", "token_type", "model_access_key"),
					mcp.Description("Dimension used to break down each period. tag and project items also include a resource_count.")),
				mcp.WithArray("Filter",
					mcp.Items(map[string]any{"type": "string"}),
					mcp.Description("Only return items whose GroupBy value matches one of these values, up to 10. "+
						"Get valid values from billing-cost-dimension-list.")),
			),
		},
		{
			Handler: c.listCostDimensions,
			Tool: mcp.NewTool("billing-cost-dimension-list",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				billingCostDimensionsOut.Schema(),
				mcp.WithDescription("List the values of a cost dimension (such as project or tag names) that had costs "+
					"in a date range. Use these values as Filter on billing-cost-list."),
				mcp.WithString("Type", mcp.Required(),
					mcp.Enum("products", "tags", "projects", "models", "token_types", "model_access_keys"),
					mcp.Description("The dimension to list values for.")),
				startDate,
				endDate,
			),
		},
	}
}
