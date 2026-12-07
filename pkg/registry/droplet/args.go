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
