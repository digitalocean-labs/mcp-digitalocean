package account

import (
	"context"
	"fmt"
	"net/http"

	"github.com/digitalocean/godo"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"mcp-digitalocean/pkg/registry/common"
)

const (
	defaultBillingPageSize = 30
	defaultBillingPage     = 1
)

// BillingTools provides tool-based handlers for DigitalOcean Billing History, standing,
// bandwidth usage, and payment methods.
type BillingTools struct {
	client func(ctx context.Context) (*godo.Client, error)
}

// NewBillingTools creates a new BillingTools instance.
func NewBillingTools(client func(ctx context.Context) (*godo.Client, error)) *BillingTools {
	return &BillingTools{client: client}
}

// listBillingHistory lists billing history with pagination support.
func (b *BillingTools) listBillingHistory(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	page, ok := req.GetArguments()["Page"].(float64)
	if !ok {
		page = defaultBillingPage
	}
	perPage, ok := req.GetArguments()["PerPage"].(float64)
	if !ok {
		perPage = defaultBillingPageSize
	}
	opt := &godo.ListOptions{
		Page:    int(page),
		PerPage: int(perPage),
	}

	client, err := b.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	billingHistory, _, err := client.BillingHistory.List(ctx, opt)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}

	return billingHistoryOut.Result(billingHistory)
}

// getStanding retrieves whether the account is in good billing standing.
func (b *BillingTools) getStanding(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	client, err := b.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	var out billingStandingResponse
	if err := doBillingRequest(ctx, client, http.MethodGet, billingStandingPath, nil, nil, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}
	return billingStandingOut.Result(out.Standing)
}

// getBandwidthUsage retrieves pooled Droplet bandwidth usage for the current and previous periods.
func (b *BillingTools) getBandwidthUsage(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	client, err := b.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	var usage BandwidthUsage
	if err := doBillingRequest(ctx, client, http.MethodGet, bandwidthUsagePath, nil, nil, &usage); err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}
	return bandwidthUsageOut.Result(&usage)
}

// listPaymentMethods lists the account's payment methods.
func (b *BillingTools) listPaymentMethods(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	client, err := b.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	var out paymentMethodsResponse
	if err := doBillingRequest(ctx, client, http.MethodGet, paymentMethodsPath, nil, nil, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}
	if out.PaymentMethods == nil {
		out.PaymentMethods = []PaymentMethod{}
	}
	return paymentMethodsOut.Result(out.PaymentMethods)
}

// Tools returns the list of server tools for billing history, standing, bandwidth usage, and payment methods.
func (b *BillingTools) Tools() []server.ServerTool {
	return []server.ServerTool{
		{
			Handler: b.listBillingHistory,
			Tool: mcp.NewTool("billing-history-list",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				billingHistoryOut.Schema(),
				mcp.WithDescription("List billing history with pagination"),
				mcp.WithNumber("Page", mcp.DefaultNumber(defaultBillingPage), mcp.Description("Page number")),
				mcp.WithNumber("PerPage", mcp.DefaultNumber(defaultBillingPageSize), mcp.Description("Items per page")),
			),
		},
		{
			Handler: b.getStanding,
			Tool: mcp.NewTool("billing-standing-get",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				billingStandingOut.Schema(),
				mcp.WithDescription("Check whether the account is in good billing standing (good_standing, past_due, "+
					"restricted, or suspended). When a payment is past due, the response says how much to pay to "+
					"return to good standing."),
			),
		},
		{
			Handler: b.getBandwidthUsage,
			Tool: mcp.NewTool("billing-bandwidth-usage-get",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				bandwidthUsageOut.Schema(),
				mcp.WithDescription("Get the account's pooled Droplet bandwidth quota and usage, in GB, for the current "+
					"and previous billing periods."),
			),
		},
		{
			Handler: b.listPaymentMethods,
			Tool: mcp.NewTool("billing-payment-method-list",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				paymentMethodsOut.Schema(),
				mcp.WithDescription("List the account's payment methods, including which one is the default."),
			),
		},
	}
}
