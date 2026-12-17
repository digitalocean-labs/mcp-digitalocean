package docs

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	jsonschemav6 "github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

const testAvailabilityJSON = `{
  "schema_version": "1.0",
  "description": "Where each product and plan is offered.",
  "source": "https://docs.digitalocean.com/platform/regional-availability/",
  "provenance": {
    "api_add_only": "Added when the API shows capacity, removed only by hand.",
    "api_checked": "Compared with the public API every day.",
    "curated": "Maintained by hand. A location the row does not list may still be offered.",
    "api_sold": "Sold here; capacity varies."
  },
  "statuses": {"full": "Available", "limited": "Limited availability", "none": "No capacity", "soon": "Coming soon"},
  "rows": [
    {"id": "droplets/basic", "group": "droplets", "group_title": "Droplet Plans", "plan": "Basic", "location_type": "datacenters", "provenance": "curated",
     "locations": [{"location": "nyc1", "status": "full"}, {"location": "nyc3", "status": "full"}, {"location": "atl1", "status": "limited", "note": "Only Premium CPUs are available."}]},
    {"id": "gpu-droplets/nvidia-h100", "group": "gpu-droplets", "group_title": "GPU Droplet Plans", "plan": "NVIDIA H100", "location_type": "datacenters", "provenance": "api_add_only",
     "locations": [{"location": "nyc2", "status": "full"}, {"location": "tor1", "status": "none"}]},
    {"id": "kubernetes/doks-clusters", "group": "kubernetes", "group_title": "Kubernetes", "plan": "DOKS Clusters", "location_type": "datacenters", "provenance": "api_checked",
     "locations": [{"location": "nyc1", "status": "full"}, {"location": "tor1", "status": "full"}]},
    {"id": "load-balancers/global", "group": "load-balancers", "group_title": "Load Balancers", "plan": "Global", "location_type": "regions", "provenance": "curated",
     "locations": [{"location": "nyc", "status": "full"}]},
    {"id": "spot-gpu-droplets/nvidia-b300", "group": "spot-gpu-droplets", "group_title": "Spot GPU Droplet Plans", "plan": "NVIDIA B300", "location_type": "datacenters", "provenance": "api_sold",
     "locations": [{"location": "atl1", "status": "full"}]},
    {"id": "databases/postgresql", "group": "databases", "group_title": "Database Engine", "plan": "PostgreSQL", "location_type": "datacenters", "provenance": "future_key",
     "locations": [{"location": "tor1", "status": "full"}]},
    {"id": "valkey/general-purpose", "group": "valkey", "group_title": "Valkey Machine Type", "plan": "General Purpose", "location_type": "datacenters", "provenance": "curated",
     "locations": []},
    {"id": "paperspace/machines", "group": "paperspace", "group_title": "Paperspace Product", "plan": "Machines", "location_type": "paperspace", "provenance": "curated",
     "locations": [{"location": "ny2", "status": "full"}]},
    {"id": "spaces/spaces-standard-storage", "group": "spaces", "group_title": "Product", "plan": "Spaces Standard Storage", "location_type": "datacenters", "provenance": "curated",
     "locations": [{"location": "nyc3", "status": "full"}]},
    {"id": "volumes/standard-volumes", "group": "volumes", "group_title": "Product", "plan": "Standard Volumes", "location_type": "datacenters", "provenance": "api_checked",
     "locations": [{"location": "nyc1", "status": "full"}]}
  ]
}`

const testLocationsJSON = `{
  "schema_version": "1.0",
  "datacenters": [
    {"slug": "nyc1", "city": "New York", "region": "nyc"}, {"slug": "nyc2", "city": "New York", "region": "nyc"},
    {"slug": "nyc3", "city": "New York", "region": "nyc"}, {"slug": "tor1", "city": "Toronto", "region": "tor"},
    {"slug": "atl1", "city": "Atlanta", "region": "atl"}
  ],
  "regions": [{"slug": "nyc", "datacenters": ["nyc1", "nyc2", "nyc3"]}, {"slug": "tor", "datacenters": ["tor1"]}, {"slug": "atl", "datacenters": ["atl1"]}],
  "paperspace": [{"slug": "ny2"}]
}`

func factsHandler(availability, locations string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case availabilityPath:
			_, _ = w.Write([]byte(availability))
		case locationsPath:
			_, _ = w.Write([]byte(locations))
		default:
			http.NotFound(w, r)
		}
	})
}

func loadTestAvailability(t *testing.T) *Availability {
	t.Helper()
	a, err := newHandlerClient(factsHandler(testAvailabilityJSON, testLocationsJSON)).GetAvailability()
	require.NoError(t, err)
	return a
}

func TestGetAvailability(t *testing.T) {
	a := loadTestAvailability(t)
	require.Len(t, a.Rows, 10)
	require.Equal(t, "api_add_only", a.Rows[1].Provenance)
	require.Equal(t, "Only Premium CPUs are available.", a.Rows[0].Locations[2].Note)
	require.Len(t, a.Locations.Regions, 3)

	for name, tc := range map[string]struct{ availability, locations, wantErr string }{
		"availability v2":   {strings.Replace(testAvailabilityJSON, `"1.0"`, `"2.0"`, 1), testLocationsJSON, "this server reads 1.x"},
		"bare major":        {strings.Replace(testAvailabilityJSON, `"1.0"`, `"1"`, 1), testLocationsJSON, "this server reads 1.x"},
		"trailing dot":      {strings.Replace(testAvailabilityJSON, `"1.0"`, `"1."`, 1), testLocationsJSON, "this server reads 1.x"},
		"locations v2":      {testAvailabilityJSON, strings.Replace(testLocationsJSON, `"1.0"`, `"2.0"`, 1), "this server reads 1.x"},
		"bad json":          {"{", testLocationsJSON, "failed to parse"},
		"no locations":      {testAvailabilityJSON, "", "failed to parse"},
		"rows null":         {strings.Replace(testAvailabilityJSON, `"rows": [`, `"rows": null, "x": [`, 1), testLocationsJSON, "has no rows"},
		"rows empty":        {`{"schema_version": "1.0", "rows": []}`, testLocationsJSON, "has no rows"},
		"missing locations": {`{"schema_version": "1.0", "rows": [{"id": "droplets/basic", "group": "droplets", "plan": "Basic", "location_type": "datacenters", "provenance": "curated"}]}`, testLocationsJSON, "missing its locations array"},
		"null locations":    {`{"schema_version": "1.0", "rows": [{"id": "droplets/basic", "group": "droplets", "plan": "Basic", "location_type": "datacenters", "provenance": "curated", "locations": null}]}`, testLocationsJSON, "missing its locations array"},
		"missing id":        {`{"schema_version": "1.0", "rows": [{"group": "droplets", "plan": "Basic", "location_type": "datacenters", "provenance": "curated", "locations": []}]}`, testLocationsJSON, "missing a required"},
		"missing cell":      {`{"schema_version": "1.0", "rows": [{"id": "droplets/basic", "group": "droplets", "plan": "Basic", "location_type": "datacenters", "provenance": "curated", "locations": [{"location": "nyc1"}]}]}`, testLocationsJSON, "missing location or status"},
		"locations empty":   {testAvailabilityJSON, `{"schema_version": "1.0"}`, "has no locations"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := newHandlerClient(factsHandler(tc.availability, tc.locations)).GetAvailability()
			require.ErrorContains(t, err, tc.wantErr)
		})
	}
}

func TestRegionAvailability(t *testing.T) {
	a := loadTestAvailability(t)

	tests := []struct {
		name        string
		args        map[string]any
		expectError bool
		contains    []string
		excludes    []string
	}{
		{
			name:     "no arguments lists rows",
			args:     map[string]any{},
			contains: []string{"covers 10 products and plans", "- GPU Droplet Plans: gpu-droplets/nvidia-h100"},
		},
		{
			name: "product shows every location and quotes provenance",
			args: map[string]any{"Product": "h100"},
			contains: []string{
				"### GPU Droplet Plans: NVIDIA H100", "provenance: api_add_only",
				"- Available: nyc2", "- No capacity: tor1",
				"- api_add_only: Added when the API shows capacity, removed only by hand.",
				"## Provenance\n\nWhere each product and plan is offered.\n",
			},
			excludes: []string{"curated:", "Not listed"},
		},
		{
			name:     "note gets its own line",
			args:     map[string]any{"Product": "droplet basic"},
			contains: []string{"- Available: nyc1, nyc3", "- atl1: Limited availability. Only Premium CPUs are available."},
		},
		{
			name:     "region covers its datacenters and region-listed rows",
			args:     map[string]any{"Location": "NYC"},
			contains: []string{"droplets/basic", "gpu-droplets/nvidia-h100", "kubernetes/doks-clusters", "load-balancers/global", "## Not listed in nyc"},
			excludes: []string{"- atl1", "- No capacity: tor1", "paperspace/machines"},
		},
		{
			name:     "datacenter matches a row listed by its region",
			args:     map[string]any{"Product": "global load", "Location": "nyc3"},
			contains: []string{"(1 of 1 matching rows list nyc or nyc3)", "- Available: nyc"},
		},
		{
			name: "unlisted rows grouped by provenance with definitions",
			args: map[string]any{"Product": "kubernetes", "Location": "atl1"},
			contains: []string{
				"(0 of 1 matching rows list atl or atl1)", "## Not listed in atl1", "- api_checked: kubernetes/doks-clusters",
				"- api_checked: Compared with the public API every day.",
			},
		},
		{
			name:     "new provenance key passes through with the file's definition",
			args:     map[string]any{"Product": "spot"},
			contains: []string{"provenance: api_sold", "- api_sold: Sold here; capacity varies."},
		},
		{
			name:     "provenance key the file does not define",
			args:     map[string]any{"Product": "postgres"},
			contains: []string{"provenance: future_key", "- future_key: No definition in the published file."},
		},
		{
			name:     "paperspace datacenter is a known location",
			args:     map[string]any{"Location": "ny2"},
			contains: []string{"Paperspace rows listed in ny2 (1 of 1 Paperspace rows)", "paperspace/machines"},
			excludes: []string{"Not listed in ny2", "kubernetes/doks-clusters"},
		},
		{
			name:        "unknown location",
			args:        map[string]any{"Location": "mars1"},
			expectError: true,
			contains:    []string{`"mars1" is not in the published locations file`, "regions: nyc, tor, atl"},
		},
		{
			name:     "punctuation-only product matches nothing",
			args:     map[string]any{"Product": "+", "Location": "tor1"},
			contains: []string{`No products or plans match "+"`},
			excludes: []string{"kubernetes/doks-clusters"},
		},
		{
			name:     "no product match",
			args:     map[string]any{"Product": "quantum"},
			contains: []string{`No products or plans match "quantum"`, "does not mean the product is unavailable"},
		},
		{
			name:     "filler words are ignored",
			args:     map[string]any{"Product": "Managed Databases"},
			contains: []string{"### Database Engine: PostgreSQL"},
		},
		{
			name:     "brand name alone matches nothing",
			args:     map[string]any{"Product": "DigitalOcean"},
			contains: []string{`No products or plans match "DigitalOcean"`},
		},
		{
			name:     "short term matches whole words only",
			args:     map[string]any{"Product": "space"},
			contains: []string{"spaces/spaces-standard-storage"},
			excludes: []string{"paperspace/machines"},
		},
		{
			name:     "brand name and product",
			args:     map[string]any{"Product": "DigitalOcean Spaces"},
			contains: []string{"spaces/spaces-standard-storage"},
			excludes: []string{"paperspace/machines", "No row matches every word"},
		},
		{
			name:     "service alias when no row matches every word",
			args:     map[string]any{"Product": "block storage"},
			contains: []string{`No row matches every word of "block storage", so it was read as the volumes group.`, "volumes/standard-volumes"},
		},
		{
			name:     "alias inside a longer name is not used",
			args:     map[string]any{"Product": "spaces object storage"},
			contains: []string{`No products or plans match "spaces object storage"`},
		},
		{
			name:     "rows listed by the other kind of location",
			args:     map[string]any{"Product": "paperspace machines", "Location": "nyc3"},
			contains: []string{"listed by Paperspace datacenters, so nyc3 does not apply to them: paperspace/machines"},
			excludes: []string{"Not listed"},
		},
		{
			name:     "abbreviation alias",
			args:     map[string]any{"Product": "k8s", "Location": "tor1"},
			contains: []string{"kubernetes/doks-clusters", "- Available: tor1"},
		},
		{
			name:     "row with no locations says so",
			args:     map[string]any{"Product": "valkey general purpose"},
			contains: []string{"### Valkey Machine Type: General Purpose", "- The published file lists no locations for this row."},
		},
		{
			name:     "row with no locations is not filed under its provenance",
			args:     map[string]any{"Product": "valkey", "Location": "nyc3"},
			contains: []string{"- Lists no locations anywhere: valkey/general-purpose"},
			excludes: []string{"- curated: valkey/general-purpose"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			mock := NewMockDocsService(ctrl)
			mock.EXPECT().GetAvailability().Return(a, nil)

			resp, err := setupDocsToolWithMock(mock).regionAvailability(t.Context(), mcp.CallToolRequest{
				Params: mcp.CallToolParams{Arguments: tc.args},
			})
			require.NoError(t, err)
			require.Equal(t, tc.expectError, resp.IsError)
			text := resp.Content[0].(mcp.TextContent).Text
			for _, want := range tc.contains {
				require.Contains(t, text, want)
			}
			for _, unwanted := range tc.excludes {
				require.NotContains(t, text, unwanted)
			}
			if !tc.expectError {
				requireMatchesOutputSchema(t, resp.StructuredContent)
			}
		})
	}
}

func requireMatchesOutputSchema(t *testing.T, structured any) {
	t.Helper()
	require.NotNil(t, structured, "structuredContent is missing")
	schemaDoc, err := jsonschemav6.UnmarshalJSON(bytes.NewReader(regionAvailabilityOut.RawSchema()))
	require.NoError(t, err)
	compiler := jsonschemav6.NewCompiler()
	require.NoError(t, compiler.AddResource("schema.json", schemaDoc))
	schema, err := compiler.Compile("schema.json")
	require.NoError(t, err)
	encoded, err := json.Marshal(structured)
	require.NoError(t, err)
	doc, err := jsonschemav6.UnmarshalJSON(bytes.NewReader(encoded))
	require.NoError(t, err)
	require.NoError(t, schema.Validate(doc))
}

func TestRegionAvailabilityStructuredContent(t *testing.T) {
	a := loadTestAvailability(t)
	call := func(args map[string]any) RegionAvailabilityResult {
		t.Helper()
		ctrl := gomock.NewController(t)
		mock := NewMockDocsService(ctrl)
		mock.EXPECT().GetAvailability().Return(a, nil)
		resp, err := setupDocsToolWithMock(mock).regionAvailability(t.Context(), mcp.CallToolRequest{
			Params: mcp.CallToolParams{Arguments: args},
		})
		require.NoError(t, err)
		encoded, err := json.Marshal(resp.StructuredContent)
		require.NoError(t, err)
		var result RegionAvailabilityResult
		require.NoError(t, json.Unmarshal(encoded, &result))
		return result
	}

	// A region query narrows each row to the locations it covers.
	result := call(map[string]any{"Product": "droplet basic", "Location": "nyc"})
	require.Equal(t, []string{"nyc", "nyc1", "nyc2", "nyc3"}, result.Covers)
	require.Len(t, result.Rows, 1)
	require.Equal(t, "droplets/basic", result.Rows[0].ID)
	require.Len(t, result.Rows[0].Locations, 2)
	require.Equal(t, "Maintained by hand. A location the row does not list may still be offered.", result.Provenance["curated"])

	// Rows that do not list the location come back with their provenance.
	result = call(map[string]any{"Product": "kubernetes", "Location": "atl1"})
	require.Empty(t, result.Rows)
	require.Equal(t, []UnlistedRow{{ID: "kubernetes/doks-clusters", Provenance: "api_checked"}}, result.Unlisted)

	// A row with no locations is flagged, and the file's description comes back.
	result = call(map[string]any{"Product": "valkey", "Location": "nyc3"})
	require.Equal(t, []UnlistedRow{{ID: "valkey/general-purpose", Provenance: "curated", NoLocations: true}}, result.Unlisted)
	require.Equal(t, "Where each product and plan is offered.", result.Description)

	// Rows of the other location kind are named, not dropped silently.
	result = call(map[string]any{"Product": "paperspace machines", "Location": "nyc3"})
	require.Equal(t, []string{"paperspace/machines"}, result.OtherKind)
	require.Empty(t, result.Rows)

	// An alias match keeps matched_groups even when every row is the other kind.
	result = call(map[string]any{"Product": "block storage", "Location": "ny2"})
	require.Equal(t, []string{"volumes"}, result.MatchedGroups)
	require.Equal(t, []string{"volumes/standard-volumes"}, result.OtherKind)

	// An alias match names the groups it used.
	result = call(map[string]any{"Product": "block storage"})
	require.Equal(t, []string{"volumes"}, result.MatchedGroups)
	require.Len(t, result.Rows, 1)

	// A provenance key the file doesn't define gets the same placeholder as the text.
	result = call(map[string]any{"Product": "postgres"})
	require.Equal(t, "No definition in the published file.", result.Provenance["future_key"])

	// No arguments lists every row without locations.
	result = call(map[string]any{})
	require.Len(t, result.Products, 10)
	require.Empty(t, result.Rows)
	require.Equal(t, "https://docs.digitalocean.com/facts/v1/availability.json", result.Data)
}

func TestRegionAvailabilityLoadError(t *testing.T) {
	ctrl := gomock.NewController(t)
	mock := NewMockDocsService(ctrl)
	mock.EXPECT().GetAvailability().Return(nil, errors.New("HTTP 503"))

	resp, err := setupDocsToolWithMock(mock).regionAvailability(t.Context(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{Arguments: map[string]any{"Product": "droplets"}},
	})
	require.NoError(t, err)
	require.True(t, resp.IsError)
	require.Contains(t, resp.Content[0].(mcp.TextContent).Text, "failed to load regional availability")
}

// invopop/jsonschema splits jsonschema tag options on commas, so a comma in a
// description silently cuts it short.
func TestRegionAvailabilitySchemaDescriptions(t *testing.T) {
	schema := string(regionAvailabilityOut.RawSchema())
	for _, want := range []string{
		"A datacenter covers itself and its region.",
		"Returned when the call has no arguments.",
		"for each provenance",
		"(k8s or doks for kubernetes)",
		"Set only when Product is given: a Location-only query covers rows of the location's own kind.",
		"Whether they list the queried location is unknown so they are not in rows or unlisted.",
		"The row lists no locations anywhere",
		"so they are not in rows or unlisted",
	} {
		require.Contains(t, schema, want)
	}
}

func TestRowMatchesProduct(t *testing.T) {
	row := func(group, title, plan string) AvailabilityRow {
		return AvailabilityRow{ID: group + "/x", Group: group, GroupTitle: title, Plan: plan}
	}
	for _, tc := range []struct {
		query string
		row   AvailabilityRow
		want  bool
	}{
		{"gpu", row("bare-metal-gpus", "Product", "Bare Metal GPUs"), true},
		{"gpus", row("gpu-droplets", "On-Demand Plans", "NVIDIA H100"), true},
		{"droplets", row("backups", "Droplet Backups", "Weekly"), false},
		{"droplets", row("droplets", "Droplet Plans", "Basic"), true},
		{"nvidia l40", row("gpu-droplets", "On-Demand Plans", "NVIDIA L40S"), false},
		{"l40s", row("gpu-droplets", "On-Demand Plans", "NVIDIA L40S"), true},
		{"machines", row("mysql", "MySQL Machine Type", "Shared CPU"), false},
		{"machines", row("paperspace", "Paperspace Product", "Machines"), true},
		{"machine", row("mysql", "MySQL Machine Type", "Shared CPU"), false},
		{"machine", row("paperspace-gpu-machines", "GPU Machine", "P4000"), true},
		{"type", row("mysql", "MySQL Machine Type", "Shared CPU"), false},
		{"product", row("spaces", "Product", "Spaces Standard Storage"), false},
		{"gpu+", row("paperspace-gpu-machines", "GPU Machine", "GPU+ (M4000)"), true},
		{"gpu+", row("gpu-droplets", "On-Demand Plans", "NVIDIA H100"), false},
		{"gpu +", row("paperspace-gpu-machines", "GPU Machine", "GPU+ (M4000)"), true},
		{"+", row("paperspace-gpu-machines", "GPU Machine", "GPU+ (M4000)"), false},
		{"rtx 4000", row("paperspace-gpu-machines", "GPU Machine", "RTX4000"), true},
		{"rtx4000", row("gpu-droplets", "On-Demand Plans", "NVIDIA RTX 4000 Ada Generation"), true},
		{"postgres", row("databases", "Database Engine", "PostgreSQL"), true},
		{"space", row("paperspace", "Paperspace Product", "Machines"), false},
		{"sql", row("databases", "Database Engine", "PostgreSQL"), false},
		{"h100 cold", row("gpu-droplets", "On-Demand Plans", "NVIDIA H100"), false},
	} {
		require.Equal(t, tc.want, rowMatchesProduct(tc.row, productTerms(tc.query)), tc.query)
	}
}

func TestAliasGroups(t *testing.T) {
	rows := []AvailabilityRow{
		{Group: "functions"}, {Group: "volumes"}, {Group: "databases"}, {Group: "kubernetes"}, {Group: "backups"}, {Group: "droplets"},
	}
	for query, want := range map[string][]string{
		"block storage":        {"volumes"},
		"Managed Kubernetes":   {"kubernetes"},
		"dbaas":                {"databases"},
		"serverless":           nil,
		"serverless inference": nil,
		"database backups":     nil,
		"droplet snapshots":    nil,
		"gpu":                  nil,
	} {
		require.Equal(t, want, aliasGroups(query, rows), query)
	}
}

func TestGetAvailabilityLocationsReference(t *testing.T) {
	withRef := func(ref string) string {
		return strings.Replace(testAvailabilityJSON, `"schema_version": "1.0",`, `"schema_version": "1.0", "locations": "`+ref+`",`, 1)
	}
	handler := func(availability string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case availabilityPath:
				_, _ = w.Write([]byte(availability))
			case "/facts/v1/other-locations.json":
				_, _ = w.Write([]byte(testLocationsJSON))
			default:
				http.NotFound(w, r)
			}
		})
	}

	for _, ref := range []string{"/facts/v1/other-locations.json", "other-locations.json", "https://docs.digitalocean.com/facts/v1/other-locations.json"} {
		a, err := newHandlerClient(handler(withRef(ref))).GetAvailability()
		require.NoError(t, err, ref)
		require.Len(t, a.Locations.Regions, 3, ref)
	}

	// The default path is not used when the file names another one.
	_, err := newHandlerClient(handler(withRef("/facts/v1/missing.json"))).GetAvailability()
	require.ErrorContains(t, err, "missing.json: HTTP 404")

	_, err = newHandlerClient(handler(withRef("https://example.com/locations.json"))).GetAvailability()
	require.ErrorContains(t, err, "refusing to fetch")
}

// TestRegionAvailabilityServiceAndLocationKinds adds rows to the shared
// fixture: a second Kubernetes plan and a row of a location type this
// server does not read.
func TestRegionAvailabilityServiceAndLocationKinds(t *testing.T) {
	a := loadTestAvailability(t)
	a.Rows = append(a.Rows,
		AvailabilityRow{ID: "kubernetes/v5-worker-nodes", Group: "kubernetes", GroupTitle: "Kubernetes", Plan: "V5 Worker Nodes", LocationType: "datacenters", Provenance: "curated",
			Locations: []AvailabilityLocation{{Location: "atl1", Status: "full"}}},
		AvailabilityRow{ID: "edge/cdn", Group: "edge", GroupTitle: "Edge", Plan: "CDN", LocationType: "edge", Provenance: "curated",
			Locations: []AvailabilityLocation{{Location: "nyc1", Status: "full"}}},
	)
	call := func(args map[string]any) (string, RegionAvailabilityResult) {
		t.Helper()
		ctrl := gomock.NewController(t)
		mock := NewMockDocsService(ctrl)
		mock.EXPECT().GetAvailability().Return(a, nil)
		resp, err := setupDocsToolWithMock(mock).regionAvailability(t.Context(), mcp.CallToolRequest{
			Params: mcp.CallToolParams{Arguments: args},
		})
		require.NoError(t, err)
		require.False(t, resp.IsError)
		requireMatchesOutputSchema(t, resp.StructuredContent)
		encoded, err := json.Marshal(resp.StructuredContent)
		require.NoError(t, err)
		var result RegionAvailabilityResult
		require.NoError(t, json.Unmarshal(encoded, &result))
		return resp.Content[0].(mcp.TextContent).Text, result
	}

	// A service name gets the whole service, not only the row named after it.
	text, result := call(map[string]any{"Product": "doks"})
	require.Contains(t, text, `"doks" is a common name for the kubernetes group, so every row in it is included`)
	require.Contains(t, text, "kubernetes/doks-clusters")
	require.Contains(t, text, "kubernetes/v5-worker-nodes")
	require.Equal(t, []string{"kubernetes"}, result.MatchedGroups)

	// A longer name is not the alias, and a group already matched in full
	// says nothing about aliases.
	text, result = call(map[string]any{"Product": "doks clusters"})
	require.NotContains(t, text, "kubernetes/v5-worker-nodes")
	require.Empty(t, result.MatchedGroups)
	text, result = call(map[string]any{"Product": "kubernetes"})
	require.Contains(t, text, "kubernetes/v5-worker-nodes")
	require.NotContains(t, text, "common name")
	require.Empty(t, result.MatchedGroups)

	// The alias rows go through the location filter like any other.
	text, result = call(map[string]any{"Product": "doks", "Location": "atl1"})
	require.Contains(t, text, "(1 of 2 matching rows list atl or atl1)")
	require.Equal(t, []UnlistedRow{{ID: "kubernetes/doks-clusters", Provenance: "api_checked"}}, result.Unlisted)

	// A row of an unknown location type is shown without a Location...
	text, _ = call(map[string]any{"Product": "cdn"})
	require.Contains(t, text, "listed by edge")

	// ...but with one it is neither listed nor unlisted, and it is never
	// filed as the other kind.
	for _, location := range []string{"nyc1", "ny2"} {
		text, result = call(map[string]any{"Product": "cdn", "Location": location})
		require.Contains(t, text, "Left out because this server does not read their location type, so it can't tell whether they list "+location+": edge/cdn (edge).")
		require.NotContains(t, text, "Every row matching")
		require.Equal(t, []string{"edge/cdn"}, result.UnknownKind)
		require.Empty(t, result.OtherKind)
		require.Empty(t, result.Rows)
		require.Empty(t, result.Unlisted)
	}
	text, result = call(map[string]any{"Location": "nyc1"})
	require.Contains(t, text, "DigitalOcean rows listed in nyc1")
	require.Contains(t, text, "edge/cdn (edge)")
	require.Equal(t, []string{"edge/cdn"}, result.UnknownKind)
	for _, row := range result.Unlisted {
		require.NotEqual(t, "edge/cdn", row.ID)
	}

	// A location whose kind has no rows says so instead of quoting an empty Product.
	a.Rows = a.Rows[:1]
	text, result = call(map[string]any{"Location": "ny2"})
	require.Equal(t, "No row in the published file is listed by Paperspace datacenters, so none list ny2.", text)
	require.Empty(t, result.OtherKind)
}

func TestGetAvailabilityValidationAndCaching(t *testing.T) {
	// An invalid payload must not be cached: a subsequent valid publish succeeds.
	calls := 0
	badPayload := `{"schema_version": "1.0", "rows": [{"id": "droplets/basic", "group": "droplets", "plan": "Basic", "location_type": "datacenters", "provenance": "curated"}]}`
	client := newHandlerClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case availabilityPath:
			calls++
			if calls == 1 {
				_, _ = w.Write([]byte(badPayload))
				return
			}
			_, _ = w.Write([]byte(testAvailabilityJSON))
		case locationsPath:
			_, _ = w.Write([]byte(testLocationsJSON))
		default:
			http.NotFound(w, r)
		}
	}))

	_, err := client.GetAvailability()
	require.ErrorContains(t, err, "missing its locations array")

	got, err := client.GetAvailability()
	require.NoError(t, err)
	require.Len(t, got.Rows, 10)
	require.Equal(t, 2, calls)

	// Validated snapshot is cached so a repeat call does not re-fetch.
	got2, err := client.GetAvailability()
	require.NoError(t, err)
	require.Same(t, got, got2)
	require.Equal(t, 2, calls)
}

func TestRegionAvailabilityExactIDAndSpotNote(t *testing.T) {
	a := loadTestAvailability(t)
	a.Rows = append(a.Rows,
		AvailabilityRow{ID: "paperspace-gpu-machines/v100", Group: "paperspace-gpu-machines", GroupTitle: "Paperspace GPU", Plan: "V100", LocationType: "paperspace", Provenance: "curated",
			Locations: []AvailabilityLocation{{Location: "ny2", Status: "full"}}},
		AvailabilityRow{ID: "paperspace-gpu-machines/v100-32g", Group: "paperspace-gpu-machines", GroupTitle: "Paperspace GPU", Plan: "V100 32G", LocationType: "paperspace", Provenance: "curated",
			Locations: []AvailabilityLocation{{Location: "ny2", Status: "limited"}}},
		AvailabilityRow{ID: "gpu-droplets/amd-instinct-mi300x", Group: "gpu-droplets", GroupTitle: "GPU Droplet Plans", Plan: "AMD Instinct MI300X", LocationType: "datacenters", Provenance: "api_add_only",
			Locations: []AvailabilityLocation{{Location: "atl1", Status: "full"}}},
		AvailabilityRow{ID: "contract-gpu-droplets/amd-instinct-mi300x", Group: "contract-gpu-droplets", GroupTitle: "Contract GPU Droplet Plans", Plan: "AMD Instinct MI300X", LocationType: "datacenters", Provenance: "curated",
			Locations: []AvailabilityLocation{{Location: "atl1", Status: "full"}}},
	)
	call := func(args map[string]any) (string, RegionAvailabilityResult) {
		t.Helper()
		ctrl := gomock.NewController(t)
		mock := NewMockDocsService(ctrl)
		mock.EXPECT().GetAvailability().Return(a, nil)
		resp, err := setupDocsToolWithMock(mock).regionAvailability(t.Context(), mcp.CallToolRequest{
			Params: mcp.CallToolParams{Arguments: args},
		})
		require.NoError(t, err)
		require.False(t, resp.IsError)
		requireMatchesOutputSchema(t, resp.StructuredContent)
		encoded, err := json.Marshal(resp.StructuredContent)
		require.NoError(t, err)
		var result RegionAvailabilityResult
		require.NoError(t, json.Unmarshal(encoded, &result))
		return resp.Content[0].(mcp.TextContent).Text, result
	}

	// Exact published IDs round-trip to one row instead of subset-matching siblings.
	_, result := call(map[string]any{"Product": "paperspace-gpu-machines/v100"})
	require.Len(t, result.Rows, 1)
	require.Equal(t, "paperspace-gpu-machines/v100", result.Rows[0].ID)

	_, result = call(map[string]any{"Product": "gpu-droplets/amd-instinct-mi300x"})
	require.Len(t, result.Rows, 1)
	require.Equal(t, "gpu-droplets/amd-instinct-mi300x", result.Rows[0].ID)

	// Spot GPU rows carry an explicit offering-vs-capacity note and link.
	text, result := call(map[string]any{"Product": "spot-gpu-droplets/nvidia-b300"})
	require.Len(t, result.Rows, 1)
	require.Contains(t, text, "not live Spot capacity")
	require.Contains(t, text, spotCapacityPageURL)
}
