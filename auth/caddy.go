package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ─── Caddy admin API client ───────────────────────────────────────────────────
//
// Tenant hosts (acme.garipro.com) are added to the running Caddy through its
// admin API, which is reached over a unix socket on a volume shared only by the
// Caddy and backend containers. Caddy applies every change atomically: an
// invalid route is rejected and the running config keeps serving, so a failed
// call here can never disturb the existing sites.

const (
	defaultCaddyBaseDomain = "garipro.com"
	defaultCaddyUpstream   = "amerxi:9040"
	defaultCaddyServerName = "srv0"
	defaultCaddyTimeout    = 10 // seconds
	defaultCaddySyncPeriod = 60 // seconds

	// caddyAdminHost is sent as the Host header of every admin call. Caddy's
	// admin listener only accepts requests addressed to itself.
	caddyAdminHost = "localhost:2019"

	// CaddyTenantIDPrefix tags every route this backend owns, so the sync and
	// the client never touch a route they did not create.
	CaddyTenantIDPrefix = "tenant-"

	caddyLogID         = "tenant-access-log"
	caddyLogName       = "tenant_access"
	caddyLogFile       = "/data/tenant-access.log"
	caddyErrBodyMaxLen = 300
)

// ErrCaddyNotConfigured is returned by every Caddy call when CADDY_ADMIN_SOCKET
// is empty. Callers decide whether that is a skip (development) or a failure
// (production).
var ErrCaddyNotConfigured = errors.New("caddy: CADDY_ADMIN_SOCKET is not configured")

// CaddyError describes a failed admin API call. Its message always starts with
// "caddy:" so callers (and the wizard) can tell a proxy failure from a
// database failure.
type CaddyError struct {
	Op      string // human description, e.g. "add route for acme.garipro.com"
	Status  int    // HTTP status, 0 when the call never got a reply
	Message string // Caddy's own error text, truncated
	Err     error  // transport error, when there was no reply
}

func (e *CaddyError) Error() string {
	switch {
	case e.Err != nil:
		return fmt.Sprintf("caddy: %s: %v", e.Op, e.Err)
	case e.Status != 0 && e.Message != "":
		return fmt.Sprintf("caddy: %s: HTTP %d: %s", e.Op, e.Status, e.Message)
	case e.Status != 0:
		return fmt.Sprintf("caddy: %s: HTTP %d", e.Op, e.Status)
	default:
		return fmt.Sprintf("caddy: %s: %s", e.Op, e.Message)
	}
}

func (e *CaddyError) Unwrap() error { return e.Err }

// ─── Configuration ────────────────────────────────────────────────────────────

// CaddySocketPath returns the admin unix socket path from CADDY_ADMIN_SOCKET.
func CaddySocketPath() string {
	return strings.TrimSpace(os.Getenv("CADDY_ADMIN_SOCKET"))
}

// CaddyEnabled reports whether a Caddy admin socket is configured.
func CaddyEnabled() bool { return CaddySocketPath() != "" }

// CaddyBaseDomain returns the domain every tenant host lives under.
func CaddyBaseDomain() string {
	d := strings.ToLower(strings.TrimSpace(os.Getenv("CADDY_BASE_DOMAIN")))
	d = strings.TrimPrefix(d, ".")
	if d == "" {
		return defaultCaddyBaseDomain
	}
	return d
}

func CaddyUpstream() string {
	u := strings.TrimSpace(os.Getenv("CADDY_FRONTEND_UPSTREAM"))
	if u == "" {
		return defaultCaddyUpstream
	}
	return u
}

func CaddyServerName() string {
	n := strings.TrimSpace(os.Getenv("CADDY_SERVER_NAME"))
	if n == "" {
		return defaultCaddyServerName
	}
	return n
}

func CaddyTimeout() time.Duration {
	secs, err := strconv.Atoi(strings.TrimSpace(os.Getenv("CADDY_TIMEOUT_SECONDS")))
	if err != nil || secs <= 0 {
		secs = defaultCaddyTimeout
	}
	return time.Duration(secs) * time.Second
}

// CaddySyncInterval returns the period of the background route sweep.
func CaddySyncInterval() time.Duration {
	secs, err := strconv.Atoi(strings.TrimSpace(os.Getenv("CADDY_SYNC_INTERVAL_SECONDS")))
	if err != nil || secs <= 0 {
		secs = defaultCaddySyncPeriod
	}
	return time.Duration(secs) * time.Second
}

// CaddyTenantRouteID is the @id tag of the route serving host.
func CaddyTenantRouteID(host string) string {
	return CaddyTenantIDPrefix + strings.ToLower(strings.TrimSpace(host))
}

// ─── Route shapes ─────────────────────────────────────────────────────────────

// caddySecurityHeaders are the headers the existing garipro.com sites send.
var caddySecurityHeaders = map[string][]string{
	"Strict-Transport-Security": {"max-age=31536000; includeSubDomains; preload"},
	"X-Content-Type-Options":    {"nosniff"},
	"X-Frame-Options":           {"SAMEORIGIN"},
	"X-XSS-Protection":          {"1; mode=block"},
	"Referrer-Policy":           {"strict-origin-when-cross-origin"},
}

// caddyTenantRoute builds the route object for one tenant host:
//
//	{"@id":"tenant-<host>","match":[{"host":["<host>"]}],
//	 "handle":[{"handler":"subroute","routes":[{"handle":[
//	   {"handler":"headers","response":{"set":{...security headers...}}},
//	   {"handler":"reverse_proxy","upstreams":[{"dial":"<upstream>"}]}]}]}],
//	 "terminal":true}
func caddyTenantRoute(host string) map[string]any {
	return map[string]any{
		"@id":   CaddyTenantRouteID(host),
		"match": []any{map[string]any{"host": []string{host}}},
		"handle": []any{map[string]any{
			"handler": "subroute",
			"routes": []any{map[string]any{
				"handle": []any{
					map[string]any{
						"handler":  "headers",
						"response": map[string]any{"set": caddySecurityHeaders},
					},
					map[string]any{
						"handler":   "reverse_proxy",
						"upstreams": []any{map[string]any{"dial": CaddyUpstream()}},
					},
				},
			}},
		}},
		"terminal": true,
	}
}

// caddyAccessLog is the shared logger every tenant host writes to:
//
//	{"@id":"tenant-access-log",
//	 "writer":{"output":"file","filename":"/data/tenant-access.log"},
//	 "encoder":{"format":"json"},
//	 "include":["http.log.access.tenant_access"]}
func caddyAccessLog() map[string]any {
	return map[string]any{
		"@id":     caddyLogID,
		"writer":  map[string]any{"output": "file", "filename": caddyLogFile},
		"encoder": map[string]any{"format": "json"},
		"include": []string{"http.log.access." + caddyLogName},
	}
}

// ─── Transport ────────────────────────────────────────────────────────────────

// caddyDial opens the admin connection. A variable so tests can swap it.
var caddyDial = func(ctx context.Context) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "unix", CaddySocketPath())
}

func caddyHTTPClient() *http.Client {
	return &http.Client{
		Timeout: CaddyTimeout(),
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return caddyDial(ctx)
			},
			DisableKeepAlives: true,
		},
	}
}

// caddyDo performs one admin call and returns the status and body. A transport
// failure or a non-2xx status is returned as a *CaddyError, except that the
// status and body are still returned alongside it so callers can look at a 404.
func caddyDo(method, path, op string, payload any) (int, []byte, error) {
	if !CaddyEnabled() {
		return 0, nil, ErrCaddyNotConfigured
	}

	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return 0, nil, &CaddyError{Op: op, Message: "cannot encode request", Err: err}
		}
		body = bytes.NewReader(raw)
	}

	req, err := http.NewRequest(method, "http://caddy"+path, body)
	if err != nil {
		return 0, nil, &CaddyError{Op: op, Message: "cannot build request", Err: err}
	}
	req.Host = caddyAdminHost
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := caddyHTTPClient().Do(req)
	if err != nil {
		return 0, nil, &CaddyError{Op: op, Err: err}
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return resp.StatusCode, nil, &CaddyError{Op: op, Status: resp.StatusCode, Err: err}
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		msg := strings.TrimSpace(string(data))
		if len(msg) > caddyErrBodyMaxLen {
			msg = msg[:caddyErrBodyMaxLen]
		}
		return resp.StatusCode, data, &CaddyError{Op: op, Status: resp.StatusCode, Message: msg}
	}
	return resp.StatusCode, data, nil
}

// caddyLookup GETs /id/<id>. found=false means Caddy answered 404 (no object
// with that tag); any other failure is an error.
func caddyLookup(id, op string) (data []byte, found bool, err error) {
	status, data, err := caddyDo(http.MethodGet, "/id/"+url.PathEscape(id), op, nil)
	if err != nil {
		var ce *CaddyError
		if errors.As(err, &ce) && status == http.StatusNotFound {
			return nil, false, nil
		}
		return nil, false, err
	}
	return data, true, nil
}

// ─── Tenant routes ────────────────────────────────────────────────────────────

// CaddyEnsureTenantRoute makes sure Caddy serves host through the tenant
// route. An existing route with the same tag is replaced in place (PATCH), a
// missing one is appended to the server's routes (POST), and the result is read
// back and checked. It never removes a route first, so a failure cannot leave
// the host without one.
func CaddyEnsureTenantRoute(host string) error {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return &CaddyError{Op: "add route", Message: "host is empty"}
	}
	op := "add route for " + host
	id := CaddyTenantRouteID(host)
	route := caddyTenantRoute(host)

	// Lookup, write and read-back run as one unit, so tenant creation and the
	// sync sweep in this process take turns instead of both appending the same
	// tag.
	caddyEnsureMu.Lock()
	defer caddyEnsureMu.Unlock()

	_, found, err := caddyLookup(id, op)
	if err != nil {
		return err
	}
	patchPath := "/id/" + url.PathEscape(id)
	if found {
		_, _, err = caddyDo(http.MethodPatch, patchPath, op, route)
	} else {
		_, _, err = caddyDo(http.MethodPost,
			"/config/apps/http/servers/"+url.PathEscape(CaddyServerName())+"/routes", op, route)
		// Another backend instance can add the same tag between our lookup and
		// the append. Caddy then refuses the duplicate: look again and replace
		// the route in place instead of failing the creation.
		if err != nil && caddyIsDuplicateID(err) {
			if _, nowFound, lookupErr := caddyLookup(id, op); lookupErr == nil && nowFound {
				_, _, err = caddyDo(http.MethodPatch, patchPath, op, route)
			}
		}
	}
	if err != nil {
		return err
	}

	got, ok, err := CaddyGetTenantRoute(host)
	if err != nil {
		return err
	}
	if !ok {
		return &CaddyError{Op: op, Message: "route not found after it was added"}
	}
	if err := CaddyVerifyRoute(host, got); err != nil {
		return &CaddyError{Op: op, Message: "read-back mismatch: " + err.Error()}
	}
	return nil
}

// caddyEnsureMu serialises CaddyEnsureTenantRoute within this process.
var caddyEnsureMu sync.Mutex

// caddyIsDuplicateID reports whether err is Caddy refusing an @id that already
// exists (HTTP 400 whose text mentions a duplicate or already-used ID).
func caddyIsDuplicateID(err error) bool {
	var ce *CaddyError
	if !errors.As(err, &ce) || ce.Status != http.StatusBadRequest {
		return false
	}
	msg := strings.ToLower(ce.Message)
	return strings.Contains(msg, "duplicate") || strings.Contains(msg, "already")
}

// CaddyGetTenantRoute reads the tenant route for host. ok=false means Caddy
// has no route with that tag.
func CaddyGetTenantRoute(host string) (route map[string]any, ok bool, err error) {
	host = strings.ToLower(strings.TrimSpace(host))
	data, found, err := caddyLookup(CaddyTenantRouteID(host), "read route for "+host)
	if err != nil || !found {
		return nil, false, err
	}
	if err := json.Unmarshal(data, &route); err != nil {
		return nil, false, &CaddyError{Op: "read route for " + host, Message: "unreadable reply", Err: err}
	}
	return route, true, nil
}

// CaddyRemoveTenantRoute deletes the tenant route for host. A route that is
// already gone is not an error.
func CaddyRemoveTenantRoute(host string) error {
	host = strings.ToLower(strings.TrimSpace(host))
	op := "remove route for " + host
	status, _, err := caddyDo(http.MethodDelete, "/id/"+url.PathEscape(CaddyTenantRouteID(host)), op, nil)
	if err != nil {
		if status == http.StatusNotFound {
			return nil
		}
		return err
	}
	return nil
}

// CaddyTenantRouteInSync reports whether Caddy already holds a correct route
// for host (right host match and upstream). A missing route is false, not an
// error; the background sync uses this to decide what to re-add.
func CaddyTenantRouteInSync(host string) (bool, error) {
	route, ok, err := CaddyGetTenantRoute(host)
	if err != nil || !ok {
		return false, err
	}
	return CaddyVerifyRoute(strings.ToLower(strings.TrimSpace(host)), route) == nil, nil
}

// CaddyVerifyRoute checks that the stored route still matches the host and
// proxies to the configured upstream.
func CaddyVerifyRoute(host string, route map[string]any) error {
	if id, _ := route["@id"].(string); id != CaddyTenantRouteID(host) {
		return fmt.Errorf("route tag is %q", id)
	}
	hostOK := false
	if matches, ok := route["match"].([]any); ok {
		for _, m := range matches {
			mm, _ := m.(map[string]any)
			hosts, _ := mm["host"].([]any)
			for _, h := range hosts {
				if s, _ := h.(string); strings.EqualFold(s, host) {
					hostOK = true
				}
			}
		}
	}
	if !hostOK {
		return fmt.Errorf("route does not match host %s", host)
	}
	if !strings.Contains(CaddyJSONString(route), `"dial":"`+CaddyUpstream()+`"`) {
		return fmt.Errorf("route does not proxy to %s", CaddyUpstream())
	}
	return nil
}

func CaddyJSONString(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(raw)
}

// ─── Shared access log ────────────────────────────────────────────────────────

// CaddyEnsureAccessLog configures the one JSON access log every tenant host
// writes to. Every existing garipro.com site has its own logger, so the only
// requests that reach the server's default logger are the tenant hosts. The
// call is idempotent. If the server already routes its default logger
// elsewhere it refuses rather than take that over.
func CaddyEnsureAccessLog() error {
	const op = "set up the shared tenant access log"
	srv := url.PathEscape(CaddyServerName())

	// 1. The logger itself (POST on an object key sets or replaces it).
	if _, _, err := caddyDo(http.MethodPost, "/config/logging/logs/"+caddyLogName, op, caddyAccessLog()); err != nil {
		return err
	}

	// 2. Point the server's default logger at it, keeping any logger_names.
	logsPath := "/config/apps/http/servers/" + srv + "/logs"
	_, data, err := caddyDo(http.MethodGet, logsPath, op, nil)
	if err != nil {
		return err
	}
	logs := map[string]any{}
	if trimmed := bytes.TrimSpace(data); len(trimmed) > 0 && string(trimmed) != "null" {
		if err := json.Unmarshal(trimmed, &logs); err != nil {
			return &CaddyError{Op: op, Message: "unreadable server logs", Err: err}
		}
	}
	if cur, _ := logs["default_logger_name"].(string); cur != "" && cur != caddyLogName {
		return &CaddyError{Op: op, Message: fmt.Sprintf("server %s already uses default logger %q", CaddyServerName(), cur)}
	}
	logs["default_logger_name"] = caddyLogName
	if _, _, err := caddyDo(http.MethodPost, logsPath, op, logs); err != nil {
		return err
	}

	// 3. Read both back.
	_, back, err := caddyDo(http.MethodGet, logsPath, op, nil)
	if err != nil {
		return err
	}
	var got map[string]any
	if err := json.Unmarshal(back, &got); err != nil || got["default_logger_name"] != caddyLogName {
		return &CaddyError{Op: op, Message: "read-back mismatch: default logger not set"}
	}
	return nil
}
