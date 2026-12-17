package account

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/digitalocean/godo"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"mcp-digitalocean/pkg/registry/common"
)

// maxIdempotencyKeyBytes is the longest Idempotency-Key the deposits endpoint accepts.
const maxIdempotencyKeyBytes = 176

// WalletTools provides tool-based handlers for DigitalOcean billing wallets.
type WalletTools struct {
	client func(ctx context.Context) (*godo.Client, error)
}

// NewWalletTools creates a new WalletTools instance.
func NewWalletTools(client func(ctx context.Context) (*godo.Client, error)) *WalletTools {
	return &WalletTools{client: client}
}

// listWallets lists the account's prepaid balance, trial credit, and product wallets.
func (w *WalletTools) listWallets(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	client, err := w.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	var wallets Wallets
	if err := doBillingRequest(ctx, client, http.MethodGet, walletsPath, nil, nil, &wallets); err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}
	if wallets.Wallets == nil {
		wallets.Wallets = []Wallet{}
	}
	return walletsOut.Result(&wallets)
}

// updateAutoReload changes the fields of a wallet's automatic reload settings that were sent.
func (w *WalletTools) updateAutoReload(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	body := map[string]any{}
	if enabled, ok := args["Enabled"].(bool); ok {
		body["enabled"] = enabled
	}
	if amount, _ := args["Amount"].(string); amount != "" {
		body["amount"] = amount
	}
	if threshold, _ := args["Threshold"].(string); threshold != "" {
		body["threshold"] = threshold
	}
	if len(body) == 0 {
		return mcp.NewToolResultError("at least one of Enabled, Amount, or Threshold is required"), nil
	}

	client, err := w.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	var out struct {
		AutoReload *WalletAutoReload `json:"auto_reload"`
	}
	if err := doBillingRequest(ctx, client, http.MethodPatch, walletPath(args)+"/auto_reload", nil, body, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}
	return walletAutoReloadOut.Result(out.AutoReload)
}

// listDeposits lists a wallet's deposits, newest first.
func (w *WalletTools) listDeposits(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	page, ok := args["Page"].(float64)
	if !ok {
		page = defaultDepositsPage
	}
	perPage, ok := args["PerPage"].(float64)
	if !ok {
		perPage = defaultDepositPerPage
	}
	query := url.Values{}
	query.Set("page", strconv.Itoa(int(page)))
	query.Set("per_page", strconv.Itoa(int(perPage)))

	client, err := w.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	var deposits WalletDepositList
	if err := doBillingRequest(ctx, client, http.MethodGet, walletPath(args)+"/deposits", query, nil, &deposits); err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}
	if deposits.Deposits == nil {
		deposits.Deposits = []WalletDeposit{}
	}
	return walletDepositsOut.Result(&deposits)
}

// previewDeposit returns the tax and total a deposit would be charged, without charging anything.
func (w *WalletTools) previewDeposit(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	amount, _ := args["Amount"].(string)
	if amount == "" {
		return mcp.NewToolResultError("Amount is required"), nil
	}

	client, err := w.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	var preview WalletDepositPreview
	query := url.Values{"amount": {amount}}
	if err := doBillingRequest(ctx, client, http.MethodGet, walletPath(args)+"/deposits/preview", query, nil, &preview); err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}
	return walletDepositPreviewOut.Result(&preview)
}

// createDeposit buys credit for a wallet, charging the account's default payment method.
func (w *WalletTools) createDeposit(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	amount, _ := args["Amount"].(string)
	if amount == "" {
		return mcp.NewToolResultError("Amount is required"), nil
	}
	idempotencyKey, _ := args["IdempotencyKey"].(string)
	if len(idempotencyKey) > maxIdempotencyKeyBytes {
		return mcp.NewToolResultError(fmt.Sprintf("IdempotencyKey must be at most %d bytes", maxIdempotencyKeyBytes)), nil
	}

	client, err := w.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	apiReq, err := client.NewRequest(ctx, http.MethodPost, walletPath(args)+"/deposits", map[string]string{"amount": amount})
	if err != nil {
		return mcp.NewToolResultErrorFromErr("failed to create request", err), nil
	}
	if idempotencyKey != "" {
		apiReq.Header.Set("Idempotency-Key", idempotencyKey)
	}

	var out struct {
		Deposit *WalletDeposit `json:"deposit"`
	}
	if _, err := client.Do(ctx, apiReq, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}
	return walletDepositOut.Result(out.Deposit)
}

// walletTypeArg is the WalletType argument shared by the per-wallet tools.
func walletTypeArg() mcp.ToolOption {
	return mcp.WithString("WalletType",
		mcp.DefaultString(defaultWalletType),
		mcp.Enum(defaultWalletType),
		mcp.Description("The wallet type. Only agents_and_inference is currently supported."),
	)
}

// Tools returns the list of server tools for billing wallets.
func (w *WalletTools) Tools() []server.ServerTool {
	return []server.ServerTool{
		{
			Handler: w.listWallets,
			Tool: mcp.NewTool("billing-wallet-list",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				walletsOut.Schema(),
				mcp.WithDescription("List the account's prepaid balance, trial credit, and product wallets. "+
					"Each wallet includes its balance, any products blocked because the wallet ran out of credit, "+
					"and its automatic reload settings."),
			),
		},
		{
			Handler: w.updateAutoReload,
			Tool: mcp.NewTool("billing-wallet-auto-reload-update",
				common.WithHints(common.HintsToggle),
				common.WithRisk(common.RiskHigh),
				walletAutoReloadOut.Schema(),
				mcp.WithDescription("Change a wallet's automatic reload settings. Only the fields sent are changed. "+
					"When enabled, the account's default payment method is charged Amount whenever the wallet "+
					"balance falls to Threshold or below."),
				walletTypeArg(),
				mcp.WithBoolean("Enabled", mcp.Description("Turns automatic reload on or off. Turning it on requires a chargeable payment method.")),
				mcp.WithString("Amount", mcp.Description("Amount to deposit when automatic reload triggers, in USD (e.g. '50.00'). Must match an available credit pack.")),
				mcp.WithString("Threshold", mcp.Description("Wallet balance, in USD, at or below which automatic reload triggers (e.g. '10.00'). Must be 0.00 or more.")),
			),
		},
		{
			Handler: w.listDeposits,
			Tool: mcp.NewTool("billing-wallet-deposit-list",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				walletDepositsOut.Schema(),
				mcp.WithDescription("List a wallet's deposits, including automatic reloads, newest first."),
				walletTypeArg(),
				mcp.WithNumber("Page", mcp.DefaultNumber(defaultDepositsPage), mcp.Description("Page number")),
				mcp.WithNumber("PerPage", mcp.DefaultNumber(defaultDepositPerPage), mcp.Description("Items per page")),
			),
		},
		{
			Handler: w.previewDeposit,
			Tool: mcp.NewTool("billing-wallet-deposit-preview",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				walletDepositPreviewOut.Schema(),
				mcp.WithDescription("Preview what a wallet deposit would cost, including tax, without charging anything. "+
					"Use this before billing-wallet-deposit-create to show the total that will be charged."),
				walletTypeArg(),
				mcp.WithString("Amount", mcp.Required(), mcp.Description("Deposit amount in USD (e.g. '50.00'). Must match an available credit pack, in $5 increments.")),
			),
		},
		{
			Handler: w.createDeposit,
			Tool: mcp.NewTool("billing-wallet-deposit-create",
				common.WithHints(common.HintsCreate),
				common.WithRisk(common.RiskHigh),
				walletDepositOut.Schema(),
				mcp.WithDescription("Buy credit for a wallet. The account's default payment method is charged immediately. "+
					"Fails if the account has an outstanding balance or the payment is declined. "+
					"Confirm the amount with the user first, and pass an IdempotencyKey so a retry does not charge twice."),
				walletTypeArg(),
				mcp.WithString("Amount", mcp.Required(), mcp.Description("Amount to add to the wallet, in USD (e.g. '50.00'). Must match an available credit pack, in $5 increments.")),
				mcp.WithString("IdempotencyKey", mcp.Description("Unique key, up to 176 bytes, that makes retries safe. Retrying with the same key returns the original deposit instead of charging again.")),
			),
		},
	}
}
