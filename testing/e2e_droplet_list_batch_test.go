//go:build integration

package testing

import (
	"fmt"
	"testing"
	"time"

	"github.com/digitalocean/godo"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/require"
)

func TestDropletCreateMultipleListAndDeleteByTag(t *testing.T) {
	t.Parallel()

	sshKeys := getSSHKeys(t)
	region := selectRegion(t)
	imageID, _ := getTestImage(t)
	suffix := time.Now().Unix()
	dropletNames := []any{
		fmt.Sprintf("mcp-e2e-multi-%d-1", suffix),
		fmt.Sprintf("mcp-e2e-multi-%d-2", suffix),
	}
	tag := fmt.Sprintf("mcp-e2e-multi-%d", suffix)

	created := callTool[[]godo.Droplet](t, "droplet-create-multiple", map[string]any{
		"Names":      dropletNames,
		"Size":       defaultDropletSize,
		"ImageID":    imageID,
		"Region":     region,
		"Monitoring": true,
		"SSHKeys":    sshKeys,
		"Tags":       []string{tag},
	})
	require.Len(t, created, 2, "droplet-create-multiple should create one droplet per name")

	for _, d := range created {
		RegisterResourceCleanup(t, "droplet", float64(d.ID))
		WaitForDropletActive(t, d.ID, dropletActiveTimeout)
	}

	type dropletEntry struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	}

	byName := callTool[[]dropletEntry](t, "droplet-list-by-name", map[string]any{"Name": created[0].Name})
	requireFoundInList(t, byName, func(d dropletEntry) bool { return d.ID == created[0].ID },
		fmt.Sprintf("droplet %d listed by name", created[0].ID))

	byTag := callTool[[]dropletEntry](t, "droplet-list-by-tag", map[string]any{"Tag": tag})
	require.Len(t, byTag, 2, "both tagged droplets should be listed")
	for _, createdDroplet := range created {
		requireFoundInList(t, byTag, func(d dropletEntry) bool { return d.ID == createdDroplet.ID },
			fmt.Sprintf("droplet %d listed by tag", createdDroplet.ID))
	}

	deleteDropletsByTagViaMCP(t, tag)
	for _, d := range created {
		err := WaitForDropletDeletion(t, d.ID, resourcePollInterval, dropletDeleteTimeout)
		if err != nil {
			t.Logf("Warning: WaitForDropletDeletion failed: %v", err)
		} else {
			t.Logf("Confirmed deletion of droplet %d via direct API", d.ID)
		}
	}
}

// deleteDropletsByTagViaMCP calls the text-only droplet-delete-by-tag tool.
func deleteDropletsByTagViaMCP(t *testing.T, tag string) {
	t.Helper()

	ctx, c := getTestClient(t)
	resp, err := c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "droplet-delete-by-tag",
			Arguments: map[string]any{"Tag": tag},
		},
	})
	require.NoError(t, err)
	require.False(t, resp.IsError, "droplet-delete-by-tag failed")
}

func TestDropletListGPUs(t *testing.T) {
	t.Parallel()

	type dropletEntry struct {
		ID int `json:"id"`
	}
	droplets := callTool[[]dropletEntry](t, "droplet-list-gpus", map[string]any{
		"Page":    defaultPage,
		"PerPage": defaultPerPage,
	})
	// The account may or may not have GPU droplets; the call must succeed and
	// return a valid list either way.
	require.NotNil(t, droplets)
}
