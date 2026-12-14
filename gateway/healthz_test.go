package gateway

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

// Issue 28's follow-up: homelab's project sheet (section 2.16) asks every app on the box to answer
// /healthz with exactly two fields and touch nothing, because Meridian's tile is that response. Ivy
// answered only /api/v1/health, which reads both databases, so the probe was a page of HTML.

func healthzServer(t *testing.T, version string, static fstest.MapFS) http.Handler {
	t.Helper()
	// No databases at all: anything the handler reads would panic, which is how "touches nothing" is
	// proved rather than asserted.
	return New(nil, version, static).Handler()
}

func get(t *testing.T, h http.Handler, method, target, host string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	req.Host = host
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHealthz(t *testing.T) {
	t.Parallel()
	h := healthzServer(t, "r1234.abc1234", nil)

	rec := get(t, h, http.MethodGet, "/healthz", "127.0.0.1:8418")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got, want := rec.Header().Get("Content-Type"), "application/json"; got != want {
		t.Errorf("Content-Type = %q, want %q", got, want)
	}
	if got, want := rec.Header().Get("Cache-Control"), "no-store"; got != want {
		t.Errorf("Cache-Control = %q, want %q", got, want)
	}
	// Exactly two fields, no trailing newline: the monitor parses this shape, so it is written by hand.
	if got, want := rec.Body.String(), `{"status":"ok","version":"r1234.abc1234"}`; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}

func TestHealthzIsNotTheAppShell(t *testing.T) {
	t.Parallel()
	// With the frontend mounted, "/" serves the shell. /healthz must not fall through to it.
	h := healthzServer(t, "r1234.abc1234", testStaticFS())

	rec := get(t, h, http.MethodGet, "/healthz", "127.0.0.1:8418")
	if rec.Code != http.StatusOK || rec.Body.String() != `{"status":"ok","version":"r1234.abc1234"}` {
		t.Fatalf("status = %d, body = %q; want the two-field JSON", rec.Code, rec.Body.String())
	}

	shell := get(t, h, http.MethodGet, "/", "127.0.0.1:8418")
	if shell.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want 200", shell.Code)
	}
}

func TestHealthzIsReadOnly(t *testing.T) {
	t.Parallel()
	h := healthzServer(t, "dev", nil)

	if rec := get(t, h, http.MethodPost, "/healthz", "127.0.0.1:8418"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /healthz = %d, want 405", rec.Code)
	}
}

func TestHealthzKeepsTheHostGuard(t *testing.T) {
	t.Parallel()
	h := healthzServer(t, "dev", nil)

	// A host name Ivy was not told about is refused here too: the guard is about DNS rebinding, and
	// the probe from the box uses loopback or a configured name.
	if rec := get(t, h, http.MethodGet, "/healthz", "rebound.example:8418"); rec.Code != http.StatusForbidden {
		t.Errorf("foreign host = %d, want 403", rec.Code)
	}
	if rec := get(t, h, http.MethodGet, "/healthz", "lepotato.taild95077.ts.net"); rec.Code != http.StatusForbidden {
		t.Errorf("unlisted tailnet host = %d, want 403", rec.Code)
	}
}
