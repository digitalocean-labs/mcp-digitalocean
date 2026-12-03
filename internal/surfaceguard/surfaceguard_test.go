package surfaceguard

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestParseMode(t *testing.T) {
	for raw, want := range map[string]Mode{
		"":         ModeEnforce,
		"enforce":  ModeEnforce,
		"ENFORCE":  ModeEnforce,
		"true":     ModeEnforce,
		"shadow":   ModeShadow,
		" shadow ": ModeShadow,
		"off":      ModeOff,
		"false":    ModeOff,
	} {
		got, err := ParseMode(raw)
		if err != nil {
			t.Fatalf("ParseMode(%q): %v", raw, err)
		}
		if got != want {
			t.Fatalf("ParseMode(%q) = %v, want %v", raw, got, want)
		}
	}
	if _, err := ParseMode("nonsense"); err == nil {
		t.Fatal("ParseMode(nonsense) succeeded, want error")
	}
}

func TestCheck(t *testing.T) {
	s := New("https://api.digitalocean.com", []Rule{
		{Prefix: "/v2/databases"},
		{Host: "inference.do-ai.run", Prefix: "/v1/batches"},
	}, ModeEnforce, slog.New(slog.NewTextHandler(io.Discard, nil)))

	tests := []struct {
		raw     string
		allowed bool
	}{
		{"https://api.digitalocean.com/v2/databases", true},
		{"https://api.digitalocean.com/v2/databases/abc", true},
		{"https://api.digitalocean.com/v2/databases/abc?per_page=1", true},
		{"https://api.digitalocean.com/v2/databasesX", false},
		{"https://api.digitalocean.com/v2/account", false},
		{"https://api.digitalocean.com/v2/databases/../account", false},
		{"https://api.digitalocean.com/v2/databases/%2e%2e/%2e%2e/account", false},
		{"https://api.digitalocean.com/v2/databases%2f..%2f..%2faccount", false},
		{"https://api.digitalocean.com:443/v2/databases", true},
		{"https://API.DIGITALOCEAN.COM/v2/databases", true},
		{"http://api.digitalocean.com/v2/databases", false},
		{"https://inference.do-ai.run/v1/batches", true},
		{"https://inference.do-ai.run/v1/batches/abc", true},
		{"http://inference.do-ai.run/v1/batches", false},
		{"https://inference.do-ai.run/v1/other", false},
		{"https://example.com/v2/databases", false}, // host outside the surface
	}
	for _, tt := range tests {
		u, err := url.Parse(tt.raw)
		if err != nil {
			t.Fatalf("parse %q: %v", tt.raw, err)
		}
		err = s.check(u)
		if tt.allowed && err != nil {
			t.Errorf("check(%q) = %v, want allowed", tt.raw, err)
		}
		if !tt.allowed && err == nil {
			t.Errorf("check(%q) allowed, want rejected", tt.raw)
		}
	}
}

func TestSameHostComparesPorts(t *testing.T) {
	u, err := url.Parse("https://example.com:8443/v2/databases")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !sameHost("example.com:8443", u) {
		t.Fatal("sameHost rejected the matching host and port")
	}
	if sameHost("example.com:9443", u) {
		t.Fatal("sameHost accepted a different port")
	}
	if sameHost("example.com", u) {
		t.Fatal("sameHost accepted a non-default port for a portless rule")
	}

	defaultPortURL, err := url.Parse("https://example.com:443/v2/databases")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !sameHost("example.com", defaultPortURL) {
		t.Fatal("sameHost rejected the default HTTPS port")
	}
	if sameHost("example.com", &url.URL{Scheme: "https", Host: "example.com:8443"}) {
		t.Fatal("sameHost accepted an explicit non-default port")
	}
}

func TestTransportEnforceBlocksBeforeBase(t *testing.T) {
	var hits int32
	base := roundTripperFunc(func(*http.Request) (*http.Response, error) {
		atomic.AddInt32(&hits, 1)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	})
	s := New("https://api.digitalocean.com", []Rule{{Prefix: "/v2/databases"}}, ModeEnforce, testLogger())
	req := httptest.NewRequest(http.MethodGet, "https://api.digitalocean.com/v2/account", nil)

	_, err := s.Transport(base).RoundTrip(req)
	if err == nil {
		t.Fatal("RoundTrip allowed a cross-product path")
	}
	if !strings.Contains(err.Error(), "product surface") {
		t.Fatalf("error = %v, want product surface error", err)
	}
	if got := atomic.LoadInt32(&hits); got != 0 {
		t.Fatalf("base transport called %d times, want 0", got)
	}
}

func TestTransportShadowAllowsAndLogs(t *testing.T) {
	var hits int32
	base := roundTripperFunc(func(*http.Request) (*http.Response, error) {
		atomic.AddInt32(&hits, 1)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	})
	s := New("https://api.digitalocean.com", []Rule{{Prefix: "/v2/databases"}}, ModeShadow, testLogger())
	req := httptest.NewRequest(http.MethodGet, "https://api.digitalocean.com/v2/account", nil)

	if _, err := s.Transport(base).RoundTrip(req); err != nil {
		t.Fatalf("shadow RoundTrip: %v", err)
	}
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Fatalf("base transport called %d times, want 1", got)
	}
}

func TestTransportEmptyRulesBlocks(t *testing.T) {
	var hits int32
	base := roundTripperFunc(func(*http.Request) (*http.Response, error) {
		atomic.AddInt32(&hits, 1)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	})
	s := New("https://api.digitalocean.com", nil, ModeEnforce, testLogger())
	req := httptest.NewRequest(http.MethodGet, "https://api.digitalocean.com/v2/regions", nil)

	if _, err := s.Transport(base).RoundTrip(req); err == nil {
		t.Fatal("empty rule set allowed a request")
	}
	if got := atomic.LoadInt32(&hits); got != 0 {
		t.Fatalf("base transport called %d times, want 0", got)
	}
}

func TestNoRedirect(t *testing.T) {
	if err := NoRedirect(nil, nil); err != http.ErrUseLastResponse {
		t.Fatalf("NoRedirect() = %v, want http.ErrUseLastResponse", err)
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
