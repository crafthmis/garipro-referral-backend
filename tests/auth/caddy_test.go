package auth_test

import (
	"encoding/json"
	"errors"
	"referral.garipro.com/auth"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// fakeCaddy is a minimal stand-in for Caddy's admin API, listening on a unix
// socket. It keeps routes by @id and records every request it receives.
type fakeCaddy struct {
	mu        sync.Mutex
	routes    map[string]map[string]any
	logs      map[string]any // /config/logging/logs/<name>
	srvLogs   map[string]any // server "logs" object
	requests  []string
	failPaths map[string]int // path prefix -> forced status
	hostSeen  string
	corrupt   bool // store a route whose upstream differs from the request
	dupOnPost bool // another instance "wins" the append: store it, answer 400 duplicate
}

func newFakeCaddy(t *testing.T) (*fakeCaddy, string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "cdy")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	sock := filepath.Join(dir, "a.sock")

	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Skipf("unix sockets unusable here: %v", err)
	}

	f := &fakeCaddy{
		routes:    map[string]map[string]any{},
		logs:      map[string]any{},
		failPaths: map[string]int{},
	}
	srv := &http.Server{Handler: http.HandlerFunc(f.serve)}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return f, sock
}

func (f *fakeCaddy) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	f.hostSeen = r.Host

	for prefix, status := range f.failPaths {
		if strings.HasPrefix(r.URL.Path, prefix) {
			http.Error(w, `{"error":"forced failure"}`, status)
			return
		}
	}

	var body map[string]any
	if raw, _ := io.ReadAll(r.Body); len(raw) > 0 {
		_ = json.Unmarshal(raw, &body)
	}

	switch {
	case strings.HasPrefix(r.URL.Path, "/id/"):
		id := strings.TrimPrefix(r.URL.Path, "/id/")
		route, ok := f.routes[id]
		switch r.Method {
		case http.MethodGet:
			if !ok {
				http.Error(w, `{"error":"unknown object ID"}`, http.StatusNotFound)
				return
			}
			json.NewEncoder(w).Encode(route)
		case http.MethodPatch:
			if !ok {
				http.Error(w, `{"error":"unknown object ID"}`, http.StatusNotFound)
				return
			}
			f.routes[id] = f.maybeCorrupt(body)
		case http.MethodDelete:
			if !ok {
				http.Error(w, `{"error":"unknown object ID"}`, http.StatusNotFound)
				return
			}
			delete(f.routes, id)
		}
	case strings.HasSuffix(r.URL.Path, "/routes") && r.Method == http.MethodPost:
		id, _ := body["@id"].(string)
		_, exists := f.routes[id]
		if exists || f.dupOnPost {
			// Like Caddy: refuse a tag that already exists. dupOnPost simulates
			// another instance having added it between our lookup and append.
			if !exists {
				f.routes[id] = f.maybeCorrupt(body)
			}
			http.Error(w, `{"error":"duplicate ID '`+id+`' found in config"}`, http.StatusBadRequest)
			return
		}
		f.routes[id] = f.maybeCorrupt(body)
	case strings.HasPrefix(r.URL.Path, "/config/logging/logs/") && r.Method == http.MethodPost:
		f.logs = body
	case strings.HasSuffix(r.URL.Path, "/logs"):
		if r.Method == http.MethodPost {
			f.srvLogs = body
			return
		}
		if f.srvLogs == nil {
			w.Write([]byte("null"))
			return
		}
		json.NewEncoder(w).Encode(f.srvLogs)
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeCaddy) maybeCorrupt(route map[string]any) map[string]any {
	if f.corrupt {
		raw, _ := json.Marshal(route)
		var copy map[string]any
		_ = json.Unmarshal([]byte(strings.ReplaceAll(string(raw), auth.CaddyUpstream(), "elsewhere:1")), &copy)
		return copy
	}
	return route
}

func setCaddyEnv(t *testing.T, sock string) {
	t.Setenv("CADDY_ADMIN_SOCKET", sock)
	t.Setenv("CADDY_SERVER_NAME", "srv0")
	t.Setenv("CADDY_FRONTEND_UPSTREAM", "amerxi:9040")
	t.Setenv("CADDY_TIMEOUT_SECONDS", "3")
}

func TestCaddyEnsureTenantRoute_Creates(t *testing.T) {
	f, sock := newFakeCaddy(t)
	setCaddyEnv(t, sock)

	if err := auth.CaddyEnsureTenantRoute("Acme.garipro.com"); err != nil {
		t.Fatalf("ensure: %v", err)
	}

	route, ok := f.routes["tenant-acme.garipro.com"]
	if !ok {
		t.Fatalf("route not stored; requests: %v", f.requests)
	}
	if err := auth.CaddyVerifyRoute("acme.garipro.com", route); err != nil {
		t.Fatalf("stored route wrong: %v", err)
	}
	raw := auth.CaddyJSONString(route)
	for _, want := range []string{`"handler":"reverse_proxy"`, `"Strict-Transport-Security"`, `"X-Content-Type-Options"`, `"terminal":true`} {
		if !strings.Contains(raw, want) {
			t.Errorf("route missing %s: %s", want, raw)
		}
	}
	if f.hostSeen != "localhost:2019" {
		t.Errorf("Host header = %q, want localhost:2019", f.hostSeen)
	}
	// new route -> lookup (404), append (POST), read back (GET). No DELETE ever.
	for _, req := range f.requests {
		if strings.HasPrefix(req, "DELETE") {
			t.Errorf("unexpected %s", req)
		}
	}
}

func TestCaddyEnsureTenantRoute_ReplacesInPlace(t *testing.T) {
	f, sock := newFakeCaddy(t)
	setCaddyEnv(t, sock)

	if err := auth.CaddyEnsureTenantRoute("acme.garipro.com"); err != nil {
		t.Fatal(err)
	}
	f.requests = nil
	t.Setenv("CADDY_FRONTEND_UPSTREAM", "other:9999")

	if err := auth.CaddyEnsureTenantRoute("acme.garipro.com"); err != nil {
		t.Fatalf("second ensure: %v", err)
	}
	if len(f.routes) != 1 {
		t.Fatalf("routes = %d, want 1 (no duplicate)", len(f.routes))
	}
	if !strings.Contains(auth.CaddyJSONString(f.routes["tenant-acme.garipro.com"]), "other:9999") {
		t.Error("route was not replaced with the new upstream")
	}
	sawPatch := false
	for _, req := range f.requests {
		if strings.HasPrefix(req, "PATCH") {
			sawPatch = true
		}
		if strings.HasPrefix(req, "DELETE") || strings.HasPrefix(req, "POST") {
			t.Errorf("replace must be in place, saw %s", req)
		}
	}
	if !sawPatch {
		t.Error("expected a PATCH")
	}
}

func TestCaddyEnsureTenantRoute_DuplicateTagFallsBackToReplace(t *testing.T) {
	f, sock := newFakeCaddy(t)
	f.dupOnPost = true
	setCaddyEnv(t, sock)

	if err := auth.CaddyEnsureTenantRoute("acme.garipro.com"); err != nil {
		t.Fatalf("a duplicate tag must fall back to replacing the route: %v", err)
	}
	if len(f.routes) != 1 {
		t.Fatalf("routes = %d, want 1", len(f.routes))
	}
	sawPatch := false
	for _, req := range f.requests {
		if strings.HasPrefix(req, "PATCH") {
			sawPatch = true
		}
		if strings.HasPrefix(req, "DELETE") {
			t.Errorf("unexpected %s", req)
		}
	}
	if !sawPatch {
		t.Error("expected a PATCH after the duplicate answer")
	}
}

func TestCaddyEnsureTenantRoute_OtherBadRequestStillFails(t *testing.T) {
	f, sock := newFakeCaddy(t)
	f.failPaths["/config/apps/http/servers/srv0/routes"] = http.StatusBadRequest
	setCaddyEnv(t, sock)

	if err := auth.CaddyEnsureTenantRoute("acme.garipro.com"); err == nil {
		t.Fatal("a 400 that is not a duplicate must still fail")
	}
	for _, req := range f.requests {
		if strings.HasPrefix(req, "PATCH") {
			t.Errorf("must not fall back on a non-duplicate 400: %s", req)
		}
	}
}

func TestCaddyEnsureTenantRoute_ConcurrentCallsTakeTurns(t *testing.T) {
	f, sock := newFakeCaddy(t)
	setCaddyEnv(t, sock)

	const workers = 8
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- auth.CaddyEnsureTenantRoute("acme.garipro.com")
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("concurrent ensure failed: %v", err)
		}
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.routes) != 1 {
		t.Fatalf("routes = %d, want 1", len(f.routes))
	}
	posts := 0
	for _, req := range f.requests {
		if strings.HasPrefix(req, "POST ") {
			posts++
		}
	}
	if posts != 1 {
		t.Errorf("appended %d times, want exactly 1 (the rest must replace in place)", posts)
	}
}

func TestCaddyEnsureTenantRoute_ReadBackMismatch(t *testing.T) {
	f, sock := newFakeCaddy(t)
	f.corrupt = true
	setCaddyEnv(t, sock)

	err := auth.CaddyEnsureTenantRoute("acme.garipro.com")
	if err == nil || !strings.Contains(err.Error(), "read-back mismatch") {
		t.Fatalf("want read-back mismatch, got %v", err)
	}
	if !strings.HasPrefix(err.Error(), "caddy:") {
		t.Errorf("error must start with caddy: %q", err)
	}
}

func TestCaddyEnsureTenantRoute_Non2xx(t *testing.T) {
	f, sock := newFakeCaddy(t)
	f.failPaths["/config/apps/http/servers/srv0/routes"] = http.StatusBadRequest
	setCaddyEnv(t, sock)

	err := auth.CaddyEnsureTenantRoute("acme.garipro.com")
	var ce *auth.CaddyError
	if !errors.As(err, &ce) || ce.Status != http.StatusBadRequest {
		t.Fatalf("want CaddyError 400, got %v", err)
	}
	if !strings.HasPrefix(err.Error(), "caddy:") || !strings.Contains(err.Error(), "forced failure") {
		t.Errorf("unexpected message %q", err)
	}
	if len(f.routes) != 0 {
		t.Error("a failed add must store nothing")
	}
}

func TestCaddyEnsureTenantRoute_LookupServerError(t *testing.T) {
	f, sock := newFakeCaddy(t)
	f.failPaths["/id/"] = http.StatusInternalServerError
	setCaddyEnv(t, sock)

	err := auth.CaddyEnsureTenantRoute("acme.garipro.com")
	var ce *auth.CaddyError
	if !errors.As(err, &ce) || ce.Status != http.StatusInternalServerError {
		t.Fatalf("want CaddyError 500, got %v", err)
	}
}

func TestCaddyEnsureTenantRoute_Unreachable(t *testing.T) {
	dir := t.TempDir()
	setCaddyEnv(t, filepath.Join(dir, "missing.sock"))

	err := auth.CaddyEnsureTenantRoute("acme.garipro.com")
	var ce *auth.CaddyError
	if !errors.As(err, &ce) || ce.Err == nil {
		t.Fatalf("want transport CaddyError, got %v", err)
	}
	if !strings.HasPrefix(err.Error(), "caddy:") {
		t.Errorf("error must start with caddy: %q", err)
	}
}

func TestCaddy_EmptySocket(t *testing.T) {
	t.Setenv("CADDY_ADMIN_SOCKET", "")

	if auth.CaddyEnabled() {
		t.Error("CaddyEnabled should be false")
	}
	if err := auth.CaddyEnsureTenantRoute("acme.garipro.com"); !errors.Is(err, auth.ErrCaddyNotConfigured) {
		t.Errorf("route: want ErrCaddyNotConfigured, got %v", err)
	}
	if err := auth.CaddyEnsureAccessLog(); !errors.Is(err, auth.ErrCaddyNotConfigured) {
		t.Errorf("log: want ErrCaddyNotConfigured, got %v", err)
	}
	if err := auth.CaddyRemoveTenantRoute("acme.garipro.com"); !errors.Is(err, auth.ErrCaddyNotConfigured) {
		t.Errorf("remove: want ErrCaddyNotConfigured, got %v", err)
	}
}

func TestCaddyRemoveTenantRoute(t *testing.T) {
	f, sock := newFakeCaddy(t)
	setCaddyEnv(t, sock)

	if err := auth.CaddyEnsureTenantRoute("acme.garipro.com"); err != nil {
		t.Fatal(err)
	}
	if err := auth.CaddyRemoveTenantRoute("acme.garipro.com"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if len(f.routes) != 0 {
		t.Error("route still present")
	}
	if err := auth.CaddyRemoveTenantRoute("acme.garipro.com"); err != nil {
		t.Errorf("removing a missing route must not fail: %v", err)
	}
}

func TestCaddyEnsureAccessLog(t *testing.T) {
	f, sock := newFakeCaddy(t)
	setCaddyEnv(t, sock)

	for i := 0; i < 2; i++ { // idempotent
		if err := auth.CaddyEnsureAccessLog(); err != nil {
			t.Fatalf("ensure log (run %d): %v", i+1, err)
		}
	}
	if f.srvLogs["default_logger_name"] != "tenant_access" {
		t.Errorf("default_logger_name = %v", f.srvLogs["default_logger_name"])
	}
	raw := auth.CaddyJSONString(f.logs)
	for _, want := range []string{"/data/tenant-access.log", `"format":"json"`, "http.log.access.tenant_access", `"@id":"tenant-access-log"`} {
		if !strings.Contains(raw, want) {
			t.Errorf("logger missing %s: %s", want, raw)
		}
	}
}

func TestCaddyEnsureAccessLog_KeepsLoggerNamesRefusesForeignDefault(t *testing.T) {
	f, sock := newFakeCaddy(t)
	setCaddyEnv(t, sock)

	f.srvLogs = map[string]any{"logger_names": map[string]any{"api.garipro.com": "log1"}}
	if err := auth.CaddyEnsureAccessLog(); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.srvLogs["logger_names"]; !ok {
		t.Error("existing logger_names were dropped")
	}

	f.srvLogs = map[string]any{"default_logger_name": "log0"}
	err := auth.CaddyEnsureAccessLog()
	if err == nil || !strings.Contains(err.Error(), "already uses default logger") {
		t.Fatalf("want refusal, got %v", err)
	}
	if f.srvLogs["default_logger_name"] != "log0" {
		t.Error("a foreign default logger must not be overwritten")
	}
}

func TestCaddyConfigDefaults(t *testing.T) {
	for _, k := range []string{"CADDY_BASE_DOMAIN", "CADDY_FRONTEND_UPSTREAM", "CADDY_SERVER_NAME", "CADDY_TIMEOUT_SECONDS", "CADDY_SYNC_INTERVAL_SECONDS"} {
		t.Setenv(k, "")
	}
	if auth.CaddyBaseDomain() != "garipro.com" || auth.CaddyUpstream() != "amerxi:9040" || auth.CaddyServerName() != "srv0" {
		t.Error("defaults wrong")
	}
	if auth.CaddyTimeout().Seconds() != 10 || auth.CaddySyncInterval().Seconds() != 60 {
		t.Error("duration defaults wrong")
	}
}
