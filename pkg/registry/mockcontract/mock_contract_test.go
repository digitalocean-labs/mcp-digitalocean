package mockcontract_test

import (
	"testing"

	"github.com/digitalocean/godo"

	"mcp-digitalocean/pkg/registry/account"
	"mcp-digitalocean/pkg/registry/apps"
	"mcp-digitalocean/pkg/registry/common"
	dbaasmocks "mcp-digitalocean/pkg/registry/dbaas/mocks"
	dedicatedinference "mcp-digitalocean/pkg/registry/dedicated-inference"
	"mcp-digitalocean/pkg/registry/docr"
	"mcp-digitalocean/pkg/registry/docs"
	"mcp-digitalocean/pkg/registry/droplet"
	"mcp-digitalocean/pkg/registry/functions"
	"mcp-digitalocean/pkg/registry/genai"
	genaibatchinference "mcp-digitalocean/pkg/registry/genai-batchinference"
	inferencemodelcatalog "mcp-digitalocean/pkg/registry/inference-modelcatalog"
	"mcp-digitalocean/pkg/registry/insights"
	"mcp-digitalocean/pkg/registry/marketplace"
	"mcp-digitalocean/pkg/registry/networking"
	"mcp-digitalocean/pkg/registry/nfs"
	"mcp-digitalocean/pkg/registry/signals"
	"mcp-digitalocean/pkg/registry/spaces"
	"mcp-digitalocean/pkg/registry/vectordb"
	"mcp-digitalocean/pkg/registry/volumes"
)

// Compile-time contracts: if godo adds/removes service methods and mocks are
// not regenerated, `go test ./pkg/registry/mockcontract` fails to compile.
var (
	_ godo.AccountService             = (*account.MockAccountService)(nil)
	_ godo.ActionsService             = (*account.MockActionsService)(nil)
	_ godo.BalanceService             = (*account.MockBalanceService)(nil)
	_ godo.BillingHistoryService      = (*account.MockBillingHistoryService)(nil)
	_ godo.InvoicesService            = (*account.MockInvoicesService)(nil)
	_ godo.KeysService                = (*account.MockKeysService)(nil)
	_ godo.AppsService                = (*apps.MockAppsService)(nil)
	_ godo.RegionsService             = (*common.MockRegionsService)(nil)
	_ godo.DatabasesService           = (*dbaasmocks.MockDatabasesService)(nil)
	_ godo.DedicatedInferenceService  = (*dedicatedinference.MockDedicatedInferenceService)(nil)
	_ godo.RegistriesService          = (*docr.MockRegistriesService)(nil)
	_ docs.DocsService                = (*docs.MockDocsService)(nil)
	_ godo.DropletsService            = (*droplet.MockDropletsService)(nil)
	_ godo.DropletActionsService      = (*droplet.MockDropletActionsService)(nil)
	_ godo.SizesService               = (*droplet.MockSizesService)(nil)
	_ godo.ImagesService              = (*droplet.MockImagesService)(nil)
	_ godo.ImageActionsService        = (*droplet.MockImageActionsService)(nil)
	_ godo.FunctionsService           = (*functions.MockFunctionsService)(nil)
	_ godo.AgentPlatformService       = (*genai.MockAgentPlatformService)(nil)
	_ godo.BatchInferenceService      = (*genaibatchinference.MockBatchInferenceService)(nil)
	_ godo.AgentPlatformService       = (*inferencemodelcatalog.MockAgentPlatformService)(nil)
	_ godo.UptimeChecksService        = (*insights.MockUptimeChecksService)(nil)
	_ godo.MonitoringService          = (*insights.MockMonitoringService)(nil)
	_ godo.InsightsService            = (*insights.MockInsightsService)(nil)
	_ godo.OneClickService            = (*marketplace.MockOneClickService)(nil)
	_ godo.CertificatesService        = (*networking.MockCertificatesService)(nil)
	_ godo.DomainsService             = (*networking.MockDomainsService)(nil)
	_ godo.FirewallsService           = (*networking.MockFirewallsService)(nil)
	_ godo.LoadBalancersService       = (*networking.MockLoadBalancersService)(nil)
	_ godo.PartnerAttachmentService   = (*networking.MockPartnerAttachmentService)(nil)
	_ godo.ReservedIPsService         = (*networking.MockReservedIPsService)(nil)
	_ godo.ReservedIPV6sService       = (*networking.MockReservedIPV6sService)(nil)
	_ godo.ReservedIPActionsService   = (*networking.MockReservedIPActionsService)(nil)
	_ godo.ReservedIPV6ActionsService = (*networking.MockReservedIPV6ActionsService)(nil)
	_ godo.VPCsService                = (*networking.MockVPCsService)(nil)
	_ godo.BYOIPPrefixesService       = (*networking.MockBYOIPPrefixesService)(nil)
	_ godo.NfsService                 = (*nfs.MockNfsService)(nil)
	_ godo.NfsActionsService          = (*nfs.MockNfsActionsService)(nil)
	_ godo.SignalsService             = (*signals.MockSignalsService)(nil)
	_ godo.SpacesKeysService          = (*spaces.MockSpacesKeysService)(nil)
	_ godo.CDNService                 = (*spaces.MockCDNService)(nil)
	_ godo.VectorDBsService           = (*vectordb.MockVectorDBsService)(nil)
	_ godo.StorageService             = (*volumes.MockStorageService)(nil)
	_ godo.StorageActionsService      = (*volumes.MockStorageActionsService)(nil)
)

func TestGodoMockContracts(t *testing.T) {
	// The compile-time assignments above are the real assertion. This test
	// keeps the package in `go test ./...` so CI always type-checks them.
}
