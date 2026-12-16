package account

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/digitalocean/godo"
	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/require"
)

// TestCatalogStructuredOutput runs each catalog tool through an MCPServer with
// WithOutputSchemaValidation, so the server checks structuredContent against
// the declared outputSchema.
func TestCatalogStructuredOutput(t *testing.T) {
	sku := `{"sku":"1-DR-DROPL-00700","display_name":"Droplet 16 vCPU","group":{"id":"droplet-dedicated-amd",` +
		`"name":"Dedicated AMD"},"attributes":[{"name":"memory","value":"64","unit":"GIB"},{"name":"vcpu","value":"16"}],` +
		`"prices":[{"currency":"USD","unit":"ITEM_PER_SECOND","rate":"0.000322632915","monthly_cap":"864.14"}],` +
		`"allowances":[{"quantity":"8000","unit":"GIB"}]}`
	terms := `"terms":"All prices are exclusive of applicable taxes."`
	responses := map[string]string{
		"/v2/catalog/product-groups": `{"groups":[{"id":"droplets","name":"Droplets","searchable_attributes":["vcpu"]},` +
			`{"id":"droplet-dedicated-amd","name":"Dedicated AMD","parent_id":"droplets","searchable_attributes":["vcpu"]}],` + terms + `}`,
		"/v2/catalog/product-groups/droplets/skus": `{"group":{"id":"droplets","name":"Droplets"},"skus":[` + sku +
			`],"total_count":2,"next_page_token":"eyJvZmZzZXQiOjF9",` + terms + `}`,
		"/v2/catalog/products": `{"products":[{"sku":"1-DR-DROPL-00700","display_name":"Droplet 16 vCPU","category":"COMPUTE",` +
			`"prices":[{"unit":"ITEM_PER_SECOND","rate":"0.000322632915","max_amount":"864.14","min_usage":"60","currency":"USD",` +
			`"price_attributes":[]}],"allowances":[{"allowance_id":"bandwidth","quantity":"8000","unit":"GIB"}],` +
			`"attributes":[{"name":"vcpu","value":"16"}],"product_group_id":"droplet-dedicated-amd"}],` + terms + `}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := responses[r.URL.Path]
		if !ok || r.Method != http.MethodGet {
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
	svr.AddTools(NewCatalogTools(clientFn).Tools()...)

	ctx := context.Background()
	svr.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize",`+
		`"params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`))

	for tool, args := range map[string]map[string]any{
		"catalog-product-group-list": {},
		"catalog-sku-list":           {"GroupID": "droplets", "Filter": []string{"vcpu>=16"}, "PageSize": 1},
		"catalog-product-get":        {"Sku": "1-DR-DROPL-00700"},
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
			require.Contains(t, resp.Result.StructuredContent, "terms", "tool dropped the terms: %s", raw)
		})
	}
}

func TestCatalogTools_listProductGroups(t *testing.T) {
	client, call := fakeBillingAPI(t, http.StatusOK, `{"groups":[{"id":"droplets","name":"Droplets",`+
		`"searchable_attributes":["vcpu","memory"]}],"terms":"All prices are exclusive of applicable taxes."}`)

	res, err := NewCatalogTools(client).listProductGroups(context.Background(), toolRequest(nil))
	require.NoError(t, err)
	require.False(t, res.IsError, resultText(t, res))
	require.Equal(t, http.MethodGet, call.method)
	require.Equal(t, "/v2/catalog/product-groups", call.path)
	require.Empty(t, call.query)
	require.Contains(t, resultText(t, res), `"searchable_attributes"`)
	require.Contains(t, resultText(t, res), "exclusive of applicable taxes")
}

func TestCatalogTools_listSkusInGroup(t *testing.T) {
	client, call := fakeBillingAPI(t, http.StatusOK, `{"group":{"id":"droplets","name":"Droplets"},"skus":[{"sku":"1-DR-DROPL-00700",`+
		`"display_name":"Droplet 16 vCPU","group":{"id":"droplets","name":"Droplets"},"attributes":[],"prices":[{"currency":"USD",`+
		`"unit":"ITEM_PER_SECOND","rate":"0.0003","monthly_cap":"864.14"}],"allowances":[]}],"total_count":7,`+
		`"next_page_token":"eyJvZmZzZXQiOjF9","terms":"t"}`)

	res, err := NewCatalogTools(client).listSkus(context.Background(), toolRequest(map[string]any{
		"GroupID":         "droplets",
		"Filter":          []any{"vcpu>=16", "memory=64"},
		"MaxMonthlyPrice": "900",
		"Skus":            []any{"1-DR-DROPL-00700"},
		"PageSize":        float64(1),
		"PageToken":       "eyJvZmZzZXQiOjB9",
	}))
	require.NoError(t, err)
	require.False(t, res.IsError, resultText(t, res))
	require.Equal(t, "/v2/catalog/product-groups/droplets/skus", call.path)
	require.Equal(t, []string{"vcpu>=16", "memory=64"}, call.query["filter"])
	require.Equal(t, "900", call.query.Get("max_monthly_price"))
	require.Equal(t, []string{"1-DR-DROPL-00700"}, call.query["skus"])
	require.Equal(t, "1", call.query.Get("page_size"))
	require.Equal(t, "eyJvZmZzZXQiOjB9", call.query.Get("page_token"))
	require.Contains(t, resultText(t, res), `"total_count": 7`)
	require.Contains(t, resultText(t, res), `"next_page_token": "eyJvZmZzZXQiOjF9"`)
}

func TestCatalogTools_listSkusWholeCatalog(t *testing.T) {
	client, call := fakeBillingAPI(t, http.StatusOK, `{"total_count":0}`)

	res, err := NewCatalogTools(client).listSkus(context.Background(), toolRequest(map[string]any{}))
	require.NoError(t, err)
	require.False(t, res.IsError, resultText(t, res))
	require.Equal(t, "/v2/catalog/skus", call.path)
	require.Empty(t, call.query)
	require.Contains(t, resultText(t, res), `"skus": []`)
}

func TestCatalogTools_listSkusValidation(t *testing.T) {
	tools := NewCatalogTools(unreachableBillingAPI(t))
	tooManyFilters := make([]any, maxCatalogFilters+1)
	for i := range tooManyFilters {
		tooManyFilters[i] = "vcpu>=1"
	}
	tooManySkus := make([]any, maxCatalogSkus+1)
	for i := range tooManySkus {
		tooManySkus[i] = "1-DR-DROPL-00700"
	}
	for name, args := range map[string]map[string]any{
		"too many filters":    {"Filter": tooManyFilters},
		"non-string filter":   {"Filter": []any{float64(1)}},
		"empty filter":        {"Filter": []any{""}},
		"filter not an array": {"Filter": "vcpu>=16"},
		"too many skus":       {"Skus": tooManySkus},
		"page size too small": {"PageSize": float64(0)},
		"page size too large": {"PageSize": float64(maxCatalogPageSize + 1)},
		"fractional page":     {"PageSize": float64(1.5)},
	} {
		t.Run(name, func(t *testing.T) {
			res, err := tools.listSkus(context.Background(), toolRequest(args))
			require.NoError(t, err)
			require.True(t, res.IsError)
		})
	}
}

func TestCatalogTools_getProduct(t *testing.T) {
	client, call := fakeBillingAPI(t, http.StatusOK, `{"products":[{"sku":"1-DR-DROPL-00700","display_name":"Droplet 16 vCPU",`+
		`"category":"COMPUTE","prices":[{"unit":"ITEM_PER_SECOND","rate":"0.0003","max_amount":"864.14","currency":"USD",`+
		`"price_attributes":[]}],"allowances":[],"attributes":[],"product_group_id":"droplets"}],"terms":"t"}`)

	res, err := NewCatalogTools(client).getProduct(context.Background(), toolRequest(map[string]any{"Sku": "1-DR-DROPL-00700"}))
	require.NoError(t, err)
	require.False(t, res.IsError, resultText(t, res))
	require.Equal(t, "/v2/catalog/products", call.path)
	require.Equal(t, []string{"1-DR-DROPL-00700"}, call.query["sku"])
	require.Contains(t, resultText(t, res), `"max_amount": "864.14"`)
}

func TestCatalogTools_getProductUnlisted(t *testing.T) {
	client, _ := fakeBillingAPI(t, http.StatusOK, `{"terms":"t"}`)

	res, err := NewCatalogTools(client).getProduct(context.Background(), toolRequest(map[string]any{"Sku": "1-DR-DROPL-99999"}))
	require.NoError(t, err)
	require.False(t, res.IsError, resultText(t, res))
	require.Contains(t, resultText(t, res), `"products": []`)
}

func TestCatalogTools_getProductRequiresSku(t *testing.T) {
	res, err := NewCatalogTools(unreachableBillingAPI(t)).getProduct(context.Background(), toolRequest(map[string]any{}))
	require.NoError(t, err)
	require.True(t, res.IsError)
}

func TestCatalogTools_APIError(t *testing.T) {
	client, _ := fakeBillingAPI(t, http.StatusBadRequest, `{"id":"bad_request","message":"attribute \"foo\" is not searchable here"}`)

	res, err := NewCatalogTools(client).listSkus(context.Background(), toolRequest(map[string]any{"Filter": []any{"foo=1"}}))
	require.NoError(t, err)
	require.True(t, res.IsError)
	require.Contains(t, resultText(t, res), "not searchable")
}
