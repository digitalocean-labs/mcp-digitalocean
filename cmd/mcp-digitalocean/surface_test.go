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

func TestClientModes(t *testing.T) {
	tests := []struct {
		name     string
		mode     surfaceguard.Mode
		path     string
		wantErr  string
		wantHits int32
	}{
		{"enforce blocks cross-product", surfaceguard.ModeEnforce, "/v2/account", "product surface", 0},
		{"enforce allows own path", surfaceguard.ModeEnforce, "/v2/databases/abc", "", 1},
		{"shadow allows", surfaceguard.ModeShadow, "/v2/account", "", 1},
		{"off disables", surfaceguard.ModeOff, "/v2/account", "", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, hits := newCountingServer(t)
			client := newSurfaceTestClient(t, srv.URL, tt.mode, []surfaceguard.Rule{{Prefix: "/v2/databases"}})
			err := doClientRequest(t, client, tt.path)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("client.Do = %v, want %q", err, tt.wantErr)
				}
			} else if err != nil {
				t.Fatalf("client.Do: %v", err)
			}
			if got := atomic.LoadInt32(hits); got != tt.wantHits {
				t.Fatalf("upstream received %d requests, want %d", got, tt.wantHits)
			}
		})
	}
}

func TestClientRejectsUnlistedHost(t *testing.T) {
	unlisted, unlistedHits := newCountingServer(t)
	allowed, _ := newCountingServer(t)
	client := newSurfaceTestClient(t, allowed.URL, surfaceguard.ModeEnforce, []surfaceguard.Rule{{Prefix: "/v2/databases"}})

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, unlisted.URL+"/v2/databases", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if _, err := client.HTTPClient.Do(req); err == nil || !strings.Contains(err.Error(), "product surface") {
		t.Fatalf("error = %v, want product surface rejection", err)
	}
	if got := atomic.LoadInt32(unlistedHits); got != 0 {
		t.Fatalf("unlisted host received %d requests, want 0", got)
	}
}

func TestClientDoesNotFollowRedirect(t *testing.T) {
	var targetHits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/account" {
			atomic.AddInt32(&targetHits, 1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
			return
		}
		http.Redirect(w, r, "/v2/account", http.StatusMovedPermanently)
	}))
	t.Cleanup(srv.Close)

	client := newSurfaceTestClient(t, srv.URL, surfaceguard.ModeEnforce, []surfaceguard.Rule{{Prefix: "/v2/databases"}})
	if _, err := client.Do(context.Background(), mustRequest(t, client, "/v2/databases/abc"), nil); err == nil {
		t.Fatal("client.Do followed a redirect, want an error")
	}
	if got := atomic.LoadInt32(&targetHits); got != 0 {
		t.Fatalf("redirect target received %d requests, want 0", got)
	}
}

func newCountingServer(t *testing.T) (*httptest.Server, *int32) {
	t.Helper()
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func doClientRequest(t *testing.T, client *godo.Client, path string) error {
	t.Helper()
	_, err := client.Do(context.Background(), mustRequest(t, client, path), nil)
	return err
}

func mustRequest(t *testing.T, client *godo.Client, path string) *http.Request {
	t.Helper()
	req, err := client.NewRequest(context.Background(), http.MethodGet, path, nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	return req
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
