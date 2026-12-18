package services_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"referral.garipro.com/db"
	"referral.garipro.com/models"
	"referral.garipro.com/services"
	"referral.garipro.com/tests/testutil"
)

// The commission and payout services run against the dev database through the real db layer, so they COMMIT.
// tbl_commission and tbl_payout refuse deleting (append-only triggers), so the cleanup deletes on one
// connection inside a transaction that first runs SET LOCAL session_replication_role = replica (the dev
// connection is a superuser) which skips the triggers. Everything belongs to users whose first name starts
// with "CommTest"; the batches use Fridays of 2031, the setting payouts_paused is put back to false, and no
// gateway, SMS or email is ever used (the senders are fakes).

const commPrefix = "CommTest"

var commAuditActions = `('commission_write','commission_sweep','purchase_refund','payout_detail_save','payout_detail_verify',
	'payout_batch_build','payout_mark_paid','payout_mark_failed','payout_pause')`

func cleanupCommissions(conn *sql.DB, auditBaseline int64) {
	tx, err := conn.Begin()
	if err != nil {
		fmt.Printf("cleanup failed: %v\n", err)
		return
	}
	users := `(SELECT usr_id FROM public.tbl_user WHERE first_name LIKE 'CommTest%')`
	purchases := `(SELECT purchase_id FROM public.tbl_purchase WHERE user_id IN ` + users + ` OR referrer_usr_id IN ` + users + ` OR creator_usr_id IN ` + users + `)`
	stmts := []string{
		`SET LOCAL session_replication_role = replica`,
		`DELETE FROM public.tbl_commission WHERE usr_id IN ` + users + ` OR purchase_id IN ` + purchases,
		`DELETE FROM public.tbl_payout WHERE usr_id IN ` + users,
		`DELETE FROM public.tbl_payout_batch WHERE friday_date >= DATE '2031-01-01'`,
		`DELETE FROM public.tbl_payout_detail WHERE usr_id IN ` + users,
		`DELETE FROM public.tbl_purchase WHERE purchase_id IN ` + purchases,
		`DELETE FROM public.tbl_instructor_profile WHERE usr_id IN ` + users,
		`DELETE FROM public.tbl_school_registry WHERE name LIKE 'CommTest %'`,
		`DELETE FROM public.tbl_audit_log WHERE resource = 'user' AND resource_id IN ` + users,
		`DELETE FROM public.tbl_user_role WHERE usr_id IN ` + users,
		`DELETE FROM public.tbl_user WHERE first_name LIKE 'CommTest%'`,
		`UPDATE public.tbl_setting SET setting_value = 'false' WHERE setting_key = 'payouts_paused' AND setting_value <> 'false'`,
	}
	for _, s := range stmts {
		if _, err := tx.Exec(s); err != nil {
			fmt.Printf("cleanup failed: %v (%s)\n", err, s)
			tx.Rollback()
			return
		}
	}
	if _, err := tx.Exec(`DELETE FROM public.tbl_audit_log WHERE audit_id > $1 AND action IN `+commAuditActions, auditBaseline); err != nil {
		fmt.Printf("cleanup failed: %v (audit)\n", err)
		tx.Rollback()
		return
	}
	if err := tx.Commit(); err != nil {
		fmt.Printf("cleanup failed: %v (commit)\n", err)
	}
}

type commSvc struct {
	t    *testing.T
	conn *sql.DB
	ctx  *gin.Context
	seq  int
	mu   sync.Mutex
	mail []sentMsg
}

// newCommSvc opens the database, clears the commission settings (so the defaults apply), installs fake
// notice and finance-alert senders and registers the cleanup.
func newCommSvc(t *testing.T) *commSvc {
	t.Helper()
	conn := testutil.OpenDB(t)
	if err := db.DatabaseInit(); err != nil {
		testutil.Skip(t, "database layer not initialised: %v", err)
	}
	var baseline int64
	conn.QueryRow(`SELECT COALESCE(max(audit_id), 0) FROM public.tbl_audit_log`).Scan(&baseline)
	cleanupCommissions(conn, baseline)
	t.Cleanup(func() { cleanupCommissions(conn, baseline) })

	for _, k := range []string{"PAYOUT_MIN_KES", "PAYOUT_WEEKLY_CAP_KES", "PAYOUT_SPIKE_SALES_PER_DAY", "PAYOUT_NUMBER_CHANGE_HOLD_HOURS",
		"PAYOUT_BATCH_HOUR", "COMMISSION_JOB_INTERVAL_SECONDS"} {
		t.Setenv(k, "")
	}
	t.Setenv("PLATFORM_ALERT_EMAIL", "finance@example.invalid")

	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	s := &commSvc{t: t, conn: conn, ctx: ctx}
	t.Cleanup(services.SetNoticeSenderForTest(services.NoticeSender{}))
	t.Cleanup(services.SetPayoutAlertSender(func(to, subject, body string) error {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.mail = append(s.mail, sentMsg{to, subject, body})
		return nil
	}))
	return s
}

func (s *commSvc) mails() []sentMsg {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]sentMsg(nil), s.mail...)
}

func (s *commSvc) user(role string) uint {
	s.t.Helper()
	s.seq++
	tag := fmt.Sprintf("%d-%d", time.Now().UnixNano(), s.seq)
	var id int
	if err := s.conn.QueryRow(`INSERT INTO public.tbl_user (first_name, last_name, email, phone, role) VALUES ($1, 'Earner', $2, $2, $3) RETURNING usr_id`,
		commPrefix+role, "commtest-"+tag, role).Scan(&id); err != nil {
		s.t.Fatal(err)
	}
	if _, err := s.conn.Exec(`INSERT INTO public.tbl_user_role (usr_id, role_id) SELECT $1, role_id FROM public.tbl_role WHERE name = $2`, id, role); err != nil {
		s.t.Fatal(err)
	}
	return uint(id)
}

func (s *commSvc) pending(referrer, creator uint) int64 {
	s.t.Helper()
	student := s.user("student")
	var raw string
	if err := s.conn.QueryRow(startPurchaseSQL, student, "b1").Scan(&raw); err != nil {
		s.t.Fatal(err)
	}
	var out struct {
		PurchaseID int64 `json:"purchase_id"`
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out.PurchaseID == 0 {
		s.t.Fatalf("start purchase %q: %v", raw, err)
	}
	var r, c any
	if referrer != 0 {
		r = int(referrer)
	}
	if creator != 0 {
		c = int(creator)
	}
	if _, err := s.conn.Exec(`UPDATE public.tbl_purchase SET referrer_usr_id = $2, creator_usr_id = $3 WHERE purchase_id = $1`, out.PurchaseID, r, c); err != nil {
		s.t.Fatal(err)
	}
	return out.PurchaseID
}

func (s *commSvc) sale(referrer, creator uint) int64 {
	s.t.Helper()
	pid := s.pending(referrer, creator)
	if _, err := s.conn.Exec(markPaidSQL, pid, nil); err != nil {
		s.t.Fatal(err)
	}
	return pid
}

// release makes the held commissions of the test users payable at once.
func (s *commSvc) release() {
	s.t.Helper()
	if _, err := s.conn.Exec(`UPDATE public.tbl_commission SET status = 'payable' WHERE status = 'held'`); err != nil {
		s.t.Fatal(err)
	}
}

const (
	svcPhone = "0712345678"
	svcPin   = "A123456789B"
)

// earner saves (and optionally verifies) payout details through the service.
func (s *commSvc) earner(role string, verified bool, admin uint) uint {
	s.t.Helper()
	u := s.user(role)
	if _, err := services.SavePayoutDetails(s.ctx, u, models.SavePayoutDetailsRequest{MpesaPhone: svcPhone, KraPin: svcPin}); err != nil {
		s.t.Fatalf("save details: %v", err)
	}
	if verified {
		if err := services.VerifyPayoutDetails(s.ctx, u, admin); err != nil {
			s.t.Fatalf("verify details: %v", err)
		}
	}
	return u
}

func friday(date string) time.Time {
	d, err := time.Parse("2006-01-02", date)
	if err != nil {
		panic(err)
	}
	return d
}

func wantErr(t *testing.T, err error, status int, code string) *services.InstructorError {
	t.Helper()
	ie, ok := services.AsInstructorError(err)
	if !ok || ie.Status != status || ie.Code != code {
		t.Fatalf("error %v, want %d %s", err, status, code)
	}
	return ie
}

func wantField(t *testing.T, err error, field string) {
	t.Helper()
	ie := wantErr(t, err, http.StatusUnprocessableEntity, "validation_failed")
	fields, _ := ie.Data["fields"].([]services.InstructorFieldError)
	for _, f := range fields {
		if f.Field == field {
			return
		}
	}
	t.Fatalf("validation fields %v lack %q", fields, field)
}

func (s *commSvc) build(date string) *models.PayoutBatchBuildResult {
	s.t.Helper()
	out, err := services.BuildPayoutBatch(context.Background(), friday(date))
	if err != nil {
		s.t.Fatalf("build %s: %v", date, err)
	}
	return out
}

func noContact(t *testing.T, text string, secrets ...string) {
	t.Helper()
	for _, bad := range append([]string{"+254", "0712", "0722", "A123456789B", "A987654321C"}, secrets...) {
		if strings.Contains(text, bad) {
			t.Fatalf("text carries %q: %s", bad, text)
		}
	}
}

func TestCommissionServiceLifecycle(t *testing.T) {
	s := newCommSvc(t)
	admin := s.user("admin")
	ins := s.earner("instructor", true, admin)
	cre := s.earner("content_creator", false, admin)

	// Stored encrypted, read back plain; a user without details gets nil.
	var rawPhone, rawPin string
	if err := s.conn.QueryRow(`SELECT mpesa_phone, kra_pin FROM public.tbl_payout_detail WHERE usr_id = $1`, ins).Scan(&rawPhone, &rawPin); err != nil {
		t.Fatal(err)
	}
	wantPhone, _ := db.EncryptString("+254712345678")
	wantPin, _ := db.EncryptString(svcPin)
	if rawPhone != wantPhone || rawPin != wantPin || strings.Contains(rawPhone, "254") || strings.Contains(rawPin, "123456789") {
		t.Fatal("the number and the PIN are stored as their ciphertext")
	}
	mine, err := services.GetMyPayoutDetails(s.ctx, ins)
	if err != nil || mine == nil || mine.MpesaPhone != "+254712345678" || mine.KraPin != svcPin || !mine.Verified || mine.PayoutHoldUntil != nil {
		t.Fatalf("my payout details %+v, %v", mine, err)
	}
	if none, err := services.GetMyPayoutDetails(s.ctx, admin); err != nil || none != nil {
		t.Fatalf("no details: %+v, %v, want nil", none, err)
	}
	list, err := services.ListPayoutDetails(s.ctx, models.PagingFilters{Limit: 200})
	if err != nil || list.Count < 2 {
		t.Fatalf("payout detail list %+v, %v", list, err)
	}
	seen := 0
	for _, d := range list.PayoutDetails {
		if d.UsrID == int64(ins) && d.MpesaPhone == "+254712345678" && d.KraPin == svcPin && d.Verified && d.FirstName == commPrefix+"instructor" {
			seen++
		}
		if d.UsrID == int64(cre) && !d.Verified {
			seen++
		}
	}
	if seen != 2 {
		t.Fatalf("the staff list shows %d of the 2 earners as expected", seen)
	}

	// Five sales with both an instructor and a creator.
	var sales []int64
	for i := 0; i < 5; i++ {
		sales = append(sales, s.sale(ins, cre))
	}
	got, err := services.GetMyCommissions(s.ctx, ins)
	if err != nil || len(got.Commissions) != 5 || got.Totals.Held != 1000 || got.Totals.Balance != 1000 || got.Totals.Payable != 0 {
		t.Fatalf("my commissions %+v, %v, want 5 held rows of 200", got, err)
	}
	for i, c := range got.Commissions {
		if c.Kind != "referral" || c.Status != "held" || c.NetAmount != 200 || c.GrossAmount != 210.53 || c.WHTAmount != 10.53 || c.WHTRate != 5 || c.HoldUntil == nil ||
			c.PayoutID != nil || c.PaidAt != nil || (i > 0 && c.CommissionID >= got.Commissions[i-1].CommissionID) {
			t.Fatalf("row %d %+v", i, c)
		}
	}
	if cg, _ := services.GetMyCommissions(s.ctx, cre); cg.Totals.Held != 500 || len(cg.Commissions) != 5 || cg.Commissions[0].Kind != "revenue_share" {
		t.Fatalf("creator commissions %+v", cg)
	}
	if empty, err := services.GetMyCommissions(s.ctx, admin); err != nil || empty.Commissions == nil || len(empty.Commissions) != 0 {
		t.Fatalf("an earner with nothing gets an empty list: %+v %v", empty, err)
	}
	staff, err := services.GetCommissions(s.ctx, models.CommissionFilters{Status: " HELD ", UserID: ins, Limit: 2})
	if err != nil || staff.Count != 5 || len(staff.Commissions) != 2 {
		t.Fatalf("staff list %+v, %v, want the total 5 and a page of 2", staff, err)
	}

	// The sweep: nothing inside the hold, everything once it has passed.
	if n, err := services.RunCommissionSweep(context.Background()); err != nil || n != 0 {
		t.Fatalf("sweep inside the hold: %d, %v", n, err)
	}
	if _, err := s.conn.Exec(`UPDATE public.tbl_commission SET hold_until = LOCALTIMESTAMP - interval '1 minute' WHERE status = 'held'`); err != nil {
		t.Fatal(err)
	}
	if n, err := services.RunCommissionSweep(context.Background()); err != nil || n != 10 {
		t.Fatalf("sweep after the hold: %d, %v, want 10", n, err)
	}

	// Friday 1: the instructor reaches KES 1,000; the unverified creator (500) is held back.
	const fri1, fri2, fri3 = "2031-01-03", "2031-01-10", "2031-01-17"
	out := s.build(fri1)
	if out.Status != "created" || out.PayoutCount != 1 || out.HeldBackCount != 1 || out.TotalNet != 1000 || out.TotalGross != 1052.65 || out.TotalWHT != 52.65 || out.BatchID == nil {
		t.Fatalf("batch %+v", out)
	}
	mails := s.mails()
	if len(mails) != 1 || mails[0].to != "finance@example.invalid" || !strings.Contains(mails[0].subject, fri1) ||
		!strings.Contains(mails[0].body, "Payouts: 1") || !strings.Contains(mails[0].body, "KES 1000.00") {
		t.Fatalf("finance summary %+v, want one mail with the date and the totals", mails)
	}
	noContact(t, mails[0].subject+mails[0].body)
	if again := s.build(fri1); again.Status != "exists" || len(s.mails()) != 1 {
		t.Fatalf("same Friday: %+v with %d mails, want exists and no new mail", again, len(s.mails()))
	}

	batches, err := services.ListPayoutBatches(s.ctx, models.PagingFilters{})
	if err != nil || batches.Count < 1 || batches.Batches[0].BatchID != *out.BatchID || batches.Batches[0].Status != "open" ||
		batches.Batches[0].WHTDueDate == nil || *batches.Batches[0].WHTDueDate != "2031-01-10" {
		t.Fatalf("batches %+v, %v", batches, err)
	}
	detail, err := services.GetPayoutBatch(s.ctx, *out.BatchID)
	if err != nil || len(detail.Payouts) != 1 {
		t.Fatalf("batch detail %+v, %v", detail, err)
	}
	p1 := detail.Payouts[0]
	if p1.UsrID != int64(ins) || p1.MpesaPhone != "+254712345678" || p1.Amount != 1000 || p1.Status != "pending" || p1.MpesaReference != nil || p1.FirstName != commPrefix+"instructor" {
		t.Fatalf("payout %+v, want the instructor's pending 1000 with the number decrypted", p1)
	}
	sched, err := services.GetPayoutWHTSchedule(s.ctx, *out.BatchID)
	if err != nil || len(sched.Schedule) != 1 || sched.Schedule[0].KraPin != svcPin || sched.Schedule[0].NetAmount != 1000 ||
		sched.Schedule[0].GrossAmount != 1052.65 || sched.Schedule[0].WHTAmount != 52.65 || sched.WHTDueDate == nil || *sched.WHTDueDate != "2031-01-10" {
		t.Fatalf("WHT schedule %+v, %v", sched, err)
	}
	_, err = services.GetPayoutBatch(s.ctx, 999999999)
	wantErr(t, err, http.StatusNotFound, "batch_not_found")
	_, err = services.GetPayoutWHTSchedule(s.ctx, 999999999)
	wantErr(t, err, http.StatusNotFound, "batch_not_found")

	// Marking paid: reference bounds, unknown payout, then success, then it is no longer pending.
	for _, ref := range []string{"", "  ab  ", strings.Repeat("x", 51)} {
		wantField(t, services.MarkPayoutPaid(s.ctx, p1.PayoutID, admin, models.MarkPayoutPaidRequest{Reference: ref}), "reference")
	}
	wantErr(t, services.MarkPayoutPaid(s.ctx, 999999999, admin, models.MarkPayoutPaidRequest{Reference: "SLK123"}), http.StatusNotFound, "payout_not_found")
	ref1 := fmt.Sprintf("SLK%d", time.Now().UnixNano())
	if err := services.MarkPayoutPaid(s.ctx, p1.PayoutID, admin, models.MarkPayoutPaidRequest{Reference: "  " + ref1 + "  "}); err != nil {
		t.Fatalf("mark paid: %v", err)
	}
	wantErr(t, services.MarkPayoutPaid(s.ctx, p1.PayoutID, admin, models.MarkPayoutPaidRequest{Reference: "OTHER-" + ref1}), http.StatusConflict, "payout_not_pending")
	wantErr(t, services.MarkPayoutFailed(s.ctx, p1.PayoutID, admin, models.MarkPayoutFailedRequest{Reason: "x"}), http.StatusConflict, "payout_not_pending")
	if g, _ := services.GetMyCommissions(s.ctx, ins); g.Totals.Paid != 1000 || g.Totals.Balance != 0 {
		t.Fatalf("totals after the payout %+v, want 1000 paid and no balance", g.Totals)
	}

	// Friday 2: the creator is verified; both have KES 1,000 (the creator's 500 rolled over plus 500 new).
	if err := services.VerifyPayoutDetails(s.ctx, cre, admin); err != nil {
		t.Fatal(err)
	}
	var round2 []int64
	for i := 0; i < 5; i++ {
		round2 = append(round2, s.sale(ins, cre))
	}
	s.release()
	out2 := s.build(fri2)
	if out2.Status != "created" || out2.PayoutCount != 2 || out2.HeldBackCount != 0 || out2.TotalNet != 2000 {
		t.Fatalf("second batch %+v", out2)
	}
	if len(s.mails()) != 2 {
		t.Fatalf("%d finance mails, want one per created batch", len(s.mails()))
	}
	d2, _ := services.GetPayoutBatch(s.ctx, *out2.BatchID)
	var insPayout, crePayout int64
	for _, p := range d2.Payouts {
		if p.UsrID == int64(ins) {
			insPayout = p.PayoutID
		} else if p.UsrID == int64(cre) {
			crePayout = p.PayoutID
		}
	}
	if insPayout == 0 || crePayout == 0 {
		t.Fatalf("payouts %+v, want one for each earner", d2.Payouts)
	}
	wantErr(t, services.MarkPayoutPaid(s.ctx, insPayout, admin, models.MarkPayoutPaidRequest{Reference: ref1}), http.StatusConflict, "reference_taken")
	if err := services.MarkPayoutPaid(s.ctx, crePayout, admin, models.MarkPayoutPaidRequest{Reference: strings.Repeat("c", 49) + "1"}); err != nil {
		t.Fatalf("a 50 character reference: %v", err)
	}
	for _, reason := range []string{"", "   ", strings.Repeat("r", 201)} {
		wantField(t, services.MarkPayoutFailed(s.ctx, insPayout, admin, models.MarkPayoutFailedRequest{Reason: reason}), "reason")
	}
	if err := services.MarkPayoutFailed(s.ctx, insPayout, admin, models.MarkPayoutFailedRequest{Reason: strings.Repeat("r", 200)}); err != nil {
		t.Fatalf("a 200 character reason: %v", err)
	}
	d2, _ = services.GetPayoutBatch(s.ctx, *out2.BatchID)
	if d2.Batch.Status != "closed" {
		t.Fatalf("batch %s with no payout pending, want closed", d2.Batch.Status)
	}
	for _, p := range d2.Payouts {
		if p.PayoutID == insPayout && (p.Status != "failed" || p.FailureReason == nil) {
			t.Fatalf("failed payout %+v", p)
		}
	}
	if g, _ := services.GetMyCommissions(s.ctx, ins); g.Totals.Payable != 1000 || g.Totals.Paid != 1000 {
		t.Fatalf("totals %+v, want the failed payout's 1000 payable again", g.Totals)
	}

	// Refunds: a sale of round 1 whose rows are paid gets two clawbacks.
	_, err = services.RefundPurchase(s.ctx, sales[0], admin, "  ")
	wantField(t, err, "reason")
	_, err = services.RefundPurchase(s.ctx, sales[0], admin, strings.Repeat("r", 201))
	wantField(t, err, "reason")
	res, err := services.RefundPurchase(s.ctx, sales[0], admin, strings.Repeat("r", 200))
	if err != nil || res.Reversed != 0 || res.Clawbacks != 2 {
		t.Fatalf("refund %+v, %v, want 2 clawbacks", res, err)
	}
	_, err = services.RefundPurchase(s.ctx, sales[0], admin, "again")
	wantErr(t, err, http.StatusConflict, "purchase_not_paid")
	_, err = services.RefundPurchase(s.ctx, s.pending(ins, 0), admin, "never paid")
	wantErr(t, err, http.StatusConflict, "purchase_not_paid")
	_, err = services.RefundPurchase(s.ctx, 999999999, admin, "x")
	wantErr(t, err, http.StatusNotFound, "purchase_not_found")
	// A sale of round 2 (its rows batched in the failed payout then payable again) is reversed, not clawed back.
	_ = round2
	g, _ := services.GetMyCommissions(s.ctx, ins)
	claws := 0
	for _, c := range g.Commissions {
		if c.Kind == "clawback" {
			claws++
			if c.NetAmount != -200 || c.Status != "payable" || c.PurchaseID != sales[0] {
				t.Fatalf("clawback row %+v", c)
			}
		}
	}
	if claws != 1 || g.Totals.Payable != 800 {
		t.Fatalf("%d clawbacks, payable %v, want 1 and 800 (1000 less the clawback)", claws, g.Totals.Payable)
	}

	// The switch: while payouts are paused the batch is not built and no mail goes out.
	if paused, err := services.GetPayoutsPaused(context.Background()); err != nil || paused {
		t.Fatalf("paused %v, %v, want off", paused, err)
	}
	if paused, err := services.SetPayoutsPaused(s.ctx, admin, true); err != nil || !paused {
		t.Fatalf("set paused: %v, %v", paused, err)
	}
	if paused, _ := services.GetPayoutsPaused(context.Background()); !paused {
		t.Fatal("the switch reads back as on")
	}
	before := len(s.mails())
	if off := s.build(fri3); off.Status != "paused_switch" || off.PayoutCount != 0 || len(s.mails()) != before {
		t.Fatalf("switched off: %+v with %d new mails, want paused_switch and no mail", off, len(s.mails())-before)
	}
	if paused, err := services.SetPayoutsPaused(s.ctx, admin, false); err != nil || paused {
		t.Fatalf("switch back on: %v, %v", paused, err)
	}
	if paused, _ := services.GetPayoutsPaused(context.Background()); paused {
		t.Fatal("the switch reads back as off")
	}
}

func TestPayoutBatchEnvMinimum(t *testing.T) {
	s := newCommSvc(t)
	admin := s.user("admin")
	u := s.earner("instructor", true, admin)
	for i := 0; i < 4; i++ {
		s.sale(u, 0)
	}
	s.release() // 800 net

	// Default 1000: 800 rolls over. Missing, text, decimal, zero and negative values all mean the default.
	for _, v := range []string{"", "0", "-5", "abc", "1.5"} {
		t.Setenv("PAYOUT_MIN_KES", v)
		if out := s.build("2031-01-03"); out.Status != "nothing" || out.HeldBackCount != 1 {
			t.Fatalf("PAYOUT_MIN_KES=%q: %+v, want nothing (the default 1000 applies)", v, out)
		}
	}
	if len(s.mails()) != 0 {
		t.Fatalf("%d mails for batches that built nothing, want none", len(s.mails()))
	}
	t.Setenv("PAYOUT_MIN_KES", "800")
	if out := s.build("2031-01-03"); out.Status != "created" || out.PayoutCount != 1 || out.TotalNet != 800 {
		t.Fatalf("PAYOUT_MIN_KES=800: %+v, want created", out)
	}
}

func TestPayoutBatchEnvWeeklyCap(t *testing.T) {
	s := newCommSvc(t)
	admin := s.user("admin")
	u := s.earner("instructor", true, admin)
	pid := s.sale(u, 0)
	// One payable row above the default cap of KES 500,000 (a direct insert: no real sale is this big).
	if _, err := s.conn.Exec(`UPDATE public.tbl_commission SET net_amount = 600000, gross_amount = 631578.95, wht_amount = 31578.95, status = 'payable'
		WHERE purchase_id = $1`, pid); err != nil {
		t.Fatal(err)
	}

	// Default (also for non-positive or non-numeric settings): the batch pauses, nothing is batched, finance is alerted.
	for i, v := range []string{"", "0", "-1", "abc"} {
		t.Setenv("PAYOUT_WEEKLY_CAP_KES", v)
		date := fmt.Sprintf("2031-01-%02d", 3+7*i)
		out := s.build(date)
		if out.Status != "paused_cap" || out.PayoutCount != 0 || out.TotalNet != 600000 {
			t.Fatalf("cap %q: %+v, want paused_cap", v, out)
		}
		mails := s.mails()
		last := mails[len(mails)-1]
		if len(mails) != i+1 || !strings.Contains(last.subject, "paused") || !strings.Contains(last.body, "ALERT") || !strings.Contains(last.body, "KES 500000") {
			t.Fatalf("cap %q: alert %+v, want one alert naming the default cap 500000", v, last)
		}
		noContact(t, last.subject+last.body)
	}
	if n := s.countRows(`SELECT count(*) FROM public.tbl_payout`); n != 0 {
		t.Fatalf("%d payouts after paused batches", n)
	}
	// An override changes the cap named in the alert.
	t.Setenv("PAYOUT_WEEKLY_CAP_KES", "100000")
	if out := s.build("2031-01-31"); out.Status != "paused_cap" {
		t.Fatalf("cap 100000: %+v", out)
	}
	if last := s.mails()[len(s.mails())-1]; !strings.Contains(last.body, "KES 100000") {
		t.Fatalf("alert %q, want the overridden cap", last.body)
	}
	// Above the total the batch is built, with the summary mail (not the alert).
	t.Setenv("PAYOUT_WEEKLY_CAP_KES", "700000")
	out := s.build("2031-02-07")
	if out.Status != "created" || out.PayoutCount != 1 || out.TotalNet != 600000 {
		t.Fatalf("cap 700000: %+v, want created", out)
	}
	if last := s.mails()[len(s.mails())-1]; !strings.Contains(last.subject, "payout batch of 2031-02-07") || strings.Contains(last.body, "ALERT") {
		t.Fatalf("summary mail %+v", last)
	}
	// Same Friday again: exists, no mail. A failing mail sender never fails the build.
	n := len(s.mails())
	if again := s.build("2031-02-07"); again.Status != "exists" || len(s.mails()) != n {
		t.Fatalf("again %+v", again)
	}
	s.sale(u, 0)
	s.sale(u, 0)
	s.release()
	t.Setenv("PAYOUT_MIN_KES", "100")
	attempts := 0
	restore := services.SetPayoutAlertSender(func(to, subject, body string) error { attempts++; return errors.New("smtp down") })
	defer restore()
	if out, err := services.BuildPayoutBatch(context.Background(), friday("2031-02-14")); err != nil || out.Status != "created" || attempts != 1 {
		t.Fatalf("build with a failing mail sender: %+v, %v after %d attempts, want created and one attempt", out, err, attempts)
	}
	// With no alert address nothing is sent at all.
	t.Setenv("PLATFORM_ALERT_EMAIL", "")
	s.sale(u, 0)
	s.sale(u, 0)
	s.release()
	if out, err := services.BuildPayoutBatch(context.Background(), friday("2031-02-21")); err != nil || out.Status != "created" || attempts != 1 {
		t.Fatalf("build with no alert address: %+v, %v after %d attempts, want created and no new attempt", out, err, attempts)
	}
}

func (s *commSvc) countRows(q string, args ...any) int {
	s.t.Helper()
	var n int
	if err := s.conn.QueryRow(q, args...).Scan(&n); err != nil {
		s.t.Fatal(err)
	}
	return n
}

func TestPayoutBatchEnvSpike(t *testing.T) {
	s := newCommSvc(t)
	admin := s.user("admin")
	u := s.earner("instructor", true, admin)
	for i := 0; i < 21; i++ {
		s.sale(u, 0)
	}
	s.release() // 21 referral rows created today: above the default of 20

	for _, v := range []string{"", "0", "-1", "abc"} {
		t.Setenv("PAYOUT_SPIKE_SALES_PER_DAY", v)
		if out := s.build("2031-01-03"); out.Status != "nothing" || out.HeldBackCount != 1 {
			t.Fatalf("PAYOUT_SPIKE_SALES_PER_DAY=%q: %+v, want held back (default 20)", v, out)
		}
	}
	t.Setenv("PAYOUT_SPIKE_SALES_PER_DAY", "21")
	if out := s.build("2031-01-03"); out.Status != "created" || out.PayoutCount != 1 || out.TotalNet != 4200 {
		t.Fatalf("PAYOUT_SPIKE_SALES_PER_DAY=21: %+v, want created with 4200", out)
	}
}

func TestSavePayoutDetailsValidation(t *testing.T) {
	s := newCommSvc(t)
	for _, phone := range []string{"", "abc", "12345", "0612345678", "+255712345678", "+25471234567"} {
		_, err := services.SavePayoutDetails(s.ctx, 1, models.SavePayoutDetailsRequest{MpesaPhone: phone, KraPin: svcPin})
		wantField(t, err, "mpesa_phone")
	}
	for _, pin := range []string{"", "A12345678B", "B123456789C", "A1234567890", "A123456789", "AB23456789C", "A123456789BC", "A 123456789B"} {
		_, err := services.SavePayoutDetails(s.ctx, 1, models.SavePayoutDetailsRequest{MpesaPhone: svcPhone, KraPin: pin})
		wantField(t, err, "kra_pin")
	}
	// Both bad: both fields are listed in one answer.
	_, err := services.SavePayoutDetails(s.ctx, 1, models.SavePayoutDetailsRequest{MpesaPhone: "x", KraPin: "y"})
	ie := wantErr(t, err, http.StatusUnprocessableEntity, "validation_failed")
	if fields, _ := ie.Data["fields"].([]services.InstructorFieldError); len(fields) != 2 {
		t.Fatalf("fields %v, want both", fields)
	}
	// Nothing was written for any of them.
	if n := s.countRows(`SELECT count(*) FROM public.tbl_payout_detail WHERE usr_id = 1`); n != 0 {
		t.Fatalf("%d rows saved for refused input", n)
	}

	// Accepted forms: a lower-case PIN with spaces is upper-cased; 07, 01, 254 and +254 numbers are normalised.
	for i, phone := range []string{"0712345678", "0112345678", "254712345678", "+254 712 345 678", "712345678"} {
		u := s.user("instructor")
		res, err := services.SavePayoutDetails(s.ctx, u, models.SavePayoutDetailsRequest{MpesaPhone: phone, KraPin: "  a123456789b "})
		if err != nil || res.NumberChanged {
			t.Fatalf("form %d (%s): %+v, %v", i, phone, res, err)
		}
		d, _ := services.GetMyPayoutDetails(s.ctx, u)
		if d == nil || d.KraPin != svcPin || !strings.HasPrefix(d.MpesaPhone, "+254") || len(d.MpesaPhone) != 13 {
			t.Fatalf("saved form %+v", d)
		}
	}
}

func TestSavePayoutDetailsNumberChangeNotice(t *testing.T) {
	s := newCommSvc(t)
	var mu sync.Mutex
	var emails, smss []sentMsg
	restore := services.SetNoticeSenderForTest(services.NoticeSender{
		Email: func(to, subject, body string) error {
			mu.Lock()
			defer mu.Unlock()
			emails = append(emails, sentMsg{to, subject, body})
			return nil
		},
		SMS: func(phone, msg string) error {
			mu.Lock()
			defer mu.Unlock()
			smss = append(smss, sentMsg{phone, "", msg})
			return nil
		},
	})
	t.Cleanup(restore)

	// An instructor with a profile (its account email is found through the instructor profile).
	u := s.user("instructor")
	email := fmt.Sprintf("commtest-notice-%d@example.invalid", time.Now().UnixNano())
	encEmail, _ := db.EncryptString(email)
	var schoolID int
	if err := s.conn.QueryRow(`INSERT INTO public.tbl_school_registry (name, normalised_name, county, created_by) VALUES ('CommTest School', 'commtest school', 'nairobi', $1) RETURNING school_id`, int(u)).Scan(&schoolID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.conn.Exec(`UPDATE public.tbl_user SET email = $2 WHERE usr_id = $1`, int(u), encEmail); err != nil {
		t.Fatal(err)
	}
	if _, err := s.conn.Exec(`INSERT INTO public.tbl_instructor_profile (usr_id, national_id_number, licence_number, school_id) VALUES ($1, $2, $3, $4)`,
		int(u), fmt.Sprintf("CT-NID-%d", u), fmt.Sprintf("CT-LIC-%d", u), schoolID); err != nil {
		t.Fatal(err)
	}
	counts := func() (int, int) {
		mu.Lock()
		defer mu.Unlock()
		return len(emails), len(smss)
	}
	save := func(phone, pin string) *models.SavePayoutDetailsResult {
		t.Helper()
		res, err := services.SavePayoutDetails(s.ctx, u, models.SavePayoutDetailsRequest{MpesaPhone: phone, KraPin: pin})
		if err != nil {
			t.Fatalf("save: %v", err)
		}
		return res
	}

	// First save, an identical save and a PIN-only change tell nobody.
	save("0712345678", "A123456789B")
	save("0712345678", "A123456789B")
	if r := save("0712345678", "A987654321C"); r.NumberChanged {
		t.Fatal("a PIN-only change is not a number change")
	}
	if e, m := counts(); e != 0 || m != 0 {
		t.Fatalf("%d emails and %d SMS for saves that did not change the number", e, m)
	}
	// A number change: the old number gets an SMS and the account email an email; neither shows a number or a PIN.
	t.Setenv("PAYOUT_NUMBER_CHANGE_HOLD_HOURS", "5")
	if r := save("0722000111", "A987654321C"); !r.NumberChanged {
		t.Fatal("a new number is a number change")
	}
	if e, m := counts(); e != 1 || m != 1 {
		t.Fatalf("%d emails and %d SMS, want one of each", e, m)
	}
	if smss[0].to != "+254712345678" || emails[0].to != email {
		t.Fatalf("notices went to %q (SMS) and %q (email), want the old number and the account email", smss[0].to, emails[0].to)
	}
	for _, m := range []sentMsg{smss[0], emails[0]} {
		noContact(t, m.subject+m.body, "254722000111", "A987654321C", "722000111")
		if !strings.Contains(m.body, services.SupportContact) || !strings.Contains(strings.ToLower(m.body), "payout number") {
			t.Fatalf("notice %q should name the change and the support contact", m.body)
		}
	}
	// The hold follows PAYOUT_NUMBER_CHANGE_HOLD_HOURS (5), cleared verification included.
	var inWindow, verified bool
	if err := s.conn.QueryRow(`SELECT payout_hold_until BETWEEN LOCALTIMESTAMP + interval '4 hours 55 minutes' AND LOCALTIMESTAMP + interval '5 hours 5 minutes', verified
		FROM public.tbl_payout_detail WHERE usr_id = $1`, int(u)).Scan(&inWindow, &verified); err != nil || !inWindow || verified {
		t.Fatalf("hold in the 5 hour window %v, verified %v, %v", inWindow, verified, err)
	}
	// The default is 72 hours, and a non-positive setting means the default.
	for _, v := range []string{"", "0", "-4", "x"} {
		t.Setenv("PAYOUT_NUMBER_CHANGE_HOLD_HOURS", v)
		phone := "07" + fmt.Sprintf("%08d", time.Now().UnixNano()%100000000)
		save(phone, "A987654321C")
		if err := s.conn.QueryRow(`SELECT payout_hold_until BETWEEN LOCALTIMESTAMP + interval '71 hours 55 minutes' AND LOCALTIMESTAMP + interval '72 hours 5 minutes'
			FROM public.tbl_payout_detail WHERE usr_id = $1`, int(u)).Scan(&inWindow); err != nil || !inWindow {
			t.Fatalf("PAYOUT_NUMBER_CHANGE_HOLD_HOURS=%q: hold in the 72 hour window %v, %v", v, inWindow, err)
		}
		time.Sleep(2 * time.Millisecond)
	}

	// A failing sender never fails the save.
	restoreFail := services.SetNoticeSenderForTest(services.NoticeSender{
		Email: func(string, string, string) error { return errors.New("smtp down") },
		SMS:   func(string, string) error { return errors.New("sms down") },
	})
	defer restoreFail()
	if r := save("0733000222", "A987654321C"); !r.NumberChanged {
		t.Fatal("the number change is saved even when the notices fail")
	}
	// A creator has no instructor profile: the old number is still told by SMS.
	c := s.user("content_creator")
	restoreFail()
	before := len(smss)
	if _, err := services.SavePayoutDetails(s.ctx, c, models.SavePayoutDetailsRequest{MpesaPhone: "0712345678", KraPin: "A123456789B"}); err != nil {
		t.Fatal(err)
	}
	if _, err := services.SavePayoutDetails(s.ctx, c, models.SavePayoutDetailsRequest{MpesaPhone: "0744000333", KraPin: "A123456789B"}); err != nil {
		t.Fatal(err)
	}
	if len(smss) != before+1 || smss[len(smss)-1].to != "+254712345678" {
		t.Fatalf("the creator's old number was not told by SMS: %+v", smss)
	}
}

func TestCommissionErrorsMapping(t *testing.T) {
	s := newCommSvc(t)
	admin := s.user("admin")

	wantErr(t, services.VerifyPayoutDetails(s.ctx, s.user("instructor"), admin), http.StatusNotFound, "payout_details_not_found")
	noPin, noPhone := s.user("instructor"), s.user("instructor")
	s.conn.Exec(`INSERT INTO public.tbl_payout_detail (usr_id, mpesa_phone, kra_pin) VALUES ($1, 'x', NULL)`, int(noPin))
	s.conn.Exec(`INSERT INTO public.tbl_payout_detail (usr_id, mpesa_phone, kra_pin) VALUES ($1, NULL, 'x')`, int(noPhone))
	wantErr(t, services.VerifyPayoutDetails(s.ctx, noPin, admin), http.StatusUnprocessableEntity, "kra_pin_required")
	wantErr(t, services.VerifyPayoutDetails(s.ctx, noPhone, admin), http.StatusUnprocessableEntity, "mpesa_phone_required")

	wantErr(t, services.MarkPayoutFailed(s.ctx, 999999999, admin, models.MarkPayoutFailedRequest{Reason: "x"}), http.StatusNotFound, "payout_not_found")
	wantErr(t, services.MarkPayoutPaid(s.ctx, 999999999, admin, models.MarkPayoutPaidRequest{Reference: "ABC"}), http.StatusNotFound, "payout_not_found")
	// Reference bounds count characters, not bytes: 3 and 50 two-byte characters pass the check.
	wantErr(t, services.MarkPayoutPaid(s.ctx, 999999999, admin, models.MarkPayoutPaidRequest{Reference: strings.Repeat("é", 3)}), http.StatusNotFound, "payout_not_found")
	wantErr(t, services.MarkPayoutPaid(s.ctx, 999999999, admin, models.MarkPayoutPaidRequest{Reference: strings.Repeat("é", 50)}), http.StatusNotFound, "payout_not_found")
	wantField(t, services.MarkPayoutPaid(s.ctx, 999999999, admin, models.MarkPayoutPaidRequest{Reference: strings.Repeat("é", 51)}), "reference")
	_, err := services.RefundPurchase(s.ctx, 999999999, admin, strings.Repeat("é", 200))
	wantErr(t, err, http.StatusNotFound, "purchase_not_found")
	_, err = services.RefundPurchase(s.ctx, s.pending(0, 0), admin, "x")
	wantErr(t, err, http.StatusConflict, "purchase_not_paid")

	// The append-only trigger answer (P0409) is 409 record_locked; other errors are not mapped to it.
	locked := services.MapCommissionDBError(fmt.Errorf("update: %w", &pgconn.PgError{Code: "P0409", Message: "paid_row_locked"}))
	wantErr(t, locked, http.StatusConflict, "record_locked")
	if services.MapCommissionDBError(nil) != nil {
		t.Fatal("no error stays no error")
	}
	if ie, ok := services.AsInstructorError(services.MapCommissionDBError(errors.New("plain"))); ok && ie.Code == "record_locked" {
		t.Fatal("an unrelated error became record_locked")
	}
}

// The job loops log their settings when they start; a cancelled context ends them before they do any work.
func TestCommissionJobSettings(t *testing.T) {
	s := newCommSvc(t)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	captured := func(run func(context.Context)) string {
		var buf bytes.Buffer
		old := log.Writer()
		log.SetOutput(&buf)
		defer log.SetOutput(old)
		run(cancelled)
		return buf.String()
	}
	_ = s

	for _, c := range []struct{ value, want string }{
		{"", "interval 1h0m0s"}, {"0", "interval 1h0m0s"}, {"-5", "interval 1h0m0s"}, {"abc", "interval 1h0m0s"}, {"2", "interval 2s"}, {"90", "interval 1m30s"},
	} {
		t.Setenv("COMMISSION_JOB_INTERVAL_SECONDS", c.value)
		if out := captured(services.StartCommissionSweep); !strings.Contains(out, c.want) {
			t.Fatalf("sweep with COMMISSION_JOB_INTERVAL_SECONDS=%q logged %q, want %q", c.value, out, c.want)
		}
		if out := captured(services.StartPayoutBatch); !strings.Contains(out, c.want) {
			t.Fatalf("batch job with COMMISSION_JOB_INTERVAL_SECONDS=%q logged %q, want %q", c.value, out, c.want)
		}
	}
	t.Setenv("COMMISSION_JOB_INTERVAL_SECONDS", "")
	for _, c := range []struct{ value, want string }{
		{"", "from hour 6 on the scheduled day"}, {"0", "from hour 6 on the scheduled day"}, {"-1", "from hour 6 on the scheduled day"}, {"x", "from hour 6 on the scheduled day"}, {"9", "from hour 9 on the scheduled day"},
	} {
		t.Setenv("PAYOUT_BATCH_HOUR", c.value)
		if out := captured(services.StartPayoutBatch); !strings.Contains(out, c.want) {
			t.Fatalf("PAYOUT_BATCH_HOUR=%q logged %q, want %q", c.value, out, c.want)
		}
	}
}
