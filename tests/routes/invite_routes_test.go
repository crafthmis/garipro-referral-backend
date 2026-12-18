package routes_test

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/db"
	"referral.garipro.com/routes"
	"referral.garipro.com/services"
	"referral.garipro.com/tests/testutil"
	"referral.garipro.com/utils"
)

// inviteRoute is one authenticated R3 route with a request that is safe to send, the permission its gate needs and
// the answer a caller that passes the gate gets.
type inviteRoute struct {
	method, path, body, perm string
	route                    string // the registered pattern when it differs from path
	allowed                  int    // status for a caller that passes the gate
	code                     string // error code of that answer, when it is an error
}

var inviteRouteTable = []inviteRoute{
	{"POST", "/api/invites", "{}", "invites.create", "", 422, "validation_failed"},
	{"GET", "/api/invites/mine", "", "invites.read_own", "", 200, ""},
	{"POST", "/api/invites/999999999/cancel", "", "invites.create", "/api/invites/:id/cancel", 404, "invite_not_found"},
	{"GET", "/api/invites", "", "invites.read_all", "", 200, ""},
}

// What each role holds of the three R3 permissions. The admin holds every permission of the catalogue (the seed
// gives the admin role all of them), so it passes every gate; the database seed itself is checked in rbac_sql_test.go.
var inviteGrants = map[string]map[string]bool{
	"admin":           {"invites.create": true, "invites.read_own": true, "invites.read_all": true},
	"instructor":      {"invites.create": true, "invites.read_own": true},
	"content_creator": {},
	"student":         {},
}

func TestInviteRoutesRegisteredAndGuarded(t *testing.T) {
	gin.SetMode(gin.TestMode)
	denyAll(t)
	r := gin.New()
	routes.RegisterInviteRoutes(r.Group("/api"), utils.JWTWithRBACMiddleware())

	registered := map[string]bool{}
	for _, ri := range r.Routes() {
		registered[ri.Method+" "+ri.Path] = true
	}
	for _, want := range []string{"POST /api/invites", "GET /api/invites/mine", "POST /api/invites/:id/cancel", "GET /api/invites", "POST /api/invites/verify"} {
		if !registered[want] {
			t.Errorf("route missing: %s", want)
		}
	}
	if len(registered) != 5 {
		t.Errorf("%d invite routes registered, want 5: %v", len(registered), registered)
	}
	tok, _ := utils.GenerateToken(5, "student")
	for _, c := range inviteRouteTable {
		if code, _ := required(t, r, c.method, c.path, ""); code != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: %d", c.method, c.path, code)
		}
		if code, perm := required(t, r, c.method, c.path, tok); code != http.StatusForbidden || perm != c.perm {
			t.Errorf("%s %s: %d requires %q, want 403 %q", c.method, c.path, code, perm, c.perm)
		}
	}
	// The public check needs no token: with an empty body the controller itself answers 400 (not 401 or 403).
	if code, _ := required(t, r, "POST", "/api/invites/verify", ""); code != http.StatusBadRequest {
		t.Errorf("POST /api/invites/verify without a token: %d, want 400 from the controller", code)
	}
	// The fixed paths sit beside the :id route without clashing: a GET on /api/invites/mine is the list.
	if code, perm := required(t, r, "GET", "/api/invites/mine", tok); code != http.StatusForbidden || perm != "invites.read_own" {
		t.Errorf("GET /api/invites/mine: %d %q", code, perm)
	}
}

// The code check allows 20 requests a minute per client address by default; the 21st is answered 429 before the
// controller runs. A malformed code is refused before any database call, so these runs need no database: the 404s
// prove the first 20 reached the controller and the 429 proves the 21st did not.
func TestVerifyInviteIsRateLimited(t *testing.T) {
	t.Setenv("RATE_LIMIT_INVITE_VERIFY_MAX", "")
	t.Setenv("RATE_LIMIT_INVITE_VERIFY_WINDOW_SECONDS", "")
	gin.SetMode(gin.TestMode)
	r := gin.New()
	routes.RegisterInviteRoutes(r.Group("/api"), utils.JWTWithRBACMiddleware())
	do := func(addr string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/invites/verify", strings.NewReader(`{"code":"bad"}`))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = addr
		r.ServeHTTP(w, req)
		return w
	}
	for i := 1; i <= 20; i++ {
		w := do("10.9.9.9:4000")
		var a answer
		json.Unmarshal(w.Body.Bytes(), &a)
		if w.Code != http.StatusNotFound || a.Error != "invite_invalid" {
			t.Fatalf("request %d: %d %q, want 404 invite_invalid from the controller", i, w.Code, a.Error)
		}
	}
	w := do("10.9.9.9:4000")
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("request 21: %d (Retry-After %q), want 429 with Retry-After", w.Code, w.Header().Get("Retry-After"))
	}
	// The limit is per client address.
	if w := do("10.9.9.10:4000"); w.Code != http.StatusNotFound {
		t.Fatalf("another address: %d, want 404", w.Code)
	}
}

func TestVerifyInviteRateLimitFollowsTheEnvKeys(t *testing.T) {
	t.Setenv("RATE_LIMIT_INVITE_VERIFY_MAX", "3")
	t.Setenv("RATE_LIMIT_INVITE_VERIFY_WINDOW_SECONDS", "1")
	gin.SetMode(gin.TestMode)
	r := gin.New()
	routes.RegisterInviteRoutes(r.Group("/api"), utils.JWTWithRBACMiddleware())
	do := func() int {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/invites/verify", strings.NewReader(`{"code":"bad"}`))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "10.8.8.8:4000"
		r.ServeHTTP(w, req)
		return w.Code
	}
	for i := 1; i <= 3; i++ {
		if code := do(); code != http.StatusNotFound {
			t.Fatalf("request %d: %d, want 404", i, code)
		}
	}
	if code := do(); code != http.StatusTooManyRequests {
		t.Fatalf("request 4: %d, want 429 under RATE_LIMIT_INVITE_VERIFY_MAX=3", code)
	}
	time.Sleep(1100 * time.Millisecond)
	if code := do(); code != http.StatusNotFound {
		t.Fatalf("after the 1 second window: %d, want 404 again", code)
	}

	// A non-numeric or non-positive value uses the defaults (20 a minute).
	for _, bad := range []string{"abc", "0", "-3"} {
		t.Setenv("RATE_LIMIT_INVITE_VERIFY_MAX", bad)
		t.Setenv("RATE_LIMIT_INVITE_VERIFY_WINDOW_SECONDS", bad)
		r = gin.New()
		routes.RegisterInviteRoutes(r.Group("/api"), utils.JWTWithRBACMiddleware())
		for i := 1; i <= 20; i++ {
			if code := do(); code != http.StatusNotFound {
				t.Fatalf("value %q request %d: %d, want 404", bad, i, code)
			}
		}
		if code := do(); code != http.StatusTooManyRequests {
			t.Fatalf("value %q request 21: %d, want 429", bad, code)
		}
	}
}

func cleanupInviteRoutes(conn *sql.DB) {
	users := `(SELECT usr_id FROM public.tbl_user WHERE first_name LIKE 'InvRoute%')`
	for _, s := range []string{
		`DELETE FROM public.tbl_audit_log WHERE resource = 'invite' AND actor_id IN ` + users,
		`DELETE FROM public.tbl_student_invite WHERE instructor_usr_id IN ` + users,
		`DELETE FROM public.tbl_instructor_profile WHERE usr_id IN ` + users,
		`DELETE FROM public.tbl_school_registry WHERE name LIKE 'InvRoute %'`,
		`DELETE FROM public.tbl_audit_log WHERE resource = 'user' AND resource_id IN ` + users,
		`DELETE FROM public.tbl_user_role WHERE usr_id IN ` + users,
		`DELETE FROM public.tbl_user WHERE first_name LIKE 'InvRoute%'`,
	} {
		if _, err := conn.Exec(s); err != nil {
			fmt.Printf("cleanup failed: %v (%s)\n", err, s)
		}
	}
}

type inviteRouteEnv struct {
	conn   *sql.DB
	r      *gin.Engine
	tokens map[string]string
	ids    map[string]uint
	mu     sync.Mutex
	smss   []string
	seq    int
}

func newInviteRouteEnv(t *testing.T) *inviteRouteEnv {
	t.Helper()
	conn := testutil.OpenDB(t)
	if err := db.DatabaseInit(); err != nil {
		testutil.Skip(t, "database layer not initialised: %v", err)
	}
	cleanupInviteRoutes(conn)
	t.Cleanup(func() { cleanupInviteRoutes(conn) })
	t.Setenv("JWT_SECRET_KEY", "test-secret-test-secret-test-secret")
	t.Setenv("APP_BASE_URL", "https://app.example.invalid")
	t.Setenv("INVITE_EXPIRY_DAYS", "")
	t.Setenv("INVITE_DAILY_MAX", "")
	t.Setenv("RATE_LIMIT_INVITE_VERIFY_MAX", "")
	t.Setenv("RATE_LIMIT_INVITE_VERIFY_WINDOW_SECONDS", "")

	e := &inviteRouteEnv{conn: conn, tokens: map[string]string{}, ids: map[string]uint{}}
	t.Cleanup(services.SetNoticeSenderForTest(services.NoticeSender{
		SMS: func(phone, msg string) error {
			e.mu.Lock()
			defer e.mu.Unlock()
			e.smss = append(e.smss, phone+"|"+msg)
			return nil
		},
	}))

	gin.SetMode(gin.TestMode)
	e.r = gin.New()
	routes.RegisterInviteRoutes(e.r.Group("/api"), utils.JWTWithRBACMiddleware())
	for _, role := range []string{"admin", "instructor", "instructor2", "content_creator", "student"} {
		e.addUser(t, role)
	}
	return e
}

// addUser makes a user (role "instructor2" is a second instructor); instructors get an active profile at a verified school.
func (e *inviteRouteEnv) addUser(t *testing.T, name string) {
	t.Helper()
	role := strings.TrimSuffix(name, "2")
	e.seq++
	tag := fmt.Sprintf("%d-%d", time.Now().UnixNano(), e.seq)
	var id uint
	if err := e.conn.QueryRow(`INSERT INTO public.tbl_user (first_name, last_name, email, phone, role) VALUES ($1, 'R', $2, $2, $3) RETURNING usr_id`,
		"InvRoute"+name, "invroute-"+name+"-"+tag, role).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.conn.Exec(`INSERT INTO public.tbl_user_role (usr_id, role_id) SELECT $1, role_id FROM public.tbl_role WHERE name = $2`, id, role); err != nil {
		t.Fatal(err)
	}
	if role == "instructor" {
		var school int
		if err := e.conn.QueryRow(`INSERT INTO public.tbl_school_registry (name, normalised_name, county, status, created_by) VALUES ($1, $1, 'nairobi', 'verified', $2) RETURNING school_id`,
			"InvRoute School "+tag, id).Scan(&school); err != nil {
			t.Fatal(err)
		}
		if _, err := e.conn.Exec(`INSERT INTO public.tbl_instructor_profile (usr_id, national_id_number, licence_number, school_id) VALUES ($1, $2, $3, $4)`,
			id, "IR-NID-"+tag, "IR-LIC-"+tag, school); err != nil {
			t.Fatal(err)
		}
	}
	tok, err := utils.GenerateToken(id, role)
	if err != nil {
		t.Fatal(err)
	}
	e.tokens[name], e.ids[name] = tok, id
}

func (e *inviteRouteEnv) do(t *testing.T, who, method, path, body string) (int, answer, map[string]any) {
	t.Helper()
	return call(t, e.r, method, path, e.tokens[who], body)
}

func (e *inviteRouteEnv) phone() string {
	e.seq++
	return fmt.Sprintf("07%08d", (time.Now().UnixNano()/1000+int64(e.seq))%100000000)
}

func (e *inviteRouteEnv) sent() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.smss...)
}

// Real sessions and permission lookups: every role against every route.
func TestInviteRoutePermissionMatrix(t *testing.T) {
	e := newInviteRouteEnv(t)
	for _, role := range []string{"admin", "instructor", "content_creator", "student"} {
		for _, c := range inviteRouteTable {
			code, a, raw := e.do(t, role, c.method, c.path, c.body)
			if inviteGrants[role][c.perm] {
				// The admin holds the permission but has no instructor profile: only the checks that precede it differ.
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
	// Without a token every authenticated route answers 401, with or without a body.
	for _, c := range inviteRouteTable {
		if code, _, _ := call(t, e.r, c.method, c.path, "", c.body); code != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: %d, want 401", c.method, c.path, code)
		}
	}
	// Wrong roles on create, cancel and mine (the student and content creator hold none of the invite permissions).
	for _, role := range []string{"student", "content_creator"} {
		for _, c := range []struct{ method, path, body string }{
			{"POST", "/api/invites", `{"student_name":"Jane","phone":"0712345678","category_code":"b1"}`},
			{"POST", "/api/invites/1/cancel", ""},
			{"GET", "/api/invites/mine", ""},
			{"GET", "/api/invites", ""},
		} {
			if code, _, _ := e.do(t, role, c.method, c.path, c.body); code != http.StatusForbidden {
				t.Errorf("%s %s %s: %d, want 403", role, c.method, c.path, code)
			}
		}
	}
	// An instructor cannot read the staff list and the admin has no invites of their own to cancel.
	if code, _, raw := e.do(t, "instructor", "GET", "/api/invites", ""); code != http.StatusForbidden || raw["required_permission"] != "invites.read_all" {
		t.Errorf("instructor staff list: %d %v, want 403 invites.read_all", code, raw)
	}
	body := `{"student_name":"Jane Wanjiru","phone":"` + e.phone() + `","category_code":"b1"}`
	if code, a, _ := e.do(t, "admin", "POST", "/api/invites", body); code != http.StatusForbidden || a.Error != "not_eligible" {
		t.Errorf("admin create without an instructor profile: %d %q, want 403 not_eligible", code, a.Error)
	}
}

func TestInviteRouteValidation(t *testing.T) {
	e := newInviteRouteEnv(t)
	post := func(body string) (int, answer) {
		code, a, _ := e.do(t, "instructor", "POST", "/api/invites", body)
		return code, a
	}
	good := e.phone()
	for _, c := range []struct {
		body   string
		fields []string
	}{
		{`{}`, []string{"student_name", "phone", "category_code"}},
		{`{"student_name":"J","phone":"` + good + `","category_code":"b1"}`, []string{"student_name"}},
		{`{"student_name":"` + strings.Repeat("x", 101) + `","phone":"` + good + `","category_code":"b1"}`, []string{"student_name"}},
		{`{"student_name":"Jane","phone":"12345","category_code":"b1"}`, []string{"phone"}},
		{`{"student_name":"Jane","phone":"0612345678","category_code":"b1"}`, []string{"phone"}},
		{`{"student_name":"Jane","phone":"` + good + `","category_code":""}`, []string{"category_code"}},
		{`{"student_name":"","phone":"x","category_code":" "}`, []string{"student_name", "phone", "category_code"}},
	} {
		code, a := post(c.body)
		got := fieldsOf(t, a)
		if code != http.StatusUnprocessableEntity || a.Error != "validation_failed" || strings.Join(got, ",") != strings.Join(c.fields, ",") {
			t.Errorf("POST %s: %d %q fields %v, want 422 validation_failed %v", c.body, code, a.Error, got, c.fields)
		}
	}
	if code, a := post(`{"student_name":"Jane","phone":"` + good + `","category_code":"zz"}`); code != http.StatusUnprocessableEntity || a.Error != "category_invalid" {
		t.Errorf("unknown category: %d %q, want 422 category_invalid", code, a.Error)
	}
	if code, _ := post(`not json`); code != http.StatusBadRequest {
		t.Errorf("broken body: %d, want 400", code)
	}
	if n := countRows(t, e.conn, `SELECT count(*) FROM public.tbl_student_invite WHERE instructor_usr_id = $1`, e.ids["instructor"]); n != 0 {
		t.Fatalf("%d invites stored after refused requests", n)
	}
	if len(e.sent()) != 0 {
		t.Fatalf("an SMS went out for a refused request: %v", e.sent())
	}

	// Bad ids and queries are 400 or 422.
	for _, c := range []struct {
		who, method, path, body string
		want                    int
	}{
		{"instructor", "POST", "/api/invites/abc/cancel", "", 400},
		{"instructor", "POST", "/api/invites/0/cancel", "", 400},
		{"instructor", "POST", "/api/invites/-1/cancel", "", 400},
		{"instructor", "GET", "/api/invites/mine?limit=-1", "", 400},
		{"instructor", "GET", "/api/invites/mine?offset=-1", "", 400},
		{"instructor", "GET", "/api/invites/mine?limit=abc", "", 400},
		{"instructor", "GET", "/api/invites/mine?status=bogus", "", 422},
		{"admin", "GET", "/api/invites?status=bogus", "", 422},
		{"admin", "GET", "/api/invites?limit=-1", "", 400},
		{"admin", "GET", "/api/invites?offset=-1", "", 400},
		{"admin", "GET", "/api/invites?instructor_id=abc", "", 400},
		{"instructor", "GET", "/api/invites/mine?status=active&limit=1&offset=0", "", 200},
		{"admin", "GET", "/api/invites?status=expired&instructor_id=999999999&limit=5", "", 200},
	} {
		if code, _, _ := e.do(t, c.who, c.method, c.path, c.body); code != c.want {
			t.Errorf("%s %s %s: %d, want %d", c.who, c.method, c.path, code, c.want)
		}
	}
	code, a, _ := e.do(t, "instructor", "GET", "/api/invites/mine", "")
	if !strings.Contains(string(a.Data), `"invites":[]`) || !strings.Contains(string(a.Data), `"count":0`) || code != http.StatusOK {
		t.Fatalf("an empty list: %d %s, want invites [] and count 0", code, a.Data)
	}
}

// The five routes against the real database (real session and permission lookups, the seeded permissions) with a
// fake SMS sender. It COMMITS; the users start with "InvRoute" and the cleanup removes everything they own.
func TestInviteRoutesEndToEnd(t *testing.T) {
	e := newInviteRouteEnv(t)
	phone := e.phone()
	body := `{"student_name":"Jane Wanjiru","phone":"` + phone + `","category_code":"b1"}`

	code, a, _ := e.do(t, "instructor", "POST", "/api/invites", body)
	var made struct {
		InviteID  int64  `json:"invite_id"`
		Link      string `json:"link"`
		ExpiresAt string `json:"expires_at"`
	}
	if err := json.Unmarshal(a.Data, &made); code != http.StatusCreated || !a.Success || err != nil || made.InviteID <= 0 ||
		!strings.HasPrefix(made.Link, "https://app.example.invalid/register?invite=") || made.ExpiresAt == "" {
		t.Fatalf("create: %d %s (%v), want 201 with invite_id, link and expires_at", code, a.Data, err)
	}
	invCode := strings.TrimPrefix(made.Link, "https://app.example.invalid/register?invite=")
	if sent := e.sent(); len(sent) != 1 || !strings.HasPrefix(sent[0], "+254"+phone[1:]+"|") || !strings.Contains(sent[0], made.Link) {
		t.Fatalf("SMS sent %v, want one to the student carrying the link", sent)
	}

	// The same phone and category again, by the same or another instructor: 409 invite_exists.
	for _, who := range []string{"instructor", "instructor2"} {
		if code, a, _ := e.do(t, who, "POST", "/api/invites", body); code != http.StatusConflict || a.Error != "invite_exists" {
			t.Errorf("%s repeat: %d %q, want 409 invite_exists", who, code, a.Error)
		}
	}
	// An instructor inviting their own account phone: 422 self_invite.
	var ownPhone string
	ownIntl := "+254" + e.phone()[1:]
	enc, _ := db.EncryptString(ownIntl)
	if _, err := e.conn.Exec(`UPDATE public.tbl_user SET phone = $2 WHERE usr_id = $1`, e.ids["instructor2"], enc); err != nil {
		t.Fatal(err)
	}
	ownPhone = "0" + ownIntl[4:]
	if code, a, _ := e.do(t, "instructor2", "POST", "/api/invites", `{"student_name":"Me Myself","phone":"`+ownPhone+`","category_code":"b1"}`); code != http.StatusUnprocessableEntity || a.Error != "self_invite" {
		t.Errorf("own phone: %d %q, want 422 self_invite", code, a.Error)
	}

	// The list: masked phone, no link or code, newest first.
	code, a, _ = e.do(t, "instructor", "GET", "/api/invites/mine", "")
	var list struct {
		Invites []struct {
			InviteID           int64  `json:"invite_id"`
			StudentPhoneMasked string `json:"student_phone_masked"`
			Status             string `json:"status"`
			CategoryCode       string `json:"category_code"`
		} `json:"invites"`
		Count int `json:"count"`
	}
	if err := json.Unmarshal(a.Data, &list); code != http.StatusOK || err != nil || list.Count != 1 || len(list.Invites) != 1 ||
		list.Invites[0].InviteID != made.InviteID || list.Invites[0].Status != "active" || list.Invites[0].CategoryCode != "b1" ||
		list.Invites[0].StudentPhoneMasked != phone[:4]+"***"+phone[len(phone)-3:] {
		t.Fatalf("my invites: %d %s (%v)", code, a.Data, err)
	}
	for _, leak := range []string{phone, phone[1:], invCode, `"link"`, `"student_phone"`} {
		if strings.Contains(string(a.Data), leak) {
			t.Fatalf("my invites leak %q: %s", leak, a.Data)
		}
	}
	// Another instructor sees none of it; the admin sees it with the instructor's name.
	if _, a, _ = e.do(t, "instructor2", "GET", "/api/invites/mine", ""); !strings.Contains(string(a.Data), `"count":0`) {
		t.Fatalf("another instructor's list: %s", a.Data)
	}
	code, a, _ = e.do(t, "admin", "GET", fmt.Sprintf("/api/invites?instructor_id=%d&status=active", e.ids["instructor"]), "")
	if code != http.StatusOK || !strings.Contains(string(a.Data), `"instructor_name":"InvRouteinstructor R"`) ||
		!strings.Contains(string(a.Data), fmt.Sprintf(`"instructor_id":%d`, e.ids["instructor"])) || strings.Contains(string(a.Data), phone[1:]) {
		t.Fatalf("staff list: %d %s", code, a.Data)
	}

	// The public check: no token, the first name and the category, never the phone.
	code, a, _ = call(t, e.r, "POST", "/api/invites/verify", "", fmt.Sprintf(`{"code":%q}`, invCode))
	var ver struct {
		StudentFirstName string `json:"student_first_name"`
		CategoryCode     string `json:"category_code"`
		CategoryLabel    string `json:"category_label"`
	}
	if err := json.Unmarshal(a.Data, &ver); code != http.StatusOK || err != nil || ver.StudentFirstName != "Jane" || ver.CategoryCode != "b1" || ver.CategoryLabel == "" ||
		strings.Contains(string(a.Data), phone[1:]) || strings.Contains(string(a.Data), "Wanjiru") {
		t.Fatalf("verify: %d %s (%v)", code, a.Data, err)
	}

	// Cancel: another instructor gets 404, the owner 200, then 409; the code stops verifying.
	path := fmt.Sprintf("/api/invites/%d/cancel", made.InviteID)
	if code, a, _ := e.do(t, "instructor2", "POST", path, ""); code != http.StatusNotFound || a.Error != "invite_not_found" {
		t.Fatalf("cancel by another instructor: %d %q, want 404 invite_not_found", code, a.Error)
	}
	code, a, _ = e.do(t, "instructor", "POST", path, "")
	var cancelled struct {
		InviteID int64  `json:"invite_id"`
		Status   string `json:"status"`
	}
	if err := json.Unmarshal(a.Data, &cancelled); code != http.StatusOK || err != nil || cancelled.InviteID != made.InviteID || cancelled.Status != "cancelled" {
		t.Fatalf("cancel: %d %s (%v)", code, a.Data, err)
	}
	if code, a, _ := e.do(t, "instructor", "POST", path, ""); code != http.StatusConflict || a.Error != "invite_not_active" {
		t.Fatalf("second cancel: %d %q, want 409 invite_not_active", code, a.Error)
	}
	if code, a, _ := call(t, e.r, "POST", "/api/invites/verify", "", fmt.Sprintf(`{"code":%q}`, invCode)); code != http.StatusNotFound || a.Error != "invite_invalid" {
		t.Fatalf("verify after cancel: %d %q, want 404 invite_invalid", code, a.Error)
	}
	if code, a, _ := e.do(t, "instructor", "GET", "/api/invites/mine?status=cancelled", ""); code != http.StatusOK || !strings.Contains(string(a.Data), `"count":1`) {
		t.Fatalf("cancelled list: %d %s", code, a.Data)
	}
}

// Every bad code is the same 404 invite_invalid through the public route, including well-formed codes that are
// unknown (these reach the database).
func TestVerifyInviteRouteBadCodesAreAllNotFound(t *testing.T) {
	e := newInviteRouteEnv(t)
	var first answer
	for i, bad := range []string{"", " ", "x", "ABCDEFGHJ0", "ABCDEFGHJKLMN", "abcdefghjk", "ABCDEFGHJK", "'; --", "ÄÄÄÄÄÄÄÄÄÄ"} {
		code, a, _ := call(t, e.r, "POST", "/api/invites/verify", "", fmt.Sprintf(`{"code":%q}`, bad))
		if code != http.StatusNotFound || a.Error != "invite_invalid" || a.Success {
			t.Fatalf("code %q: %d %q, want 404 invite_invalid", bad, code, a.Error)
		}
		if i == 0 {
			first = a
		} else if a.Message != first.Message {
			t.Fatalf("code %q answers %q, differs from %q", bad, a.Message, first.Message)
		}
	}
	// A missing or non-JSON body is a 400 from the binder, a missing code field is the same 404 as any bad code.
	if code, _, _ := call(t, e.r, "POST", "/api/invites/verify", "", `not json`); code != http.StatusBadRequest {
		t.Errorf("broken body: %d, want 400", code)
	}
	if code, a, _ := call(t, e.r, "POST", "/api/invites/verify", "", `{}`); code != http.StatusNotFound || a.Error != "invite_invalid" {
		t.Errorf("no code: %d %q, want 404 invite_invalid", code, a.Error)
	}
}
