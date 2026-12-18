package routes_test

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/db"
	"referral.garipro.com/routes"
	"referral.garipro.com/services"
	"referral.garipro.com/tests/testutil"
	"referral.garipro.com/utils"
)

// commissionRoute is one R4 route with a request that is safe to send (an unknown id, a refused body or a
// read), the permission its gate needs and the answer a caller that passes the gate gets.
type commissionRoute struct {
	method, path, body, perm string
	route                    string // the registered pattern when it differs from path
	allowed                  int    // status for a caller that passes the gate
	code                     string // error code of that answer, when it is an error
}

var commissionRouteTable = []commissionRoute{
	{"GET", "/api/commissions/mine", "", "commissions.read_own", "", 200, ""},
	{"GET", "/api/payout-details/mine", "", "payout_details.manage_own", "", 200, ""},
	{"PUT", "/api/payout-details/mine", "{}", "payout_details.manage_own", "", 422, "validation_failed"},
	{"GET", "/api/commissions", "", "commissions.read_all", "", 200, ""},
	{"GET", "/api/payout-details", "", "payouts.read_all", "", 200, ""},
	{"POST", "/api/payout-details/999999999/verify", "", "payouts.manage", "/api/payout-details/:userId/verify", 404, "payout_details_not_found"},
	{"GET", "/api/payouts/batches", "", "payouts.read_all", "", 200, ""},
	{"GET", "/api/payouts/batches/999999999", "", "payouts.read_all", "/api/payouts/batches/:id", 404, "batch_not_found"},
	{"GET", "/api/payouts/batches/999999999/wht-schedule", "", "payouts.read_all", "/api/payouts/batches/:id/wht-schedule", 404, "batch_not_found"},
	{"POST", "/api/payouts/999999999/mark-paid", `{"reference":"SLK123"}`, "payouts.manage", "/api/payouts/:id/mark-paid", 404, "payout_not_found"},
	{"POST", "/api/payouts/999999999/mark-failed", `{"reason":"no funds"}`, "payouts.manage", "/api/payouts/:id/mark-failed", 404, "payout_not_found"},
	{"GET", "/api/payouts/pause", "", "payouts.read_all", "", 200, ""},
	{"PUT", "/api/payouts/pause", "{}", "payouts.manage", "", 400, ""},
	{"GET", "/api/payouts/schedule", "", "payouts.read_all", "", 200, ""},
	{"PUT", "/api/payouts/schedule", "{}", "payouts.manage", "", 400, ""},
	{"POST", "/api/purchases/999999999/refund", `{"reason":"customer asked"}`, "purchases.refund", "/api/purchases/:id/refund", 404, "purchase_not_found"},
}

// What each role holds of the six R4 permissions (the database seed is checked in rbac_sql_test.go).
var commissionGrants = map[string]map[string]bool{
	"admin": {"commissions.read_own": true, "payout_details.manage_own": true, "commissions.read_all": true, "payouts.read_all": true,
		"payouts.manage": true, "purchases.refund": true},
	"instructor":      {"commissions.read_own": true, "payout_details.manage_own": true},
	"content_creator": {"commissions.read_own": true, "payout_details.manage_own": true},
	"student":         {},
}

func TestCommissionRoutesRegisteredAndGuarded(t *testing.T) {
	gin.SetMode(gin.TestMode)
	denyAll(t)
	r := gin.New()
	routes.RegisterCommissionRoutes(r.Group("/api"), utils.JWTWithRBACMiddleware())
	routes.RegisterPurchaseRoutes(r.Group("/api"), utils.JWTWithRBACMiddleware())

	registered := map[string]bool{}
	for _, ri := range r.Routes() {
		registered[ri.Method+" "+ri.Path] = true
	}
	tok, _ := utils.GenerateToken(5, "student")
	for _, c := range commissionRouteTable {
		route := c.route
		if route == "" {
			route = c.path
		}
		if !registered[c.method+" "+route] {
			t.Errorf("route missing: %s %s", c.method, route)
		}
		if code, _ := required(t, r, c.method, c.path, ""); code != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: %d", c.method, c.path, code)
		}
		if code, perm := required(t, r, c.method, c.path, tok); code != http.StatusForbidden || perm != c.perm {
			t.Errorf("%s %s: %d requires %q, want 403 %q", c.method, c.path, code, perm, c.perm)
		}
	}
	// The fixed paths sit beside the :id routes without clashing.
	for _, want := range []string{"GET /api/payouts/pause", "PUT /api/payouts/pause", "GET /api/payouts/schedule", "PUT /api/payouts/schedule", "GET /api/payouts/batches", "POST /api/payouts/:id/mark-paid"} {
		if !registered[want] {
			t.Errorf("route missing: %s", want)
		}
	}
}

func cleanupCommissionRoutes(conn *sql.DB) {
	users := `(SELECT usr_id FROM public.tbl_user WHERE first_name LIKE 'CommRoute%')`
	purchases := `(SELECT purchase_id FROM public.tbl_purchase WHERE user_id IN ` + users + `)`
	for _, s := range []string{
		`DELETE FROM public.tbl_audit_log WHERE (resource = 'payout_detail' AND resource_id IN ` + users + `) OR (resource = 'purchase' AND resource_id IN ` + purchases + `)`,
		`DELETE FROM public.tbl_payout_detail WHERE usr_id IN ` + users,
		`DELETE FROM public.tbl_purchase WHERE user_id IN ` + users,
		`DELETE FROM public.tbl_audit_log WHERE resource = 'user' AND resource_id IN ` + users,
		`DELETE FROM public.tbl_user_role WHERE usr_id IN ` + users,
		`DELETE FROM public.tbl_user WHERE first_name LIKE 'CommRoute%'`,
	} {
		if _, err := conn.Exec(s); err != nil {
			fmt.Printf("cleanup failed: %v (%s)\n", err, s)
		}
	}
}

type commissionRouteEnv struct {
	conn   *sql.DB
	r      *gin.Engine
	tokens map[string]string
	ids    map[string]uint
}

func newCommissionRouteEnv(t *testing.T) *commissionRouteEnv {
	t.Helper()
	conn := testutil.OpenDB(t)
	if err := db.DatabaseInit(); err != nil {
		testutil.Skip(t, "database layer not initialised: %v", err)
	}
	cleanupCommissionRoutes(conn)
	t.Cleanup(func() { cleanupCommissionRoutes(conn) })
	t.Setenv("JWT_SECRET_KEY", "test-secret-test-secret-test-secret")
	t.Cleanup(services.SetNoticeSenderForTest(services.NoticeSender{}))

	gin.SetMode(gin.TestMode)
	r := gin.New()
	routes.RegisterCommissionRoutes(r.Group("/api"), utils.JWTWithRBACMiddleware())
	routes.RegisterPurchaseRoutes(r.Group("/api"), utils.JWTWithRBACMiddleware())
	e := &commissionRouteEnv{conn: conn, r: r, tokens: map[string]string{}, ids: map[string]uint{}}
	tag := fmt.Sprintf("%d", time.Now().UnixNano())
	for _, role := range []string{"admin", "instructor", "content_creator", "student"} {
		var id uint
		if err := conn.QueryRow(`INSERT INTO public.tbl_user (first_name, last_name, email, phone, role) VALUES ($1, 'R', $2, $2, $3) RETURNING usr_id`,
			"CommRoute"+role, "commroute-"+role+"-"+tag, role).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(`INSERT INTO public.tbl_user_role (usr_id, role_id) SELECT $1, role_id FROM public.tbl_role WHERE name = $2`, id, role); err != nil {
			t.Fatal(err)
		}
		tok, err := utils.GenerateToken(id, role)
		if err != nil {
			t.Fatal(err)
		}
		e.tokens[role], e.ids[role] = tok, id
	}
	return e
}

func (e *commissionRouteEnv) do(t *testing.T, role, method, path, body string) (int, answer, map[string]any) {
	t.Helper()
	return call(t, e.r, method, path, e.tokens[role], body)
}

func fieldsOf(t *testing.T, a answer) []string {
	t.Helper()
	var d struct {
		Fields []struct {
			Field string `json:"field"`
		} `json:"fields"`
	}
	if err := json.Unmarshal(a.Data, &d); err != nil {
		t.Fatalf("data %s: %v", a.Data, err)
	}
	var out []string
	for _, f := range d.Fields {
		out = append(out, f.Field)
	}
	return out
}

func countRows(t *testing.T, conn *sql.DB, q string, args ...any) int {
	t.Helper()
	var n int
	if err := conn.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Real sessions and permission lookups: every role against every route.
func TestCommissionRoutePermissionMatrix(t *testing.T) {
	e := newCommissionRouteEnv(t)
	for _, role := range []string{"admin", "instructor", "content_creator", "student"} {
		for _, c := range commissionRouteTable {
			code, a, raw := e.do(t, role, c.method, c.path, c.body)
			if commissionGrants[role][c.perm] {
				if code != c.allowed || (c.code != "" && a.Error != c.code) {
					t.Errorf("%s %s %s: %d %q, want %d %q", role, c.method, c.path, code, a.Error, c.allowed, c.code)
				}
				continue
			}
			perm, _ := raw["required_permission"].(string)
			if code != http.StatusForbidden || perm != c.perm {
				t.Errorf("%s %s %s: %d requires %q, want 403 %q", role, c.method, c.path, code, perm, c.perm)
			}
		}
	}
	// Without a token every route answers 401, with or without a body.
	for _, c := range commissionRouteTable {
		if code, _, _ := call(t, e.r, c.method, c.path, "", c.body); code != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: %d, want 401", c.method, c.path, code)
		}
	}
	// An instructor reads their own money and details but none of the staff routes.
	for _, path := range []string{"/api/commissions", "/api/payouts/batches", "/api/payouts/pause", "/api/payout-details"} {
		if code, _, _ := e.do(t, "instructor", "GET", path, ""); code != http.StatusForbidden {
			t.Errorf("instructor GET %s: %d, want 403", path, code)
		}
	}
	if code, _, _ := e.do(t, "instructor", "POST", "/api/purchases/1/refund", `{"reason":"x"}`); code != http.StatusForbidden {
		t.Errorf("instructor refund: %d, want 403", code)
	}
}

func TestCommissionRouteValidation(t *testing.T) {
	e := newCommissionRouteEnv(t)
	put := func(body string) (int, answer) {
		code, a, _ := e.do(t, "instructor", "PUT", "/api/payout-details/mine", body)
		return code, a
	}

	// Payout details: 422 validation_failed with data.fields; a broken body is 400.
	for _, c := range []struct {
		body   string
		fields []string
	}{
		{`{"mpesa_phone":"12345","kra_pin":"A123456789B"}`, []string{"mpesa_phone"}},
		{`{"mpesa_phone":"0612345678","kra_pin":"A123456789B"}`, []string{"mpesa_phone"}},
		{`{"mpesa_phone":"0712345678","kra_pin":"A12345678B"}`, []string{"kra_pin"}},
		{`{"mpesa_phone":"0712345678","kra_pin":"1234567890A"}`, []string{"kra_pin"}},
		{`{"mpesa_phone":"x","kra_pin":"y"}`, []string{"mpesa_phone", "kra_pin"}},
		{`{}`, []string{"mpesa_phone", "kra_pin"}},
	} {
		code, a := put(c.body)
		got := fieldsOf(t, a)
		if code != http.StatusUnprocessableEntity || a.Error != "validation_failed" || strings.Join(got, ",") != strings.Join(c.fields, ",") {
			t.Errorf("PUT %s: %d %q fields %v, want 422 validation_failed %v", c.body, code, a.Error, got, c.fields)
		}
	}
	if code, _ := put(`not json`); code != http.StatusBadRequest {
		t.Errorf("broken body: %d, want 400", code)
	}
	if n := countRows(t, e.conn, `SELECT count(*) FROM public.tbl_payout_detail WHERE usr_id = $1`, e.ids["instructor"]); n != 0 {
		t.Fatalf("%d payout detail rows after refused saves", n)
	}

	// A good save answers 200 { number_changed: false }; the details read back plain; the same save again changes nothing.
	for i := 0; i < 2; i++ {
		code, a := put(`{"mpesa_phone":"0712345678","kra_pin":"a123456789b"}`)
		var res struct {
			NumberChanged bool `json:"number_changed"`
		}
		if json.Unmarshal(a.Data, &res); code != http.StatusOK || !a.Success || res.NumberChanged {
			t.Fatalf("save %d: %d %+v, want 200 with number_changed false", i, code, a)
		}
	}
	code, a, _ := e.do(t, "instructor", "GET", "/api/payout-details/mine", "")
	var mine struct {
		MpesaPhone string `json:"mpesa_phone"`
		KraPin     string `json:"kra_pin"`
		Verified   bool   `json:"verified"`
	}
	if err := json.Unmarshal(a.Data, &mine); code != http.StatusOK || err != nil || mine.MpesaPhone != "+254712345678" || mine.KraPin != "A123456789B" || mine.Verified {
		t.Fatalf("my details: %d %s (%v), want the number in +254 form and the upper-cased PIN, unverified", code, a.Data, err)
	}
	// Before the first save the answer is data null.
	code, a, _ = e.do(t, "content_creator", "GET", "/api/payout-details/mine", "")
	if code != http.StatusOK || !a.Success || (len(a.Data) > 0 && string(a.Data) != "null") {
		t.Fatalf("details before a save: %d %s, want 200 with null data", code, a.Data)
	}

	// Mark paid: reference 3 to 50 characters.
	for _, ref := range []string{"", "ab", strings.Repeat("x", 51)} {
		code, a, _ := e.do(t, "admin", "POST", "/api/payouts/1/mark-paid", fmt.Sprintf(`{"reference":%q}`, ref))
		if f := fieldsOf(t, a); code != http.StatusUnprocessableEntity || a.Error != "validation_failed" || len(f) != 1 || f[0] != "reference" {
			t.Errorf("reference %q: %d %q %v, want 422 validation_failed on reference", ref, code, a.Error, f)
		}
	}
	for _, ref := range []string{"abc", strings.Repeat("x", 50)} {
		if code, a, _ := e.do(t, "admin", "POST", "/api/payouts/999999999/mark-paid", fmt.Sprintf(`{"reference":%q}`, ref)); code != http.StatusNotFound || a.Error != "payout_not_found" {
			t.Errorf("reference of %d characters: %d %q, want it accepted (404 payout_not_found)", len(ref), code, a.Error)
		}
	}
	// Mark failed and refund: reason 1 to 200 characters.
	for _, path := range []string{"/api/payouts/1/mark-failed", "/api/purchases/1/refund"} {
		for _, reason := range []string{"   ", strings.Repeat("r", 201)} {
			code, a, _ := e.do(t, "admin", "POST", path, fmt.Sprintf(`{"reason":%q}`, reason))
			if f := fieldsOf(t, a); code != http.StatusUnprocessableEntity || a.Error != "validation_failed" || len(f) != 1 || f[0] != "reason" {
				t.Errorf("%s reason of %d characters: %d %q %v, want 422 on reason", path, len(reason), code, a.Error, f)
			}
		}
	}
	if code, a, _ := e.do(t, "admin", "POST", "/api/payouts/999999999/mark-failed", fmt.Sprintf(`{"reason":%q}`, strings.Repeat("r", 200))); code != http.StatusNotFound || a.Error != "payout_not_found" {
		t.Errorf("a 200 character reason: %d %q, want it accepted", code, a.Error)
	}
	// Missing or broken bodies and bad ids are 400.
	for _, c := range []struct{ method, path, body string }{
		{"POST", "/api/payouts/1/mark-paid", `not json`},
		{"POST", "/api/payouts/1/mark-failed", `not json`},
		{"POST", "/api/purchases/1/refund", `{}`},
		{"POST", "/api/purchases/1/refund", `{"reason":""}`},
		{"POST", "/api/purchases/abc/refund", `{"reason":"x"}`},
		{"POST", "/api/payouts/0/mark-paid", `{"reference":"abc"}`},
		{"POST", "/api/payouts/abc/mark-failed", `{"reason":"x"}`},
		{"POST", "/api/payout-details/abc/verify", ``},
		{"GET", "/api/payouts/batches/abc", ``},
		{"GET", "/api/payouts/batches/-1/wht-schedule", ``},
		{"PUT", "/api/payouts/pause", `{}`},
		{"PUT", "/api/payouts/pause", `{"paused":"yes"}`},
		{"PUT", "/api/payouts/pause", `{"paused":null}`},
		{"PUT", "/api/payouts/pause", `not json`},
		{"PUT", "/api/payouts/schedule", `{}`},
		{"PUT", "/api/payouts/schedule", `{"period":5}`},
		{"PUT", "/api/payouts/schedule", `not json`},
		{"GET", "/api/commissions?limit=-1", ``},
		{"GET", "/api/commissions?offset=-1", ``},
		{"GET", "/api/commissions?user_id=abc", ``},
		{"GET", "/api/payout-details?limit=-5", ``},
		{"GET", "/api/payouts/batches?offset=-1", ``},
	} {
		if code, _, _ := e.do(t, "admin", c.method, c.path, c.body); code != http.StatusBadRequest {
			t.Errorf("%s %s %q: %d, want 400", c.method, c.path, c.body, code)
		}
	}
	// The switch read is a plain boolean and a filtered commission list is an empty page, not null.
	code, a, _ = e.do(t, "admin", "GET", "/api/payouts/pause", "")
	var pause struct {
		Paused bool `json:"paused"`
	}
	if err := json.Unmarshal(a.Data, &pause); code != http.StatusOK || err != nil || !strings.Contains(string(a.Data), `"paused"`) {
		t.Fatalf("pause read: %d %s", code, a.Data)
	}
	code, a, _ = e.do(t, "admin", "GET", fmt.Sprintf("/api/commissions?status=held&user_id=%d&limit=5", e.ids["student"]), "")
	if !strings.Contains(string(a.Data), `"commissions":[]`) || !strings.Contains(string(a.Data), `"count":0`) || code != http.StatusOK {
		t.Fatalf("filtered commissions: %d %s, want an empty list and count 0", code, a.Data)
	}
}

// The refund route against real purchases (none has a referrer or creator, so no commission row is written).
func TestRefundRouteEndToEnd(t *testing.T) {
	e := newCommissionRouteEnv(t)
	student := e.ids["student"]
	var raw string
	if err := e.conn.QueryRow(`CALL public.spo_purchase_start($1::integer, $2::text, NULL)`, student, "b1").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var made struct {
		PurchaseID int64 `json:"purchase_id"`
	}
	if err := json.Unmarshal([]byte(raw), &made); err != nil || made.PurchaseID == 0 {
		t.Fatalf("purchase %q: %v", raw, err)
	}
	path := fmt.Sprintf("/api/purchases/%d/refund", made.PurchaseID)

	// Not paid yet: 409 purchase_not_paid.
	if code, a, _ := e.do(t, "admin", "POST", path, `{"reason":"too early"}`); code != http.StatusConflict || a.Error != "purchase_not_paid" {
		t.Fatalf("refund of a pending purchase: %d %q, want 409 purchase_not_paid", code, a.Error)
	}
	if _, err := e.conn.Exec(`CALL public.spo_purchase_mark_paid($1::bigint, NULL)`, made.PurchaseID); err != nil {
		t.Fatal(err)
	}
	code, a, _ := e.do(t, "admin", "POST", path, `{"reason":"customer asked"}`)
	var res struct {
		Reversed  int `json:"reversed"`
		Clawbacks int `json:"clawbacks"`
	}
	if err := json.Unmarshal(a.Data, &res); code != http.StatusOK || !a.Success || err != nil || res.Reversed != 0 || res.Clawbacks != 0 {
		t.Fatalf("refund: %d %s (%v), want 200 with reversed 0 and clawbacks 0", code, a.Data, err)
	}
	var status string
	e.conn.QueryRow(`SELECT status FROM public.tbl_purchase WHERE purchase_id = $1`, made.PurchaseID).Scan(&status)
	if status != "refunded" {
		t.Fatalf("purchase is %s, want refunded", status)
	}
	// A second refund is 409 purchase_not_paid and the student cannot refund their own purchase.
	if code, a, _ := e.do(t, "admin", "POST", path, `{"reason":"again"}`); code != http.StatusConflict || a.Error != "purchase_not_paid" {
		t.Fatalf("second refund: %d %q, want 409 purchase_not_paid", code, a.Error)
	}
	if code, _, raw := e.do(t, "student", "POST", path, `{"reason":"mine"}`); code != http.StatusForbidden || raw["required_permission"] != "purchases.refund" {
		t.Fatalf("student refund: %d %v, want 403 purchases.refund", code, raw)
	}
	// The audit log names ids and counts, not the reason.
	var details string
	if err := e.conn.QueryRow(`SELECT details::text FROM public.tbl_audit_log WHERE action = 'purchase_refund' AND resource_id = $1`, made.PurchaseID).Scan(&details); err != nil ||
		strings.Contains(details, "customer asked") {
		t.Fatalf("refund audit %q (%v)", details, err)
	}
}
