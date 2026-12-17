package account

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCostTools_listCosts(t *testing.T) {
	client, call := fakeBillingAPI(t, http.StatusOK, `{"periods":[{"period_start":"2026-11-01","period_end":"2026-11-30",`+
		`"status":"final","gross_total":"120.00","net_total":"100.00","items":[{"name":"Production","gross":"80.00",`+
		`"discount":"-5.00","credit":"-10.00","net":"65.00","resource_count":12}]}]}`)

	res, err := NewCostTools(client).listCosts(context.Background(), toolRequest(map[string]any{
		"StartDate":   "2026-11-01",
		"EndDate":     "2026-11-30",
		"Granularity": "monthly",
		"GroupBy":     "project",
		"Filter":      []any{"Production", "No project"},
	}))
	require.NoError(t, err)
	require.False(t, res.IsError, resultText(t, res))
	require.Equal(t, http.MethodGet, call.method)
	require.Equal(t, "/v2/billing/my/costs", call.path)
	require.Equal(t, "2026-11-01", call.query.Get("start_date"))
	require.Equal(t, "2026-11-30", call.query.Get("end_date"))
	require.Equal(t, "monthly", call.query.Get("granularity"))
	require.Equal(t, "project", call.query.Get("group_by"))
	require.Equal(t, []string{"Production", "No project"}, call.query["filter"])
	require.Contains(t, resultText(t, res), `"resource_count": 12`)
}

func TestCostTools_listCostsOmitsOptionalParams(t *testing.T) {
	client, call := fakeBillingAPI(t, http.StatusOK, `{}`)

	res, err := NewCostTools(client).listCosts(context.Background(), toolRequest(map[string]any{
		"StartDate": "2026-11-01",
		"EndDate":   "2026-11-30",
	}))
	require.NoError(t, err)
	require.False(t, res.IsError)
	require.NotContains(t, call.query, "granularity")
	require.NotContains(t, call.query, "group_by")
	require.NotContains(t, call.query, "filter")
	require.Equal(t, "[]", resultText(t, res))
}

func TestCostTools_listCostsValidation(t *testing.T) {
	tools := NewCostTools(unreachableBillingAPI(t))
	tooMany := make([]any, maxCostFilters+1)
	for i := range tooMany {
		tooMany[i] = "value"
	}
	for name, args := range map[string]map[string]any{
		"missing start date": {"EndDate": "2026-11-30"},
		"missing end date":   {"StartDate": "2026-11-01"},
		"too many filters":   {"StartDate": "2026-11-01", "EndDate": "2026-11-30", "Filter": tooMany},
		"non-string filter":  {"StartDate": "2026-11-01", "EndDate": "2026-11-30", "Filter": []any{float64(1)}},
		"empty filter":       {"StartDate": "2026-11-01", "EndDate": "2026-11-30", "Filter": []any{""}},
	} {
		t.Run(name, func(t *testing.T) {
			res, err := tools.listCosts(context.Background(), toolRequest(args))
			require.NoError(t, err)
			require.True(t, res.IsError)
		})
	}
}

func TestCostTools_listCostDimensions(t *testing.T) {
	client, call := fakeBillingAPI(t, http.StatusOK, `{"type":"projects","values":["Production","No project"]}`)

	res, err := NewCostTools(client).listCostDimensions(context.Background(), toolRequest(map[string]any{
		"Type":      "projects",
		"StartDate": "2026-11-01",
		"EndDate":   "2026-11-30",
	}))
	require.NoError(t, err)
	require.False(t, res.IsError, resultText(t, res))
	require.Equal(t, "/v2/billing/my/costs/dimensions/projects", call.path)
	require.Equal(t, "2026-11-01", call.query.Get("start_date"))
	require.Equal(t, "2026-11-30", call.query.Get("end_date"))
	require.Contains(t, resultText(t, res), "No project")
}

func TestCostTools_listCostDimensionsValidation(t *testing.T) {
	tools := NewCostTools(unreachableBillingAPI(t))
	for name, args := range map[string]map[string]any{
		"missing type":       {"StartDate": "2026-11-01", "EndDate": "2026-11-30"},
		"missing start date": {"Type": "tags", "EndDate": "2026-11-30"},
	} {
		t.Run(name, func(t *testing.T) {
			res, err := tools.listCostDimensions(context.Background(), toolRequest(args))
			require.NoError(t, err)
			require.True(t, res.IsError)
		})
	}
}

func TestCostTools_APIError(t *testing.T) {
	client, _ := fakeBillingAPI(t, http.StatusUnauthorized, apiErrorBody)

	res, err := NewCostTools(client).listCosts(context.Background(), toolRequest(map[string]any{
		"StartDate": "2026-11-01",
		"EndDate":   "2026-11-30",
	}))
	require.NoError(t, err)
	require.True(t, res.IsError)
	require.Contains(t, resultText(t, res), "api error")
}
