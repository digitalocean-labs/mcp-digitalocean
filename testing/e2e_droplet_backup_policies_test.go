//go:build integration

package testing

import (
	"testing"

	"github.com/digitalocean/godo"
	"github.com/stretchr/testify/require"
)

func TestDropletListSupportedBackupPolicies(t *testing.T) {
	t.Parallel()

	policies := callTool[[]godo.SupportedBackupPolicy](t, "droplet-list-supported-backup-policies", map[string]any{})
	require.NotEmpty(t, policies, "account should support at least one backup policy")
}

func TestDropletListBackupPolicies(t *testing.T) {
	t.Parallel()

	droplet := CreateTestDroplet(t, "mcp-e2e-backup-policies")

	type policyEntry struct {
		DropletID int `json:"droplet_id"`
	}
	policies := callTool[[]policyEntry](t, "droplet-list-backup-policies", map[string]any{
		"Page":    defaultPage,
		"PerPage": defaultPerPage,
	})
	// Droplets without backups enabled may not carry a policy; the call must
	// succeed and every returned entry must reference a droplet.
	for _, p := range policies {
		require.NotZero(t, p.DropletID, "every policy entry must reference a droplet")
	}
	t.Logf("Listed %d backup policies while probing droplet %d", len(policies), droplet.ID)
}

func TestDropletListAssociatedResources(t *testing.T) {
	t.Parallel()

	droplet := CreateTestDroplet(t, "mcp-e2e-associated")

	resources := callTool[godo.DropletAssociatedResources](t, "droplet-list-associated-resources", map[string]any{"ID": float64(droplet.ID)})
	require.NotNil(t, resources, "associated resources for droplet %d must be listed", droplet.ID)
}
