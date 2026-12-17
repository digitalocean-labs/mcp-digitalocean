package account

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/digitalocean/godo"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

// TestStructuredOutputSatisfiesDeclaredSchema drives a migrated tool through a
// real MCPServer with WithOutputSchemaValidation enabled, so the server itself
// checks the emitted structuredContent against the outputSchema the tool
// advertises. Unit tests on the handler cannot catch a schema that the payload
// does not satisfy; only the server (or a spec-compliant client) validates.
//
// Validation is enabled only here, not in cmd/mcp-digitalocean: in production
// a schema mismatch should degrade to a slightly-wrong schema, not a failed
// tool call. This test is what keeps the mismatch from reaching production.
func TestStructuredOutputSatisfiesDeclaredSchema(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockActions := NewMockActionsService(ctrl)
	// started_at/completed_at are left nil on purpose: godo.Timestamp has no
	// omitempty, so it serialises to null and the schema has to admit it.
	mockActions.EXPECT().
		List(gomock.Any(), gomock.Any()).
		Return([]godo.Action{
			{ID: 1, Status: "completed", Type: "create", ResourceID: 42, ResourceType: "droplet", RegionSlug: "blr1"},
		}, nil, nil).
		Times(1)

	svr := server.NewMCPServer("test", "test", server.WithOutputSchemaValidation())
	svr.AddTools(setupActionToolsWithMock(mockActions).Tools()...)

	ctx := context.Background()
	svr.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize",`+
		`"params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`))

	raw, err := json.Marshal(svr.HandleMessage(ctx,
		[]byte(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"action-list","arguments":{}}}`)))
	require.NoError(t, err)

	var resp struct {
		Error  *struct{ Message string } `json:"error"`
		Result struct {
			IsError           bool                       `json:"isError"`
			Content           []mcp.TextContent          `json:"content"`
			StructuredContent map[string]json.RawMessage `json:"structuredContent"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(raw, &resp))

	require.Nil(t, resp.Error, "server rejected the call")
	require.False(t, resp.Result.IsError, "tool returned an error result: %s", raw)

	// structuredContent carries the payload under the declared field.
	require.Contains(t, resp.Result.StructuredContent, actionsOut.Field())
	var actions []godo.Action
	require.NoError(t, json.Unmarshal(resp.Result.StructuredContent[actionsOut.Field()], &actions))
	require.Len(t, actions, 1)
	require.Equal(t, 1, actions[0].ID)

	// The text block is retained for backwards compatibility, and still holds
	// the bare payload rather than the envelope.
	require.Len(t, resp.Result.Content, 1)
	var fromText []godo.Action
	require.NoError(t, json.Unmarshal([]byte(resp.Result.Content[0].Text), &fromText))
	require.Equal(t, actions, fromText)
}

// TestBillingPublicAPIStructuredOutput drives the tools that call the billing
// API directly through a server with output validation on, using the example
// responses from the public API spec.
func TestBillingPublicAPIStructuredOutput(t *testing.T) {
	deposit := `{"id":"3f9a1c2e-5b7d-4e8f-9a0b-1c2d3e4f5a6b","amount":"50.00","tax_amount":"4.00","total_amount":"54.00",` +
		`"status":"completed","source":"auto_reload","created_at":"2026-12-01T15:04:05Z","completed_at":"2026-12-01T15:04:09Z"}`
	alert := `{"id":"7","name":"Monthly budget","threshold_amount":"250.00","milestones_percentages":[50,90,100],` +
		`"scope":{"type":"account"},"created_at":"2026-12-01T15:04:05Z","updated_at":"2026-12-01T15:04:05Z"}`
	section := func(name, amount string) string {
		return `{"name":"` + name + `","amount":"` + amount + `","items":[{"name":"Droplets","amount":"25.00","count":"2"}]}`
	}
	responses := map[string]string{
		"GET /v2/billing/my/wallets": `{"account_prepaid_balance":"100.00","trial_credit":{"balance":"10.00",` +
			`"expires_at":"2027-01-31T23:59:59Z"},"wallets":[{"type":"agents_and_inference","balance":"25.00",` +
			`"blocked_products":["inference"],"auto_reload":{"enabled":true,"amount":"50.00","threshold":"10.00"}}]}`,
		"PATCH /v2/billing/my/wallets/agents_and_inference/auto_reload": `{"auto_reload":{"enabled":false,"amount":"50.00","threshold":"10.00"}}`,
		"GET /v2/billing/my/wallets/agents_and_inference/deposits": `{"deposits":[` + deposit + `],"links":{"pages":` +
			`{"next":"https://api.digitalocean.com/v2/billing/my/wallets/agents_and_inference/deposits?page=2&per_page=1",` +
			`"last":"https://api.digitalocean.com/v2/billing/my/wallets/agents_and_inference/deposits?page=3&per_page=1"}},"meta":{"total":3}}`,
		"GET /v2/billing/my/wallets/agents_and_inference/deposits/preview": `{"amount":"50.00","tax_amount":"4.00","total_amount":"54.00"}`,
		"POST /v2/billing/my/wallets/agents_and_inference/deposits":        `{"deposit":` + deposit + `}`,
		"GET /v2/billing/my/costs": `{"periods":[{"period_start":"2026-11-01","period_end":"2026-11-30","status":"final",` +
			`"gross_total":"120.00","net_total":"100.00","items":[{"name":"Production","gross":"80.00","discount":"-5.00",` +
			`"credit":"-10.00","net":"65.00","resource_count":12}]}]}`,
		"GET /v2/billing/my/costs/dimensions/projects": `{"type":"projects","values":["Production","Staging","No project"]}`,
		"GET /v2/billing/my/invoices/preview": `{"invoice_uuid":"9c4c2f6e-4f5a-4d3b-8b2a-1e2f3a4b5c6d","billing_period":"2026-12",` +
			`"issue_date":"2026-12-15","invoice_generated_at":"2026-12-15T14:30:00Z","due_date":"2027-01-01","amount":"45.67",` +
			`"usage_total":"42.00","user_name":"Sammy Shark","user_email":"sammy@example.com","user_billing_address":` +
			`{"address_line1":"101 Shark Row","city":"New York","country_iso2_code":"US"},"product_charges":` +
			section("Product charges", "37.00") + `,"overages":` + section("Overages", "5.00") +
			`,"credits":{"name":"Credits","amount":"-4.00"},"taxes":{"name":"Taxes","amount":"9.67"}}`,
		"GET /v2/billing/my/standing": `{"standing":{"status":"past_due","message":"Please submit a payment of $5.00.",` +
			`"min_payment_required":"5.00","has_payment_method":true}}`,
		"GET /v2/billing/my/bandwidth_usage": `{"current":{"quota_gb":"2000","projected_quota_gb":"2000","usage_gb":"412.5",` +
			`"as_of":"2026-12-15T06:00:00Z","updated_at":"2026-12-15T06:05:00Z"},"previous":{"quota_gb":"1000",` +
			`"projected_quota_gb":"1000","usage_gb":"150.25","as_of":"2026-11-30T23:00:00Z","updated_at":"2026-12-01T00:05:00Z"}}`,
		"GET /v2/billing/my/payment_methods": `{"payment_methods":[{"id":"12345","description":"Visa ending in 4242",` +
			`"type":"credit_card","expiration_date":"04/2029","is_default":true,"details":{"brand":"visa","last_four":"4242"},` +
			`"address":{"name":"Sammy Shark","address_line_1":"101 Shark Row","city":"New York","region":"NY",` +
			`"country":"US","postal_code":"10001"},"currency":"usd","supported_currencies":["usd"]}]}`,
		"GET /v2/billing/my/spend_alerts":   `{"spend_alerts":[` + alert + `]}`,
		"GET /v2/billing/my/spend_alerts/7": `{"spend_alert":` + alert + `}`,
		"POST /v2/billing/my/spend_alerts":  `{"spend_alert":` + alert + `}`,
		"PUT /v2/billing/my/spend_alerts/7": `{"spend_alert":` + alert + `}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := responses[r.Method+" "+r.URL.Path]
		if !ok {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	clientFn := func(context.Context) (*godo.Client, error) {
		return godo.New(srv.Client(), godo.SetBaseURL(srv.URL+"/"))
	}

	svr := server.NewMCPServer("test", "test", server.WithOutputSchemaValidation())
	svr.AddTools(NewWalletTools(clientFn).Tools()...)
	svr.AddTools(NewCostTools(clientFn).Tools()...)
	svr.AddTools(NewSpendAlertTools(clientFn).Tools()...)
	svr.AddTools(NewBillingTools(clientFn).Tools()...)
	svr.AddTools(NewInvoiceTools(clientFn).Tools()...)

	ctx := context.Background()
	svr.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize",`+
		`"params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`))

	alertArgs := map[string]any{"Name": "Monthly budget", "ThresholdAmount": "250.00", "MilestonesPercentages": []int{50, 90, 100}}
	dates := map[string]any{"StartDate": "2026-11-01", "EndDate": "2026-11-30"}
	for tool, args := range map[string]map[string]any{
		"billing-wallet-list":               {},
		"billing-wallet-auto-reload-update": {"Enabled": false},
		"billing-wallet-deposit-list":       {},
		"billing-wallet-deposit-preview":    {"Amount": "50.00"},
		"billing-wallet-deposit-create":     {"Amount": "50.00", "IdempotencyKey": "k"},
		"billing-cost-list":                 dates,
		"billing-cost-dimension-list":       {"Type": "projects", "StartDate": "2026-11-01", "EndDate": "2026-11-30"},
		"invoice-preview-get":               {},
		"billing-standing-get":              {},
		"billing-bandwidth-usage-get":       {},
		"billing-payment-method-list":       {},
		"billing-spend-alert-list":          {},
		"billing-spend-alert-get":           {"SpendAlertID": "7"},
		"billing-spend-alert-create":        alertArgs,
		"billing-spend-alert-update":        {"SpendAlertID": "7", "Name": "Monthly budget", "ThresholdAmount": "250.00", "MilestonesPercentages": []int{50}},
	} {
		t.Run(tool, func(t *testing.T) {
			call, err := json.Marshal(map[string]any{
				"jsonrpc": "2.0", "id": 2, "method": "tools/call",
				"params": map[string]any{"name": tool, "arguments": args},
			})
			require.NoError(t, err)
			raw, err := json.Marshal(svr.HandleMessage(ctx, call))
			require.NoError(t, err)

			var resp struct {
				Error  *struct{ Message string } `json:"error"`
				Result struct {
					IsError           bool                       `json:"isError"`
					StructuredContent map[string]json.RawMessage `json:"structuredContent"`
				} `json:"result"`
			}
			require.NoError(t, json.Unmarshal(raw, &resp))
			require.Nil(t, resp.Error, "server rejected the call: %s", raw)
			require.False(t, resp.Result.IsError, "tool returned an error result: %s", raw)
			require.NotEmpty(t, resp.Result.StructuredContent, "tool returned no structured content: %s", raw)
		})
	}
}
