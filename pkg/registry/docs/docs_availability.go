package docs

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"mcp-digitalocean/pkg/registry/common"

	"github.com/mark3labs/mcp-go/mcp"
)

const (
	availabilityPath = "/facts/v1/availability.json"
	locationsPath    = "/facts/v1/locations.json"

	// availabilitySchemaMajor is the facts schema major version this tool
	// reads. The docs site keeps additive changes in v1 and publishes
	// breaking ones under a new path, so any 1.x file is readable.
	availabilitySchemaMajor = "1"
)

// Availability is the published regional availability facts file. Each row
// carries a provenance key whose meaning, including what an unlisted location
// means, is defined by the file itself in Provenance.
type Availability struct {
	SchemaVersion string              `json:"schema_version"`
	Description   string              `json:"description"`
	Source        string              `json:"source"`
	Provenance    map[string]string   `json:"provenance"`
	Statuses      map[string]string   `json:"statuses"`
	Rows          []AvailabilityRow   `json:"rows"`
	Locations     *AvailabilityPlaces `json:"-"`
}

// AvailabilityRow is one product or plan and the locations that list it.
type AvailabilityRow struct {
	ID           string                 `json:"id"`
	Group        string                 `json:"group"`
	GroupTitle   string                 `json:"group_title"`
	Plan         string                 `json:"plan"`
	LocationType string                 `json:"location_type"`
	Provenance   string                 `json:"provenance"`
	Locations    []AvailabilityLocation `json:"locations"`
}

// AvailabilityLocation is one listed location for a row.
type AvailabilityLocation struct {
	Location string `json:"location"`
	Status   string `json:"status"`
	Note     string `json:"note,omitempty"`
}

// AvailabilityPlaces is the published locations facts file: datacenters,
// the regions that group them, and Paperspace datacenters.
type AvailabilityPlaces struct {
	SchemaVersion string `json:"schema_version"`
	Datacenters   []struct {
		Slug   string `json:"slug"`
		City   string `json:"city"`
		Region string `json:"region"`
	} `json:"datacenters"`
	Regions []struct {
		Slug        string   `json:"slug"`
		Datacenters []string `json:"datacenters"`
	} `json:"regions"`
	Paperspace []struct {
		Slug string `json:"slug"`
	} `json:"paperspace"`
}

// RegionAvailabilityResult is docs-region-availability's structuredContent.
// Rows are the matching rows that list the location (all matching rows when
// no Location is given), with their locations narrowed to the ones the
// Location covers. Unlisted names matching rows that do not list it.
// Provenance holds the published definition of every provenance key used.
type RegionAvailabilityResult struct {
	Product       string            `json:"product,omitempty"`
	Location      string            `json:"location,omitempty"`
	Covers        []string          `json:"covers,omitempty" jsonschema:"description=Location slugs the Location query covers: a region and its datacenters, or a datacenter and its region"`
	Rows          []AvailabilityRow `json:"rows,omitempty"`
	Unlisted      []UnlistedRow     `json:"unlisted,omitempty"`
	Products      []ProductRef      `json:"products,omitempty" jsonschema:"description=Every product and plan, returned when the call has no arguments"`
	Provenance    map[string]string `json:"provenance,omitempty"`
	Statuses      map[string]string `json:"statuses,omitempty"`
	Source        string            `json:"source"`
	Data          string            `json:"data"`
	SchemaVersion string            `json:"schema_version"`
}

// UnlistedRow is a matching row that does not list the queried location.
type UnlistedRow struct {
	ID         string `json:"id"`
	Provenance string `json:"provenance"`
}

// ProductRef names one row for the no-argument listing.
type ProductRef struct {
	ID         string `json:"id"`
	GroupTitle string `json:"group_title"`
	Plan       string `json:"plan"`
}

var regionAvailabilityOut = common.NewObjectOutput[RegionAvailabilityResult]()

func checkFactsSchema(name, version string) error {
	major, _, _ := strings.Cut(version, ".")
	if major != availabilitySchemaMajor {
		return fmt.Errorf("%s has schema_version %q; this server reads %s.x", name, version, availabilitySchemaMajor)
	}
	return nil
}

// GetAvailability loads the regional availability facts file and the
// locations file it references. Both are cached like docs pages.
func (d *DocsClient) GetAvailability() (*Availability, error) {
	body, err := d.fetch(docsBase + availabilityPath)
	if err != nil {
		return nil, err
	}
	var availability Availability
	if err := json.Unmarshal([]byte(body), &availability); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", availabilityPath, err)
	}
	if err := checkFactsSchema(availabilityPath, availability.SchemaVersion); err != nil {
		return nil, err
	}
	// An empty file is a broken publish, not an answer: reporting "no match"
	// would tell an agent that a product is offered nowhere.
	if len(availability.Rows) == 0 {
		return nil, fmt.Errorf("%s has no rows", availabilityPath)
	}

	body, err = d.fetch(docsBase + locationsPath)
	if err != nil {
		return nil, err
	}
	var places AvailabilityPlaces
	if err := json.Unmarshal([]byte(body), &places); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", locationsPath, err)
	}
	if err := checkFactsSchema(locationsPath, places.SchemaVersion); err != nil {
		return nil, err
	}
	if len(places.Datacenters) == 0 && len(places.Regions) == 0 && len(places.Paperspace) == 0 {
		return nil, fmt.Errorf("%s has no locations", locationsPath)
	}
	availability.Locations = &places
	return &availability, nil
}

// normalizeTerms lowercases text and splits it on anything that is not a
// letter or digit, so "GPU Droplets" and "gpu-droplets" compare equal.
func normalizeTerms(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
}

// rowMatchesProduct reports whether every query term appears in the row's
// group, group title, plan, or id. Terms match as substrings of those words,
// so "postgres" finds PostgreSQL and "h100" finds NVIDIA H100.
func rowMatchesProduct(row AvailabilityRow, terms []string) bool {
	words := normalizeTerms(strings.Join([]string{row.Group, row.GroupTitle, row.Plan, row.ID}, " "))
	for _, term := range terms {
		found := false
		for _, word := range words {
			if strings.Contains(word, term) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// resolveLocation expands a location query to the slugs it covers: a region
// slug covers the region and its datacenters, and a datacenter slug covers
// itself and its region. It returns nil when the slug is not a published
// location.
func resolveLocation(places *AvailabilityPlaces, query string) map[string]bool {
	slug := strings.ToLower(strings.TrimSpace(query))
	for _, region := range places.Regions {
		if region.Slug == slug {
			covered := map[string]bool{slug: true}
			for _, dc := range region.Datacenters {
				covered[dc] = true
			}
			return covered
		}
	}
	for _, dc := range places.Datacenters {
		if dc.Slug == slug {
			// A row listed by region covers every datacenter in it.
			return map[string]bool{slug: true, dc.Region: true}
		}
	}
	for _, ps := range places.Paperspace {
		if ps.Slug == slug {
			return map[string]bool{slug: true}
		}
	}
	return nil
}

func knownLocations(places *AvailabilityPlaces) string {
	var dcs, regions, paperspace []string
	for _, dc := range places.Datacenters {
		dcs = append(dcs, dc.Slug)
	}
	for _, region := range places.Regions {
		regions = append(regions, region.Slug)
	}
	for _, ps := range places.Paperspace {
		paperspace = append(paperspace, ps.Slug)
	}
	return fmt.Sprintf("datacenters: %s; regions: %s; Paperspace datacenters: %s",
		strings.Join(dcs, ", "), strings.Join(regions, ", "), strings.Join(paperspace, ", "))
}

func statusLabel(statuses map[string]string, status string) string {
	if label, ok := statuses[status]; ok && label != "" {
		return label
	}
	return status
}

// writeAvailabilityRow renders one row: locations with the same status share
// a line, and a location with a note gets its own.
func writeAvailabilityRow(sb *strings.Builder, a *Availability, row AvailabilityRow, only map[string]bool) {
	title := row.GroupTitle
	if row.Plan != "" && !strings.EqualFold(row.Plan, row.GroupTitle) {
		title += ": " + row.Plan
	}
	fmt.Fprintf(sb, "### %s\n", title)
	fmt.Fprintf(sb, "id: %s | provenance: %s | listed by %s\n", row.ID, row.Provenance, row.LocationType)

	var order []string
	plain := make(map[string][]string)
	for _, loc := range row.Locations {
		if only != nil && !only[loc.Location] {
			continue
		}
		label := statusLabel(a.Statuses, loc.Status)
		if loc.Note != "" {
			fmt.Fprintf(sb, "- %s: %s. %s\n", loc.Location, label, cleanInline(loc.Note))
			continue
		}
		if _, seen := plain[label]; !seen {
			order = append(order, label)
		}
		plain[label] = append(plain[label], loc.Location)
	}
	for _, label := range order {
		fmt.Fprintf(sb, "- %s: %s\n", label, strings.Join(plain[label], ", "))
	}
	sb.WriteByte('\n')
}

func listsAny(row AvailabilityRow, covered map[string]bool) bool {
	for _, loc := range row.Locations {
		if covered[loc.Location] {
			return true
		}
	}
	return false
}

// writeProvenance quotes the file's own definition of each provenance key the
// response used, so the agent reads absence the way the docs define it.
// provenanceDefinition is the file's definition of key, or a placeholder that
// says the file has none. Text and structuredContent both use it, so an
// undefined key never reads as an empty, caveat-free definition.
func provenanceDefinition(a *Availability, key string) string {
	if text := a.Provenance[key]; text != "" {
		return text
	}
	return "No definition in the published file."
}

func writeProvenance(sb *strings.Builder, a *Availability, used map[string]bool) {
	keys := make([]string, 0, len(used))
	for key := range used {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	sb.WriteString("## Provenance\n\n")
	for _, key := range keys {
		fmt.Fprintf(sb, "- %s: %s\n", key, cleanInline(provenanceDefinition(a, key)))
	}
	fmt.Fprintf(sb, "\nSource: %s (data: %s%s, schema %s)\n", a.Source, docsBase, availabilityPath, a.SchemaVersion)
}

// regionAvailability answers where a product or plan is offered, or what a
// location offers, from the docs site's regional availability facts file.
func (d *DocsTool) regionAvailability(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	product, _ := args["Product"].(string)
	location, _ := args["Location"].(string)
	product = strings.TrimSpace(product)
	location = strings.TrimSpace(location)

	a, err := d.client.GetAvailability()
	if err != nil {
		return mcp.NewToolResultErrorFromErr("failed to load regional availability", err), nil
	}

	if product == "" && location == "" {
		var sb strings.Builder
		fmt.Fprintf(&sb, "Regional availability covers %d products and plans. Pass Product, Location, or both.\n\n", len(a.Rows))
		var groups []string
		ids := make(map[string][]string)
		for _, row := range a.Rows {
			if _, seen := ids[row.GroupTitle]; !seen {
				groups = append(groups, row.GroupTitle)
			}
			ids[row.GroupTitle] = append(ids[row.GroupTitle], row.ID)
		}
		for _, group := range groups {
			fmt.Fprintf(&sb, "- %s: %s\n", group, strings.Join(ids[group], ", "))
		}
		fmt.Fprintf(&sb, "\nSource: %s\n", a.Source)
		result := newRegionAvailabilityResult(a, "", "", nil)
		for _, row := range a.Rows {
			result.Products = append(result.Products, ProductRef{ID: row.ID, GroupTitle: row.GroupTitle, Plan: row.Plan})
		}
		return regionAvailabilityOut.ResultWithText(sb.String(), result)
	}

	var covered map[string]bool
	if location != "" {
		covered = resolveLocation(a.Locations, location)
		if covered == nil {
			return mcp.NewToolResultError(fmt.Sprintf("Location %q is not a published DigitalOcean location. Known %s.", location, knownLocations(a.Locations))), nil
		}
	}

	terms := normalizeTerms(product)
	var matched []AvailabilityRow
	for _, row := range a.Rows {
		// A Product with no letters or digits ("+", "???") has no terms;
		// it must match nothing rather than every row.
		if product == "" || (len(terms) > 0 && rowMatchesProduct(row, terms)) {
			matched = append(matched, row)
		}
	}
	if len(matched) == 0 {
		text := fmt.Sprintf("No products or plans match %q. Call docs-region-availability with no arguments to list them.", product)
		return regionAvailabilityOut.ResultWithText(text, newRegionAvailabilityResult(a, product, location, covered))
	}

	var listed, unlisted []AvailabilityRow
	for _, row := range matched {
		if covered == nil || listsAny(row, covered) {
			listed = append(listed, row)
		} else {
			unlisted = append(unlisted, row)
		}
	}

	result := newRegionAvailabilityResult(a, product, location, covered)
	var sb strings.Builder
	used := make(map[string]bool)
	switch {
	case covered == nil:
		fmt.Fprintf(&sb, "Regional availability for %q (%d rows):\n\n", product, len(listed))
	case product == "":
		fmt.Fprintf(&sb, "Products and plans listed in %s (%d of %d rows):\n\n", strings.ToLower(location), len(listed), len(matched))
	default:
		fmt.Fprintf(&sb, "Regional availability for %q in %s (%d of %d matching rows list it):\n\n", product, strings.ToLower(location), len(listed), len(matched))
	}
	for _, row := range listed {
		writeAvailabilityRow(&sb, a, row, covered)
		used[row.Provenance] = true
		result.Rows = append(result.Rows, narrowRow(row, covered))
	}

	if len(unlisted) > 0 {
		byProvenance := make(map[string][]string)
		for _, row := range unlisted {
			byProvenance[row.Provenance] = append(byProvenance[row.Provenance], row.ID)
			used[row.Provenance] = true
			result.Unlisted = append(result.Unlisted, UnlistedRow{ID: row.ID, Provenance: row.Provenance})
		}
		keys := make([]string, 0, len(byProvenance))
		for key := range byProvenance {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		fmt.Fprintf(&sb, "## Not listed in %s\n\n", strings.ToLower(location))
		sb.WriteString("What an unlisted location means depends on the row's provenance (see below).\n\n")
		for _, key := range keys {
			fmt.Fprintf(&sb, "- %s: %s\n", key, strings.Join(byProvenance[key], ", "))
		}
		sb.WriteByte('\n')
	}

	writeProvenance(&sb, a, used)
	result.Provenance = make(map[string]string, len(used))
	for key := range used {
		result.Provenance[key] = provenanceDefinition(a, key)
	}
	return regionAvailabilityOut.ResultWithText(sb.String(), result)
}

func newRegionAvailabilityResult(a *Availability, product, location string, covered map[string]bool) RegionAvailabilityResult {
	result := RegionAvailabilityResult{
		Product:       product,
		Location:      strings.ToLower(location),
		Statuses:      a.Statuses,
		Source:        a.Source,
		Data:          docsBase + availabilityPath,
		SchemaVersion: a.SchemaVersion,
	}
	for slug := range covered {
		result.Covers = append(result.Covers, slug)
	}
	sort.Strings(result.Covers)
	return result
}

// narrowRow copies row with only the locations covered lists, or all of them
// when covered is nil.
func narrowRow(row AvailabilityRow, covered map[string]bool) AvailabilityRow {
	if covered == nil {
		return row
	}
	narrowed := row
	narrowed.Locations = nil
	for _, loc := range row.Locations {
		if covered[loc.Location] {
			narrowed.Locations = append(narrowed.Locations, loc)
		}
	}
	return narrowed
}
