package registry

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"

	"github.com/digitalocean/godo"
	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/require"
)

func listRegisteredTools(t *testing.T, services ...string) map[string]bool {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	s := server.NewMCPServer("test", "0.0.0")
	getClient := func(context.Context) (*godo.Client, error) {
		return nil, nil
	}
	require.NoError(t, Register(logger, s, getClient, services...))

	raw := s.HandleMessage(t.Context(), []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	encoded, err := json.Marshal(raw)
	require.NoError(t, err)

	var resp struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(encoded, &resp))

	names := make(map[string]bool, len(resp.Result.Tools))
	for _, tool := range resp.Result.Tools {
		names[tool.Name] = true
	}
	return names
}

func TestRegisterDocsOnlySkipsAccountCommonTools(t *testing.T) {
	tools := listRegisteredTools(t, "docs")
	require.True(t, tools["docs-search"])
	require.True(t, tools["docs-region-availability"])
	require.False(t, tools["region-list"], "docs-only server must not register authenticated common tools")
	require.Len(t, tools, 7)
}

func TestRegisterAuthenticatedServicesIncludeCommonTools(t *testing.T) {
	for _, services := range [][]string{{"droplets"}, {"droplets", "docs"}} {
		tools := listRegisteredTools(t, services...)
		require.True(t, tools["region-list"], "services %v should include region-list", services)
	}
}
