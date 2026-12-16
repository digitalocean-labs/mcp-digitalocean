package inferencemodelcatalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/digitalocean/godo"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func catalogListOpt(search string) *godo.ModelCatalogV2ListOptions {
	return &godo.ModelCatalogV2ListOptions{Page: 1, PerPage: 200, Search: search}
}

func catalogList(ids []string) *godo.ModelCatalogV2List {
	data := make([]*godo.ModelCatalogEntryV2, 0, len(ids))
	for _, id := range ids {
		data = append(data, &godo.ModelCatalogEntryV2{ID: id})
	}
	return &godo.ModelCatalogV2List{Data: data}
}

func setupModelToolWithMock(mockAgentPlatform godo.AgentPlatformService) *ModelTool {
	client := func(ctx context.Context) (*godo.Client, error) {
		return &godo.Client{
			AgentPlatform: mockAgentPlatform,
		}, nil
	}
	return NewModelTool(client)
}

func TestModelTool_searchModels(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testUUIDs := []string{
		"12345678-1234-1234-1234-123456789012",
		"87654321-4321-4321-4321-210987654321",
	}

	tests := []struct {
		name          string
		args          map[string]any
		mockSetup     func(*MockAgentPlatformService)
		expectError   bool
		expectGoError bool
		checkUUIDs    bool
	}{
		{
			name: "missing SearchQuery returns all models",
			args: map[string]any{},
			mockSetup: func(m *MockAgentPlatformService) {
				m.EXPECT().ListModelCatalogV2(gomock.Any(), catalogListOpt("")).Return(catalogList(testUUIDs), nil, nil)
			},
			checkUUIDs: true,
		},
		{
			name: "empty SearchQuery returns all models",
			args: map[string]any{"SearchQuery": ""},
			mockSetup: func(m *MockAgentPlatformService) {
				m.EXPECT().ListModelCatalogV2(gomock.Any(), catalogListOpt("")).Return(catalogList(testUUIDs), nil, nil)
			},
			checkUUIDs: true,
		},
		{
			name: "api error",
			args: map[string]any{"SearchQuery": "llama"},
			mockSetup: func(m *MockAgentPlatformService) {
				m.EXPECT().ListModelCatalogV2(gomock.Any(), catalogListOpt("llama")).Return(nil, nil, errors.New("api error"))
			},
			expectError: true,
		},
		{
			name: "success with results",
			args: map[string]any{"SearchQuery": "llama"},
			mockSetup: func(m *MockAgentPlatformService) {
				m.EXPECT().ListModelCatalogV2(gomock.Any(), catalogListOpt("llama")).Return(catalogList(testUUIDs), nil, nil)
			},
			checkUUIDs: true,
		},
		{
			name: "success with no results",
			args: map[string]any{"SearchQuery": "nonexistent"},
			mockSetup: func(m *MockAgentPlatformService) {
				m.EXPECT().ListModelCatalogV2(gomock.Any(), catalogListOpt("nonexistent")).Return(catalogList(nil), nil, nil)
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mock := NewMockAgentPlatformService(ctrl)
			if tc.mockSetup != nil {
				tc.mockSetup(mock)
			}
			tool := setupModelToolWithMock(mock)
			req := mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: tc.args}}
			resp, err := tool.searchModels(context.Background(), req)
			if tc.expectGoError {
				require.Error(t, err)
				return
			}
			if tc.expectError {
				require.NoError(t, err)
				require.NotNil(t, resp)
				require.True(t, resp.IsError)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, resp)
			require.False(t, resp.IsError)
			require.NotEmpty(t, resp.Content)
			textContent, ok := resp.Content[0].(mcp.TextContent)
			require.True(t, ok)
			require.Contains(t, textContent.Text, "model_uuids")

			if tc.checkUUIDs {
				var result struct {
					ModelUUIDs  []string `json:"model_uuids"`
					SearchQuery string   `json:"search_query"`
					Count       int      `json:"count"`
				}
				err := json.Unmarshal([]byte(textContent.Text), &result)
				require.NoError(t, err)
				require.Equal(t, testUUIDs, result.ModelUUIDs, "should return exact UUIDs from mock")
				require.Equal(t, len(testUUIDs), result.Count, "count should match number of UUIDs")
			}
		})
	}
}

func TestModelTool_getModelCard(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testModel := &godo.ModelCatalogEntryV2{
		ID:                       "12345678-1234-1234-1234-123456789012",
		ModelID:                  "llama3.3-70b-instruct",
		Name:                     "Llama 3.3 Instruct (70B)",
		Description:              "An advanced language model with greater capabilities due to its larger size.",
		Provider:                 "MODEL_PROVIDER_DIGITALOCEAN",
		Serving:                  []string{"MODEL_SERVING_SERVERLESS"},
		ContextWindow:            "131072",
		Capabilities:             []string{"inference", "chat"},
		InputModality:            []string{"MODEL_MODALITY_TEXT"},
		OutputModality:           []string{"MODEL_MODALITY_TEXT"},
		ParameterCountInBillions: 70.0,
		Type:                     "chat",
		Pricing: &godo.ModelCatalogPricing{ModelPricing: godo.ModelPricing{
			InputPricePerMillion:  3.0,
			OutputPricePerMillion: 15.0,
		}},
	}

	tests := []struct {
		name          string
		args          map[string]any
		mockSetup     func(*MockAgentPlatformService)
		expectError   bool
		expectGoError bool
		checkModel    bool
	}{
		{
			name:        "missing ModelUUID",
			args:        map[string]any{},
			expectError: true,
		},
		{
			name:        "empty ModelUUID",
			args:        map[string]any{"ModelUUID": ""},
			expectError: true,
		},
		{
			name: "api error",
			args: map[string]any{"ModelUUID": "12345678-1234-1234-1234-123456789012"},
			mockSetup: func(m *MockAgentPlatformService) {
				m.EXPECT().GetModelCatalogCardV2(gomock.Any(), "12345678-1234-1234-1234-123456789012", "").
					Return(nil, nil, errors.New("api error"))
			},
			expectError: true,
		},
		{
			name: "model not found",
			args: map[string]any{"ModelUUID": "99999999-9999-9999-9999-999999999999"},
			mockSetup: func(m *MockAgentPlatformService) {
				m.EXPECT().GetModelCatalogCardV2(gomock.Any(), "99999999-9999-9999-9999-999999999999", "").
					Return(nil, nil, nil)
			},
			expectError: true,
		},
		{
			name: "success",
			args: map[string]any{"ModelUUID": "12345678-1234-1234-1234-123456789012"},
			mockSetup: func(m *MockAgentPlatformService) {
				m.EXPECT().GetModelCatalogCardV2(gomock.Any(), "12345678-1234-1234-1234-123456789012", "").
					Return(testModel, nil, nil)
			},
			checkModel: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mock := NewMockAgentPlatformService(ctrl)
			if tc.mockSetup != nil {
				tc.mockSetup(mock)
			}
			tool := setupModelToolWithMock(mock)
			req := mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: tc.args}}
			resp, err := tool.getModelCard(context.Background(), req)
			if tc.expectGoError {
				require.Error(t, err)
				return
			}
			if tc.expectError {
				require.NoError(t, err)
				require.NotNil(t, resp)
				require.True(t, resp.IsError)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, resp)
			require.False(t, resp.IsError)
			require.NotEmpty(t, resp.Content)
			textContent, ok := resp.Content[0].(mcp.TextContent)
			require.True(t, ok)
			require.Contains(t, textContent.Text, testModel.ID)
			require.Contains(t, textContent.Text, testModel.Name)

			if tc.checkModel {
				var result struct {
					UUID              string                `json:"uuid"`
					Name              string                `json:"name"`
					Description       string                `json:"description,omitempty"`
					Provider          string                `json:"provider,omitempty"`
					ModelAvailability string                `json:"model_availability,omitempty"`
					ContextWindow     string                `json:"context_window,omitempty"`
					Capabilities      []string              `json:"capabilities,omitempty"`
					Modalities        *godo.ModelModalities `json:"modalities,omitempty"`
					ParameterCount    float64               `json:"parameter_count,omitempty"`
					Type              string                `json:"type,omitempty"`
					Pricing           *godo.ModelPricing    `json:"pricing,omitempty"`
				}
				err := json.Unmarshal([]byte(textContent.Text), &result)
				require.NoError(t, err)
				require.Equal(t, testModel.ID, result.UUID, "should return exact UUID")
				require.Equal(t, testModel.Name, result.Name, "should return exact name")
				require.Equal(t, testModel.Description, result.Description, "should return exact description")
				require.Equal(t, "digitalocean", result.Provider, "should strip the enum prefix and fall back to the hosting provider")
				require.Equal(t, "serverless", result.ModelAvailability, "should return the normalized serving surface")
				require.Equal(t, testModel.ContextWindow, result.ContextWindow, "should return exact context window")
				require.Equal(t, testModel.Capabilities, result.Capabilities, "should return exact capabilities")
				require.Equal(t, testModel.ParameterCountInBillions, result.ParameterCount, "should return exact parameter count")
				require.Equal(t, testModel.Type, result.Type, "should return exact type")
				require.NotNil(t, result.Pricing, "should include pricing")
				require.Equal(t, testModel.Pricing.InputPricePerMillion, result.Pricing.InputPricePerMillion, "should return exact input price")
				require.Equal(t, testModel.Pricing.OutputPricePerMillion, result.Pricing.OutputPricePerMillion, "should return exact output price")
				require.NotNil(t, result.Modalities, "should include modalities")
				require.Equal(t, testModel.InputModality, result.Modalities.Input, "should return exact modalities input")
				require.Equal(t, testModel.OutputModality, result.Modalities.Output, "should return exact modalities output")
			}
		})
	}
}

func TestModelTool_Tools(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mock := NewMockAgentPlatformService(ctrl)
	tool := setupModelToolWithMock(mock)

	tools := tool.Tools()
	require.Len(t, tools, 2)

	// Check that both tools are present
	toolNames := make(map[string]bool)
	for _, t := range tools {
		toolNames[t.Tool.Name] = true
	}

	require.True(t, toolNames["inference-model-catalog-search"], "should have inference-model-catalog-search tool")
	require.True(t, toolNames["inference-model-catalog-get-card"], "should have inference-model-catalog-get-card tool")
}

func TestMetadataFromCatalogEntry(t *testing.T) {
	t.Run("creator becomes provider and hosting provider is kept", func(t *testing.T) {
		md := metadataFromCatalogEntry(&godo.ModelCatalogEntryV2{
			ID:       "id-1",
			ModelID:  "llama3.3-70b-instruct",
			Creator:  "Meta",
			Provider: "MODEL_PROVIDER_DIGITALOCEAN",
			Type:     "chat",
		})
		require.Equal(t, "Meta", md.Provider)
		require.Equal(t, "digitalocean", md.HostingProvider)
		require.Equal(t, "llama3.3-70b-instruct", md.ModelID)
		require.Equal(t, "chat", md.Type)
	})

	t.Run("provider is used when there is no creator", func(t *testing.T) {
		md := metadataFromCatalogEntry(&godo.ModelCatalogEntryV2{Provider: "MODEL_PROVIDER_DIGITALOCEAN"})
		require.Equal(t, "digitalocean", md.Provider)
		require.Empty(t, md.HostingProvider)
	})

	t.Run("all serving options are joined", func(t *testing.T) {
		md := metadataFromCatalogEntry(&godo.ModelCatalogEntryV2{
			Serving: []string{"MODEL_SERVING_SERVERLESS", "MODEL_SERVING_DEDICATED"},
		})
		require.Equal(t, "serverless, dedicated", md.ModelAvailability)
	})

	t.Run("no serving options", func(t *testing.T) {
		require.Empty(t, metadataFromCatalogEntry(&godo.ModelCatalogEntryV2{}).ModelAvailability)
	})
}

func TestNormalizeEnum(t *testing.T) {
	require.Equal(t, "serverless", normalizeEnum("MODEL_SERVING_SERVERLESS"))
	require.Equal(t, "digitalocean", normalizeEnum("MODEL_PROVIDER_DIGITALOCEAN"))
	require.Equal(t, "some_value", normalizeEnum("SOME_VALUE"))
	require.Equal(t, "Meta", normalizeEnum("Meta"))
	require.Equal(t, "IBM", normalizeEnum("IBM"))
	require.Equal(t, "chat", normalizeEnum(" chat "))
	require.Equal(t, "", normalizeEnum(""))
}

func TestModelTool_getModelCard_ByModelID(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	entry := &godo.ModelCatalogEntryV2{ID: "cat-id-1", ModelID: "llama3.3-70b-instruct", Name: "Llama 3.3"}

	t.Run("explicit ModelID argument", func(t *testing.T) {
		mock := NewMockAgentPlatformService(ctrl)
		mock.EXPECT().GetModelCatalogCardV2(gomock.Any(), "", "llama3.3-70b-instruct").Return(entry, nil, nil)
		tool := setupModelToolWithMock(mock)

		resp, err := tool.getModelCard(context.Background(), mcp.CallToolRequest{
			Params: mcp.CallToolParams{Arguments: map[string]any{"ModelID": "llama3.3-70b-instruct"}},
		})
		require.NoError(t, err)
		require.False(t, resp.IsError)
		require.Contains(t, resp.Content[0].(mcp.TextContent).Text, "cat-id-1")
	})

	t.Run("name passed as ModelUUID falls back to model ID on 404", func(t *testing.T) {
		notFound := &godo.Response{Response: &http.Response{StatusCode: http.StatusNotFound}}
		mock := NewMockAgentPlatformService(ctrl)
		gomock.InOrder(
			mock.EXPECT().GetModelCatalogCardV2(gomock.Any(), "llama3.3-70b-instruct", "").Return(nil, notFound, errors.New("404 not found")),
			mock.EXPECT().GetModelCatalogCardV2(gomock.Any(), "", "llama3.3-70b-instruct").Return(entry, nil, nil),
		)
		tool := setupModelToolWithMock(mock)

		resp, err := tool.getModelCard(context.Background(), mcp.CallToolRequest{
			Params: mcp.CallToolParams{Arguments: map[string]any{"ModelUUID": "llama3.3-70b-instruct"}},
		})
		require.NoError(t, err)
		require.False(t, resp.IsError)
		require.Contains(t, resp.Content[0].(mcp.TextContent).Text, "cat-id-1")
	})

	t.Run("non-404 errors are not retried", func(t *testing.T) {
		serverErr := &godo.Response{Response: &http.Response{StatusCode: http.StatusInternalServerError}}
		mock := NewMockAgentPlatformService(ctrl)
		mock.EXPECT().GetModelCatalogCardV2(gomock.Any(), "some-id", "").Return(nil, serverErr, errors.New("boom"))
		tool := setupModelToolWithMock(mock)

		resp, err := tool.getModelCard(context.Background(), mcp.CallToolRequest{
			Params: mcp.CallToolParams{Arguments: map[string]any{"ModelUUID": "some-id"}},
		})
		require.NoError(t, err)
		require.True(t, resp.IsError)
	})
}

func pagedResponse(next string) *godo.Response {
	resp := &godo.Response{}
	if next != "" {
		resp.Links = &godo.Links{Pages: &godo.Pages{Next: next}}
	}
	return resp
}

func catalogPage(prefix string, from, to int) *godo.ModelCatalogV2List {
	ids := make([]string, 0, to-from)
	for i := from; i < to; i++ {
		ids = append(ids, fmt.Sprintf("%s-%d", prefix, i))
	}
	return catalogList(ids)
}

func pageOpt(page int) *godo.ModelCatalogV2ListOptions {
	return &godo.ModelCatalogV2ListOptions{Page: page, PerPage: catalogPageSize}
}

func TestModelTool_listCatalog_MultiPage(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mock := NewMockAgentPlatformService(ctrl)
	gomock.InOrder(
		mock.EXPECT().ListModelCatalogV2(gomock.Any(), pageOpt(1)).Return(catalogPage("m", 0, 200), pagedResponse("https://api.example/p2"), nil),
		mock.EXPECT().ListModelCatalogV2(gomock.Any(), pageOpt(2)).Return(catalogPage("m", 200, 400), pagedResponse("https://api.example/p3"), nil),
		mock.EXPECT().ListModelCatalogV2(gomock.Any(), pageOpt(3)).Return(catalogPage("m", 400, 450), pagedResponse(""), nil),
	)
	tool := setupModelToolWithMock(mock)

	entries, err := tool.listCatalog(context.Background(), "")
	require.NoError(t, err)
	require.Len(t, entries, 450)
	require.Equal(t, "m-0", entries[0].ID)
	require.Equal(t, "m-449", entries[449].ID)
}

func TestModelTool_listCatalog_CapsEntries(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	// The API keeps reporting a next page with fresh IDs; the cap must stop it.
	mock := NewMockAgentPlatformService(ctrl)
	pages := maxCatalogEntries / catalogPageSize
	for p := 1; p <= pages; p++ {
		mock.EXPECT().ListModelCatalogV2(gomock.Any(), pageOpt(p)).
			Return(catalogPage("m", (p-1)*catalogPageSize, p*catalogPageSize), pagedResponse(fmt.Sprintf("https://api.example/p%d", p+1)), nil)
	}
	tool := setupModelToolWithMock(mock)

	entries, err := tool.listCatalog(context.Background(), "")
	require.NoError(t, err)
	require.Len(t, entries, maxCatalogEntries)
}

func TestModelTool_listCatalog_StopsWhenPageParamIgnored(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	// The API ignores the page parameter and always returns the same rows with
	// a next link: the second page adds no new IDs, so paging stops there.
	mock := NewMockAgentPlatformService(ctrl)
	gomock.InOrder(
		mock.EXPECT().ListModelCatalogV2(gomock.Any(), pageOpt(1)).Return(catalogPage("m", 0, 10), pagedResponse("https://api.example/next"), nil),
		mock.EXPECT().ListModelCatalogV2(gomock.Any(), pageOpt(2)).Return(catalogPage("m", 0, 10), pagedResponse("https://api.example/next"), nil),
	)
	tool := setupModelToolWithMock(mock)

	entries, err := tool.listCatalog(context.Background(), "")
	require.NoError(t, err)
	require.Len(t, entries, 10)
}

func TestModelTool_listCatalog_StopsWhenNextLinkRepeats(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mock := NewMockAgentPlatformService(ctrl)
	gomock.InOrder(
		mock.EXPECT().ListModelCatalogV2(gomock.Any(), pageOpt(1)).Return(catalogPage("m", 0, 5), pagedResponse("https://api.example/next"), nil),
		mock.EXPECT().ListModelCatalogV2(gomock.Any(), pageOpt(2)).Return(catalogPage("m", 5, 10), pagedResponse("https://api.example/next"), nil),
	)
	tool := setupModelToolWithMock(mock)

	entries, err := tool.listCatalog(context.Background(), "")
	require.NoError(t, err)
	require.Len(t, entries, 10)
}

func TestModelTool_listCatalog_PageError(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mock := NewMockAgentPlatformService(ctrl)
	gomock.InOrder(
		mock.EXPECT().ListModelCatalogV2(gomock.Any(), pageOpt(1)).Return(catalogPage("m", 0, 5), pagedResponse("https://api.example/p2"), nil),
		mock.EXPECT().ListModelCatalogV2(gomock.Any(), pageOpt(2)).Return(nil, nil, errors.New("api error")),
	)
	tool := setupModelToolWithMock(mock)

	_, err := tool.listCatalog(context.Background(), "")
	require.Error(t, err)
}
