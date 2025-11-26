package droplet

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/digitalocean/godo"
)

const (
	defaultListPage    = 1
	defaultListPerPage = 50
	maxListPerPage     = 200
)

func positiveInt(v any) (int, bool) {
	f, ok := v.(float64)
	if !ok || math.IsInf(f, 0) || f < 1 || f != math.Trunc(f) {
		return 0, false
	}
	return int(f), true
}

func requiredPositiveInt(args map[string]any, key string) (int, error) {
	raw, ok := args[key]
	if !ok || raw == nil {
		return 0, fmt.Errorf("%s is required", key)
	}
	v, ok := positiveInt(raw)
	if !ok {
		return 0, fmt.Errorf("%s must be a positive integer", key)
	}
	return v, nil
}

func optionalPositiveInt(args map[string]any, key string) (int, bool, error) {
	if raw, ok := args[key]; !ok || raw == nil {
		return 0, false, nil
	}
	v, err := requiredPositiveInt(args, key)
	return v, err == nil, err
}

func requiredString(args map[string]any, key string) (string, error) {
	raw, ok := args[key]
	if !ok || raw == nil {
		return "", fmt.Errorf("%s is required", key)
	}
	s, ok := raw.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return "", fmt.Errorf("%s must be a non-empty string", key)
	}
	return s, nil
}

func stringArg(args map[string]any, key string) string {
	s, _ := args[key].(string)
	return s
}

func boolArg(args map[string]any, key string) bool {
	b, _ := args[key].(bool)
	return b
}

func optionalBool(args map[string]any, key string) (*bool, error) {
	raw, ok := args[key]
	if !ok || raw == nil {
		return nil, nil
	}
	b, ok := raw.(bool)
	if !ok {
		return nil, fmt.Errorf("%s must be a boolean", key)
	}
	return &b, nil
}

func paginationOpts(args map[string]any, defaultPage, defaultPerPage int) *godo.ListOptions {
	page, ok := positiveInt(args["Page"])
	if !ok {
		page = defaultPage
	}
	perPage, ok := positiveInt(args["PerPage"])
	if !ok {
		perPage = defaultPerPage
	}
	return &godo.ListOptions{Page: page, PerPage: min(perPage, maxListPerPage)}
}

// parseSSHKeys parses SSHKeys entries as numeric IDs (JSON numbers or decimal
// strings) or fingerprint strings, matching the string-item input schema while
// preserving raw numeric ID compatibility.
func parseSSHKeys(raw any) ([]godo.DropletCreateSSHKey, error) {
	if raw == nil {
		return nil, nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("SSHKeys must be an array of SSH key IDs or fingerprints")
	}
	keys := make([]godo.DropletCreateSSHKey, 0, len(list))
	for _, item := range list {
		switch v := item.(type) {
		case float64:
			id, ok := positiveInt(v)
			if !ok {
				return nil, fmt.Errorf("SSHKeys numeric IDs must be positive integers")
			}
			keys = append(keys, godo.DropletCreateSSHKey{ID: id})
		case string:
			trimmed := strings.TrimSpace(v)
			if trimmed == "" {
				return nil, fmt.Errorf("SSHKeys items must be non-empty")
			}
			if id, err := strconv.Atoi(trimmed); err == nil {
				if id < 1 {
					return nil, fmt.Errorf("SSHKeys numeric IDs must be positive integers")
				}
				keys = append(keys, godo.DropletCreateSSHKey{ID: id})
				continue
			}
			keys = append(keys, godo.DropletCreateSSHKey{Fingerprint: trimmed})
		default:
			return nil, fmt.Errorf("SSHKeys items must be SSH key IDs or fingerprints")
		}
	}
	return keys, nil
}

func parseTags(raw any) ([]string, error) {
	if raw == nil {
		return nil, nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("invalid Tags: must be an array of strings")
	}
	tags := make([]string, 0, len(list))
	for _, item := range list {
		s, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("invalid Tags: items must be strings")
		}
		tags = append(tags, s)
	}
	return tags, nil
}

// parseStringArray parses a required, non-empty array-of-strings argument
// (e.g. the Names argument of droplet-create-multiple).
func parseStringArray(raw any, key string) ([]string, error) {
	if raw == nil {
		return nil, fmt.Errorf("%s is required", key)
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("invalid %s: must be an array of strings", key)
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("%s must be a non-empty array", key)
	}
	items := make([]string, 0, len(list))
	for _, item := range list {
		s, ok := item.(string)
		if !ok || strings.TrimSpace(s) == "" {
			return nil, fmt.Errorf("invalid %s: items must be non-empty strings", key)
		}
		items = append(items, s)
	}
	return items, nil
}

// parseDropletCreateImage parses the mutually exclusive ImageID/ImageSlug
// pair shared by droplet-create and droplet-create-multiple into a
// godo.DropletCreateImage.
func parseDropletCreateImage(args map[string]any) (godo.DropletCreateImage, error) {
	imageID, hasID, err := optionalPositiveInt(args, "ImageID")
	if err != nil {
		return godo.DropletCreateImage{}, err
	}
	imageSlug := stringArg(args, "ImageSlug")
	hasSlug := imageSlug != ""

	if !hasID && !hasSlug {
		return godo.DropletCreateImage{}, fmt.Errorf("exactly one of ImageID or ImageSlug must be provided")
	}
	if hasID && hasSlug {
		return godo.DropletCreateImage{}, fmt.Errorf("exactly one of ImageID or ImageSlug must be provided, not both")
	}

	if hasSlug {
		return godo.DropletCreateImage{Slug: imageSlug}, nil
	}
	return godo.DropletCreateImage{ID: imageID}, nil
}

func parseVolumes(raw any) ([]godo.DropletCreateVolume, error) {
	if raw == nil {
		return nil, nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("invalid Volumes: must be an array of volume IDs")
	}
	volumes := make([]godo.DropletCreateVolume, 0, len(list))
	for _, item := range list {
		s, ok := item.(string)
		if !ok || strings.TrimSpace(s) == "" {
			return nil, fmt.Errorf("invalid Volumes: items must be non-empty volume ID strings")
		}
		volumes = append(volumes, godo.DropletCreateVolume{ID: strings.TrimSpace(s)})
	}
	return volumes, nil
}

func parseBackupPolicy(raw any) (*godo.DropletBackupPolicyRequest, error) {
	if raw == nil {
		return nil, nil
	}
	obj, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("invalid BackupPolicy: must be an object")
	}

	var policy godo.DropletBackupPolicyRequest
	if v, ok := obj["plan"]; ok && v != nil {
		s, ok := v.(string)
		if !ok || strings.TrimSpace(s) == "" {
			return nil, fmt.Errorf("invalid BackupPolicy.plan: must be a non-empty string")
		}
		policy.Plan = strings.TrimSpace(s)
	}
	if v, ok := obj["weekday"]; ok && v != nil {
		s, ok := v.(string)
		if !ok || strings.TrimSpace(s) == "" {
			return nil, fmt.Errorf("invalid BackupPolicy.weekday: must be a non-empty string")
		}
		policy.Weekday = strings.TrimSpace(s)
	}
	if v, ok := obj["hour"]; ok && v != nil {
		f, ok := v.(float64)
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) || f < 0 || f > 23 {
			return nil, fmt.Errorf("invalid BackupPolicy.hour: must be an integer between 0 and 23")
		}
		h := int(f)
		policy.Hour = &h
	}
	if policy.Plan == "" && policy.Weekday == "" && policy.Hour == nil {
		return nil, fmt.Errorf("invalid BackupPolicy: must specify at least one of plan, weekday, or hour")
	}
	return &policy, nil
}
