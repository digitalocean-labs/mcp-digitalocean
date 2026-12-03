package registry

import (
	"testing"

	"mcp-digitalocean/internal/surfaceguard"
)

func TestServiceSurfaceCoversEveryService(t *testing.T) {
	for service := range supportedServices {
		if _, ok := serviceSurface[service]; !ok {
			t.Errorf("service %q has no product surface entry", service)
		}
	}
	for service := range serviceSurface {
		if _, ok := supportedServices[service]; !ok {
			t.Errorf("surface entry %q does not match a supported service", service)
		}
	}
}

func TestProductSurfaceDatabasesDoesNotReachAccount(t *testing.T) {
	rules, err := ProductSurface("databases")
	if err != nil {
		t.Fatalf("ProductSurface: %v", err)
	}
	if !containsRule(rules, surfaceguard.Rule{Prefix: "/v2/databases"}) {
		t.Fatal("databases surface missing /v2/databases")
	}
	if !containsRule(rules, surfaceguard.Rule{Prefix: "/v2/regions"}) {
		t.Fatal("databases surface missing the common /v2/regions")
	}
	if containsRule(rules, surfaceguard.Rule{Prefix: "/v2/account"}) {
		t.Fatal("databases surface reaches /v2/account")
	}
}

func TestProductSurfaceEmptyMeansAll(t *testing.T) {
	rules, err := ProductSurface()
	if err != nil {
		t.Fatalf("ProductSurface: %v", err)
	}
	for _, want := range []surfaceguard.Rule{
		{Prefix: "/v2/apps"},
		{Prefix: "/v2/databases"},
		{Host: "inference.do-ai.run", Prefix: "/v1/batches"},
		{Prefix: "/v1/signals"},
	} {
		if !containsRule(rules, want) {
			t.Errorf("all-services surface missing %+v", want)
		}
	}
}

func TestProductSurfaceIncludesAuditedToolRoutes(t *testing.T) {
	tests := []struct {
		service string
		host    string
		prefix  string
	}{
		{"docr", "", "/v2/registries"},
		{"networking", "", "/v2/reserved_ipv6"},
		{"networking", "", "/v2/vpc_peerings"},
		{"signals", "", "/v1/consent"},
		{"genai-batchinference", "inference.do-ai.run", "/v1/batches"},
		{"harness-runtime", "", "/v2/harness-runtime"},
		{"volumes", "", "/v2/snapshots"},
	}
	for _, tt := range tests {
		rules, err := ProductSurface(tt.service)
		if err != nil {
			t.Fatalf("ProductSurface(%q): %v", tt.service, err)
		}
		if !containsRule(rules, surfaceguard.Rule{Host: tt.host, Prefix: tt.prefix}) {
			t.Errorf("%s surface missing %s%s", tt.service, tt.host, tt.prefix)
		}
	}
}

func TestProductSurfaceOnlyAccountsReachesAccount(t *testing.T) {
	for service := range serviceSurface {
		rules, err := ProductSurface(service)
		if err != nil {
			t.Fatalf("ProductSurface(%q): %v", service, err)
		}
		if service != "accounts" && containsRule(rules, surfaceguard.Rule{Prefix: "/v2/account"}) {
			t.Errorf("%s surface reaches /v2/account", service)
		}
	}
}

func TestProductSurfaceUnknownService(t *testing.T) {
	if _, err := ProductSurface("not-a-service"); err == nil {
		t.Fatal("ProductSurface(not-a-service) succeeded, want error")
	}
}

func TestProductSurfaceIsDeterministic(t *testing.T) {
	first, err := ProductSurface("droplets", "accounts")
	if err != nil {
		t.Fatalf("ProductSurface: %v", err)
	}
	second, err := ProductSurface("accounts", "droplets")
	if err != nil {
		t.Fatalf("ProductSurface: %v", err)
	}
	if len(first) != len(second) {
		t.Fatalf("rule counts differ: %d vs %d", len(first), len(second))
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("rule %d differs: %+v vs %+v", i, first[i], second[i])
		}
	}
}

func containsRule(rules []surfaceguard.Rule, want surfaceguard.Rule) bool {
	for _, r := range rules {
		if r == want {
			return true
		}
	}
	return false
}
