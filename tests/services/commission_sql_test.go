package services_test

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"referral.garipro.com/tests/testutil"
)

// The commission and payout procedures run on the dev database inside a rolled-back transaction (the
// append-only triggers refuse deleting a commission or payout row, so nothing here is ever committed). The
// seeded rates (commission 200 and 100, WHT 5 percent, hold 7 days) are read as they are. Inside one
// transaction LOCALTIMESTAMP is constant, so the hold checks are exact.

const (
	commFriday     = "2031-01-03"
	commNextFriday = "2031-01-10"
	commThirdFri   = "2031-01-17"

	refundSQL      = `CALL public.spo_purchase_refund($1::bigint, $2::text, $3::integer, NULL)`
	commissionSQL  = `CALL public.spo_commission_write_for_purchase($1::bigint)`
	sweepSQL       = `CALL public.spo_commission_sweep(NULL)`
	saveDetailSQL  = `CALL public.spo_payout_detail_save($1::integer, $2::text, $3::text, $4::integer, NULL)`
	verifyDetail   = `CALL public.spo_payout_detail_verify($1::integer, $2::integer, NULL)`
	buildBatchSQL  = `CALL public.spo_payout_batch_build($1::text::date, $2::integer, $3::integer, $4::integer, NULL)`
	markPaidPayout = `CALL public.spo_payout_mark_paid($1::bigint, $2::text, $3::integer, NULL)`
	markFailedPay  = `CALL public.spo_payout_mark_failed($1::bigint, $2::text, $3::integer, NULL)`
	setSettingSQL  = `CALL public.spo_setting_set($1::text, $2::text, $3::integer)`
	earlierThanNow = `LOCALTIMESTAMP - interval '1 minute'`
)

var commSeq int64

type commEnv struct {
	t     *testing.T
	f     *testutil.Tx
	admin int
}

func newCommEnv(t *testing.T) *commEnv {
	t.Helper()
	f := testutil.NewTx(t)
	e := &commEnv{t: t, f: f}
	e.admin = e.user("admin")
	return e
}

func (e *commEnv) user(role string) int {
	e.t.Helper()
	return e.f.NewUser(role, fmt.Sprintf("comm-%d-%d", time.Now().UnixNano(), atomic.AddInt64(&commSeq, 1)), true)
}

func nullable(id int) any {
	if id == 0 {
		return nil
	}
	return id
}

// sale makes a paid purchase of a new student with the given referrer and creator (0 for none).
func (e *commEnv) sale(referrer, creator int) int64 {
	e.t.Helper()
	pid := e.pending(referrer, creator)
	e.f.Exec(markPaidSQL, pid, nil)
	return pid
}

// pending makes a pending purchase of a new student with the given attribution.
func (e *commEnv) pending(referrer, creator int) int64 {
	e.t.Helper()
	student := e.user("student")
	pid, _ := startPurchaseRow(e.f, student, "b1")
	e.f.Exec(`UPDATE public.tbl_purchase SET referrer_usr_id = $2, creator_usr_id = $3 WHERE purchase_id = $1`,
		pid, nullable(referrer), nullable(creator))
	return pid
}

func (e *commEnv) call(query string, args ...any) map[string]any {
	e.t.Helper()
	raw := e.f.StrRow(query, args...)
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		e.t.Fatalf("answer %q of %s: %v", raw, query, err)
	}
	return m
}

type commRow struct {
	ID       int64
	Usr      int
	Role     string
	Kind     string
	Status   string
	Net      string
	Gross    string
	WHT      string
	Rate     string
	PayoutID sql.NullInt64
	Reverses sql.NullInt64
}

func (e *commEnv) rowsOf(where string, args ...any) []commRow {
	e.t.Helper()
	rows, err := e.f.Tx.QueryContext(e.f.Ctx, `SELECT commission_id, usr_id, earner_role, kind, status, net_amount::text, gross_amount::text,
		wht_amount::text, wht_rate::text, payout_id, reverses_commission_id FROM public.tbl_commission WHERE `+where+` ORDER BY commission_id`, args...)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []commRow
	for rows.Next() {
		var r commRow
		if err := rows.Scan(&r.ID, &r.Usr, &r.Role, &r.Kind, &r.Status, &r.Net, &r.Gross, &r.WHT, &r.Rate, &r.PayoutID, &r.Reverses); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

func (e *commEnv) ofPurchase(pid int64) map[string]commRow {
	e.t.Helper()
	out := map[string]commRow{}
	for _, r := range e.rowsOf(`purchase_id = $1`, pid) {
		if _, dup := out[r.Kind]; dup && r.Kind != "clawback" {
			e.t.Fatalf("purchase %d has two %s rows", pid, r.Kind)
		}
		out[r.Kind] = r
	}
	return out
}

func (e *commEnv) count(where string, args ...any) int {
	e.t.Helper()
	return e.f.IntRow(`SELECT count(*) FROM public.tbl_commission WHERE `+where, args...)
}

// details saves an earner's payout details (phone and PIN are opaque text to the database) and verifies them.
func (e *commEnv) details(usr int, verified bool) {
	e.t.Helper()
	if r := e.call(saveDetailSQL, usr, fmt.Sprintf("ENC-PHONE-%d", usr), fmt.Sprintf("ENC-PIN-%d", usr), 72); r["ok"] != true {
		e.t.Fatalf("save details: %v", r)
	}
	if verified {
		if r := e.call(verifyDetail, usr, e.admin); r["ok"] != true {
			e.t.Fatalf("verify details: %v", r)
		}
	}
}

// release makes every held commission payable (as the sweep does once the hold has passed).
func (e *commEnv) release() {
	e.t.Helper()
	e.f.Exec(`UPDATE public.tbl_commission SET status = 'payable' WHERE status = 'held'`)
}

type buildOut struct {
	Status        string
	BatchID       int64
	PayoutCount   int
	HeldBackCount int
	TotalNet      float64
	TotalGross    float64
	TotalWHT      float64
}

func (e *commEnv) build(friday string, minAmount, cap, spike int) buildOut {
	e.t.Helper()
	m := e.call(buildBatchSQL, friday, minAmount, cap, spike)
	out := buildOut{Status: m["status"].(string), PayoutCount: int(m["payout_count"].(float64)), HeldBackCount: int(m["held_back_count"].(float64)),
		TotalNet: m["total_net"].(float64), TotalGross: m["total_gross"].(float64), TotalWHT: m["total_wht"].(float64)}
	if id, ok := m["batch_id"].(float64); ok {
		out.BatchID = int64(id)
	}
	return out
}

func (e *commEnv) payoutOf(batch int64, usr int) (id int64, amount, gross, wht, status, phone string) {
	e.t.Helper()
	if err := e.f.Tx.QueryRowContext(e.f.Ctx, `SELECT payout_id, amount::text, gross_amount::text, wht_amount::text, status, mpesa_phone
		FROM public.tbl_payout WHERE batch_id = $1 AND usr_id = $2`, batch, usr).Scan(&id, &amount, &gross, &wht, &status, &phone); err != nil {
		e.t.Fatalf("payout of user %d in batch %d: %v", usr, batch, err)
	}
	return
}

func TestCommissionWHTMathsAndRows(t *testing.T) {
	e := newCommEnv(t)
	instructor, creator := e.user("instructor"), e.user("content_creator")
	pid := e.sale(instructor, creator)
	rows := e.ofPurchase(pid)
	if len(rows) != 2 {
		t.Fatalf("%d commission rows, want a referral and a revenue_share row", len(rows))
	}
	ref, rev := rows["referral"], rows["revenue_share"]
	if ref.Usr != instructor || ref.Role != "instructor" || ref.Status != "held" || ref.Net != "200.00" || ref.Gross != "210.53" || ref.WHT != "10.53" || ref.Rate != "5.00" {
		t.Fatalf("referral row %+v, want net 200.00, gross 210.53, WHT 10.53 at 5.00, held", ref)
	}
	if rev.Usr != creator || rev.Role != "content_creator" || rev.Status != "held" || rev.Net != "100.00" || rev.Gross != "105.26" || rev.WHT != "5.26" || rev.Rate != "5.00" {
		t.Fatalf("revenue_share row %+v, want net 100.00, gross 105.26, WHT 5.26 at 5.00, held", rev)
	}
	// Seven day hold from the payment time.
	if !e.f.BoolRow(`SELECT bool_and(c.hold_until = p.paid_at + interval '7 days') FROM public.tbl_commission c
		JOIN public.tbl_purchase p ON p.purchase_id = c.purchase_id WHERE c.purchase_id = $1`, pid) {
		t.Fatal("hold_until is the payment time plus 7 days on both rows")
	}
	// The write is audited with a count only.
	if d := e.f.StrRow(`SELECT details::text FROM public.tbl_audit_log WHERE action = 'commission_write' AND resource = 'purchase' AND resource_id = $1`, pid); d != `{"rows": 2}` {
		t.Fatalf("commission_write audit details %s, want only the row count", d)
	}

	// A repeat mark_paid, or the write procedure itself, writes nothing more.
	e.f.Exec(markPaidSQL, pid, nil)
	e.f.Exec(commissionSQL, pid)
	e.f.Exec(commissionSQL, pid)
	if n := e.count(`purchase_id = $1`, pid); n != 2 {
		t.Fatalf("%d rows after repeats, want 2", n)
	}
}

func TestCommissionWriteCases(t *testing.T) {
	e := newCommEnv(t)
	instructor, creator := e.user("instructor"), e.user("content_creator")

	none := e.sale(0, 0)
	if n := e.count(`purchase_id = $1`, none); n != 0 {
		t.Fatalf("a purchase without referrer or creator wrote %d rows", n)
	}
	refOnly := e.ofPurchase(e.sale(instructor, 0))
	if len(refOnly) != 1 || refOnly["referral"].Net != "200.00" {
		t.Fatalf("referrer-only rows %+v, want one referral row", refOnly)
	}
	creOnly := e.ofPurchase(e.sale(0, creator))
	if len(creOnly) != 1 || creOnly["revenue_share"].Net != "100.00" || creOnly["revenue_share"].Usr != creator {
		t.Fatalf("creator-only rows %+v, want one revenue_share row", creOnly)
	}
	// A purchase that is not paid writes nothing, even when the procedure is called.
	pending := e.pending(instructor, creator)
	e.f.Exec(commissionSQL, pending)
	if n := e.count(`purchase_id = $1`, pending); n != 0 {
		t.Fatalf("a pending purchase wrote %d rows", n)
	}
	e.f.Exec(commissionSQL, int64(-1)) // an unknown id is ignored
	// Paying it now writes the rows once.
	e.f.Exec(markPaidSQL, pending, nil)
	if n := e.count(`purchase_id = $1`, pending); n != 2 {
		t.Fatalf("%d rows after the payment, want 2", n)
	}
	// A failed purchase never pays out a commission.
	failed := e.pending(instructor, creator)
	e.f.Exec(markFailedSQL, failed)
	e.f.Exec(markPaidSQL, failed, nil)
	if n := e.count(`purchase_id = $1`, failed); n != 0 {
		t.Fatalf("a failed purchase wrote %d rows", n)
	}
}

func TestCommissionSweep(t *testing.T) {
	e := newCommEnv(t)
	instructor := e.user("instructor")
	pid := e.sale(instructor, 0)
	status := func() string {
		return e.f.StrRow(`SELECT status FROM public.tbl_commission WHERE purchase_id = $1`, pid)
	}

	if n := e.f.IntRow(sweepSQL); n != 0 || status() != "held" {
		t.Fatalf("sweep released %d inside the hold (status %s), want nothing", n, status())
	}
	e.f.Exec(`UPDATE public.tbl_commission SET hold_until = LOCALTIMESTAMP + interval '1 minute' WHERE purchase_id = $1`, pid)
	if n := e.f.IntRow(sweepSQL); n != 0 || status() != "held" {
		t.Fatalf("sweep released %d one minute before hold_until", n)
	}
	// Past hold_until but the purchase is no longer paid: stays held.
	e.f.Exec(`UPDATE public.tbl_commission SET hold_until = `+earlierThanNow+` WHERE purchase_id = $1`, pid)
	e.f.Exec(`UPDATE public.tbl_purchase SET status = 'failed' WHERE purchase_id = $1`, pid)
	if n := e.f.IntRow(sweepSQL); n != 0 || status() != "held" {
		t.Fatalf("sweep released %d for a purchase that is not paid", n)
	}
	e.f.Exec(`UPDATE public.tbl_purchase SET status = 'paid' WHERE purchase_id = $1`, pid)
	if n := e.f.IntRow(sweepSQL); n != 1 || status() != "payable" {
		t.Fatalf("sweep released %d (status %s), want 1 payable", n, status())
	}
	if n := e.f.IntRow(sweepSQL); n != 0 {
		t.Fatalf("a second sweep released %d", n)
	}
	if d := e.f.StrRow(`SELECT details::text FROM public.tbl_audit_log WHERE action = 'commission_sweep' ORDER BY audit_id DESC LIMIT 1`); d != `{"released": 1}` {
		t.Fatalf("commission_sweep audit %s, want only the count", d)
	}
}

func TestPurchaseRefundReversesHeldAndPayable(t *testing.T) {
	e := newCommEnv(t)
	instructor, creator := e.user("instructor"), e.user("content_creator")
	reason := fmt.Sprintf("REFUND-REASON-%d", time.Now().UnixNano())

	pid := e.sale(instructor, creator)
	e.f.Exec(`UPDATE public.tbl_commission SET status = 'payable' WHERE purchase_id = $1 AND kind = 'referral'`, pid) // one payable, one held
	r := e.call(refundSQL, pid, reason, e.admin)
	if r["ok"] != true || r["reversed"].(float64) != 2 || r["clawbacks"].(float64) != 0 {
		t.Fatalf("refund answer %v, want ok, 2 reversed, 0 clawbacks", r)
	}
	for kind, row := range e.ofPurchase(pid) {
		if row.Status != "reversed" {
			t.Fatalf("%s row is %s, want reversed", kind, row.Status)
		}
	}
	if st := e.f.StrRow(`SELECT status FROM public.tbl_purchase WHERE purchase_id = $1`, pid); st != "refunded" {
		t.Fatalf("purchase %s, want refunded", st)
	}
	if n := e.count(`purchase_id = $1 AND kind = 'clawback'`, pid); n != 0 {
		t.Fatalf("%d clawbacks for rows that never left the platform", n)
	}

	// Ids only in the audit log: no reason text, no names.
	var details, resource string
	var actor sql.NullInt64
	if err := e.f.Tx.QueryRowContext(e.f.Ctx, `SELECT details::text, resource, actor_id FROM public.tbl_audit_log
		WHERE action = 'purchase_refund' AND resource_id = $1`, pid).Scan(&details, &resource, &actor); err != nil {
		t.Fatalf("audit row: %v", err)
	}
	if resource != "purchase" || !actor.Valid || int(actor.Int64) != e.admin || details != `{"reversed": 2, "clawbacks": 0}` || strings.Contains(details, reason) {
		t.Fatalf("audit %s/%v/%s, want purchase, the admin, counts only", resource, actor, details)
	}
	if n := e.f.IntRow(`SELECT count(*) FROM public.tbl_audit_log WHERE action = 'purchase_refund' AND details::text LIKE '%' || $1 || '%'`, reason); n != 0 {
		t.Fatal("the refund reason reached the audit log")
	}

	// Refused: a second refund, a purchase that is not paid, an unknown purchase.
	if r := e.call(refundSQL, pid, "again", e.admin); r["ok"] != false || r["reason"] != "not_paid" {
		t.Fatalf("second refund %v, want not_paid", r)
	}
	if r := e.call(refundSQL, e.pending(instructor, 0), "x", e.admin); r["ok"] != false || r["reason"] != "not_paid" {
		t.Fatalf("refund of an unpaid purchase %v, want not_paid", r)
	}
	if r := e.call(refundSQL, int64(-1), "x", e.admin); r["ok"] != false || r["reason"] != "not_found" {
		t.Fatalf("refund of an unknown purchase %v, want not_found", r)
	}
}

func TestPurchaseRefundClawsBackBatchedAndPaidRows(t *testing.T) {
	e := newCommEnv(t)
	instructor, creator := e.user("instructor"), e.user("content_creator")
	e.details(instructor, true)
	e.details(creator, true)

	batchedSale := e.sale(instructor, creator)
	paidSale := e.sale(instructor, creator)
	e.release()
	// Both earners are paid in the batch, then the payout of the instructor is marked paid: the paid sale's
	// instructor row is paid, the creator rows are only batched.
	out := e.build(commFriday, 100, 0, 20)
	if out.Status != "created" || out.PayoutCount != 2 {
		t.Fatalf("batch %+v, want 2 payouts", out)
	}
	pay, _, _, _, _, _ := e.payoutOf(out.BatchID, instructor)
	if r := e.call(markPaidPayout, pay, fmt.Sprintf("REF%d", time.Now().UnixNano()), e.admin); r["ok"] != true {
		t.Fatalf("mark paid: %v", r)
	}

	// Batched and paid rows get one negative payable clawback each; the original rows stay as they are.
	for _, pid := range []int64{batchedSale, paidSale} {
		before := e.ofPurchase(pid)
		r := e.call(refundSQL, pid, "customer asked", e.admin)
		if r["ok"] != true || r["reversed"].(float64) != 0 || r["clawbacks"].(float64) != 2 {
			t.Fatalf("refund of %d: %v, want 0 reversed and 2 clawbacks", pid, r)
		}
		after := e.rowsOf(`purchase_id = $1`, pid)
		if len(after) != 4 {
			t.Fatalf("%d rows after the refund, want the 2 originals and 2 clawbacks", len(after))
		}
		for _, row := range after {
			switch row.Kind {
			case "referral", "revenue_share":
				if row.Status != before[row.Kind].Status {
					t.Fatalf("original %s row changed from %s to %s", row.Kind, before[row.Kind].Status, row.Status)
				}
			case "clawback":
				orig := before["referral"]
				if row.Role == "content_creator" {
					orig = before["revenue_share"]
				}
				if row.Status != "payable" || !row.Reverses.Valid || row.Reverses.Int64 != orig.ID || row.PayoutID.Valid ||
					row.Usr != orig.Usr || row.Net != "-"+orig.Net || row.Gross != "-"+orig.Gross || row.WHT != "-"+orig.WHT {
					t.Fatalf("clawback %+v of %+v: want a negative payable mirror", row, orig)
				}
			}
		}
	}
	// A refund again is refused and writes no further clawback.
	if r := e.call(refundSQL, paidSale, "again", e.admin); r["reason"] != "not_paid" {
		t.Fatalf("second refund %v", r)
	}
	if n := e.count(`kind = 'clawback'`); n != 4 {
		t.Fatalf("%d clawbacks, want 4", n)
	}
	// The paid rows were never touched: the instructor's row of the paid sale is still paid.
	if st := e.ofPurchase(paidSale)["referral"].Status; st != "paid" {
		t.Fatalf("paid row became %s", st)
	}
}

func TestPayoutBatchGatesAndRollover(t *testing.T) {
	e := newCommEnv(t)
	good, unverified, noPin, held, under, noDetail := e.user("instructor"), e.user("instructor"), e.user("instructor"),
		e.user("instructor"), e.user("instructor"), e.user("instructor")
	for _, u := range []int{good, unverified, noPin, held, under, noDetail} {
		n := 2
		if u == under {
			n = 1
		}
		for i := 0; i < n; i++ {
			e.sale(u, 0)
		}
	}
	e.details(good, true)
	e.details(unverified, false)
	e.details(held, true)
	e.details(under, true)
	e.f.Exec(`INSERT INTO public.tbl_payout_detail (usr_id, mpesa_phone, kra_pin, verified) VALUES ($1, 'ENC-PHONE-x', NULL, true)`, noPin)
	// Changing the number clears the verification and holds the payout for 72 hours; verified again, the hold stays.
	if r := e.call(saveDetailSQL, held, "ENC-PHONE-NEW", fmt.Sprintf("ENC-PIN-%d", held), 72); r["number_changed"] != true {
		t.Fatalf("number change: %v", r)
	}
	e.call(verifyDetail, held, e.admin)
	e.release()

	out := e.build(commFriday, 300, 0, 20)
	if out.Status != "created" || out.PayoutCount != 1 || out.HeldBackCount != 5 || out.TotalNet != 400 || out.TotalGross != 421.06 || out.TotalWHT != 21.06 {
		t.Fatalf("batch %+v, want one payout of 400 (gross 421.06, WHT 21.06) and 5 held back", out)
	}
	id, amount, gross, wht, status, phone := e.payoutOf(out.BatchID, good)
	if amount != "400.00" || gross != "421.06" || wht != "21.06" || status != "pending" || phone != fmt.Sprintf("ENC-PHONE-%d", good) {
		t.Fatalf("payout %s %s %s %s %s, want 400.00, 421.06, 21.06, pending and the saved number", amount, gross, wht, status, phone)
	}
	if n := e.f.IntRow(`SELECT count(*) FROM public.tbl_payout WHERE batch_id = $1`, out.BatchID); n != 1 {
		t.Fatalf("%d payouts, want only the earner that passed every gate", n)
	}
	if n := e.count(`usr_id = $1 AND status = 'batched' AND payout_id = $2`, good, id); n != 2 {
		t.Fatalf("%d batched rows of the paid earner, want 2", n)
	}
	for _, u := range []int{unverified, noPin, held, under, noDetail} {
		if n := e.count(`usr_id = $1 AND status = 'payable' AND payout_id IS NULL`, u); n == 0 {
			t.Fatalf("the rows of user %d must stay payable", u)
		}
	}
	if st, due := e.f.StrRow(`SELECT status FROM public.tbl_payout_batch WHERE batch_id = $1`, out.BatchID),
		e.f.StrRow(`SELECT wht_due_date::text FROM public.tbl_payout_batch WHERE batch_id = $1`, out.BatchID); st != "open" || due != "2031-01-10" {
		t.Fatalf("batch %s due %s, want open and five working days after the Friday (2031-01-10)", st, due)
	}

	// Next Friday the two that were fixed are paid with their rolled over rows.
	e.call(verifyDetail, unverified, e.admin)
	e.f.Exec(`UPDATE public.tbl_payout_detail SET payout_hold_until = `+earlierThanNow+` WHERE usr_id = $1`, held)
	next := e.build(commNextFriday, 300, 0, 20)
	if next.Status != "created" || next.PayoutCount != 2 || next.HeldBackCount != 3 || next.TotalNet != 800 {
		t.Fatalf("next batch %+v, want 2 payouts of 400 and 3 still held back", next)
	}
	for _, u := range []int{unverified, held} {
		if _, a, _, _, _, _ := e.payoutOf(next.BatchID, u); a != "400.00" {
			t.Fatalf("user %d paid %s, want the 400.00 that rolled over", u, a)
		}
	}
	// Nothing left that can be paid: no batch row is saved.
	again := e.build(commThirdFri, 300, 0, 20)
	if again.Status != "nothing" || again.HeldBackCount != 3 {
		t.Fatalf("third batch %+v, want nothing with 3 held back", again)
	}
	if n := e.f.IntRow(`SELECT count(*) FROM public.tbl_payout_batch WHERE friday_date = $1::text::date`, commThirdFri); n != 0 {
		t.Fatal("a batch with nothing to pay is not saved")
	}
}

func TestPayoutBatchUnderMinimumRollsOver(t *testing.T) {
	e := newCommEnv(t)
	u := e.user("instructor")
	e.details(u, true)
	for i := 0; i < 4; i++ {
		e.sale(u, 0)
	}
	e.release()
	// 4 x 200 = 800 is below the KES 1,000 default minimum.
	if out := e.build(commFriday, 1000, 0, 20); out.Status != "nothing" || out.PayoutCount != 0 || out.HeldBackCount != 1 {
		t.Fatalf("below the minimum: %+v, want nothing with 1 held back", out)
	}
	if n := e.count(`usr_id = $1 AND status = 'payable'`, u); n != 4 {
		t.Fatalf("%d payable rows, want all 4 rolled over", n)
	}
	e.sale(u, 0)
	e.release()
	if out := e.build(commNextFriday, 1000, 0, 20); out.Status != "created" || out.PayoutCount != 1 || out.TotalNet != 1000 {
		t.Fatalf("at the minimum: %+v, want a payout of exactly 1000", out)
	}
}

func TestPayoutBatchSalesSpike(t *testing.T) {
	e := newCommEnv(t)
	spiky, calm, creator := e.user("instructor"), e.user("instructor"), e.user("content_creator")
	for _, u := range []int{spiky, calm, creator} {
		e.details(u, true)
	}
	for i := 0; i < 3; i++ {
		e.sale(spiky, creator) // 3 referral rows of one earner on one day, and 3 revenue_share rows
	}
	e.sale(calm, 0)
	e.sale(calm, 0)
	e.release()

	// More than 2 referral rows of an earner on one day holds the earner back; revenue_share rows are not counted.
	out := e.build(commFriday, 300, 0, 2)
	if out.Status != "created" || out.PayoutCount != 2 || out.HeldBackCount != 1 {
		t.Fatalf("batch %+v, want the calm instructor and the creator paid, the spiky one held back", out)
	}
	if n := e.count(`usr_id = $1 AND status = 'payable'`, spiky); n != 3 {
		t.Fatalf("%d payable rows of the spiky earner, want all 3 kept back", n)
	}
	if n := e.count(`usr_id = $1 AND status = 'batched'`, creator); n != 3 {
		t.Fatalf("%d batched creator rows, want 3 (revenue_share is not a sales spike)", n)
	}
	// Exactly the limit is allowed.
	if next := e.build(commNextFriday, 300, 0, 3); next.Status != "created" || next.PayoutCount != 1 || next.TotalNet != 600 {
		t.Fatalf("next batch %+v, want the spiky earner paid 600 at a limit of 3", next)
	}
}

func TestPayoutBatchWeeklyCap(t *testing.T) {
	e := newCommEnv(t)
	a, b := e.user("instructor"), e.user("instructor")
	e.details(a, true)
	e.details(b, true)
	e.sale(a, 0)
	e.sale(a, 0)
	e.sale(b, 0)
	e.sale(b, 0)
	e.release()

	out := e.build(commFriday, 300, 799, 20) // the payouts would total 800
	if out.Status != "paused_cap" || out.PayoutCount != 0 || out.TotalNet != 800 || out.HeldBackCount != 2 {
		t.Fatalf("batch %+v, want paused_cap with nothing batched (800 would be paid)", out)
	}
	var status, note string
	var payouts, count int
	e.f.Tx.QueryRowContext(e.f.Ctx, `SELECT status, COALESCE(note, ''), payout_count, (SELECT count(*) FROM public.tbl_payout WHERE batch_id = b.batch_id)
		FROM public.tbl_payout_batch b WHERE batch_id = $1`, out.BatchID).Scan(&status, &note, &count, &payouts)
	if status != "paused" || !strings.HasPrefix(note, "paused_cap") || count != 0 || payouts != 0 {
		t.Fatalf("saved batch %s/%q/%d/%d, want paused, a paused_cap note and no payouts", status, note, count, payouts)
	}
	if n := e.count(`status = 'payable'`); n != 4 {
		t.Fatalf("%d payable rows, want all 4 untouched", n)
	}
	// The paused Friday is not built again.
	if again := e.build(commFriday, 300, 0, 20); again.Status != "exists" {
		t.Fatalf("same Friday after a pause: %+v, want exists", again)
	}
	// A total equal to the cap is allowed.
	if ok := e.build(commNextFriday, 300, 800, 20); ok.Status != "created" || ok.PayoutCount != 2 {
		t.Fatalf("at the cap: %+v, want created with 2 payouts", ok)
	}
}

func TestPayoutBatchPauseSwitch(t *testing.T) {
	e := newCommEnv(t)
	u := e.user("instructor")
	e.details(u, true)
	e.sale(u, 0)
	e.sale(u, 0)
	e.release()

	e.f.Exec(setSettingSQL, "payouts_paused", "true", e.admin)
	if out := e.build(commFriday, 300, 0, 20); out.Status != "paused_switch" || out.PayoutCount != 0 {
		t.Fatalf("switched off: %+v, want paused_switch", out)
	}
	if n := e.f.IntRow(`SELECT count(*) FROM public.tbl_payout_batch WHERE friday_date = $1::text::date`, commFriday); n != 0 {
		t.Fatal("a switched off Friday leaves no batch row, so it can still be built later")
	}
	if n := e.count(`status = 'payable'`); n != 2 {
		t.Fatalf("%d payable rows, want 2 untouched", n)
	}
	if d := e.f.StrRow(`SELECT details::text FROM public.tbl_audit_log WHERE action = 'payout_pause' ORDER BY audit_id DESC LIMIT 1`); d != `{"key": "payouts_paused", "value": "true"}` {
		t.Fatalf("payout_pause audit %s", d)
	}
	e.f.Exec(setSettingSQL, "payouts_paused", "false", e.admin)
	if out := e.build(commFriday, 300, 0, 20); out.Status != "created" || out.PayoutCount != 1 {
		t.Fatalf("switched on: %+v, want created", out)
	}
}

func TestPayoutBatchSameFridayTwice(t *testing.T) {
	e := newCommEnv(t)
	a, b := e.user("instructor"), e.user("instructor")
	e.details(a, true)
	e.details(b, true)
	e.sale(a, 0)
	e.sale(a, 0)
	e.release()
	first := e.build(commFriday, 300, 0, 20)
	if first.Status != "created" || first.PayoutCount != 1 {
		t.Fatalf("first run %+v", first)
	}
	// New payable rows after the batch: a second run for the same Friday changes nothing.
	e.sale(b, 0)
	e.sale(b, 0)
	e.release()
	second := e.build(commFriday, 300, 0, 20)
	if second.Status != "exists" || second.BatchID != first.BatchID || second.PayoutCount != 1 || second.TotalNet != 400 {
		t.Fatalf("second run %+v, want exists with the first batch's numbers", second)
	}
	if n := e.f.IntRow(`SELECT count(*) FROM public.tbl_payout`); n != 1 {
		t.Fatalf("%d payouts, want 1", n)
	}
	if n := e.count(`usr_id = $1 AND status = 'payable'`, b); n != 2 {
		t.Fatalf("%d payable rows of the second earner, want 2 left for the next Friday", n)
	}
	if n := e.f.IntRow(`SELECT count(*) FROM public.tbl_payout_batch WHERE friday_date = $1::text::date`, commFriday); n != 1 {
		t.Fatalf("%d batches for the Friday", n)
	}
}

func TestPayoutBatchNetsClawbackOff(t *testing.T) {
	e := newCommEnv(t)
	u := e.user("instructor")
	e.details(u, true)
	old := e.sale(u, 0)
	e.release()
	first := e.build(commFriday, 100, 0, 20)
	pay, _, _, _, _, _ := e.payoutOf(first.BatchID, u)
	if r := e.call(markPaidPayout, pay, fmt.Sprintf("NET%d", time.Now().UnixNano()), e.admin); r["ok"] != true {
		t.Fatalf("mark paid: %v", r)
	}
	if r := e.call(refundSQL, old, "refunded after payout", e.admin); r["clawbacks"].(float64) != 1 {
		t.Fatalf("refund %v, want 1 clawback", r)
	}

	// Only the negative row is payable: the total is not positive, so nothing is paid and it rolls over.
	if out := e.build(commNextFriday, 100, 0, 20); out.Status != "nothing" || out.HeldBackCount != 1 {
		t.Fatalf("a negative total: %+v, want nothing with the earner held back", out)
	}
	if n := e.count(`usr_id = $1 AND kind = 'clawback' AND status = 'payable'`, u); n != 1 {
		t.Fatal("the clawback stays payable")
	}

	// Three new sales (600) net off the clawback (-200): the payout is 400 and includes the clawback row.
	for i := 0; i < 3; i++ {
		e.sale(u, 0)
	}
	e.release()
	out := e.build(commThirdFri, 300, 0, 20)
	if out.Status != "created" || out.PayoutCount != 1 || out.TotalNet != 400 || out.TotalGross != 421.06 {
		t.Fatalf("batch %+v, want one payout of 400 (600 less the 200 clawback)", out)
	}
	id, amount, gross, wht, _, _ := e.payoutOf(out.BatchID, u)
	if amount != "400.00" || gross != "421.06" || wht != "21.06" {
		t.Fatalf("payout %s/%s/%s, want 400.00/421.06/21.06", amount, gross, wht)
	}
	claw := e.rowsOf(`usr_id = $1 AND kind = 'clawback'`, u)
	if len(claw) != 1 || claw[0].Status != "batched" || !claw[0].PayoutID.Valid || claw[0].PayoutID.Int64 != id {
		t.Fatalf("clawback %+v, want batched into the payout", claw)
	}
}

func TestPayoutMarkPaidAndFailed(t *testing.T) {
	e := newCommEnv(t)
	a, b := e.user("instructor"), e.user("instructor")
	for _, u := range []int{a, b} {
		e.details(u, true)
		e.sale(u, 0)
		e.sale(u, 0)
	}
	e.release()
	out := e.build(commFriday, 300, 0, 20)
	if out.PayoutCount != 2 {
		t.Fatalf("batch %+v", out)
	}
	payA, _, _, _, _, _ := e.payoutOf(out.BatchID, a)
	payB, _, _, _, _, _ := e.payoutOf(out.BatchID, b)
	ref := fmt.Sprintf("SLK%d", time.Now().UnixNano())
	batchStatus := func() string {
		return e.f.StrRow(`SELECT status FROM public.tbl_payout_batch WHERE batch_id = $1`, out.BatchID)
	}

	if r := e.call(markPaidPayout, payA, ref, e.admin); r["ok"] != true {
		t.Fatalf("mark paid: %v", r)
	}
	if n := e.count(`payout_id = $1 AND status = 'paid' AND paid_at IS NOT NULL`, payA); n != 2 {
		t.Fatalf("%d paid rows, want 2", n)
	}
	if !e.f.BoolRow(`SELECT status = 'paid' AND mpesa_reference = $2 AND paid_at IS NOT NULL FROM public.tbl_payout WHERE payout_id = $1`, payA, ref) {
		t.Fatal("the payout carries the paid status, reference and time")
	}
	if batchStatus() != "open" {
		t.Fatalf("batch %s while a payout is still pending, want open", batchStatus())
	}
	// Refused: the same reference on another payout, a payout already paid, an unknown payout.
	if r := e.call(markPaidPayout, payB, ref, e.admin); r["ok"] != false || r["reason"] != "reference_taken" {
		t.Fatalf("repeated reference: %v, want reference_taken", r)
	}
	if st := e.f.StrRow(`SELECT status FROM public.tbl_payout WHERE payout_id = $1`, payB); st != "pending" {
		t.Fatalf("the refused payout is %s, want still pending", st)
	}
	if r := e.call(markPaidPayout, payA, "OTHER-"+ref, e.admin); r["ok"] != false || r["reason"] != "not_pending" {
		t.Fatalf("paid again: %v, want not_pending", r)
	}
	if r := e.call(markPaidPayout, int64(-1), "X-"+ref, e.admin); r["ok"] != false || r["reason"] != "not_found" {
		t.Fatalf("unknown payout: %v, want not_found", r)
	}
	if r := e.call(markFailedPay, payA, "x", e.admin); r["ok"] != false || r["reason"] != "not_pending" {
		t.Fatalf("a paid payout cannot fail: %v", r)
	}
	if r := e.call(markFailedPay, int64(-1), "x", e.admin); r["ok"] != false || r["reason"] != "not_found" {
		t.Fatalf("unknown payout failed: %v", r)
	}

	// Failing the last pending payout returns its rows to payable and closes the batch.
	if r := e.call(markFailedPay, payB, "number not registered", e.admin); r["ok"] != true {
		t.Fatalf("mark failed: %v", r)
	}
	if n := e.count(`usr_id = $1 AND status = 'payable' AND payout_id IS NULL`, b); n != 2 {
		t.Fatalf("%d payable rows of the failed payout, want 2 back for the next Friday", n)
	}
	if r := e.f.StrRow(`SELECT status || '/' || failure_reason FROM public.tbl_payout WHERE payout_id = $1`, payB); r != "failed/number not registered" {
		t.Fatalf("failed payout %q", r)
	}
	if batchStatus() != "closed" {
		t.Fatalf("batch %s when no payout is pending, want closed", batchStatus())
	}
	if r := e.call(markFailedPay, payB, "again", e.admin); r["reason"] != "not_pending" {
		t.Fatalf("failed twice: %v", r)
	}
	// The returned rows go out again on the next Friday.
	if next := e.build(commNextFriday, 300, 0, 20); next.Status != "created" || next.PayoutCount != 1 || next.TotalNet != 400 {
		t.Fatalf("next Friday %+v, want the failed payout's 400 paid again", next)
	}
	for _, action := range []string{"payout_mark_paid", "payout_mark_failed"} {
		if d := e.f.StrRow(`SELECT details::text FROM public.tbl_audit_log WHERE action = $1 ORDER BY audit_id DESC LIMIT 1`, action); d != `{}` {
			t.Fatalf("%s audit %s, want ids only", action, d)
		}
	}
}

func TestPayoutBatchClosesWhenAllPaid(t *testing.T) {
	e := newCommEnv(t)
	a, b := e.user("instructor"), e.user("content_creator")
	for _, u := range []int{a, b} {
		e.details(u, true)
	}
	e.sale(a, b)
	e.sale(a, b)
	e.sale(a, b)
	e.release()
	out := e.build(commFriday, 300, 0, 20)
	if out.PayoutCount != 2 {
		t.Fatalf("batch %+v", out)
	}
	for i, u := range []int{a, b} {
		id, _, _, _, _, _ := e.payoutOf(out.BatchID, u)
		e.call(markPaidPayout, id, fmt.Sprintf("ALL%d-%d", i, time.Now().UnixNano()), e.admin)
	}
	if st := e.f.StrRow(`SELECT status FROM public.tbl_payout_batch WHERE batch_id = $1`, out.BatchID); st != "closed" {
		t.Fatalf("batch %s after every payout was paid, want closed", st)
	}
	if n := e.count(`status = 'paid'`); n != 6 {
		t.Fatalf("%d paid rows, want 6", n)
	}
}

func TestCommissionAppendOnlyTriggers(t *testing.T) {
	e := newCommEnv(t)
	u := e.user("instructor")
	e.details(u, true)
	pid := e.sale(u, 0)
	e.sale(u, 0)
	e.release()
	row := e.ofPurchase(pid)["referral"]

	e.f.ExpectCode("P0409", "append_only", "delete a commission", `DELETE FROM public.tbl_commission WHERE commission_id = $1`, row.ID)
	e.f.ExpectCode("P0409", "append_only", "delete all commissions", `DELETE FROM public.tbl_commission`)
	// A row that is not paid may still change (status moves); a paid one may not.
	e.f.Exec(`UPDATE public.tbl_commission SET status = 'batched' WHERE commission_id = $1`, row.ID)
	e.f.Exec(`UPDATE public.tbl_commission SET status = 'paid', paid_at = LOCALTIMESTAMP WHERE commission_id = $1`, row.ID)
	e.f.ExpectCode("P0409", "paid_row_locked", "update a paid commission", `UPDATE public.tbl_commission SET status = 'payable' WHERE commission_id = $1`, row.ID)
	e.f.ExpectCode("P0409", "paid_row_locked", "change the amount of a paid commission", `UPDATE public.tbl_commission SET net_amount = 1 WHERE commission_id = $1`, row.ID)

	out := e.build(commFriday, 100, 0, 20)
	id, _, _, _, _, _ := e.payoutOf(out.BatchID, u)
	e.f.ExpectCode("P0409", "append_only", "delete a payout", `DELETE FROM public.tbl_payout WHERE payout_id = $1`, id)
	e.call(markPaidPayout, id, fmt.Sprintf("TRG%d", time.Now().UnixNano()), e.admin)
	e.f.ExpectCode("P0409", "paid_row_locked", "update a paid payout", `UPDATE public.tbl_payout SET status = 'failed' WHERE payout_id = $1`, id)
	e.f.ExpectCode("P0409", "paid_row_locked", "change the amount of a paid payout", `UPDATE public.tbl_payout SET amount = 1 WHERE payout_id = $1`, id)
	e.f.ExpectCode("P0409", "append_only", "delete a paid payout", `DELETE FROM public.tbl_payout WHERE payout_id = $1`, id)
	// The batch table has no such guard, but a batch with payouts cannot go while they exist (foreign key).
	e.f.ExpectCode("23503", "", "delete a batch with payouts", `DELETE FROM public.tbl_payout_batch WHERE batch_id = $1`, out.BatchID)
}

func TestPayoutDetailSaveRules(t *testing.T) {
	e := newCommEnv(t)
	u := e.user("instructor")
	state := func() (verified bool, hold sql.NullString, phone, pin string) {
		e.t.Helper()
		if err := e.f.Tx.QueryRowContext(e.f.Ctx, `SELECT verified, payout_hold_until::text, mpesa_phone, kra_pin FROM public.tbl_payout_detail WHERE usr_id = $1`, u).
			Scan(&verified, &hold, &phone, &pin); err != nil {
			e.t.Fatal(err)
		}
		return
	}

	// First save: no previous number, no hold, not verified.
	r := e.call(saveDetailSQL, u, "PH-1", "PIN-1", 72)
	if r["ok"] != true || r["number_changed"] != false || r["previous_mpesa_phone"] != nil {
		t.Fatalf("first save %v, want ok, no change and no previous number", r)
	}
	if v, hold, ph, pin := state(); v || hold.Valid || ph != "PH-1" || pin != "PIN-1" {
		t.Fatalf("first save state %v/%v/%s/%s, want unverified with no hold", v, hold, ph, pin)
	}

	// Saving the same values again changes nothing, not even the verification.
	e.call(verifyDetail, u, e.admin)
	if r := e.call(saveDetailSQL, u, "PH-1", "PIN-1", 72); r["number_changed"] != false {
		t.Fatalf("same values %v", r)
	}
	if v, _, _, _ := state(); !v {
		t.Fatal("saving the same details cleared the verification")
	}

	// A PIN-only change clears the verification and sets no hold.
	if r := e.call(saveDetailSQL, u, "PH-1", "PIN-2", 72); r["ok"] != true || r["number_changed"] != false || r["previous_mpesa_phone"] != nil {
		t.Fatalf("PIN change %v, want no number change", r)
	}
	if v, hold, _, pin := state(); v || hold.Valid || pin != "PIN-2" {
		t.Fatalf("after a PIN-only change: verified %v hold %v pin %s, want unverified, no hold, new PIN", v, hold, pin)
	}

	// A number change clears the verification, holds for p_hold_hours and returns the old number.
	e.call(verifyDetail, u, e.admin)
	r = e.call(saveDetailSQL, u, "PH-2", "PIN-2", 5)
	if r["number_changed"] != true || r["previous_mpesa_phone"] != "PH-1" {
		t.Fatalf("number change %v, want number_changed and the previous number", r)
	}
	if v, hold, ph, _ := state(); v || !hold.Valid || ph != "PH-2" {
		t.Fatalf("after a number change: verified %v hold %v phone %s, want unverified with a hold", v, hold, ph)
	}
	if !e.f.BoolRow(`SELECT payout_hold_until = LOCALTIMESTAMP + interval '5 hours' AND verified_by IS NULL AND verified_at IS NULL
		FROM public.tbl_payout_detail WHERE usr_id = $1`, u) {
		t.Fatal("the hold is p_hold_hours from now and verified_by and verified_at are cleared")
	}
	if d := e.f.StrRow(`SELECT details::text FROM public.tbl_audit_log WHERE action = 'payout_detail_save' AND resource_id = $1 ORDER BY audit_id DESC LIMIT 1`, u); d != `{"number_changed": true}` {
		t.Fatalf("payout_detail_save audit %s, want the flag only (no number, no PIN)", d)
	}
	if n := e.f.IntRow(`SELECT count(*) FROM public.tbl_audit_log WHERE action LIKE 'payout_detail%' AND (details::text LIKE '%PH-%' OR details::text LIKE '%PIN-%')`); n != 0 {
		t.Fatal("a phone number or PIN reached the audit log")
	}
}

func TestPayoutDetailVerifyGate(t *testing.T) {
	e := newCommEnv(t)
	if r := e.call(verifyDetail, e.user("instructor"), e.admin); r["ok"] != false || r["reason"] != "not_found" {
		t.Fatalf("no details: %v, want not_found", r)
	}
	noPin, noPhone, neither, empty := e.user("instructor"), e.user("instructor"), e.user("instructor"), e.user("instructor")
	e.f.Exec(`INSERT INTO public.tbl_payout_detail (usr_id, mpesa_phone, kra_pin) VALUES ($1, 'PH', NULL)`, noPin)
	e.f.Exec(`INSERT INTO public.tbl_payout_detail (usr_id, mpesa_phone, kra_pin) VALUES ($1, NULL, 'PIN')`, noPhone)
	e.f.Exec(`INSERT INTO public.tbl_payout_detail (usr_id, mpesa_phone, kra_pin) VALUES ($1, NULL, NULL)`, neither)
	e.f.Exec(`INSERT INTO public.tbl_payout_detail (usr_id, mpesa_phone, kra_pin) VALUES ($1, '', '')`, empty)
	for _, c := range []struct {
		usr    int
		reason string
	}{{noPin, "kra_pin_required"}, {noPhone, "mpesa_phone_required"}, {neither, "kra_pin_required"}, {empty, "kra_pin_required"}} {
		if r := e.call(verifyDetail, c.usr, e.admin); r["ok"] != false || r["reason"] != c.reason {
			t.Fatalf("user %d: %v, want %s", c.usr, r, c.reason)
		}
		if e.f.BoolRow(`SELECT verified FROM public.tbl_payout_detail WHERE usr_id = $1`, c.usr) {
			t.Fatalf("user %d was verified despite the refusal", c.usr)
		}
	}
	ok := e.user("instructor")
	e.details(ok, false)
	if r := e.call(verifyDetail, ok, e.admin); r["ok"] != true {
		t.Fatalf("complete details: %v", r)
	}
	if !e.f.BoolRow(`SELECT verified AND verified_by = $2 AND verified_at IS NOT NULL FROM public.tbl_payout_detail WHERE usr_id = $1`, ok, e.admin) {
		t.Fatal("verify records who and when")
	}
	if d := e.f.StrRow(`SELECT details::text FROM public.tbl_audit_log WHERE action = 'payout_detail_verify' AND resource_id = $1`, ok); d != `{}` {
		t.Fatalf("payout_detail_verify audit %s, want ids only", d)
	}
}

func TestCommissionReadFunctions(t *testing.T) {
	e := newCommEnv(t)
	u, other := e.user("instructor"), e.user("instructor")
	e.details(u, true)
	for i := 0; i < 3; i++ {
		e.sale(u, 0)
	}
	e.sale(other, 0)
	// One row each of held, payable, batched and paid for the first earner.
	rows := e.rowsOf(`usr_id = $1`, u)
	e.f.Exec(`UPDATE public.tbl_commission SET status = 'payable' WHERE commission_id = $1`, rows[1].ID)
	e.f.Exec(`UPDATE public.tbl_commission SET status = 'batched' WHERE commission_id = $1`, rows[2].ID)
	e.f.Exec(`UPDATE public.tbl_commission SET status = 'paid' WHERE commission_id = $1`, rows[0].ID)
	e.sale(u, 0) // a fourth, held

	var mine struct {
		Totals struct {
			Held, Payable, Batched, Paid, Balance float64
		} `json:"totals"`
		Commissions []map[string]any `json:"commissions"`
	}
	if err := json.Unmarshal([]byte(e.f.StrRow(`SELECT public.fnc_get_my_commissions($1::integer)::text`, u)), &mine); err != nil {
		t.Fatal(err)
	}
	if mine.Totals.Held != 200 || mine.Totals.Payable != 200 || mine.Totals.Batched != 200 || mine.Totals.Paid != 200 || mine.Totals.Balance != 600 || len(mine.Commissions) != 4 {
		t.Fatalf("my commissions %+v, want 200 in each status, balance 600 and 4 rows", mine)
	}
	for _, c := range mine.Commissions {
		if len(c) != 13 {
			t.Fatalf("commission row has %d keys: %v", len(c), c)
		}
	}
	var list struct {
		Commissions []map[string]any `json:"commissions"`
		Count       int              `json:"count"`
	}
	if err := json.Unmarshal([]byte(e.f.StrRow(`SELECT public.fnc_get_commissions('held', $1::integer, 1, 0)::text`, u)), &list); err != nil {
		t.Fatal(err)
	}
	if list.Count != 1 || len(list.Commissions) != 1 || list.Commissions[0]["status"] != "held" || int(list.Commissions[0]["usr_id"].(float64)) != u {
		t.Fatalf("filtered list %+v, want the one held row of the earner", list)
	}
	if err := json.Unmarshal([]byte(e.f.StrRow(`SELECT public.fnc_get_commissions(NULL, NULL, 2, 0)::text`)), &list); err != nil {
		t.Fatal(err)
	}
	if list.Count != 5 || len(list.Commissions) != 2 {
		t.Fatalf("paged list: count %d rows %d, want the total 5 and a page of 2", list.Count, len(list.Commissions))
	}
}
