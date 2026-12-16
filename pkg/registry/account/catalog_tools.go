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

const (
	catalogPath            = "v2/catalog"
	defaultCatalogPageSize = 20
	maxCatalogPageSize     = 100
	maxCatalogFilters      = 20
	maxCatalogSkus         = 100
)

// CatalogAttribute is a public attribute of a SKU or price, such as vcpu or gpu_model.
type CatalogAttribute struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Unit  string `json:"unit,omitempty"`
}

// CatalogProductGroup is a product group and the attributes its SKUs can be searched by.
type CatalogProductGroup struct {
	ID                   string   `json:"id"`
	Name                 string   `json:"name"`
	ParentID             string   `json:"parent_id,omitempty"`
	SearchableAttributes []string `json:"searchable_attributes"`
}

// CatalogProductGroups is the response of GET /v2/catalog/product-groups.
type CatalogProductGroups struct {
	Groups []CatalogProductGroup `json:"groups"`
	Terms  string                `json:"terms,omitempty"`
}

// CatalogProductGroupRef identifies a product group.
type CatalogProductGroupRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// CatalogPrice is a current price of a SKU.
type CatalogPrice struct {
	Currency       string `json:"currency"`
	Unit           string `json:"unit"`
	Rate           string `json:"rate"`
	MonthlyCap     string `json:"monthly_cap,omitempty"`
	ListRate       string `json:"list_rate,omitempty"`
	ListMonthlyCap string `json:"list_monthly_cap,omitempty"`
}

// CatalogAllowance is free usage granted by a SKU.
type CatalogAllowance struct {
	Quantity string `json:"quantity"`
	Unit     string `json:"unit"`
}

// CatalogSku is a SKU with its public attributes and current prices.
type CatalogSku struct {
	Sku         string                 `json:"sku"`
	DisplayName string                 `json:"display_name"`
	Group       CatalogProductGroupRef `json:"group"`
	Attributes  []CatalogAttribute     `json:"attributes"`
	Prices      []CatalogPrice         `json:"prices"`
	Allowances  []CatalogAllowance     `json:"allowances"`
}

// CatalogSkuList is the response of the SKU search routes.
type CatalogSkuList struct {
	Group         *CatalogProductGroupRef `json:"group,omitempty"`
	Skus          []CatalogSku            `json:"skus"`
	TotalCount    int                     `json:"total_count"`
	NextPageToken string                  `json:"next_page_token,omitempty"`
	Terms         string                  `json:"terms,omitempty"`
}

// CatalogProductPrice is one way a product is charged, with its usage and amount bounds.
type CatalogProductPrice struct {
	Unit            string             `json:"unit"`
	Rate            string             `json:"rate"`
	MinAmount       string             `json:"min_amount,omitempty"`
	MaxAmount       string             `json:"max_amount,omitempty"`
	MinUsage        string             `json:"min_usage,omitempty"`
	MaxUsage        string             `json:"max_usage,omitempty"`
	Currency        string             `json:"currency"`
	PriceAttributes []CatalogAttribute `json:"price_attributes"`
	ScaledRate      string             `json:"scaled_rate,omitempty"`
	ScaledMaxAmount string             `json:"scaled_max_amount,omitempty"`
}

// CatalogProductAllowance is free usage granted by a product.
type CatalogProductAllowance struct {
	AllowanceID string `json:"allowance_id"`
	Quantity    string `json:"quantity"`
	Unit        string `json:"unit"`
}

// CatalogProduct is the full pricing of a SKU.
type CatalogProduct struct {
	Sku            string                    `json:"sku"`
	DisplayName    string                    `json:"display_name"`
	Category       string                    `json:"category"`
	Prices         []CatalogProductPrice     `json:"prices"`
	Allowances     []CatalogProductAllowance `json:"allowances"`
	Attributes     []CatalogAttribute        `json:"attributes"`
	ProductGroupID string                    `json:"product_group_id,omitempty"`
}

// CatalogProducts is the response of GET /v2/catalog/products.
type CatalogProducts struct {
	Products []CatalogProduct `json:"products"`
	Terms    string           `json:"terms,omitempty"`
}

// CatalogTools provides tool-based handlers for the DigitalOcean product catalog.
type CatalogTools struct {
	client func(ctx context.Context) (*godo.Client, error)
}

// NewCatalogTools creates a new CatalogTools instance.
func NewCatalogTools(client func(ctx context.Context) (*godo.Client, error)) *CatalogTools {
	return &CatalogTools{client: client}
}

// stringList adds each value of the array argument name to query under param.
func stringList(args map[string]any, name, param string, limit int, query url.Values) error {
	raw, ok := args[name]
	if !ok || raw == nil {
		return nil
	}
	values, ok := raw.([]any)
	if !ok {
		return fmt.Errorf("%s must be an array of strings", name)
	}
	if len(values) > limit {
		return fmt.Errorf("%s accepts at most %d values", name, limit)
	}
	for _, v := range values {
		value, ok := v.(string)
		if !ok || value == "" {
			return fmt.Errorf("%s values must be non-empty strings", name)
		}
		query.Add(param, value)
	}
	return nil
}

// listProductGroups lists the catalog's product groups.
func (c *CatalogTools) listProductGroups(ctx context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	client, err := c.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	var groups CatalogProductGroups
	if err := doBillingRequest(ctx, client, http.MethodGet, catalogPath+"/product-groups", nil, nil, &groups); err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}
	if groups.Groups == nil {
		groups.Groups = []CatalogProductGroup{}
	}
	return catalogProductGroupsOut.Result(&groups)
}

// listSkus searches the SKUs in a product group, or the whole catalog when GroupID is empty.
func (c *CatalogTools) listSkus(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	query := url.Values{}
	if err := stringList(args, "Filter", "filter", maxCatalogFilters, query); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if err := stringList(args, "Skus", "skus", maxCatalogSkus, query); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if maxPrice, _ := args["MaxMonthlyPrice"].(string); maxPrice != "" {
		query.Set("max_monthly_price", maxPrice)
	}
	if pageSize, ok := args["PageSize"].(float64); ok {
		if pageSize < 1 || pageSize > maxCatalogPageSize || pageSize != float64(int(pageSize)) {
			return mcp.NewToolResultError(fmt.Sprintf("PageSize must be a whole number between 1 and %d", maxCatalogPageSize)), nil
		}
		query.Set("page_size", strconv.Itoa(int(pageSize)))
	}
	if pageToken, _ := args["PageToken"].(string); pageToken != "" {
		query.Set("page_token", pageToken)
	}

	path := catalogPath + "/skus"
	if groupID, _ := args["GroupID"].(string); groupID != "" {
		path = catalogPath + "/product-groups/" + url.PathEscape(groupID) + "/skus"
	}

	client, err := c.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	var skus CatalogSkuList
	if err := doBillingRequest(ctx, client, http.MethodGet, path, query, nil, &skus); err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}
	if skus.Skus == nil {
		skus.Skus = []CatalogSku{}
	}
	return catalogSkusOut.Result(&skus)
}

// getProduct returns the full pricing of one SKU.
func (c *CatalogTools) getProduct(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	sku, _ := req.GetArguments()["Sku"].(string)
	if sku == "" {
		return mcp.NewToolResultError("Sku is required"), nil
	}

	client, err := c.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	var products CatalogProducts
	if err := doBillingRequest(ctx, client, http.MethodGet, catalogPath+"/products", url.Values{"sku": {sku}}, nil, &products); err != nil {
		return mcp.NewToolResultErrorFromErr("api error", err), nil
	}
	if products.Products == nil {
		products.Products = []CatalogProduct{}
	}
	return catalogProductsOut.Result(&products)
}

// Tools returns the list of server tools for the product catalog.
func (c *CatalogTools) Tools() []server.ServerTool {
	return []server.ServerTool{
		{
			Handler: c.listProductGroups,
			Tool: mcp.NewTool("catalog-product-group-list",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				catalogProductGroupsOut.Schema(),
				mcp.WithDescription("List the product groups in DigitalOcean's public product catalog (Public Preview), "+
					"such as Droplets or GPU Droplets, in tree order. Each group has an id to pass as GroupID to "+
					"catalog-sku-list, its parent_id, and the searchable_attributes its SKUs can be filtered by."),
			),
		},
		{
			Handler: c.listSkus,
			Tool: mcp.NewTool("catalog-sku-list",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				catalogSkusOut.Schema(),
				mcp.WithDescription("Search the SKUs in DigitalOcean's public product catalog (Public Preview), in one "+
					"product group and its child groups, or the whole catalog when GroupID is omitted. Returns each "+
					"SKU's public attributes and current global prices in USD, sorted by SKU and paginated. Prices "+
					"exclude taxes; rate is what is charged now and list_rate the price before dynamic pricing (such as Spot)."),
				mcp.WithString("GroupID",
					mcp.Description("The id of a product group from catalog-product-group-list, such as droplets. Omit to search the whole catalog.")),
				mcp.WithArray("Filter",
					mcp.Items(map[string]any{"type": "string"}),
					mcp.Description("Attribute filters a SKU must all match, up to 20, written as name, operator and value, "+
						"such as vcpu>=16 or gpu_model=nvidia_h100. Operators are =, >, >=, < and <=; = compares text "+
						"without regard to case and the others need a number. Use the group's searchable_attributes.")),
				mcp.WithString("MaxMonthlyPrice",
					mcp.Description("Only return prices whose monthly_cap is at or below this USD amount, such as 100. "+
						"SKUs left with no prices, including uncapped ones, are not returned.")),
				mcp.WithArray("Skus",
					mcp.Items(map[string]any{"type": "string"}),
					mcp.Description("Only return these SKUs, formatted as 1-XX-XXXXX-XXXXX, up to 100.")),
				mcp.WithNumber("PageSize",
					mcp.DefaultNumber(defaultCatalogPageSize),
					mcp.Min(1),
					mcp.Max(maxCatalogPageSize),
					mcp.Description("Number of SKUs per page.")),
				mcp.WithString("PageToken",
					mcp.Description("The next_page_token from the previous response. Omit for the first page.")),
			),
		},
		{
			Handler: c.getProduct,
			Tool: mcp.NewTool("catalog-product-get",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				catalogProductsOut.Schema(),
				mcp.WithDescription("Get the full pricing of one SKU from DigitalOcean's public product catalog (Public "+
					"Preview): every global price with its unit, rate, minimum and maximum amounts and usage, plus "+
					"allowances and public attributes. products is empty when the SKU isn't listed."),
				mcp.WithString("Sku", mcp.Required(),
					mcp.Description("The SKU to look up, formatted as 1-XX-XXXXX-XXXXX, such as 1-DR-DROPL-00700.")),
			),
		},
	}
}
