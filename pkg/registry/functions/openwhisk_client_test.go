package functions

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestOWClientDoesNotFollowRedirect(t *testing.T) {
	var targetHits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/evil" {
			atomic.AddInt32(&targetHits, 1)
			_, _ = w.Write([]byte(`{}`))
			return
		}
		http.Redirect(w, r, "/api/v1/evil", http.StatusMovedPermanently)
	}))
	defer srv.Close()

	client := newOWClient(srv.URL, "key:secret")
	if _, err := client.do(context.Background(), http.MethodGet, "/namespaces/ns/actions/foo", nil, nil); err == nil {
		t.Fatal("do followed a redirect, want an error")
	}
	if got := atomic.LoadInt32(&targetHits); got != 0 {
		t.Fatalf("redirect target received %d requests, want 0", got)
	}
}
