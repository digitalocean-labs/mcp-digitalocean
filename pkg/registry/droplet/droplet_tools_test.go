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

func setupDropletToolWithMocks(droplets *MockDropletsService, actions *MockDropletActionsService) *DropletTool {
	client := func(ctx context.Context) (*godo.Client, error) {
		return &godo.Client{
			Droplets:       droplets,
			DropletActions: actions,
		}, nil
	}
	return NewDropletTool(client)
}

func TestDropletTool_createDroplet(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testDroplet := &godo.Droplet{
		ID:   123,
		Name: "test-droplet",
	}
	tests := []struct {
		name        string
		args        map[string]any
		mockSetup   func(*MockDropletsService)
		expectError bool
	}{
		{
			name: "Successful create",
			args: map[string]any{
				"Name":       "test-droplet",
				"Size":       "s-1vcpu-1gb",
				"ImageID":    float64(456),
				"Region":     "nyc1",
				"Backup":     true,
				"Monitoring": false,
			},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					Create(gomock.Any(), &godo.DropletCreateRequest{
						Name:       "test-droplet",
						Region:     "nyc1",
						Size:       "s-1vcpu-1gb",
						Image:      godo.DropletCreateImage{ID: 456},
						Backups:    true,
						Monitoring: false,
					}).
					Return(testDroplet, nil, nil).
					Times(1)
			},
		},
		{
			name: "API error",
			args: map[string]any{
				"Name":       "fail-droplet",
				"Size":       "s-1vcpu-1gb",
				"ImageID":    float64(789),
				"Region":     "nyc3",
				"Backup":     false,
				"Monitoring": true,
			},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					Create(gomock.Any(), &godo.DropletCreateRequest{
						Name:       "fail-droplet",
						Region:     "nyc3",
						Size:       "s-1vcpu-1gb",
						Image:      godo.DropletCreateImage{ID: 789},
						Backups:    false,
						Monitoring: true,
					}).
					Return(nil, nil, errors.New("api error")).
					Times(1)
			},
			expectError: true,
		},
		{
			name: "Successful create with ImageSlug (1-click marketplace image)",
			args: map[string]any{
				"Name":       "marketplace-droplet",
				"Size":       "s-1vcpu-1gb",
				"ImageSlug":  "wordpress-20-04",
				"Region":     "nyc1",
				"Backup":     false,
				"Monitoring": false,
			},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					Create(gomock.Any(), &godo.DropletCreateRequest{
						Name:       "marketplace-droplet",
						Region:     "nyc1",
						Size:       "s-1vcpu-1gb",
						Image:      godo.DropletCreateImage{Slug: "wordpress-20-04"},
						Backups:    false,
						Monitoring: false,
					}).
					Return(testDroplet, nil, nil).
					Times(1)
			},
		},
		{
			name: "Error when neither ImageID nor ImageSlug provided",
			args: map[string]any{
				"Name":   "no-image-droplet",
				"Size":   "s-1vcpu-1gb",
				"Region": "nyc1",
			},
			mockSetup:   func(m *MockDropletsService) {},
			expectError: true,
		},
		{
			name: "Error when both ImageID and ImageSlug provided",
			args: map[string]any{
				"Name":      "both-image-droplet",
				"Size":      "s-1vcpu-1gb",
				"ImageID":   float64(456),
				"ImageSlug": "wordpress-20-04",
				"Region":    "nyc1",
			},
			mockSetup:   func(m *MockDropletsService) {},
			expectError: true,
		},
		{
			name: "Successful create with SSHKeys and Tags",
			args: map[string]any{
				"Name":      "ssh-droplet",
				"Size":      "s-1vcpu-1gb",
				"ImageSlug": "ubuntu-22-04-x64",
				"Region":    "nyc1",
				"SSHKeys":   []any{"12345", float64(67890), "aa:bb:cc:dd"},
				"Tags":      []any{"web", "prod"},
			},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					Create(gomock.Any(), &godo.DropletCreateRequest{
						Name:   "ssh-droplet",
						Region: "nyc1",
						Size:   "s-1vcpu-1gb",
						Image:  godo.DropletCreateImage{Slug: "ubuntu-22-04-x64"},
						SSHKeys: []godo.DropletCreateSSHKey{
							{ID: 12345},
							{ID: 67890},
							{Fingerprint: "aa:bb:cc:dd"},
						},
						Tags: []string{"web", "prod"},
					}).
					Return(testDroplet, nil, nil).
					Times(1)
			},
		},
		{
			name: "Successful create with all optional fields",
			args: map[string]any{
				"Name":              "full-droplet",
				"Size":              "gpu-h100x1-80gb",
				"ImageSlug":         "ubuntu-24-04-x64",
				"Region":            "nyc2",
				"Backup":            true,
				"IPv6":              true,
				"PrivateNetworking": true,
				"Monitoring":        true,
				"UserData":          "#cloud-config\npackage_update: true",
				"Volumes":           []any{"vol-uuid-1", "vol-uuid-2"},
				"VPCUUID":           "vpc-uuid-123",
				"SubnetUUID":        "subnet-uuid-456",
				"WithDropletAgent":  true,
				"PublicNetworking":  false,
				"BackupPolicy": map[string]any{
					"plan":    "weekly",
					"weekday": "MON",
					"hour":    float64(8),
				},
				"GPUPartitionMode": godo.GPUPartitionModeSPXNPS1,
			},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					Create(gomock.Any(), &godo.DropletCreateRequest{
						Name:              "full-droplet",
						Region:            "nyc2",
						Size:              "gpu-h100x1-80gb",
						Image:             godo.DropletCreateImage{Slug: "ubuntu-24-04-x64"},
						Backups:           true,
						IPv6:              true,
						PrivateNetworking: true,
						Monitoring:        true,
						UserData:          "#cloud-config\npackage_update: true",
						Volumes: []godo.DropletCreateVolume{
							{ID: "vol-uuid-1"},
							{ID: "vol-uuid-2"},
						},
						VPCUUID:          "vpc-uuid-123",
						SubnetUUID:       "subnet-uuid-456",
						WithDropletAgent: godo.PtrTo(true),
						PublicNetworking: godo.PtrTo(false),
						BackupPolicy: &godo.DropletBackupPolicyRequest{
							Plan:    "weekly",
							Weekday: "MON",
							Hour:    godo.PtrTo(8),
						},
						GPUPartitionMode: godo.GPUPartitionModeSPXNPS1,
					}).
					Return(testDroplet, nil, nil).
					Times(1)
			},
		},
		{
			name: "Error on invalid GPUPartitionMode",
			args: map[string]any{
				"Name":             "gpu-droplet",
				"Size":             "gpu-h100x1-80gb",
				"ImageSlug":        "ubuntu-24-04-x64",
				"Region":           "nyc2",
				"GPUPartitionMode": "INVALID_MODE",
			},
			mockSetup:   func(m *MockDropletsService) {},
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
			req := mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: tc.args}}
			resp, err := tool.createDroplet(context.Background(), req)
			if tc.expectError {
				require.NotNil(t, resp)
				require.True(t, resp.IsError)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, resp)
			require.False(t, resp.IsError)
		})
	}
}

func TestDropletTool_getDropletByID(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testDroplet := &godo.Droplet{
		ID:   123,
		Name: "test-droplet",
	}
	tests := []struct {
		name        string
		args        map[string]any
		mockSetup   func(*MockDropletsService)
		expectError bool
	}{
		{
			name: "Successful get",
			args: map[string]any{"ID": float64(123)},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					Get(gomock.Any(), 123).
					Return(testDroplet, nil, nil).
					Times(1)
			},
		},
		{
			name: "API error",
			args: map[string]any{"ID": float64(456)},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					Get(gomock.Any(), 456).
					Return(nil, nil, errors.New("api error")).
					Times(1)
			},
			expectError: true,
		},
		{
			name:        "Missing ID argument",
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
			req := mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: tc.args}}
			resp, err := tool.getDropletByID(context.Background(), req)
			if tc.expectError {
				require.NotNil(t, resp)
				require.True(t, resp.IsError)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, resp)
			require.False(t, resp.IsError)
			var outDroplet godo.Droplet
			require.NoError(t, json.Unmarshal([]byte(resp.Content[0].(mcp.TextContent).Text), &outDroplet))
			require.Equal(t, testDroplet.ID, outDroplet.ID)
		})
	}
}

func TestDropletTool_getDropletActionByID(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testAction := &godo.Action{
		ID:     789,
		Status: "completed",
	}
	tests := []struct {
		name        string
		args        map[string]any
		mockSetup   func(*MockDropletActionsService)
		expectError bool
	}{
		{
			name: "Successful get action",
			args: map[string]any{"DropletID": float64(123), "ActionID": float64(789)},
			mockSetup: func(m *MockDropletActionsService) {
				m.EXPECT().
					Get(gomock.Any(), 123, 789).
					Return(testAction, nil, nil).
					Times(1)
			},
		},
		{
			name: "API error",
			args: map[string]any{"DropletID": float64(456), "ActionID": float64(999)},
			mockSetup: func(m *MockDropletActionsService) {
				m.EXPECT().
					Get(gomock.Any(), 456, 999).
					Return(nil, nil, errors.New("api error")).
					Times(1)
			},
			expectError: true,
		},
		{
			name:        "Missing DropletID argument",
			args:        map[string]any{"ActionID": float64(789)},
			mockSetup:   nil,
			expectError: true,
		},
		{
			name:        "Missing ActionID argument",
			args:        map[string]any{"DropletID": float64(123)},
			mockSetup:   nil,
			expectError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mockDroplets := NewMockDropletsService(ctrl)
			mockActions := NewMockDropletActionsService(ctrl)
			if tc.mockSetup != nil {
				tc.mockSetup(mockActions)
			}
			tool := setupDropletToolWithMocks(mockDroplets, mockActions)
			req := mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: tc.args}}
			resp, err := tool.getDropletActionByID(context.Background(), req)
			if tc.expectError {
				require.NotNil(t, resp)
				require.True(t, resp.IsError)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, resp)
			require.False(t, resp.IsError)
			var outAction godo.Action
			require.NoError(t, json.Unmarshal([]byte(resp.Content[0].(mcp.TextContent).Text), &outAction))
			require.Equal(t, testAction.ID, outAction.ID)
		})
	}
}

func TestDropletTool_deleteDroplet(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	tests := []struct {
		name        string
		args        map[string]any
		mockSetup   func(*MockDropletsService)
		expectError bool
		expectText  string
	}{
		{
			name: "Successful delete",
			args: map[string]any{"ID": float64(123)},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					Delete(gomock.Any(), 123).
					Return(&godo.Response{}, nil).
					Times(1)
			},
			expectText: "Droplet deleted successfully",
		},
		{
			name: "API error",
			args: map[string]any{"ID": float64(456)},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					Delete(gomock.Any(), 456).
					Return(nil, errors.New("api error")).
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
			req := mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: tc.args}}
			resp, err := tool.deleteDroplet(context.Background(), req)
			if tc.expectError {
				require.NotNil(t, resp)
				require.True(t, resp.IsError)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, resp)
			require.False(t, resp.IsError)
			require.Contains(t, resp.Content[0].(mcp.TextContent).Text, tc.expectText)
		})
	}
}

func TestDropletTool_getDroplets(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testDroplet := godo.Droplet{
		ID:               123,
		Name:             "test-droplet",
		Memory:           2048,
		Vcpus:            2,
		Disk:             50,
		Region:           &godo.Region{Slug: "nyc1", Name: "New York 1"},
		Image:            &godo.Image{ID: 456, Name: "ubuntu-20-04-x64", Distribution: "Ubuntu"},
		Size:             &godo.Size{Slug: "s-1vcpu-2gb", Memory: 2048, Vcpus: 2, Disk: 50},
		SizeSlug:         "s-1vcpu-2gb",
		BackupIDs:        []int{1, 2},
		NextBackupWindow: &godo.BackupWindow{},
		SnapshotIDs:      []int{3, 4},
		Features:         []string{"ipv6", "private_networking"},
		Locked:           false,
		Status:           "active",
		Networks:         &godo.Networks{},
		Created:          "2023-01-01T00:00:00Z",
		Kernel:           &godo.Kernel{ID: 789, Name: "kernel-1", Version: "1.0.0"},
		Tags:             []string{"web", "prod"},
		VolumeIDs:        []string{"vol-1", "vol-2"},
		VPCUUID:          "vpc-uuid-123",
	}

	tests := []struct {
		name        string
		args        map[string]any
		mockSetup   func(*MockDropletsService)
		expectError bool
	}{
		{
			name: "Successful list",
			args: map[string]any{"Page": float64(1), "PerPage": float64(1)},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().List(gomock.Any(), &godo.ListOptions{Page: 1, PerPage: 1}).Return([]godo.Droplet{testDroplet}, nil, nil).Times(1)
			},
		},
		{
			name: "API error",
			args: map[string]any{"Page": float64(1), "PerPage": float64(1)},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().List(gomock.Any(), &godo.ListOptions{Page: 1, PerPage: 1}).Return(nil, nil, errors.New("api error")).Times(1)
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
			req := mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: tc.args}}
			resp, err := tool.getDroplets(context.Background(), req)
			if tc.expectError {
				require.NotNil(t, resp)
				require.True(t, resp.IsError)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, resp)
			require.False(t, resp.IsError)
			var outDroplets []map[string]any
			require.NoError(t, json.Unmarshal([]byte(resp.Content[0].(mcp.TextContent).Text), &outDroplets))
			require.Len(t, outDroplets, 1)
			out := outDroplets[0]
			// Check that all expected fields are present
			for _, field := range []string{
				"id", "name", "memory", "vcpus", "disk", "region", "image", "size", "size_slug", "backup_ids", "next_backup_window", "snapshot_ids", "features", "locked", "status", "networks", "created_at", "kernel", "tags", "volume_ids", "vpc_uuid",
			} {
				require.Contains(t, out, field)
			}
			// Spot check a few values
			require.Equal(t, float64(testDroplet.ID), out["id"])
			require.Equal(t, testDroplet.Name, out["name"])
			require.Equal(t, testDroplet.SizeSlug, out["size_slug"])
		})
	}
}

func TestDropletTool_enablePrivateNetworking(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	for _, tc := range []struct {
		name      string
		args      map[string]any
		mockSetup func(*MockDropletActionsService)
		wantErr   bool
	}{
		{
			name: "success",
			args: map[string]any{"ID": float64(123)},
			mockSetup: func(m *MockDropletActionsService) {
				m.EXPECT().EnablePrivateNetworking(gomock.Any(), 123).Return(&godo.Action{ID: 501, Status: "in-progress"}, nil, nil).Times(1)
			},
		},
		{
			name: "api error",
			args: map[string]any{"ID": float64(456)},
			mockSetup: func(m *MockDropletActionsService) {
				m.EXPECT().EnablePrivateNetworking(gomock.Any(), 456).Return(nil, nil, errors.New("api error")).Times(1)
			},
			wantErr: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mockActions := NewMockDropletActionsService(ctrl)
			tc.mockSetup(mockActions)
			tool := setupDropletToolWithMocks(NewMockDropletsService(ctrl), mockActions)
			resp, err := tool.enablePrivateNetworking(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: tc.args}})
			require.NoError(t, err)
			require.Equal(t, tc.wantErr, resp.IsError)
		})
	}
}

func TestDropletTool_getDropletKernels(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	for _, tc := range []struct {
		name      string
		args      map[string]any
		mockSetup func(*MockDropletsService)
		wantErr   bool
	}{
		{
			name: "default pagination",
			args: map[string]any{"ID": float64(123)},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().Kernels(gomock.Any(), 123, &godo.ListOptions{Page: 1, PerPage: 100}).Return([]godo.Kernel{{ID: 1}}, nil, nil).Times(1)
			},
		},
		{
			name: "explicit pagination",
			args: map[string]any{"ID": float64(123), "Page": float64(2), "PerPage": float64(50)},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().Kernels(gomock.Any(), 123, &godo.ListOptions{Page: 2, PerPage: 50}).Return([]godo.Kernel{{ID: 2}}, nil, nil).Times(1)
			},
		},
		{
			name: "api error",
			args: map[string]any{"ID": float64(456)},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().Kernels(gomock.Any(), 456, gomock.Any()).Return(nil, nil, errors.New("api error")).Times(1)
			},
			wantErr: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mockDroplets := NewMockDropletsService(ctrl)
			tc.mockSetup(mockDroplets)
			tool := setupDropletToolWithMocks(mockDroplets, NewMockDropletActionsService(ctrl))
			resp, err := tool.getDropletKernels(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: tc.args}})
			require.NoError(t, err)
			require.Equal(t, tc.wantErr, resp.IsError)
		})
	}
}

func TestDropletTool_getDropletBackupPolicy(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	for _, tc := range []struct {
		name      string
		args      map[string]any
		mockSetup func(*MockDropletsService)
		wantErr   bool
	}{
		{
			name: "success",
			args: map[string]any{"ID": float64(123)},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().GetBackupPolicy(gomock.Any(), 123).Return(&godo.DropletBackupPolicy{DropletID: 123, BackupEnabled: true}, nil, nil).Times(1)
			},
		},
		{
			name: "api error",
			args: map[string]any{"ID": float64(456)},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().GetBackupPolicy(gomock.Any(), 456).Return(nil, nil, errors.New("api error")).Times(1)
			},
			wantErr: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mockDroplets := NewMockDropletsService(ctrl)
			tc.mockSetup(mockDroplets)
			tool := setupDropletToolWithMocks(mockDroplets, NewMockDropletActionsService(ctrl))
			resp, err := tool.getDropletBackupPolicy(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: tc.args}})
			require.NoError(t, err)
			require.Equal(t, tc.wantErr, resp.IsError)
		})
	}
}

func TestDropletTool_MissingRequiredArgs(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	tool := setupDropletToolWithMocks(NewMockDropletsService(ctrl), NewMockDropletActionsService(ctrl))
	for _, st := range tool.Tools() {
		if len(st.Tool.InputSchema.Required) == 0 {
			continue
		}
		t.Run(st.Tool.Name, func(t *testing.T) {
			resp, err := st.Handler(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: map[string]any{}}})
			require.NoError(t, err)
			require.True(t, resp.IsError)
		})
	}
}

func TestDropletTool_createMultipleDroplets(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testDroplets := []godo.Droplet{{ID: 123, Name: "multi-1"}, {ID: 124, Name: "multi-2"}}
	tests := []struct {
		name        string
		args        map[string]any
		mockSetup   func(*MockDropletsService)
		expectError bool
	}{
		{
			name: "Successful create",
			args: map[string]any{
				"Names":      []any{"multi-1", "multi-2"},
				"Size":       "s-1vcpu-1gb",
				"ImageID":    float64(456),
				"Region":     "nyc3",
				"Monitoring": true,
			},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					CreateMultiple(gomock.Any(), &godo.DropletMultiCreateRequest{
						Names:      []string{"multi-1", "multi-2"},
						Region:     "nyc3",
						Size:       "s-1vcpu-1gb",
						Image:      godo.DropletCreateImage{ID: 456},
						Monitoring: true,
					}).
					Return(testDroplets, nil, nil).
					Times(1)
			},
		},
		{
			name: "Successful create with ImageSlug",
			args: map[string]any{
				"Names":     []any{"multi-1"},
				"Size":      "s-1vcpu-1gb",
				"ImageSlug": "ubuntu-22-04-x64",
				"Region":    "nyc3",
			},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					CreateMultiple(gomock.Any(), gomock.Any()).
					Return(testDroplets, nil, nil).
					Times(1)
			},
		},
		{
			name: "Missing Names",
			args: map[string]any{
				"Size":    "s-1vcpu-1gb",
				"ImageID": float64(456),
				"Region":  "nyc3",
			},
			mockSetup:   nil,
			expectError: true,
		},
		{
			name: "Neither ImageID nor ImageSlug",
			args: map[string]any{
				"Names":  []any{"multi-1"},
				"Size":   "s-1vcpu-1gb",
				"Region": "nyc3",
			},
			mockSetup:   nil,
			expectError: true,
		},
		{
			name: "API error",
			args: map[string]any{
				"Names":   []any{"multi-1"},
				"Size":    "s-1vcpu-1gb",
				"ImageID": float64(456),
				"Region":  "nyc3",
			},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					CreateMultiple(gomock.Any(), gomock.Any()).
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

			resp, err := tool.createMultipleDroplets(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: tc.args}})
			require.NoError(t, err)
			require.Equal(t, tc.expectError, resp.IsError)
		})
	}
}

func TestDropletTool_deleteDropletsByTag(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	tests := []struct {
		name        string
		args        map[string]any
		mockSetup   func(*MockDropletsService)
		expectError bool
	}{
		{
			name: "Successful delete",
			args: map[string]any{"Tag": "prod"},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().DeleteByTag(gomock.Any(), "prod").Return(nil, nil).Times(1)
			},
		},
		{
			name: "API error",
			args: map[string]any{"Tag": "fail"},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().DeleteByTag(gomock.Any(), "fail").Return(nil, errors.New("api error")).Times(1)
			},
			expectError: true,
		},
		{
			name:        "Missing Tag",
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

			resp, err := tool.deleteDropletsByTag(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: tc.args}})
			require.NoError(t, err)
			require.Equal(t, tc.expectError, resp.IsError)
		})
	}
}

func TestDropletTool_listDropletsWithGPUs(t *testing.T) {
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
					ListWithGPUs(gomock.Any(), gomock.Any()).
					Return([]godo.Droplet{{ID: 123, Name: "gpu-1", SizeSlug: "gpu-h100x1-80gb"}}, nil, nil).
					Times(1)
			},
		},
		{
			name: "API error",
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().ListWithGPUs(gomock.Any(), gomock.Any()).Return(nil, nil, errors.New("api error")).Times(1)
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

			resp, err := tool.listDropletsWithGPUs(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: map[string]any{}}})
			require.NoError(t, err)
			require.Equal(t, tc.expectError, resp.IsError)
		})
	}
}

func TestDropletTool_listDropletsByName(t *testing.T) {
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
			args: map[string]any{"Name": "web-1"},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					ListByName(gomock.Any(), "web-1", gomock.Any()).
					Return([]godo.Droplet{{ID: 123, Name: "web-1"}}, nil, nil).
					Times(1)
			},
		},
		{
			name:        "Missing Name",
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

			resp, err := tool.listDropletsByName(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: tc.args}})
			require.NoError(t, err)
			require.Equal(t, tc.expectError, resp.IsError)
		})
	}
}

func TestDropletTool_listDropletsByTag(t *testing.T) {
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
			args: map[string]any{"Tag": "prod"},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().
					ListByTag(gomock.Any(), "prod", gomock.Any()).
					Return([]godo.Droplet{{ID: 123, Name: "web-1", Tags: []string{"prod"}}}, nil, nil).
					Times(1)
			},
		},
		{
			name: "API error",
			args: map[string]any{"Tag": "fail"},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().ListByTag(gomock.Any(), "fail", gomock.Any()).Return(nil, nil, errors.New("api error")).Times(1)
			},
			expectError: true,
		},
		{
			name:        "Missing Tag",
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

			resp, err := tool.listDropletsByTag(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: tc.args}})
			require.NoError(t, err)
			require.Equal(t, tc.expectError, resp.IsError)
		})
	}
}

func TestDropletTool_getDropletNeighbors(t *testing.T) {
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
					Neighbors(gomock.Any(), 123).
					Return([]godo.Droplet{{ID: 456, Name: "neighbor-1"}}, nil, nil).
					Times(1)
			},
		},
		{
			name: "API error",
			args: map[string]any{"ID": float64(456)},
			mockSetup: func(m *MockDropletsService) {
				m.EXPECT().Neighbors(gomock.Any(), 456).Return(nil, nil, errors.New("api error")).Times(1)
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

			resp, err := tool.getDropletNeighbors(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: tc.args}})
			require.NoError(t, err)
			require.Equal(t, tc.expectError, resp.IsError)
		})
	}
}
