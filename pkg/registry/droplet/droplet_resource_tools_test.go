package droplet

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/digitalocean/godo"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestDropletTool_listDropletSnapshots(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	tests := []struct {
		name        string
		args        map[string]any
		mockSetup   func(*MockDropletsService)
		expectError bool
	}{
		{
			name: "Successful list",
			args: map[string]any{"ID": float64(123)},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					Snapshots(gomock.Any(), 123, gomock.Any()).
					Return([]godo.Image{{ID: 456, Name: "snapshot-1", Type: "snapshot"}}, nil, nil).
					Times(1)
			},
		},
		{
			name: "API error",
			args: map[string]any{"ID": float64(456)},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					Snapshots(gomock.Any(), 456, gomock.Any()).
					Return(nil, nil, errors.New("api error")).
					Times(1)
			},
			expectError: true,
		},
		{
			name:        "Missing ID",
			args:        map[string]any{},
			mockSetup:   nil,
			expectError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mockDroplets := NewMockDropletsService(ctrl)
			mockActions := NewMockDropletActionsService(ctrl)
			if tc.mockSetup != nil {
				tc.mockSetup(mockDroplets)
			}
			tool := setupDropletToolWithMocks(mockDroplets, mockActions)

			resp, err := tool.listDropletSnapshots(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: tc.args}})
			require.NoError(t, err)
			require.Equal(t, tc.expectError, resp.IsError)
		})
	}
}

func TestDropletTool_listDropletBackups(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	tests := []struct {
		name        string
		args        map[string]any
		mockSetup   func(*MockDropletsService)
		expectError bool
	}{
		{
			name: "Successful list",
			args: map[string]any{"ID": float64(123)},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					Backups(gomock.Any(), 123, gomock.Any()).
					Return([]godo.Image{{ID: 789, Name: "backup-1", Type: "backup"}}, nil, nil).
					Times(1)
			},
		},
		{
			name: "API error",
			args: map[string]any{"ID": float64(456)},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					Backups(gomock.Any(), 456, gomock.Any()).
					Return(nil, nil, errors.New("api error")).
					Times(1)
			},
			expectError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mockDroplets := NewMockDropletsService(ctrl)
			mockActions := NewMockDropletActionsService(ctrl)
			if tc.mockSetup != nil {
				tc.mockSetup(mockDroplets)
			}
			tool := setupDropletToolWithMocks(mockDroplets, mockActions)

			resp, err := tool.listDropletBackups(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: tc.args}})
			require.NoError(t, err)
			require.Equal(t, tc.expectError, resp.IsError)
		})
	}
}

func TestDropletTool_listDropletActions(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	tests := []struct {
		name        string
		args        map[string]any
		mockSetup   func(*MockDropletsService)
		expectError bool
	}{
		{
			name: "Successful list",
			args: map[string]any{"ID": float64(123)},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					Actions(gomock.Any(), 123, gomock.Any()).
					Return([]godo.Action{{ID: 1, Status: "completed"}}, nil, nil).
					Times(1)
			},
		},
		{
			name: "API error",
			args: map[string]any{"ID": float64(456)},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					Actions(gomock.Any(), 456, gomock.Any()).
					Return(nil, nil, errors.New("api error")).
					Times(1)
			},
			expectError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mockDroplets := NewMockDropletsService(ctrl)
			mockActions := NewMockDropletActionsService(ctrl)
			if tc.mockSetup != nil {
				tc.mockSetup(mockDroplets)
			}
			tool := setupDropletToolWithMocks(mockDroplets, mockActions)

			resp, err := tool.listDropletActions(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: tc.args}})
			require.NoError(t, err)
			require.Equal(t, tc.expectError, resp.IsError)
		})
	}
}

func TestDropletTool_listBackupPolicies(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	tests := []struct {
		name        string
		args        map[string]any
		mockSetup   func(*MockDropletsService)
		expectError bool
	}{
		{
			name: "Successful list",
			args: map[string]any{},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					ListBackupPolicies(gomock.Any(), gomock.Any()).
					Return(map[int]*godo.DropletBackupPolicy{
						123: {DropletID: 123, BackupEnabled: true},
						456: {DropletID: 456, BackupEnabled: false},
					}, nil, nil).
					Times(1)
			},
		},
		{
			name: "API error",
			args: map[string]any{},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					ListBackupPolicies(gomock.Any(), gomock.Any()).
					Return(nil, nil, errors.New("api error")).
					Times(1)
			},
			expectError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mockDroplets := NewMockDropletsService(ctrl)
			mockActions := NewMockDropletActionsService(ctrl)
			if tc.mockSetup != nil {
				tc.mockSetup(mockDroplets)
			}
			tool := setupDropletToolWithMocks(mockDroplets, mockActions)

			resp, err := tool.listBackupPolicies(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: tc.args}})
			require.NoError(t, err)
			require.Equal(t, tc.expectError, resp.IsError)

			if !tc.expectError {
				var entries []dropletBackupPolicyEntry
				require.NoError(t, json.Unmarshal([]byte(resp.Content[0].(mcp.TextContent).Text), &entries))
				require.Len(t, entries, 2)
				require.Equal(t, 123, entries[0].DropletID)
				require.Equal(t, 456, entries[1].DropletID)
			}
		})
	}
}

func TestDropletTool_listSupportedBackupPolicies(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	tests := []struct {
		name        string
		mockSetup   func(*MockDropletsService)
		expectError bool
	}{
		{
			name: "Successful list",
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					ListSupportedBackupPolicies(gomock.Any()).
					Return([]*godo.SupportedBackupPolicy{{Name: "weekly"}}, nil, nil).
					Times(1)
			},
		},
		{
			name: "API error",
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					ListSupportedBackupPolicies(gomock.Any()).
					Return(nil, nil, errors.New("api error")).
					Times(1)
			},
			expectError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mockDroplets := NewMockDropletsService(ctrl)
			mockActions := NewMockDropletActionsService(ctrl)
			if tc.mockSetup != nil {
				tc.mockSetup(mockDroplets)
			}
			tool := setupDropletToolWithMocks(mockDroplets, mockActions)

			resp, err := tool.listSupportedBackupPolicies(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: map[string]any{}}})
			require.NoError(t, err)
			require.Equal(t, tc.expectError, resp.IsError)
		})
	}
}

func TestDropletTool_listAssociatedResourcesForDeletion(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	tests := []struct {
		name        string
		args        map[string]any
		mockSetup   func(*MockDropletsService)
		expectError bool
	}{
		{
			name: "Successful list",
			args: map[string]any{"ID": float64(123)},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					ListAssociatedResourcesForDeletion(gomock.Any(), 123).
					Return(&godo.DropletAssociatedResources{
						Snapshots: []*godo.DropletAssociatedResource{{ID: "456", Name: "snapshot-1", Cost: "0.05"}},
					}, nil, nil).
					Times(1)
			},
		},
		{
			name: "API error",
			args: map[string]any{"ID": float64(456)},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					ListAssociatedResourcesForDeletion(gomock.Any(), 456).
					Return(nil, nil, errors.New("api error")).
					Times(1)
			},
			expectError: true,
		},
		{
			name:        "Missing ID",
			args:        map[string]any{},
			mockSetup:   nil,
			expectError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mockDroplets := NewMockDropletsService(ctrl)
			mockActions := NewMockDropletActionsService(ctrl)
			if tc.mockSetup != nil {
				tc.mockSetup(mockDroplets)
			}
			tool := setupDropletToolWithMocks(mockDroplets, mockActions)

			resp, err := tool.listAssociatedResourcesForDeletion(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: tc.args}})
			require.NoError(t, err)
			require.Equal(t, tc.expectError, resp.IsError)
		})
	}
}
