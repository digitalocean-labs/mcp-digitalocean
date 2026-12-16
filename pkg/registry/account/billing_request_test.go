package account

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/digitalocean/godo"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/require"
)

// apiCall is what a fake billing API saw for one request.
type apiCall struct {
	method string
	path   string
	query  url.Values
	header http.Header
	body   map[string]any
}

// fakeBillingAPI serves status and response for every request and records the last one.
func fakeBillingAPI(t *testing.T, status int, response string) (func(context.Context) (*godo.Client, error), *apiCall) {
	t.Helper()
	call := &apiCall{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call.method = r.Method
		call.path = r.URL.Path
		call.query = r.URL.Query()
		call.header = r.Header.Clone()
		call.body = nil
		if raw, _ := io.ReadAll(r.Body); len(raw) > 0 {
			require.NoError(t, json.Unmarshal(raw, &call.body))
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(srv.Close)
	return func(context.Context) (*godo.Client, error) {
		return godo.New(srv.Client(), godo.SetBaseURL(srv.URL+"/"))
	}, call
}

// unreachableBillingAPI fails the test if a handler calls the API, for input that must be rejected first.
func unreachableBillingAPI(t *testing.T) func(context.Context) (*godo.Client, error) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("API must not be called for invalid input")
	}))
	t.Cleanup(srv.Close)
	return func(context.Context) (*godo.Client, error) {
		return godo.New(srv.Client(), godo.SetBaseURL(srv.URL+"/"))
	}
}

func toolRequest(args map[string]any) mcp.CallToolRequest {
	return mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: args}}
}

func resultText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	require.NotEmpty(t, res.Content)
	text, ok := res.Content[0].(mcp.TextContent)
	require.True(t, ok)
	return text.Text
}

const apiErrorBody = `{"id":"unauthorized","message":"Unable to authenticate you"}`
