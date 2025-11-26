package droplet

import (
	"github.com/digitalocean/godo"

	"mcp-digitalocean/pkg/registry/common"
)

// Summary shapes for the list tools that return a curated field subset.
// No omitempty: these replace map[string]any literals, which always
// serialised every key they held. A typed struct is what lets outputSchema
// name those keys; map[string]any only reflects as "object".
type (
	// dropletSummary is godo.Droplet minus GPUPartitionMode, which the DO API
	// only populates on the create response.
	dropletSummary struct {
		ID               int                `json:"id"`
		Name             string             `json:"name"`
		Memory           int                `json:"memory"`
		Vcpus            int                `json:"vcpus"`
		Disk             int                `json:"disk"`
		Region           *godo.Region       `json:"region"`
		Image            *godo.Image        `json:"image"`
		Size             *godo.Size         `json:"size"`
		SizeSlug         string             `json:"size_slug"`
		BackupIDs        []int              `json:"backup_ids"`
		NextBackupWindow *godo.BackupWindow `json:"next_backup_window"`
		SnapshotIDs      []int              `json:"snapshot_ids"`
		Features         []string           `json:"features"`
		Locked           bool               `json:"locked"`
		Status           string             `json:"status"`
		Networks         *godo.Networks     `json:"networks"`
		CreatedAt        string             `json:"created_at"`
		Kernel           *godo.Kernel       `json:"kernel"`
		Tags             []string           `json:"tags"`
		VolumeIDs        []string           `json:"volume_ids"`
		VPCUUID          string             `json:"vpc_uuid"`
		SubnetUUID       string             `json:"subnet_uuid"`
	}

	imageSummary struct {
		ID            int      `json:"id"`
		Name          string   `json:"name"`
		Slug          string   `json:"slug"`
		Distribution  string   `json:"distribution"`
		Type          string   `json:"type"`
		Public        bool     `json:"public"`
		Regions       []string `json:"regions"`
		CreatedAt     string   `json:"created_at"`
		MinDiskSize   int      `json:"min_disk_size"`
		SizeGigaBytes float64  `json:"size_gigabytes"`
		Description   string   `json:"description"`
		Tags          []string `json:"tags"`
		Status        string   `json:"status"`
		ErrorMessage  string   `json:"error_message"`
	}

	sizeSummary struct {
		Slug         string          `json:"slug"`
		Available    bool            `json:"available"`
		PriceMonthly float64         `json:"price_monthly"`
		PriceHourly  float64         `json:"price_hourly"`
		Memory       int             `json:"memory"`
		Vcpus        int             `json:"vcpus"`
		Disk         int             `json:"disk"`
		Transfer     float64         `json:"transfer"`
		Regions      []string        `json:"regions"`
		Description  string          `json:"description"`
		GPUInfo      *godo.GPUInfo   `json:"gpu_info"`
		DiskInfo     []godo.DiskInfo `json:"disk_info"`
	}
)

func newDropletSummary(d godo.Droplet) dropletSummary {
	return dropletSummary{
		ID:               d.ID,
		Name:             d.Name,
		Memory:           d.Memory,
		Vcpus:            d.Vcpus,
		Disk:             d.Disk,
		Region:           d.Region,
		Image:            d.Image,
		Size:             d.Size,
		SizeSlug:         d.SizeSlug,
		BackupIDs:        d.BackupIDs,
		NextBackupWindow: d.NextBackupWindow,
		SnapshotIDs:      d.SnapshotIDs,
		Features:         d.Features,
		Locked:           d.Locked,
		Status:           d.Status,
		Networks:         d.Networks,
		CreatedAt:        d.Created,
		Kernel:           d.Kernel,
		Tags:             d.Tags,
		VolumeIDs:        d.VolumeIDs,
		VPCUUID:          d.VPCUUID,
		SubnetUUID:       d.SubnetUUID,
	}
}

func newImageSummary(i godo.Image) imageSummary {
	return imageSummary{
		ID:            i.ID,
		Name:          i.Name,
		Slug:          i.Slug,
		Distribution:  i.Distribution,
		Type:          i.Type,
		Public:        i.Public,
		Regions:       i.Regions,
		CreatedAt:     i.Created,
		MinDiskSize:   i.MinDiskSize,
		SizeGigaBytes: i.SizeGigaBytes,
		Description:   i.Description,
		Tags:          i.Tags,
		Status:        i.Status,
		ErrorMessage:  i.ErrorMessage,
	}
}

func newSizeSummary(s godo.Size) sizeSummary {
	return sizeSummary{
		Slug:         s.Slug,
		Available:    s.Available,
		PriceMonthly: s.PriceMonthly,
		PriceHourly:  s.PriceHourly,
		Memory:       s.Memory,
		Vcpus:        s.Vcpus,
		Disk:         s.Disk,
		Transfer:     s.Transfer,
		Regions:      s.Regions,
		Description:  s.Description,
		GPUInfo:      s.GPUInfo,
		DiskInfo:     s.DiskInfo,
	}
}

// Output contracts for this package's tools. Droplet and image actions all
// resolve to an action the caller polls, so the single-target tools share
// actionOut and the by-tag variants share actionsOut. droplet-delete and
// image-delete stay text-only: they return a confirmation, not a payload.
var (
	dropletOut          = common.NewOutput[*godo.Droplet]("droplet")
	dropletSummariesOut = common.NewOutput[[]dropletSummary]("droplets")
	neighborsOut        = common.NewOutput[[]godo.Droplet]("droplets")
	kernelsOut          = common.NewOutput[[]godo.Kernel]("kernels")
	backupPolicyOut     = common.NewOutput[*godo.DropletBackupPolicy]("backup_policy")

	imageOut          = common.NewOutput[*godo.Image]("image")
	imageSummariesOut = common.NewOutput[[]imageSummary]("images")
	sizeSummariesOut  = common.NewOutput[[]sizeSummary]("sizes")

	// dropletsOut carries the full create response for droplet-create-multiple;
	// it mirrors neighborsOut's shape but keeps the two uses distinct.
	dropletsOut                = common.NewOutput[[]godo.Droplet]("droplets")
	snapshotsOut               = common.NewOutput[[]imageSummary]("snapshots")
	backupsOut                 = common.NewOutput[[]imageSummary]("backups")
	backupPoliciesOut          = common.NewOutput[[]dropletBackupPolicyEntry]("backup_policies")
	supportedBackupPoliciesOut = common.NewOutput[[]*godo.SupportedBackupPolicy]("supported_backup_policies")
	associatedResourcesOut     = common.NewOutput[*godo.DropletAssociatedResources]("associated_resources")

	actionOut  = common.NewOutput[*godo.Action]("action")
	actionsOut = common.NewOutput[[]godo.Action]("actions")
)

// dropletBackupPolicyEntry flattens one droplet-ID/policy pair from the
// map-shaped ListBackupPolicies response into a schema-friendly list item.
type dropletBackupPolicyEntry struct {
	DropletID int                       `json:"droplet_id"`
	Policy    *godo.DropletBackupPolicy `json:"policy"`
}
