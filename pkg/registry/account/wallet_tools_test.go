package account

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const walletDepositJSON = `{"id":"3f9a1c2e-5b7d-4e8f-9a0b-1c2d3e4f5a6b","amount":"50.00","tax_amount":"4.00",` +
	`"total_amount":"54.00","status":"completed","source":"manual","created_at":"2026-12-01T15:04:05Z"}`

func TestWalletTools_listWallets(t *testing.T) {
	client, call := fakeBillingAPI(t, http.StatusOK, `{"account_prepaid_balance":"100.00",`+
		`"trial_credit":{"balance":"10.00"},"wallets":[{"type":"agents_and_inference","balance":"25.00",`+
		`"blocked_products":["inference"],"auto_reload":{"enabled":true,"amount":"50.00","threshold":"10.00"}}]}`)

	res, err := NewWalletTools(client).listWallets(context.Background(), toolRequest(nil))
	require.NoError(t, err)
	require.False(t, res.IsError, resultText(t, res))
	require.Equal(t, http.MethodGet, call.method)
	require.Equal(t, "/v2/billing/my/wallets", call.path)

	require.NotNil(t, res.StructuredContent)
	require.Contains(t, resultText(t, res), `"blocked_products"`)
}

func TestWalletTools_listWalletsEmpty(t *testing.T) {
	client, _ := fakeBillingAPI(t, http.StatusOK, `{}`)

	res, err := NewWalletTools(client).listWallets(context.Background(), toolRequest(nil))
	require.NoError(t, err)
	require.False(t, res.IsError)
	require.Regexp(t, `"wallets":\s*\[\]`, resultText(t, res))
}

func TestWalletTools_updateAutoReload(t *testing.T) {
	client, call := fakeBillingAPI(t, http.StatusOK, `{"auto_reload":{"enabled":false,"amount":"50.00","threshold":"10.00"}}`)

	res, err := NewWalletTools(client).updateAutoReload(context.Background(), toolRequest(map[string]any{
		"Enabled": false,
	}))
	require.NoError(t, err)
	require.False(t, res.IsError, resultText(t, res))
	require.Equal(t, http.MethodPatch, call.method)
	require.Equal(t, "/v2/billing/my/wallets/agents_and_inference/auto_reload", call.path)
	require.Equal(t, map[string]any{"enabled": false}, call.body, "only sent fields are changed")
	require.Contains(t, resultText(t, res), `"enabled": false`)
}

func TestWalletTools_updateAutoReloadAllFields(t *testing.T) {
	client, call := fakeBillingAPI(t, http.StatusOK, `{"auto_reload":{"enabled":true,"amount":"100.00","threshold":"5.00"}}`)

	res, err := NewWalletTools(client).updateAutoReload(context.Background(), toolRequest(map[string]any{
		"WalletType": "agents_and_inference",
		"Enabled":    true,
		"Amount":     "100.00",
		"Threshold":  "5.00",
	}))
	require.NoError(t, err)
	require.False(t, res.IsError, resultText(t, res))
	require.Equal(t, map[string]any{"enabled": true, "amount": "100.00", "threshold": "5.00"}, call.body)
}

func TestWalletTools_updateAutoReloadRequiresAField(t *testing.T) {
	res, err := NewWalletTools(unreachableBillingAPI(t)).updateAutoReload(context.Background(), toolRequest(nil))
	require.NoError(t, err)
	require.True(t, res.IsError)
}

func TestWalletTools_listDeposits(t *testing.T) {
	client, call := fakeBillingAPI(t, http.StatusOK, `{"deposits":[`+walletDepositJSON+`],`+
		`"links":{"pages":{"next":"https://api.digitalocean.com/v2/billing/my/wallets/agents_and_inference/deposits?page=2"}},`+
		`"meta":{"total":3}}`)

	res, err := NewWalletTools(client).listDeposits(context.Background(), toolRequest(map[string]any{
		"Page":    float64(2),
		"PerPage": float64(10),
	}))
	require.NoError(t, err)
	require.False(t, res.IsError, resultText(t, res))
	require.Equal(t, "/v2/billing/my/wallets/agents_and_inference/deposits", call.path)
	require.Equal(t, "2", call.query.Get("page"))
	require.Equal(t, "10", call.query.Get("per_page"))
	text := resultText(t, res)
	require.Contains(t, text, "3f9a1c2e-5b7d-4e8f-9a0b-1c2d3e4f5a6b")
	require.Contains(t, text, `"total": 3`)
}

func TestWalletTools_listDepositsDefaults(t *testing.T) {
	client, call := fakeBillingAPI(t, http.StatusOK, `{}`)

	res, err := NewWalletTools(client).listDeposits(context.Background(), toolRequest(nil))
	require.NoError(t, err)
	require.False(t, res.IsError)
	require.Equal(t, "1", call.query.Get("page"))
	require.Equal(t, "25", call.query.Get("per_page"))
	require.Regexp(t, `"deposits":\s*\[\]`, resultText(t, res))
}

func TestWalletTools_previewDeposit(t *testing.T) {
	client, call := fakeBillingAPI(t, http.StatusOK, `{"amount":"50.00","tax_amount":"4.00","total_amount":"54.00"}`)

	res, err := NewWalletTools(client).previewDeposit(context.Background(), toolRequest(map[string]any{
		"Amount": "50.00",
	}))
	require.NoError(t, err)
	require.False(t, res.IsError, resultText(t, res))
	require.Equal(t, http.MethodGet, call.method)
	require.Equal(t, "/v2/billing/my/wallets/agents_and_inference/deposits/preview", call.path)
	require.Equal(t, "50.00", call.query.Get("amount"))
	require.Contains(t, resultText(t, res), `"total_amount": "54.00"`)
}

func TestWalletTools_previewDepositRequiresAmount(t *testing.T) {
	res, err := NewWalletTools(unreachableBillingAPI(t)).previewDeposit(context.Background(), toolRequest(nil))
	require.NoError(t, err)
	require.True(t, res.IsError)
}

func TestWalletTools_createDeposit(t *testing.T) {
	client, call := fakeBillingAPI(t, http.StatusOK, `{"deposit":`+walletDepositJSON+`}`)

	res, err := NewWalletTools(client).createDeposit(context.Background(), toolRequest(map[string]any{
		"Amount":         "50.00",
		"IdempotencyKey": "deposit-1",
	}))
	require.NoError(t, err)
	require.False(t, res.IsError, resultText(t, res))
	require.Equal(t, http.MethodPost, call.method)
	require.Equal(t, "/v2/billing/my/wallets/agents_and_inference/deposits", call.path)
	require.Equal(t, map[string]any{"amount": "50.00"}, call.body)
	require.Equal(t, "deposit-1", call.header.Get("Idempotency-Key"))
	require.Contains(t, resultText(t, res), `"status": "completed"`)
}

func TestWalletTools_createDepositWithoutIdempotencyKey(t *testing.T) {
	client, call := fakeBillingAPI(t, http.StatusOK, `{"deposit":`+walletDepositJSON+`}`)

	res, err := NewWalletTools(client).createDeposit(context.Background(), toolRequest(map[string]any{
		"Amount": "50.00",
	}))
	require.NoError(t, err)
	require.False(t, res.IsError, resultText(t, res))
	require.Empty(t, call.header.Get("Idempotency-Key"))
}

func TestWalletTools_createDepositValidation(t *testing.T) {
	tools := NewWalletTools(unreachableBillingAPI(t))
	for name, args := range map[string]map[string]any{
		"missing amount":           nil,
		"idempotency key too long": {"Amount": "50.00", "IdempotencyKey": strings.Repeat("k", maxIdempotencyKeyBytes+1)},
	} {
		t.Run(name, func(t *testing.T) {
			res, err := tools.createDeposit(context.Background(), toolRequest(args))
			require.NoError(t, err)
			require.True(t, res.IsError)
		})
	}
}

func TestWalletTools_APIError(t *testing.T) {
	client, _ := fakeBillingAPI(t, http.StatusConflict, `{"id":"conflict","message":"account has an outstanding balance"}`)

	res, err := NewWalletTools(client).createDeposit(context.Background(), toolRequest(map[string]any{
		"Amount": "50.00",
	}))
	require.NoError(t, err)
	require.True(t, res.IsError)
	require.Contains(t, resultText(t, res), "outstanding balance")
}
