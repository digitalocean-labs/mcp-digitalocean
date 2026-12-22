package docs

import (
	"context"
	"encoding/json"
	"fmt"
	neturl "net/url"
	"slices"
	"sort"
	"strings"

	"mcp-digitalocean/pkg/registry/common"

	"github.com/mark3labs/mcp-go/mcp"
)

const (
	availabilityPath     = "/facts/v1/availability.json"
	locationsPath        = "/facts/v1/locations.json"
	availabilityCacheKey = "facts:availability"
	spotGroup            = "spot-gpu-droplets"
	spotCapacityPageURL  = "https://docs.digitalocean.com/products/droplets/details/spot-gpu-capacity/"

	// availabilitySchemaMajor is the facts schema major version this tool
	// reads. The docs site keeps additive changes in v1 and publishes
	// breaking ones under a new path, so any 1.x file is readable.
	availabilitySchemaMajor = "1"
)

// Availability is the published regional availability facts file. Each row
// carries a provenance key defined by the file itself in Provenance. What a
// location a row does not list means is in Description, which the tool
// quotes alongside the provenance definitions. LocationsURL is the file's
// reference to the locations file its row slugs come from.
type Availability struct {
	SchemaVersion string              `json:"schema_version"`
	Description   string              `json:"description"`
	Source        string              `json:"source"`
	LocationsURL  string              `json:"locations"`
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
	Covers        []string          `json:"covers,omitempty" jsonschema:"description=Location slugs the Location query covers. A region covers its datacenters. A datacenter covers itself and its region."`
	OtherKind     []string          `json:"other_location_kind,omitempty" jsonschema:"description=Ids of matching rows listed by the other kind of location (Paperspace or DigitalOcean). They cannot list the queried location so they are not in rows or unlisted. Set only when Product is given: a Location-only query covers rows of the location's own kind."`
	UnknownKind   []string          `json:"unknown_location_type,omitempty" jsonschema:"description=Ids of matching rows whose location_type this server does not read. Whether they list the queried location is unknown so they are not in rows or unlisted."`
	MatchedGroups []string          `json:"matched_groups,omitempty" jsonschema:"description=Row groups included in full because Product is a common name for the service (k8s or doks for kubernetes)"`
	Rows          []AvailabilityRow `json:"rows,omitempty"`
	Unlisted      []UnlistedRow     `json:"unlisted,omitempty"`
	Products      []ProductRef      `json:"products,omitempty" jsonschema:"description=Every product and plan. Returned when the call has no arguments."`
	Description   string            `json:"description,omitempty" jsonschema:"description=The published file's own description of the data. It says what a location that a row does not list means for each provenance."`
	Provenance    map[string]string `json:"provenance,omitempty"`
	Statuses      map[string]string `json:"statuses,omitempty"`
	Source        string            `json:"source"`
	Data          string            `json:"data"`
	SchemaVersion string            `json:"schema_version"`
}

// UnlistedRow is a matching row that does not list the queried location.
type UnlistedRow struct {
	ID          string `json:"id"`
	Provenance  string `json:"provenance"`
	NoLocations bool   `json:"no_locations,omitempty" jsonschema:"description=The row lists no locations anywhere"`
}

// ProductRef names one row for the no-argument listing.
type ProductRef struct {
	ID         string `json:"id"`
	GroupTitle string `json:"group_title"`
	Plan       string `json:"plan"`
}

var regionAvailabilityOut = common.NewObjectOutput[RegionAvailabilityResult]()

func checkFactsSchema(name, version string) error {
	major, minor, hasDot := strings.Cut(version, ".")
	if !hasDot || major != availabilitySchemaMajor || minor == "" {
		return fmt.Errorf("%s has schema_version %q; this server reads %s.x", name, version, availabilitySchemaMajor)
	}
	return nil
}

// validateAvailability checks the minimum row contract before caching a facts
// snapshot. An intentionally empty locations array ("locations": []) is valid,
// while an omitted or null locations field is a broken publish.
func validateAvailability(a *Availability) error {
	if len(a.Rows) == 0 {
		return fmt.Errorf("%s has no rows", availabilityPath)
	}
	for i, row := range a.Rows {
		if row.ID == "" || row.Group == "" || row.LocationType == "" {
			return fmt.Errorf("%s row %d is missing a required id, group, or location_type", availabilityPath, i)
		}
		if row.Locations == nil {
			return fmt.Errorf("%s row %q is missing its locations array", availabilityPath, row.ID)
		}
		for j, cell := range row.Locations {
			if cell.Location == "" || cell.Status == "" {
				return fmt.Errorf("%s row %q location %d is missing location or status", availabilityPath, row.ID, j)
			}
		}
	}
	return nil
}

// GetAvailability loads and validates the regional availability facts file and
// the locations file it references as a single cached snapshot. Invalid or
// incomplete payloads are rejected before caching.
func (d *DocsClient) GetAvailability() (*Availability, error) {
	if cached, ok := d.cache.get(availabilityCacheKey); ok {
		return cached.(*Availability), nil
	}

	result, err, _ := d.fetchGroup.Do(availabilityCacheKey, func() (any, error) {
		if cached, ok := d.cache.get(availabilityCacheKey); ok {
			return cached, nil
		}

		body, err := d.fetchUncached(docsBase + availabilityPath)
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
		// An empty or incomplete file is a broken publish, not an answer:
		// reporting "no match" or zero locations would tell an agent that a
		// product is offered nowhere.
		if err := validateAvailability(&availability); err != nil {
			return nil, err
		}

		placesURL, err := resolveLocationsURL(availability.LocationsURL)
		if err != nil {
			return nil, err
		}
		// fetchUncached refuses any URL off the docs origin, so the reference
		// can't send the server anywhere else.
		body, err = d.fetchUncached(placesURL)
		if err != nil {
			return nil, err
		}
		var places AvailabilityPlaces
		if err := json.Unmarshal([]byte(body), &places); err != nil {
			return nil, fmt.Errorf("failed to parse %s: %w", placesURL, err)
		}
		if err := checkFactsSchema(placesURL, places.SchemaVersion); err != nil {
			return nil, err
		}
		if len(places.Datacenters) == 0 && len(places.Regions) == 0 && len(places.Paperspace) == 0 {
			return nil, fmt.Errorf("%s has no locations", placesURL)
		}
		availability.Locations = &places
		d.cache.set(availabilityCacheKey, &availability, pageCacheTTL)
		return &availability, nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*Availability), nil
}

// resolveLocationsURL resolves the availability file's locations reference
// against the file's own URL. A file without one uses the v1 locations file.
func resolveLocationsURL(ref string) (string, error) {
	if ref == "" {
		return docsBase + locationsPath, nil
	}
	base, err := neturl.Parse(docsBase + availabilityPath)
	if err != nil {
		return "", err
	}
	resolved, err := base.Parse(ref)
	if err != nil {
		return "", fmt.Errorf("%s has an unreadable locations reference %q: %w", availabilityPath, ref, err)
	}
	return resolved.String(), nil
}

// normalizeTerms lowercases text and splits it on anything that is not a
// letter, digit, or "+", so "GPU Droplets" and "gpu-droplets" compare equal
// and "GPU+" stays a word of its own.
func normalizeTerms(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '+')
	})
}

// productFillerWords are dropped from a Product query. Every row is a
// DigitalOcean product, and the rows name products without "managed", so
// "Managed Databases" and "DigitalOcean Spaces" would otherwise match nothing.
var productFillerWords = map[string]bool{"digitalocean": true, "managed": true}

func productTerms(product string) []string {
	var terms []string
	for _, term := range normalizeTerms(product) {
		if !productFillerWords[term] {
			terms = append(terms, term)
		}
	}
	return terms
}

func isLetters(word string) bool {
	for _, r := range word {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	return word != ""
}

// pluralStem drops one trailing "s" from a word of four or more letters.
func pluralStem(word string) string {
	if len(word) >= 4 && strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss") {
		return word[:len(word)-1]
	}
	return word
}

// termMatchesWord matches a whole word. A letter-only term also matches a
// letter-only word with or without a plural "s" ("gpu" and "gpus") and the
// start of a word when the term has at least four letters ("postgres" and
// "postgresql"), but "space" does not match "paperspace". A term with
// digits or "+" is a model or plan name and matches only exactly: "l40" does
// not match "l40s", and "gpu+" does not match "gpu".
func termMatchesWord(term, word string) bool {
	if word == term {
		return true
	}
	if !isLetters(term) {
		return false
	}
	if len(term) >= 4 && strings.HasPrefix(word, term) {
		return true
	}
	return isLetters(word) && pluralStem(word) == pluralStem(term)
}

// rowWords splits the row's group, plan, and id into words, and adds each
// pair of neighboring words within a field run together, so a query for
// "rtx4000" finds "RTX 4000". Group titles are left out: they are shared
// labels ("MySQL Machine Type", "Product", "Feature") whose words would
// match plans the query does not name.
func rowWords(row AvailabilityRow) []string {
	var words []string
	for _, field := range []string{row.Group, row.Plan, row.ID} {
		parts := normalizeTerms(field)
		for i, part := range parts {
			words = append(words, part)
			if i+1 < len(parts) {
				words = append(words, part+parts[i+1])
			}
		}
	}
	return words
}

// rowMatchesProduct reports whether every query term matches a word of the
// row, or the terms run together do, so "rtx 4000" finds "RTX4000".
func rowMatchesProduct(row AvailabilityRow, terms []string) bool {
	words := rowWords(row)
	if matchesAllTerms(words, terms) {
		return true
	}
	return len(terms) > 1 && matchesAllTerms(words, []string{strings.Join(terms, "")})
}

func matchesAllTerms(words, terms []string) bool {
	for _, term := range terms {
		found := false
		for _, word := range words {
			if termMatchesWord(term, word) {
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

// availabilityAliasOverrides replaces serviceAliases entries whose docs URL
// slug is not the availability group for that name. An empty value skips the
// alias: "gpu" names several groups (gpu-droplets, its spot and contract
// plans, and bare-metal-gpus), which the word match already finds.
//
// "serverless" is skipped too: it could mean Functions or Serverless
// Inference, and Inference has no availability rows.
var availabilityAliasOverrides = map[string]string{
	"gpu":          "",
	"gpu droplets": "gpu-droplets",
	"serverless":   "",
}

// aliasGroups returns the availability group a service alias names when the
// whole Product, less filler words, is that alias: "block storage" is
// volumes and "k8s" and "doks" are kubernetes. The whole group is included
// along with any row that matches every word, since a row whose plan carries
// the name ("DOKS Clusters") is only part of the service. A longer name that
// only contains an alias gets nothing, since "serverless inference" is not
// Functions and "database backups" is not the database engines.
func aliasGroups(product string, rows []AvailabilityRow) []string {
	name := strings.Join(productTerms(product), " ")
	for alias, slug := range serviceAliases {
		if strings.Join(productTerms(alias), " ") != name {
			continue
		}
		if override, ok := availabilityAliasOverrides[alias]; ok {
			slug = override
		}
		group := slug[strings.LastIndex(slug, "/")+1:]
		for _, row := range rows {
			if slug != "" && row.Group == group {
				return []string{group}
			}
		}
	}
	return nil
}

// The kinds of location a row can be listed by. Paperspace and DigitalOcean
// slugs never appear on the same row, so a row of one kind says nothing
// about a location of the other.
const (
	kindDigitalOcean = "digitalocean"
	kindPaperspace   = "paperspace"
)

// locationKind maps a row's location_type to its kind of location. It
// returns "" for a type added to the schema after this server was written,
// since the server can't tell what that type's absence means.
func locationKind(locationType string) string {
	switch locationType {
	case "datacenters", "regions":
		return kindDigitalOcean
	case "paperspace":
		return kindPaperspace
	}
	return ""
}

// kindLabel names a kind of location in response text.
func kindLabel(kind string) string {
	if kind == kindPaperspace {
		return "Paperspace"
	}
	return "DigitalOcean"
}

// kindLocations names the locations a kind of row is listed by.
func kindLocations(kind string) string {
	if kind == kindPaperspace {
		return "Paperspace datacenters"
	}
	return "DigitalOcean datacenters and regions"
}

// resolveLocation expands a location query to the slugs it covers: a region
// slug covers the region and its datacenters, and a datacenter slug covers
// itself and its region. It returns nil when the slug is not a published
// location, and reports whether the slug is a Paperspace datacenter.
func resolveLocation(places *AvailabilityPlaces, query string) (map[string]bool, bool) {
	slug := strings.ToLower(strings.TrimSpace(query))
	for _, region := range places.Regions {
		if region.Slug == slug {
			covered := map[string]bool{slug: true}
			for _, dc := range region.Datacenters {
				covered[dc] = true
			}
			return covered, false
		}
	}
	for _, dc := range places.Datacenters {
		if dc.Slug == slug {
			// Rows listed by region also come back for a datacenter in it. The
			// text shows the region slug, so the agent sees which matched.
			return map[string]bool{slug: true, dc.Region: true}, false
		}
	}
	for _, ps := range places.Paperspace {
		if ps.Slug == slug {
			return map[string]bool{slug: true}, true
		}
	}
	return nil, false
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

	if len(row.Locations) == 0 {
		sb.WriteString("- The published file lists no locations for this row.\n\n")
		return
	}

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
	if row.Group == spotGroup {
		fmt.Fprintf(sb, "- Note: Spot GPU rows show where plans are offered, not live Spot capacity; check %s or the live API for current capacity.\n", spotCapacityPageURL)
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
	if a.Description != "" {
		sb.WriteString(cleanInline(a.Description) + "\n\n")
	}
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
	var paperspace bool
	if location != "" {
		covered, paperspace = resolveLocation(a.Locations, location)
		if covered == nil {
			return mcp.NewToolResultError(fmt.Sprintf("Location %q is not in the published locations file, which lists only locations open to new resources and leaves out legacy datacenters. Known %s.", location, knownLocations(a.Locations))), nil
		}
	}

	// An exact published row ID matches only that row, so IDs returned by an
	// earlier call round-trip cleanly instead of also matching rows whose IDs
	// extend the same words (such as v100 and v100-32g).
	var matched []AvailabilityRow
	var viaAlias []string
	var aliasText string
	exactID := false
	if product != "" {
		for _, row := range a.Rows {
			if strings.EqualFold(row.ID, product) {
				matched = []AvailabilityRow{row}
				exactID = true
				break
			}
		}
	}
	if !exactID {
		terms := productTerms(product)
		// A Product that is a service's common name also gets the rest of that
		// service's group. matched_groups is reported only when that added rows.
		if product != "" {
			viaAlias = aliasGroups(product, a.Rows)
		}
		directCount := 0
		for _, row := range a.Rows {
			// A Product with no terms left ("+", "DigitalOcean") must match
			// nothing rather than every row.
			direct := product == "" || (len(terms) > 0 && rowMatchesProduct(row, terms))
			if direct {
				directCount++
			}
			if direct || slices.Contains(viaAlias, row.Group) {
				matched = append(matched, row)
			}
		}
		if len(matched) == directCount {
			viaAlias = nil
		}
		aliasText = aliasNote(product, viaAlias, directCount > 0)
	}

	// Rows listed by the other kind of location can't list this one, so they
	// are neither listed nor unlisted here. With a Product they are named, so
	// the answer can't read as a no-match. Rows of a location type this server
	// doesn't read are named with or without a Product.
	loc := strings.ToLower(location)
	queryKind, otherKindOf := kindDigitalOcean, kindPaperspace
	if paperspace {
		queryKind, otherKindOf = kindPaperspace, kindDigitalOcean
	}
	var otherKind []string
	var unknownRows []AvailabilityRow
	if covered != nil && len(matched) > 0 {
		var inScope []AvailabilityRow
		for _, row := range matched {
			switch locationKind(row.LocationType) {
			case queryKind:
				inScope = append(inScope, row)
			case "":
				unknownRows = append(unknownRows, row)
			default:
				if product != "" {
					// A Location-only query covers one kind by definition, so
					// naming every row of the other kind would be noise.
					otherKind = append(otherKind, row.ID)
				}
			}
		}
		if len(inScope) == 0 {
			var text string
			switch {
			case product == "":
				text = fmt.Sprintf("No row in the published file is listed by %s, so none list %s.", kindLocations(queryKind), loc)
			case len(otherKind) > 0 && len(unknownRows) == 0:
				text = fmt.Sprintf("Every row matching %q is listed by %s, so %s does not apply to them: %s.", product, kindLocations(otherKindOf), loc, strings.Join(otherKind, ", "))
			default:
				text = fmt.Sprintf("No row matching %q is listed by %s, so none list %s.", product, kindLocations(queryKind), loc)
				if len(otherKind) > 0 {
					text += fmt.Sprintf(" Listed by %s: %s.", kindLocations(otherKindOf), strings.Join(otherKind, ", "))
				}
			}
			if len(unknownRows) > 0 {
				text += " " + unknownKindNote(unknownRows, loc)
			}
			if product != "" {
				text += " Call again without Location to see where they are offered."
			}
			if aliasText != "" {
				text = aliasText + " " + text
			}
			result := newRegionAvailabilityResult(a, product, location, covered)
			result.OtherKind = otherKind
			result.UnknownKind = rowIDs(unknownRows)
			result.MatchedGroups = viaAlias
			return regionAvailabilityOut.ResultWithText(text, result)
		}
		matched = inScope
	}
	if len(matched) == 0 {
		text := fmt.Sprintf("No products or plans match %q. The name matched no row, which does not mean the product is unavailable. Call docs-region-availability with no arguments to list every product and plan id.", product)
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
	result.MatchedGroups = viaAlias
	result.OtherKind = otherKind
	result.UnknownKind = rowIDs(unknownRows)
	var sb strings.Builder
	used := make(map[string]bool)
	switch {
	case covered == nil:
		fmt.Fprintf(&sb, "Regional availability for %q (%d rows):\n\n", product, len(listed))
	case product == "":
		fmt.Fprintf(&sb, "%s rows listed in %s (%d of %d %s rows):\n\n", kindLabel(queryKind), loc, len(listed), len(matched), kindLabel(queryKind))
	default:
		fmt.Fprintf(&sb, "Regional availability for %q in %s (%d of %d matching rows list %s):\n\n", product, loc, len(listed), len(matched), joinOr(result.Covers))
	}
	if len(otherKind) > 0 {
		fmt.Fprintf(&sb, "Left out because they are listed by %s: %s.\n\n", kindLocations(otherKindOf), strings.Join(otherKind, ", "))
	}
	if len(unknownRows) > 0 {
		sb.WriteString(unknownKindNote(unknownRows, loc) + "\n\n")
	}
	if aliasText != "" {
		sb.WriteString(aliasText + "\n\n")
	}
	for _, row := range listed {
		writeAvailabilityRow(&sb, a, row, covered)
		used[row.Provenance] = true
		result.Rows = append(result.Rows, narrowRow(row, covered))
	}

	if len(unlisted) > 0 {
		byProvenance := make(map[string][]string)
		var empty []string
		for _, row := range unlisted {
			used[row.Provenance] = true
			result.Unlisted = append(result.Unlisted, UnlistedRow{ID: row.ID, Provenance: row.Provenance, NoLocations: len(row.Locations) == 0})
			if len(row.Locations) == 0 {
				empty = append(empty, row.ID)
				continue
			}
			byProvenance[row.Provenance] = append(byProvenance[row.Provenance], row.ID)
		}
		keys := make([]string, 0, len(byProvenance))
		for key := range byProvenance {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		fmt.Fprintf(&sb, "## Not listed in %s\n\n", strings.ToLower(location))
		sb.WriteString("What an unlisted location means depends on the row's provenance. The file's description under Provenance below says what it means for each.\n\n")
		for _, key := range keys {
			fmt.Fprintf(&sb, "- %s: %s\n", key, strings.Join(byProvenance[key], ", "))
		}
		if len(empty) > 0 {
			fmt.Fprintf(&sb, "- Lists no locations anywhere: %s\n", strings.Join(empty, ", "))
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
		Description:   a.Description,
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

// joinOr lists slugs as "a", "a or b", or "a, b, or c".
func joinOr(slugs []string) string {
	switch len(slugs) {
	case 0:
		return ""
	case 1:
		return slugs[0]
	case 2:
		return slugs[0] + " or " + slugs[1]
	}
	return strings.Join(slugs[:len(slugs)-1], ", ") + ", or " + slugs[len(slugs)-1]
}

// aliasNote says how a service alias shaped the match, or returns "" when
// it didn't.
func aliasNote(product string, groups []string, direct bool) string {
	if len(groups) == 0 {
		return ""
	}
	noun := "group"
	if len(groups) > 1 {
		noun = "groups"
	}
	names := strings.Join(groups, ", ")
	if !direct {
		return fmt.Sprintf("No row matches every word of %q, so it was read as the %s %s.", product, names, noun)
	}
	return fmt.Sprintf("%q is a common name for the %s %s, so every row in it is included, not only rows that match the name.", product, names, noun)
}

// unknownKindNote names rows whose location type this server doesn't read.
func unknownKindNote(rows []AvailabilityRow, location string) string {
	names := make([]string, len(rows))
	for i, row := range rows {
		names[i] = fmt.Sprintf("%s (%s)", row.ID, row.LocationType)
	}
	return fmt.Sprintf("Left out because this server does not read their location type, so it can't tell whether they list %s: %s.", location, strings.Join(names, ", "))
}

func rowIDs(rows []AvailabilityRow) []string {
	var ids []string
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	return ids
}
