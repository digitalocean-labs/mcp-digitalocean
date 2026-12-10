package droplet

import (
	"math"
	"testing"

	"github.com/digitalocean/godo"
	"github.com/stretchr/testify/require"
)

func TestRequiredAndOptionalPositiveInt(t *testing.T) {
	for _, tc := range []struct {
		name    string
		args    map[string]any
		want    int
		wantOK  bool
		wantErr bool
	}{
		{name: "valid", args: map[string]any{"ID": float64(42)}, want: 42, wantOK: true},
		{name: "missing", args: map[string]any{}, wantErr: true},
		{name: "zero", args: map[string]any{"ID": float64(0)}, wantErr: true},
		{name: "negative", args: map[string]any{"ID": float64(-3)}, wantErr: true},
		{name: "fractional", args: map[string]any{"ID": 1.5}, wantErr: true},
		{name: "NaN", args: map[string]any{"ID": math.NaN()}, wantErr: true},
		{name: "Inf", args: map[string]any{"ID": math.Inf(1)}, wantErr: true},
		{name: "wrong type", args: map[string]any{"ID": "42"}, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := requiredPositiveInt(tc.args, "ID")
			require.Equal(t, tc.wantErr, err != nil)
			require.Equal(t, tc.want, got)

			optGot, ok, optErr := optionalPositiveInt(tc.args, "ID")
			if tc.name == "missing" {
				require.NoError(t, optErr)
				require.False(t, ok)
				return
			}
			require.Equal(t, tc.wantErr, optErr != nil)
			require.Equal(t, tc.wantOK, ok)
			require.Equal(t, tc.want, optGot)
		})
	}
}

func TestRequiredString(t *testing.T) {
	for _, tc := range []struct {
		name    string
		args    map[string]any
		want    string
		wantErr bool
	}{
		{name: "valid", args: map[string]any{"Name": "web-1"}, want: "web-1"},
		{name: "missing", args: map[string]any{}, wantErr: true},
		{name: "whitespace", args: map[string]any{"Name": "   "}, wantErr: true},
		{name: "wrong type", args: map[string]any{"Name": float64(1)}, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := requiredString(tc.args, "Name")
			require.Equal(t, tc.wantErr, err != nil)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestPaginationOpts(t *testing.T) {
	for _, tc := range []struct {
		name string
		args map[string]any
		want *godo.ListOptions
	}{
		{name: "defaults", args: map[string]any{}, want: &godo.ListOptions{Page: 1, PerPage: 50}},
		{name: "explicit", args: map[string]any{"Page": float64(3), "PerPage": float64(25)}, want: &godo.ListOptions{Page: 3, PerPage: 25}},
		{name: "clamped", args: map[string]any{"Page": float64(0), "PerPage": float64(500)}, want: &godo.ListOptions{Page: 1, PerPage: 200}},
		{name: "negative and invalid", args: map[string]any{"Page": float64(-2), "PerPage": "bad"}, want: &godo.ListOptions{Page: 1, PerPage: 50}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, paginationOpts(tc.args, 1, 50))
		})
	}
}

func TestParseSSHKeys(t *testing.T) {
	for _, tc := range []struct {
		name    string
		raw     any
		want    []godo.DropletCreateSSHKey
		wantErr bool
	}{
		{name: "nil", raw: nil},
		{
			name: "numeric string, number, and fingerprint",
			raw:  []any{"12345", float64(67890), "aa:bb:cc"},
			want: []godo.DropletCreateSSHKey{{ID: 12345}, {ID: 67890}, {Fingerprint: "aa:bb:cc"}},
		},
		{name: "not an array", raw: "12345", wantErr: true},
		{name: "non-positive string ID", raw: []any{"0"}, wantErr: true},
		{name: "non-positive numeric ID", raw: []any{float64(-1)}, wantErr: true},
		{name: "empty string", raw: []any{"  "}, wantErr: true},
		{name: "wrong element type", raw: []any{true}, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseSSHKeys(tc.raw)
			require.Equal(t, tc.wantErr, err != nil)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestParseTags(t *testing.T) {
	for _, tc := range []struct {
		name    string
		raw     any
		want    []string
		wantErr bool
	}{
		{name: "nil", raw: nil},
		{name: "valid", raw: []any{"web", "prod"}, want: []string{"web", "prod"}},
		{name: "not an array", raw: "web", wantErr: true},
		{name: "non-string item", raw: []any{float64(1)}, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseTags(tc.raw)
			require.Equal(t, tc.wantErr, err != nil)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestOptionalBool(t *testing.T) {
	trueVal := true
	falseVal := false
	for _, tc := range []struct {
		name    string
		args    map[string]any
		want    *bool
		wantErr bool
	}{
		{name: "missing", args: map[string]any{}, want: nil},
		{name: "nil", args: map[string]any{"Flag": nil}, want: nil},
		{name: "true", args: map[string]any{"Flag": true}, want: &trueVal},
		{name: "false", args: map[string]any{"Flag": false}, want: &falseVal},
		{name: "wrong type", args: map[string]any{"Flag": "true"}, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := optionalBool(tc.args, "Flag")
			require.Equal(t, tc.wantErr, err != nil)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestParseVolumes(t *testing.T) {
	for _, tc := range []struct {
		name    string
		raw     any
		want    []godo.DropletCreateVolume
		wantErr bool
	}{
		{name: "nil", raw: nil},
		{
			name: "valid",
			raw:  []any{"vol-1", " vol-2 "},
			want: []godo.DropletCreateVolume{{ID: "vol-1"}, {ID: "vol-2"}},
		},
		{name: "not an array", raw: "vol-1", wantErr: true},
		{name: "empty item", raw: []any{"  "}, wantErr: true},
		{name: "wrong element type", raw: []any{float64(1)}, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseVolumes(tc.raw)
			require.Equal(t, tc.wantErr, err != nil)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestParseBackupPolicy(t *testing.T) {
	hour := 4
	for _, tc := range []struct {
		name    string
		raw     any
		want    *godo.DropletBackupPolicyRequest
		wantErr bool
	}{
		{name: "nil", raw: nil},
		{
			name: "valid full",
			raw:  map[string]any{"plan": "weekly", "weekday": "SUN", "hour": float64(4)},
			want: &godo.DropletBackupPolicyRequest{Plan: "weekly", Weekday: "SUN", Hour: &hour},
		},
		{name: "not an object", raw: "weekly", wantErr: true},
		{name: "empty object", raw: map[string]any{}, wantErr: true},
		{name: "empty plan", raw: map[string]any{"plan": "  "}, wantErr: true},
		{name: "invalid hour negative", raw: map[string]any{"hour": float64(-1)}, wantErr: true},
		{name: "invalid hour over 23", raw: map[string]any{"hour": float64(24)}, wantErr: true},
		{name: "invalid hour fractional", raw: map[string]any{"hour": 4.5}, wantErr: true},
		{name: "invalid hour type", raw: map[string]any{"hour": "4"}, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseBackupPolicy(tc.raw)
			require.Equal(t, tc.wantErr, err != nil)
			require.Equal(t, tc.want, got)
		})
	}
}
