package registry

import (
	"fmt"
	"sort"

	"mcp-digitalocean/internal/surfaceguard"
)

// commonSurface is reachable from every server because registerCommonTools
// always adds the region tools.
var commonSurface = []surfaceguard.Rule{
	{Prefix: "/v2/regions"},
}

// serviceSurface lists the outbound API paths each product server may use.
// Keep it in sync with the tools: a missing entry breaks tools, a foreign
// entry defeats containment.
var serviceSurface = map[string][]surfaceguard.Rule{
	"accounts": {
		{Prefix: "/v2/account"},
		{Prefix: "/v2/actions"},
		{Prefix: "/v2/customers/my/balance"},
		{Prefix: "/v2/customers/my/billing_history"},
		{Prefix: "/v2/customers/my/invoices"},
		{Prefix: "/v2/account/keys"},
	},
	"apps": {
		{Prefix: "/v2/apps"},
	},
	"databases": {
		{Prefix: "/v2/databases"},
	},
	"dedicated-inference": {
		{Prefix: "/v2/dedicated-inferences"},
	},
	"docr": {
		{Prefix: "/v2/registries"},
		{Prefix: "/v2/registry"},
	},
	"docs": {},
	"doks": {
		{Prefix: "/v2/kubernetes"},
	},
	"droplets": {
		{Prefix: "/v2/droplets"},
		{Prefix: "/v2/images"},
		{Prefix: "/v2/sizes"},
	},
	"functions": {
		{Prefix: "/v2/functions"},
	},
	"genai-batchinference": {
		{Host: "inference.do-ai.run", Prefix: "/v1/batches"},
	},
	"genai-custom-models": {
		{Prefix: "/v2/gen-ai"},
	},
	"genai-evaluation": {
		{Prefix: "/v2/gen-ai"},
	},
	"genai-inferencerouter": {
		{Prefix: "/v2/gen-ai"},
	},
	"harness-runtime": {
		{Prefix: "/v2/harness-runtime"},
	},
	"inference-modelcatalog": {
		{Prefix: "/v2/gen-ai"},
	},
	"insights": {
		{Prefix: "/v2/insights"},
		{Prefix: "/v2/monitoring"},
		{Prefix: "/v2/uptime/checks"},
	},
	"marketplace": {
		{Prefix: "/v2/1-clicks"},
		{Prefix: "/v2/marketplace"},
	},
	"microvms": {
		{Prefix: "/v2/microvms"},
	},
	"networking": {
		{Prefix: "/v2/byoip_prefixes"},
		{Prefix: "/v2/certificates"},
		{Prefix: "/v2/domains"},
		{Prefix: "/v2/firewalls"},
		{Prefix: "/v2/load_balancers"},
		{Prefix: "/v2/partner_network_connect"},
		{Prefix: "/v2/reserved_ipv6"},
		{Prefix: "/v2/reserved_ips"},
		{Prefix: "/v2/vpc_peerings"},
		{Prefix: "/v2/vpcs"},
	},
	"nfs": {
		{Prefix: "/v2/nfs"},
	},
	"signals": {
		{Prefix: "/v1/consent"},
		{Prefix: "/v1/signals"},
	},
	"spaces": {
		{Prefix: "/v2/cdn/endpoints"},
		{Prefix: "/v2/spaces/keys"},
	},
	"vector-databases": {
		{Prefix: "/v2/vector-databases"},
	},
	"volumes": {
		{Prefix: "/v2/snapshots"},
		{Prefix: "/v2/volumes"},
	},
}

// ProductSurface returns the union of the outbound API paths the requested
// services may reach. An empty service list means every supported service,
// matching Register's behaviour. The result is deterministic.
func ProductSurface(services ...string) ([]surfaceguard.Rule, error) {
	if len(services) == 0 {
		services = make([]string, 0, len(supportedServices))
		for name := range supportedServices {
			services = append(services, name)
		}
	}

	seen := make(map[string]struct{}, len(commonSurface))
	rules := make([]surfaceguard.Rule, 0, len(commonSurface))
	add := func(r surfaceguard.Rule) {
		key := r.Host + "|" + r.Prefix
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		rules = append(rules, r)
	}
	for _, r := range commonSurface {
		add(r)
	}
	for _, service := range services {
		rs, ok := serviceSurface[service]
		if !ok {
			return nil, fmt.Errorf("unsupported service %q", service)
		}
		for _, r := range rs {
			add(r)
		}
	}
	sort.Slice(rules, func(i, j int) bool {
		if rules[i].Host != rules[j].Host {
			return rules[i].Host < rules[j].Host
		}
		return rules[i].Prefix < rules[j].Prefix
	})
	return rules, nil
}
