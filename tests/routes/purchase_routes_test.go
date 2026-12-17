package routes_test

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/auth"
	"referral.garipro.com/db"
	"referral.garipro.com/routes"
	"referral.garipro.com/services"
	"referral.garipro.com/tests/testutil"
	"referral.garipro.com/utils"
)

func TestPurchaseRoutesRegisteredAndGuarded(t *testing.T) {
	gin.SetMode(gin.TestMode)
	denyAll(t)
	r := gin.New()
	routes.RegisterPurchaseRoutes(r.Group("/api"), utils.JWTWithRBACMiddleware())

	registered := map[string]bool{}
	for _, ri := range r.Routes() {
		registered[ri.Method+" "+ri.Path] = true
	}
	tok, _ := utils.GenerateToken(5, "student")
	for _, c := range []struct{ method, path, perm string }{
		{"POST", "/api/purchases", "purchases.create"},
		{"GET", "/api/purchases/mine", "purchases.read_own"},
		{"GET", "/api/purchases", "purchases.read_all"},
	} {
		if !registered[c.method+" "+c.path] {
			t.Errorf("route missing: %s %s", c.method, c.path)
		}
		if code, _ := required(t, r, c.method, c.path, ""); code != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: %d", c.method, c.path, code)
		}
		if code, perm := required(t, r, c.method, c.path, tok); code != http.StatusForbidden || perm != c.perm {
			t.Errorf("%s %s: %d requires %q, want 403 %q", c.method, c.path, code, perm, c.perm)
		}
	}
	if !registered["POST /api/students/register"] {
		t.Error("the public student sign-up route is missing")
	}
	// The sign-up needs no token: an empty body reaches the controller and is answered 400, not 401.
	if code, _ := required(t, r, "POST", "/api/students/register", ""); code != http.StatusBadRequest {
		t.Errorf("POST /api/students/register without a token: %d, want 400 from the controller", code)
	}
}

// The sign-up allows 20 requests a minute per client address; the 21st is answered 429 before the
// controller runs. An empty body makes the controller answer 400 without touching the database.
func TestStudentRegisterIsRateLimited(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	routes.RegisterPurchaseRoutes(r.Group("/api"), utils.JWTWithRBACMiddleware())
	do := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/students/register", strings.NewReader(""))
		req.RemoteAddr = "10.9.9.8:4000"
		r.ServeHTTP(w, req)
		return w
	}
	for i := 1; i <= 20; i++ {
		if w := do(); w.Code != http.StatusBadRequest {
			t.Fatalf("request %d: %d, want 400 from the controller", i, w.Code)
		}
	}
	w := do()
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("request 21: %d (Retry-After %q), want 429 with Retry-After", w.Code, w.Header().Get("Retry-After"))
	}
	var body struct {
		Error string `json:"error"`
	}
	json.Unmarshal(w.Body.Bytes(), &body)
	if body.Error != utils.CodeRateLimited {
		t.Fatalf("429 body %s, want error %q", w.Body.String(), utils.CodeRateLimited)
	}
}

// The limit is a setting: with RATE_LIMIT_STUDENT_REGISTER_MAX=3 the 4th request in the window is refused.
func TestStudentRegisterRateLimitFollowsSetting(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("RATE_LIMIT_STUDENT_REGISTER_MAX", "3")
	t.Setenv("RATE_LIMIT_STUDENT_REGISTER_WINDOW_SECONDS", "120")
	r := gin.New()
	routes.RegisterPurchaseRoutes(r.Group("/api"), utils.JWTWithRBACMiddleware())
	for i := 1; i <= 4; i++ {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/students/register", strings.NewReader(""))
		req.RemoteAddr = "10.9.9.7:4000"
		r.ServeHTTP(w, req)
		want := http.StatusBadRequest
		if i == 4 {
			want = http.StatusTooManyRequests
		}
		if w.Code != want {
			t.Fatalf("request %d: %d, want %d", i, w.Code, want)
		}
		if i == 4 && w.Header().Get("Retry-After") != "120" {
			t.Fatalf("Retry-After %q, want the 120 second window", w.Header().Get("Retry-After"))
		}
	}
}

func cleanupRoutePurchases(conn *sql.DB) {
	users := `(SELECT usr_id FROM public.tbl_user WHERE first_name LIKE 'PurRoute%')`
	for _, s := range []string{
		`UPDATE public.tbl_mpesa_payment SET purchase_id = NULL WHERE user_id IN ` + users,
		`DELETE FROM public.tbl_purchase WHERE user_id IN ` + users,
		`DELETE FROM public.tbl_mpesa_payment WHERE user_id IN ` + users,
		`DELETE FROM public.tbl_audit_log WHERE resource = 'user' AND resource_id IN ` + users,
		`DELETE FROM public.tbl_user_role WHERE usr_id IN ` + users,
		`DELETE FROM public.tbl_user WHERE first_name LIKE 'PurRoute%'`,
	} {
		if _, err := conn.Exec(s); err != nil {
			fmt.Printf("cleanup failed: %v (%s)\n", err, s)
		}
	}
}

type answer struct {
	Success bool            `json:"success"`
	Error   string          `json:"error"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func call(t *testing.T, r *gin.Engine, method, path, token, body string) (int, answer, map[string]any) {
	t.Helper()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	r.ServeHTTP(w, req)
	var a answer
	json.Unmarshal(w.Body.Bytes(), &a)
	var raw map[string]any
	json.Unmarshal(w.Body.Bytes(), &raw)
	return w.Code, a, raw
}

// The routes against the real database (real session and permission lookups, the seeded student and admin
// permissions) with a fake gateway. It COMMITS; the users start with "PurRoute" and the cleanup removes
// everything they own.
func TestPurchaseRoutesEndToEnd(t *testing.T) {
	conn := testutil.OpenDB(t)
	if err := db.DatabaseInit(); err != nil {
		testutil.Skip(t, "database layer not initialised: %v", err)
	}
	cleanupRoutePurchases(conn)
	t.Cleanup(func() { cleanupRoutePurchases(conn) })
	t.Setenv("JWT_SECRET_KEY", "test-secret-test-secret-test-secret")

	restoreHook := services.SetPaymentFulfilmentHook(nil)
	services.RegisterPurchaseFulfilmentHook()
	t.Cleanup(restoreHook)

	decline := false
	receiptSeq := 0
	restoreGW := services.SetMpesaGatewayForTest(func(phone string, amount int64, reference, description string) (*auth.GatewayPaymentResult, error) {
		if decline {
			return &auth.GatewayPaymentResult{Outcome: auth.GatewayOutcomeCancelled, Message: "Request cancelled by user"}, nil
		}
		receiptSeq++
		receipt := fmt.Sprintf("PRR%d%d", time.Now().UnixNano()%100000000, receiptSeq)
		return &auth.GatewayPaymentResult{Outcome: auth.GatewayOutcomePaid, Message: "Paid", Receipt: receipt,
			Amount: float64(amount), HasAmount: true, CheckoutRequestID: "ws_CO_" + receipt}, nil
	})
	t.Cleanup(restoreGW)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	routes.RegisterPurchaseRoutes(r.Group("/api"), utils.JWTWithRBACMiddleware())

	// Sign-up: public, 201 with no token and no data, duplicates 409, bad bodies 400 and 422.
	tag := fmt.Sprintf("%d", time.Now().UnixNano())
	email, phone := "purroute"+tag+"@example.invalid", "+2547"+tag[len(tag)-8:]
	form := func(first, last, mail, ph string) string {
		return fmt.Sprintf(`{"first_name":%q,"last_name":%q,"email":%q,"phone":%q}`, first, last, mail, ph)
	}
	code, a, raw := call(t, r, "POST", "/api/students/register", "", form("PurRouteAnna", "Student", email, phone))
	if code != http.StatusCreated || !a.Success {
		t.Fatalf("register: %d %+v, want 201", code, a)
	}
	if _, has := raw["token"]; has || len(a.Data) > 0 {
		t.Fatalf("register answer %v must carry no token or data", raw)
	}
	if code, a, _ := call(t, r, "POST", "/api/students/register", "", form("PurRouteBen", "Student", email, "+2547"+tag[len(tag)-8:]+"1")); code != http.StatusConflict || a.Error != "account_exists" {
		t.Fatalf("duplicate email: %d %q, want 409 account_exists", code, a.Error)
	}
	if code, a, _ := call(t, r, "POST", "/api/students/register", "", form("PurRouteCy", "Student", "cy"+email, phone)); code != http.StatusConflict || a.Error != "account_exists" {
		t.Fatalf("duplicate phone: %d %q, want 409 account_exists", code, a.Error)
	}
	if code, _, _ := call(t, r, "POST", "/api/students/register", "", `{"first_name":"PurRouteDee"}`); code != http.StatusBadRequest {
		t.Fatalf("incomplete body: %d, want 400", code)
	}
	if code, _, _ := call(t, r, "POST", "/api/students/register", "", `not json`); code != http.StatusBadRequest {
		t.Fatalf("broken body: %d, want 400", code)
	}
	if code, a, _ := call(t, r, "POST", "/api/students/register", "", form("PurRouteEd", "Student", "not-an-email", "+2547"+tag[len(tag)-8:]+"2")); code != http.StatusUnprocessableEntity || a.Error != "validation_failed" {
		t.Fatalf("bad email: %d %q, want 422 validation_failed", code, a.Error)
	}

	var studentID uint
	if err := conn.QueryRow(`SELECT usr_id FROM public.tbl_user WHERE first_name = 'PurRouteAnna'`).Scan(&studentID); err != nil {
		t.Fatalf("the registered student is not in the database: %v", err)
	}
	var adminID uint
	if err := conn.QueryRow(`INSERT INTO public.tbl_user (first_name, last_name, email, phone, role) VALUES ('PurRouteAdmin', 'A', $1, $1, 'admin') RETURNING usr_id`, "purroute-admin-"+tag).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`INSERT INTO public.tbl_user_role (usr_id, role_id) SELECT $1, role_id FROM public.tbl_role WHERE name = 'admin'`, adminID); err != nil {
		t.Fatal(err)
	}
	student, _ := utils.GenerateToken(studentID, "student")
	admin, _ := utils.GenerateToken(adminID, "admin")

	// Purchases need a token.
	if code, _, _ := call(t, r, "POST", "/api/purchases", "", `{"category_code":"b1","phone":"0712345678"}`); code != http.StatusUnauthorized {
		t.Fatalf("POST /api/purchases without a token: %d, want 401", code)
	}
	if code, _, _ := call(t, r, "GET", "/api/purchases/mine", "", ""); code != http.StatusUnauthorized {
		t.Fatalf("GET /api/purchases/mine without a token: %d, want 401", code)
	}

	// The student's refusals: bad body 400, no phone 422, bad category 422; none of them reach the gateway.
	if code, _, _ := call(t, r, "POST", "/api/purchases", student, `{"phone":"0712345678"}`); code != http.StatusBadRequest {
		t.Fatalf("no category: %d, want 400", code)
	}
	if code, a, _ := call(t, r, "POST", "/api/purchases", student, `{"category_code":"b1"}`); code != http.StatusUnprocessableEntity || a.Error != "validation_failed" {
		t.Fatalf("no phone: %d %q, want 422 validation_failed", code, a.Error)
	}
	if code, a, _ := call(t, r, "POST", "/api/purchases", student, `{"category_code":"zz","phone":"0712345678"}`); code != http.StatusUnprocessableEntity || a.Error != "category_invalid" {
		t.Fatalf("bad category: %d %q, want 422 category_invalid", code, a.Error)
	}
	if receiptSeq != 0 {
		t.Fatalf("the gateway was asked %d times for a refused purchase", receiptSeq)
	}

	// A declined payment is 402 and the student may try again.
	decline = true
	if code, a, _ := call(t, r, "POST", "/api/purchases", student, `{"category_code":"b1","phone":"0712345678"}`); code != http.StatusPaymentRequired || a.Error != "payment_cancelled" {
		t.Fatalf("cancelled payment: %d %q, want 402 payment_cancelled", code, a.Error)
	}
	decline = false
	code, a, _ = call(t, r, "POST", "/api/purchases", student, `{"category_code":"b1","phone":"0712345678"}`)
	if code != http.StatusCreated || !a.Success {
		t.Fatalf("purchase: %d %+v, want 201", code, a)
	}
	var made struct {
		PurchaseID int64   `json:"purchase_id"`
		Amount     float64 `json:"amount"`
		Payment    struct {
			Status string `json:"status"`
		} `json:"payment"`
	}
	if err := json.Unmarshal(a.Data, &made); err != nil || made.PurchaseID == 0 || made.Amount != 1000 || made.Payment.Status != "completed" {
		t.Fatalf("purchase data %s (%v), want an id, amount 1000 and a completed payment", a.Data, err)
	}
	if code, a, _ := call(t, r, "POST", "/api/purchases", student, `{"category_code":"b1","phone":"0712345678"}`); code != http.StatusConflict || a.Error != "already_purchased" {
		t.Fatalf("second purchase: %d %q, want 409 already_purchased", code, a.Error)
	}

	// Reads: the student sees their own purchases only; the staff list needs purchases.read_all.
	code, a, _ = call(t, r, "GET", "/api/purchases/mine", student, "")
	var list struct {
		Count     int `json:"count"`
		Purchases []struct {
			PurchaseID int64   `json:"purchase_id"`
			Status     string  `json:"status"`
			NetAmount  float64 `json:"net_amount"`
			VATAmount  float64 `json:"vat_amount"`
		} `json:"purchases"`
	}
	if err := json.Unmarshal(a.Data, &list); code != http.StatusOK || err != nil || list.Count != 2 || len(list.Purchases) != 2 {
		t.Fatalf("my purchases: %d %s (%v), want 200 with the failed try and the paid one", code, a.Data, err)
	}
	if p := list.Purchases[0]; p.PurchaseID != made.PurchaseID || p.Status != "paid" || p.NetAmount != 862.07 || p.VATAmount != 137.93 {
		t.Fatalf("newest purchase %+v, want the paid one with net 862.07 and VAT 137.93", p)
	}
	if p := list.Purchases[1]; p.Status != "failed" {
		t.Fatalf("older purchase %+v, want failed", p)
	}
	code, _, raw = call(t, r, "GET", "/api/purchases", student, "")
	if perm, _ := raw["required_permission"].(string); code != http.StatusForbidden || perm != "purchases.read_all" {
		t.Fatalf("student GET /api/purchases: %d %v, want 403 purchases.read_all", code, raw)
	}
	code, a, _ = call(t, r, "GET", "/api/purchases?status=paid&category_code=b1&limit=0", admin, "")
	list.Purchases = nil
	if err := json.Unmarshal(a.Data, &list); code != http.StatusOK || err != nil {
		t.Fatalf("admin list: %d %s (%v), want 200", code, a.Data, err)
	}
	found := false
	for _, p := range list.Purchases {
		if p.Status != "paid" {
			t.Fatalf("status filter let %q through", p.Status)
		}
		if p.PurchaseID == made.PurchaseID {
			found = true
		}
	}
	if !found {
		t.Fatalf("the admin list lacks the purchase %d", made.PurchaseID)
	}
	if code, _, _ := call(t, r, "GET", "/api/purchases?limit=-1", admin, ""); code != http.StatusBadRequest {
		t.Fatalf("negative limit: %d, want 400", code)
	}
}
