//go:build integration

package testing

import (
	"fmt"
	"testing"
	"time"

	"github.com/digitalocean/godo"
	"github.com/stretchr/testify/require"
)

func TestDropletSnapshotsList(t *testing.T) {
	t.Parallel()

	droplet := CreateTestDroplet(t, "mcp-e2e-droplet-snapshots")

	snapshotName := fmt.Sprintf("mcp-e2e-snap-%d", time.Now().Unix())
	imageID := CreateDropletSnapshot(t, droplet.ID, snapshotName)

	type snapshotEntry struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	}
	snapshots := callTool[[]snapshotEntry](t, "droplet-snapshots", map[string]any{"ID": float64(droplet.ID)})
	requireFoundInList(t, snapshots, func(s snapshotEntry) bool { return s.ID == imageID },
		fmt.Sprintf("snapshot %d from droplet %d", imageID, droplet.ID))
}

func TestDropletBackupsList(t *testing.T) {
	t.Parallel()

	droplet := CreateTestDroplet(t, "mcp-e2e-droplet-backups")

	type backupEntry struct {
		ID int `json:"id"`
	}
	backups := callTool[[]backupEntry](t, "droplet-backups", map[string]any{"ID": float64(droplet.ID)})
	require.Empty(t, backups, "droplet created without backups should list none")
}

func TestDropletActionsList(t *testing.T) {
	t.Parallel()

	droplet := CreateTestDroplet(t, "mcp-e2e-droplet-actions")

	actions := callTool[[]godo.Action](t, "droplet-actions-list", map[string]any{"ID": float64(droplet.ID)})
	require.NotEmpty(t, actions, "droplet should have at least its create action")
	requireFoundInList(t, actions, func(a godo.Action) bool { return a.Type == "create" }, "create action")
}

func TestDropletNeighbors(t *testing.T) {
	t.Parallel()

	droplet := CreateTestDroplet(t, "mcp-e2e-droplet-neighbors")

	type neighborEntry struct {
		ID int `json:"id"`
	}
	neighbors := callTool[[]neighborEntry](t, "droplet-neighbors", map[string]any{"ID": float64(droplet.ID)})
	for _, n := range neighbors {
		require.NotEqual(t, droplet.ID, n.ID, "a droplet must not list itself as a neighbor")
	}
}
