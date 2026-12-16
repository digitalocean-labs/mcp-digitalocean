package inferencemodelcatalog

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/digitalocean/godo"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"mcp-digitalocean/pkg/registry/common"
)

const (
	// catalogPageSize is the number of catalog rows requested per page.
	catalogPageSize = 200
	// maxCatalogEntries is the hard cap on the number of catalog entries
	// listCatalog returns, regardless of how many pages the API reports.
	maxCatalogEntries = 1000
)

// enumPrefixes are the raw API enum prefixes stripped from catalog values
// (e.g. MODEL_SERVING_SERVERLESS is reported as "serverless").
var enumPrefixes = []string{
	"MODEL_SERVING_",
	"MODEL_PROVIDER_",
	"MODEL_TYPE_",
}

// ModelTool provides model catalog management tools
type ModelTool struct {
	client func(ctx context.Context) (*godo.Client, error)
}

// ModelMetadata represents model card metadata
type ModelMetadata struct {
	UUID    string `json:"uuid"`
	ModelID string `json:"model_id,omitempty"`
	Name    string `json:"name"`
	// Description is the model description.
	Description string `json:"description,omitempty"`
	// Provider is the model author (the catalog "creator", e.g. "Meta"). It
	// falls back to the hosting provider when the catalog has no creator.
	Provider string `json:"provider,omitempty"`
	// HostingProvider is the infrastructure provider serving the model
	// (e.g. "digitalocean"). Only set when it differs from Provider.
	HostingProvider string `json:"hosting_provider,omitempty"`
	// ModelAvailability lists every serving option, comma separated
	// (e.g. "serverless, dedicated").
	ModelAvailability string                        `json:"model_availability,omitempty"`
	ContextWindow     string                        `json:"context_window,omitempty"`
	Capabilities      []string                      `json:"capabilities,omitempty"`
	Modalities        *godo.ModelModalities         `json:"modalities,omitempty"`
	ParameterCount    float64                       `json:"parameter_count,omitempty"`
	Type              string                        `json:"type,omitempty"`
	Pricing           *godo.ModelPricing            `json:"pricing,omitempty"`
	Performance       *godo.ModelCatalogPerformance `json:"performance,omitempty"`
}

// NewModelTool creates a new ModelTool instance
func NewModelTool(client func(ctx context.Context) (*godo.Client, error)) *ModelTool {
	return &ModelTool{
		client: client,
	}
}

// getModelMetadata fetches a V2 catalog card by catalog ID. If the catalog has
// no entry with that ID (404) the value is retried as an inference model ID,
// so names such as "llama3.3-70b-instruct" also resolve.
func (m *ModelTool) getModelMetadata(ctx context.Context, ref string) (*ModelMetadata, error) {
	return m.getModelMetadataByRef(ctx, ref, "")
}

// getModelMetadataByRef fetches a V2 catalog card by catalog ID and/or
// inference model ID.
func (m *ModelTool) getModelMetadataByRef(ctx context.Context, id, modelID string) (*ModelMetadata, error) {
	client, err := m.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	model, resp, err := client.AgentPlatform.GetModelCatalogCardV2(ctx, id, modelID)
	if err != nil && id != "" && modelID == "" && resp != nil && resp.Response != nil && resp.StatusCode == http.StatusNotFound {
		// The value is not a catalog ID; try it as an inference model ID.
		model, _, err = client.AgentPlatform.GetModelCatalogCardV2(ctx, "", id)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get model: %w", err)
	}

	if model == nil {
		return nil, fmt.Errorf("model '%s' not found", strings.TrimSpace(id+" "+modelID))
	}

	return metadataFromCatalogEntry(model), nil
}

func metadataFromCatalogEntry(model *godo.ModelCatalogEntryV2) *ModelMetadata {
	serving := make([]string, 0, len(model.Serving))
	for _, s := range model.Serving {
		if v := normalizeEnum(s); v != "" {
			serving = append(serving, v)
		}
	}

	var modalities *godo.ModelModalities
	if len(model.InputModality) > 0 || len(model.OutputModality) > 0 {
		modalities = &godo.ModelModalities{
			Input:  model.InputModality,
			Output: model.OutputModality,
		}
	}

	// In v2 the model author moved to Creator and Provider is the hosting
	// provider. Report the author as Provider, falling back to the hosting
	// provider, and keep the hosting provider for filtering.
	hosting := normalizeEnum(model.Provider)
	provider := strings.TrimSpace(model.Creator)
	if provider == "" {
		provider = hosting
		hosting = ""
	}
	if strings.EqualFold(provider, hosting) {
		hosting = ""
	}

	return &ModelMetadata{
		UUID:              model.ID,
		ModelID:           model.ModelID,
		Name:              model.Name,
		Description:       model.Description,
		Provider:          provider,
		HostingProvider:   hosting,
		ModelAvailability: strings.Join(serving, ", "),
		ContextWindow:     model.ContextWindow,
		Capabilities:      model.Capabilities,
		Modalities:        modalities,
		ParameterCount:    model.ParameterCountInBillions,
		Type:              normalizeEnum(model.Type),
		Pricing:           catalogPricing(model.Pricing),
		Performance:       model.Performance,
	}
}

// normalizeEnum strips known API enum prefixes and lowercases raw enum values
// (MODEL_SERVING_SERVERLESS -> serverless). Values that are not upper-case,
// underscore-separated enums, such as "Meta", "IBM" or "chat", are returned
// trimmed and otherwise unchanged.
func normalizeEnum(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || !strings.Contains(s, "_") || s != strings.ToUpper(s) {
		return s
	}
	for _, prefix := range enumPrefixes {
		if strings.HasPrefix(s, prefix) {
			s = strings.TrimPrefix(s, prefix)
			break
		}
	}
	return strings.ToLower(s)
}

func catalogPricing(pricing *godo.ModelCatalogPricing) *godo.ModelPricing {
	if pricing == nil {
		return nil
	}
	shared := pricing.ModelPricing
	return &shared
}

// searchModels searches for models in the catalog using a search string
func (m *ModelTool) searchModels(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	// Default to empty string if SearchQuery is not provided (returns all models)
	searchQuery, ok := req.GetArguments()["SearchQuery"].(string)
	if !ok {
		searchQuery = ""
	}

	entries, err := m.listCatalog(ctx, searchQuery)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to search models", err), nil
	}

	uuids := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry == nil || entry.ID == "" {
			continue
		}
		uuids = append(uuids, entry.ID)
	}

	return searchOut.Result(modelSearchResult{
		ModelUUIDs:  uuids,
		SearchQuery: searchQuery,
		Count:       len(uuids),
	})
}

// listCatalog pages through List Model Catalog V2 and returns at most
// maxCatalogEntries entries. Paging stops early when the API reports no next
// page, repeats the same next link, or returns a page with no new entries
// (which happens if the API ignores the page parameter).
func (m *ModelTool) listCatalog(ctx context.Context, searchQuery string) ([]*godo.ModelCatalogEntryV2, error) {
	client, err := m.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	var entries []*godo.ModelCatalogEntryV2
	seen := make(map[string]struct{})
	lastNext := ""
	for page := 1; len(entries) < maxCatalogEntries; page++ {
		list, resp, err := client.AgentPlatform.ListModelCatalogV2(ctx, &godo.ModelCatalogV2ListOptions{
			Page:    page,
			PerPage: catalogPageSize,
			Search:  searchQuery,
		})
		if err != nil {
			return nil, err
		}

		added := 0
		if list != nil {
			for _, entry := range list.Data {
				if entry == nil {
					continue
				}
				if entry.ID != "" {
					if _, dup := seen[entry.ID]; dup {
						continue
					}
					seen[entry.ID] = struct{}{}
				}
				entries = append(entries, entry)
				added++
				if len(entries) >= maxCatalogEntries {
					break
				}
			}
		}

		next := nextPageLink(resp)
		if next == "" || next == lastNext || added == 0 {
			break
		}
		lastNext = next
	}
	return entries, nil
}

// nextPageLink returns the next-page link of a list response, or "" if none.
func nextPageLink(resp *godo.Response) string {
	if resp == nil || resp.Links == nil || resp.Links.Pages == nil {
		return ""
	}
	return resp.Links.Pages.Next
}

// getModelCard retrieves metadata for a specific model
func (m *ModelTool) getModelCard(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	modelUUID, _ := args["ModelUUID"].(string)
	modelID, _ := args["ModelID"].(string)
	modelUUID = strings.TrimSpace(modelUUID)
	modelID = strings.TrimSpace(modelID)
	if modelUUID == "" && modelID == "" {
		return mcp.NewToolResultError("ModelUUID or ModelID is required"), nil
	}

	metadata, err := m.getModelMetadataByRef(ctx, modelUUID, modelID)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to get model", err), nil
	}

	return modelCardOut.Result(metadata)
}

// Tools returns the list of server tools for model catalog management
func (m *ModelTool) Tools() []server.ServerTool {
	return []server.ServerTool{
		{
			Handler: m.searchModels,
			Tool: mcp.NewTool(
				"inference-model-catalog-search",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				searchOut.Schema(),
				mcp.WithDescription("Search the V2 model catalog. Returns catalog IDs for models that match the search query (at most 1000 entries). An empty or missing search query returns every catalog model visible to the authenticated account, up to that limit."),
				mcp.WithString("SearchQuery", mcp.Description("Search query string to find models (optional; empty or omitted returns all models)")),
			),
		},
		{
			Handler: m.getModelCard,
			Tool: mcp.NewTool(
				"inference-model-catalog-get-card",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				modelCardOut.Schema(),
				mcp.WithDescription("Get the V2 model catalog card for a catalog ID or an inference model ID (for example llama3.3-70b-instruct). Provide ModelUUID, ModelID, or both."),
				mcp.WithString("ModelUUID", mcp.Description("Catalog ID of the model, as returned by inference-model-catalog-search")),
				mcp.WithString("ModelID", mcp.Description("Inference model ID/name of the model (e.g. 'llama3.3-70b-instruct'); use this when you do not have the catalog ID")),
			),
		},
	}
}
