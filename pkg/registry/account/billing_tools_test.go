package account

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/digitalocean/godo"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func setupBillingToolsWithMock(mockBilling *MockBillingHistoryService) *BillingTools {
	client := func(ctx context.Context) (*godo.Client, error) {
		return &godo.Client{
			BillingHistory: mockBilling,
		}, nil
	}

	return &BillingTools{client: client}
}

func TestBillingTools_listBillingHistory(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testBillingHistory := &godo.BillingHistory{
		BillingHistory: []godo.BillingHistoryEntry{
			{
				Description: "Droplet usage",
				Amount:      "10.00",
				Type:        "usage",
			},
			{
				Description: "App Platform usage",
				Amount:      "5.00",
				Type:        "usage",
			},
		},
	}

	tests := []struct {
		name        string
		page        float64
		perPage     float64
		mockSetup   func(*MockBillingHistoryService)
		expectError bool
	}{
		{
			name:    "Successful list",
			page:    1,
			perPage: 2,
			mockSetup: func(m *MockBillingHistoryService) {
				m.EXPECT().
					List(gomock.Any(), &godo.ListOptions{Page: 1, PerPage: 2}).
					Return(testBillingHistory, nil, nil).
					Times(1)
			},
		},
		{
			name:    "API error",
			page:    1,
			perPage: 3,
			mockSetup: func(m *MockBillingHistoryService) {
				m.EXPECT().
					List(gomock.Any(), &godo.ListOptions{Page: 1, PerPage: 3}).
					Return(nil, nil, errors.New("api error")).
					Times(1)
			},
			expectError: true,
		},
		{
			name:    "Default pagination",
			page:    0,
			perPage: 0,
			mockSetup: func(m *MockBillingHistoryService) {
				m.EXPECT().
					List(gomock.Any(), &godo.ListOptions{Page: 1, PerPage: 30}).
					Return(testBillingHistory, nil, nil).
					Times(1)
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mockBilling := NewMockBillingHistoryService(ctrl)
			if tc.mockSetup != nil {
				tc.mockSetup(mockBilling)
			}
			tool := setupBillingToolsWithMock(mockBilling)
			args := map[string]any{}
			if tc.page != 0 {
				args["Page"] = tc.page
			}
			if tc.perPage != 0 {
				args["PerPage"] = tc.perPage
			}
			req := mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: args}}
			resp, err := tool.listBillingHistory(context.Background(), req)
			if tc.expectError {
				require.NotNil(t, resp)
				require.True(t, resp.IsError)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, resp)
			require.False(t, resp.IsError)
			require.NotEmpty(t, resp.Content)
		})
	}
}

func TestBillingTools_getStanding(t *testing.T) {
	client, call := fakeBillingAPI(t, http.StatusOK, `{"standing":{"status":"past_due",`+
		`"message":"Please submit a payment of $5.00","min_payment_required":"5.00","has_payment_method":true}}`)

	res, err := NewBillingTools(client).getStanding(context.Background(), toolRequest(nil))
	require.NoError(t, err)
	require.False(t, res.IsError, resultText(t, res))
	require.Equal(t, http.MethodGet, call.method)
	require.Equal(t, "/v2/billing/my/standing", call.path)
	require.Contains(t, resultText(t, res), `"status": "past_due"`)
}

func TestBillingTools_getBandwidthUsage(t *testing.T) {
	client, call := fakeBillingAPI(t, http.StatusOK, `{"current":{"quota_gb":"2000","usage_gb":"412.5"},`+
		`"previous":{"quota_gb":"1000","usage_gb":"150.25"}}`)

	res, err := NewBillingTools(client).getBandwidthUsage(context.Background(), toolRequest(nil))
	require.NoError(t, err)
	require.False(t, res.IsError, resultText(t, res))
	require.Equal(t, "/v2/billing/my/bandwidth_usage", call.path)
	require.Contains(t, resultText(t, res), `"usage_gb": "412.5"`)
}

func TestBillingTools_listPaymentMethods(t *testing.T) {
	client, call := fakeBillingAPI(t, http.StatusOK, `{"payment_methods":[{"id":"12345","description":"Visa ending in 4242",`+
		`"type":"credit_card","is_default":true,"details":{"brand":"visa","last_four":"4242"}}]}`)

	res, err := NewBillingTools(client).listPaymentMethods(context.Background(), toolRequest(nil))
	require.NoError(t, err)
	require.False(t, res.IsError, resultText(t, res))
	require.Equal(t, "/v2/billing/my/payment_methods", call.path)
	require.Contains(t, resultText(t, res), "Visa ending in 4242")
}

func TestBillingTools_listPaymentMethodsEmpty(t *testing.T) {
	client, _ := fakeBillingAPI(t, http.StatusOK, `{}`)

	res, err := NewBillingTools(client).listPaymentMethods(context.Background(), toolRequest(nil))
	require.NoError(t, err)
	require.False(t, res.IsError)
	require.Equal(t, "[]", resultText(t, res))
}

func TestBillingTools_publicAPIError(t *testing.T) {
	client, _ := fakeBillingAPI(t, http.StatusUnauthorized, apiErrorBody)
	tools := NewBillingTools(client)

	for name, handler := range map[string]func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error){
		"standing":        tools.getStanding,
		"bandwidth usage": tools.getBandwidthUsage,
		"payment methods": tools.listPaymentMethods,
	} {
		t.Run(name, func(t *testing.T) {
			res, err := handler(context.Background(), toolRequest(nil))
			require.NoError(t, err)
			require.True(t, res.IsError)
		})
	}
}
