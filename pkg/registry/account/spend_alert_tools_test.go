package account

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

const spendAlertJSON = `{"id":"7","name":"Monthly budget","threshold_amount":"250.00","milestones_percentages":[50,90,100],` +
	`"scope":{"type":"account"},"created_at":"2026-12-01T15:04:05Z","updated_at":"2026-12-01T15:04:05Z"}`

func validSpendAlertArgs() map[string]any {
	return map[string]any{
		"Name":                  "Monthly budget",
		"ThresholdAmount":       "250.00",
		"MilestonesPercentages": []any{float64(50), float64(90), float64(100)},
	}
}

func TestSpendAlertTools_listSpendAlerts(t *testing.T) {
	client, call := fakeBillingAPI(t, http.StatusOK, `{"spend_alerts":[`+spendAlertJSON+`]}`)

	res, err := NewSpendAlertTools(client).listSpendAlerts(context.Background(), toolRequest(nil))
	require.NoError(t, err)
	require.False(t, res.IsError, resultText(t, res))
	require.Equal(t, http.MethodGet, call.method)
	require.Equal(t, "/v2/billing/my/spend_alerts", call.path)
	require.Contains(t, resultText(t, res), "Monthly budget")
}

func TestSpendAlertTools_listSpendAlertsEmpty(t *testing.T) {
	client, _ := fakeBillingAPI(t, http.StatusOK, `{}`)

	res, err := NewSpendAlertTools(client).listSpendAlerts(context.Background(), toolRequest(nil))
	require.NoError(t, err)
	require.False(t, res.IsError)
	require.Equal(t, "[]", resultText(t, res))
}

func TestSpendAlertTools_getSpendAlert(t *testing.T) {
	for name, id := range map[string]any{"string id": "7", "number id": float64(7)} {
		t.Run(name, func(t *testing.T) {
			client, call := fakeBillingAPI(t, http.StatusOK, `{"spend_alert":`+spendAlertJSON+`}`)

			res, err := NewSpendAlertTools(client).getSpendAlert(context.Background(), toolRequest(map[string]any{
				"SpendAlertID": id,
			}))
			require.NoError(t, err)
			require.False(t, res.IsError, resultText(t, res))
			require.Equal(t, "/v2/billing/my/spend_alerts/7", call.path)
			require.Contains(t, resultText(t, res), `"threshold_amount": "250.00"`)
		})
	}
}

func TestSpendAlertTools_invalidSpendAlertID(t *testing.T) {
	tools := NewSpendAlertTools(unreachableBillingAPI(t))
	for name, id := range map[string]any{
		"missing":        nil,
		"zero":           "0",
		"negative":       float64(-1),
		"fraction":       1.5,
		"not a number":   "abc",
		"path traversal": "7/../../account",
	} {
		t.Run(name, func(t *testing.T) {
			args := map[string]any{}
			if id != nil {
				args["SpendAlertID"] = id
			}
			res, err := tools.getSpendAlert(context.Background(), toolRequest(args))
			require.NoError(t, err)
			require.True(t, res.IsError)
		})
	}
}

func TestSpendAlertTools_createSpendAlert(t *testing.T) {
	client, call := fakeBillingAPI(t, http.StatusOK, `{"spend_alert":`+spendAlertJSON+`}`)

	res, err := NewSpendAlertTools(client).createSpendAlert(context.Background(), toolRequest(validSpendAlertArgs()))
	require.NoError(t, err)
	require.False(t, res.IsError, resultText(t, res))
	require.Equal(t, http.MethodPost, call.method)
	require.Equal(t, "/v2/billing/my/spend_alerts", call.path)
	require.Equal(t, map[string]any{
		"name":                   "Monthly budget",
		"threshold_amount":       "250.00",
		"milestones_percentages": []any{float64(50), float64(90), float64(100)},
		"scope":                  map[string]any{"type": "account"},
	}, call.body)
}

func TestSpendAlertTools_createSpendAlertValidation(t *testing.T) {
	tools := NewSpendAlertTools(unreachableBillingAPI(t))
	with := func(key string, value any) map[string]any {
		args := validSpendAlertArgs()
		if value == nil {
			delete(args, key)
		} else {
			args[key] = value
		}
		return args
	}
	elevenMilestones := make([]any, maxSpendAlertMilestones+1)
	for i := range elevenMilestones {
		elevenMilestones[i] = float64(i + 1)
	}
	for name, args := range map[string]map[string]any{
		"missing name":          with("Name", nil),
		"missing threshold":     with("ThresholdAmount", nil),
		"missing milestones":    with("MilestonesPercentages", nil),
		"empty milestones":      with("MilestonesPercentages", []any{}),
		"too many milestones":   with("MilestonesPercentages", elevenMilestones),
		"milestone above 100":   with("MilestonesPercentages", []any{float64(101)}),
		"milestone below 1":     with("MilestonesPercentages", []any{float64(0)}),
		"fractional milestone":  with("MilestonesPercentages", []any{50.5}),
		"non-numeric milestone": with("MilestonesPercentages", []any{"50"}),
	} {
		t.Run(name, func(t *testing.T) {
			res, err := tools.createSpendAlert(context.Background(), toolRequest(args))
			require.NoError(t, err)
			require.True(t, res.IsError)
		})
	}
}

func TestSpendAlertTools_updateSpendAlert(t *testing.T) {
	client, call := fakeBillingAPI(t, http.StatusOK, `{"spend_alert":`+spendAlertJSON+`}`)

	args := validSpendAlertArgs()
	args["SpendAlertID"] = "7"
	res, err := NewSpendAlertTools(client).updateSpendAlert(context.Background(), toolRequest(args))
	require.NoError(t, err)
	require.False(t, res.IsError, resultText(t, res))
	require.Equal(t, http.MethodPut, call.method)
	require.Equal(t, "/v2/billing/my/spend_alerts/7", call.path)
	require.Equal(t, "Monthly budget", call.body["name"])
	require.Equal(t, map[string]any{"type": "account"}, call.body["scope"])
}

func TestSpendAlertTools_updateSpendAlertRequiresID(t *testing.T) {
	res, err := NewSpendAlertTools(unreachableBillingAPI(t)).updateSpendAlert(context.Background(), toolRequest(validSpendAlertArgs()))
	require.NoError(t, err)
	require.True(t, res.IsError)
}

func TestSpendAlertTools_deleteSpendAlert(t *testing.T) {
	client, call := fakeBillingAPI(t, http.StatusOK, `{}`)

	res, err := NewSpendAlertTools(client).deleteSpendAlert(context.Background(), toolRequest(map[string]any{
		"SpendAlertID": "7",
	}))
	require.NoError(t, err)
	require.False(t, res.IsError, resultText(t, res))
	require.Equal(t, http.MethodDelete, call.method)
	require.Equal(t, "/v2/billing/my/spend_alerts/7", call.path)
	require.Equal(t, "Spend alert deleted successfully", resultText(t, res))
}

func TestSpendAlertTools_APIError(t *testing.T) {
	client, _ := fakeBillingAPI(t, http.StatusNotFound, `{"id":"not_found","message":"spend alert not found"}`)

	res, err := NewSpendAlertTools(client).deleteSpendAlert(context.Background(), toolRequest(map[string]any{
		"SpendAlertID": "7",
	}))
	require.NoError(t, err)
	require.True(t, res.IsError)
	require.Contains(t, resultText(t, res), "spend alert not found")
}
