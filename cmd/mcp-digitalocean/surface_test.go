package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"mcp-digitalocean/internal/surfaceguard"

	"github.com/digitalocean/godo"
)

func TestClientRejectsCrossProductPath(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	client := newSurfaceTestClient(t, srv.URL, surfaceguard.ModeEnforce, []surfaceguard.Rule{{Prefix: "/v2/databases"}})
	req, err := client.NewRequest(context.Background(), http.MethodGet, "/v2/account", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if _, err := client.Do(context.Background(), req, nil); err == nil {
		t.Fatal("client reached /v2/account from a databases-only surface")
	} else if !strings.Contains(err.Error(), "product surface") {
		t.Fatalf("error = %v, want product surface rejection", err)
	}
	if got := atomic.LoadInt32(&hits); got != 0 {
		t.Fatalf("upstream received %d requests, want 0", got)
	}
}

func TestClientAllowsOwnProductPath(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	client := newSurfaceTestClient(t, srv.URL, surfaceguard.ModeEnforce, []surfaceguard.Rule{{Prefix: "/v2/databases"}})
	req, err := client.NewRequest(context.Background(), http.MethodGet, "/v2/databases/abc", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if _, err := client.Do(context.Background(), req, nil); err != nil {
		t.Fatalf("client.Do: %v", err)
	}
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Fatalf("upstream received %d requests, want 1", got)
	}
}

func TestClientShadowModeLogsAndAllows(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	client := newSurfaceTestClient(t, srv.URL, surfaceguard.ModeShadow, []surfaceguard.Rule{{Prefix: "/v2/databases"}})
	req, err := client.NewRequest(context.Background(), http.MethodGet, "/v2/account", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if _, err := client.Do(context.Background(), req, nil); err != nil {
		t.Fatalf("client.Do: %v", err)
	}
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Fatalf("upstream received %d requests, want 1", got)
	}
}

func TestClientRejectsUnlistedHost(t *testing.T) {
	var unlistedHits int32
	unlisted := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&unlistedHits, 1)
	}))
	defer unlisted.Close()

	allowed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer allowed.Close()

	client := newSurfaceTestClient(t, allowed.URL, surfaceguard.ModeEnforce, []surfaceguard.Rule{{Prefix: "/v2/databases"}})
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, unlisted.URL+"/v2/databases", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if _, err := client.HTTPClient.Do(req); err == nil {
		t.Fatal("client reached an unlisted host")
	} else if !strings.Contains(err.Error(), "product surface") {
		t.Fatalf("error = %v, want product surface rejection", err)
	}
	if got := atomic.LoadInt32(&unlistedHits); got != 0 {
		t.Fatalf("unlisted host received %d requests, want 0", got)
	}
}

func TestClientOffModeDisablesSurface(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	client := newSurfaceTestClient(t, srv.URL, surfaceguard.ModeOff, []surfaceguard.Rule{{Prefix: "/v2/databases"}})
	req, err := client.NewRequest(context.Background(), http.MethodGet, "/v2/account", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if _, err := client.Do(context.Background(), req, nil); err != nil {
		t.Fatalf("off mode blocked the request: %v", err)
	}
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Fatalf("upstream received %d requests, want 1", got)
	}
}

func TestClientDoesNotFollowRedirect(t *testing.T) {
	var targetHits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/account":
			atomic.AddInt32(&targetHits, 1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		default:
			http.Redirect(w, r, "/v2/account", http.StatusMovedPermanently)
		}
	}))
	defer srv.Close()

	client := newSurfaceTestClient(t, srv.URL, surfaceguard.ModeEnforce, []surfaceguard.Rule{{Prefix: "/v2/databases"}})
	req, err := client.NewRequest(context.Background(), http.MethodGet, "/v2/databases/abc", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if _, err := client.Do(context.Background(), req, nil); err == nil {
		t.Fatal("client.Do followed a redirect, want an error")
	}
	if got := atomic.LoadInt32(&targetHits); got != 0 {
		t.Fatalf("redirect target received %d requests, want 0", got)
	}
}

func newSurfaceTestClient(t *testing.T, endpoint string, mode surfaceguard.Mode, rules []surfaceguard.Rule) *godo.Client {
	t.Helper()
	surface := surfaceguard.New(endpoint, rules, mode, slog.New(slog.NewTextHandler(io.Discard, nil)))
	client, err := newGodoClientWithTokenAndEndpoint(context.Background(), "dop_v1_test", endpoint, "test", "", "", surface)
	if err != nil {
		t.Fatalf("newGodoClientWithTokenAndEndpoint: %v", err)
	}
	return client
}
