package services_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"referral.garipro.com/tests/testutil"
)

// The purchase procedures and functions run on the dev database inside a rolled-back transaction. The
// seeded rates (student price 1000, VAT 16) and the licence_categories values are read as they are.

const (
	startPurchaseSQL = `CALL public.spo_purchase_start($1::integer, $2::text, NULL)`
	markPaidSQL      = `CALL public.spo_purchase_mark_paid($1::bigint, $2::bigint)`
	markFailedSQL    = `CALL public.spo_purchase_mark_failed($1::bigint)`
	registerSQL      = `CALL public.spo_student_register($1::text, $2::text, $3::text, $4::text, NULL)`
)

func startPurchaseRow(f *testutil.Tx, userID int, category string) (id int64, amount float64) {
	f.T.Helper()
	var raw string
	if err := f.Tx.QueryRowContext(f.Ctx, startPurchaseSQL, userID, category).Scan(&raw); err != nil {
		f.T.Fatalf("start purchase %s: %v", category, err)
	}
	var out struct {
		PurchaseID int64   `json:"purchase_id"`
		Amount     float64 `json:"amount"`
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out.PurchaseID == 0 {
		f.T.Fatalf("start purchase answer %q: %v", raw, err)
	}
	return out.PurchaseID, out.Amount
}

func purchaseSnapshot(f *testutil.Tx, id int64) string {
	f.T.Helper()
	return f.StrRow(`SELECT concat_ws('|', status, COALESCE(mpesa_payment_id::text, '-'), COALESCE(amount::text, '-'),
		COALESCE(net_amount::text, '-'), COALESCE(vat_amount::text, '-'), COALESCE(paid_at::text, '-'))
		FROM public.tbl_purchase WHERE purchase_id = $1`, id)
}

func testPayment(f *testutil.Tx, userID int, receipt string) int64 {
	f.T.Helper()
	return int64(f.IntRow(`INSERT INTO public.tbl_mpesa_payment (checkout_request_id, user_id, phone_number, amount_kes, purpose, status, mpesa_receipt_number)
		VALUES ($1, $2, 'x', 1000, 'course_category', 'completed', $3) RETURNING payment_id`,
		fmt.Sprintf("GW-purtest-%d", time.Now().UnixNano()), userID, receipt))
}

func TestPurchaseStartAndVATSplit(t *testing.T) {
	f := testutil.NewTx(t)
	uid := f.NewUser("student", fmt.Sprintf("pur-vat-%d", time.Now().UnixNano()), true)

	id, amount := startPurchaseRow(f, uid, "b1")
	if amount != 1000 {
		t.Fatalf("amount %v, want 1000 from the rate table", amount)
	}
	if got := purchaseSnapshot(f, id); got != "pending|-|1000.00|-|-|-" {
		t.Fatalf("pending purchase %q has no net, VAT or paid time yet", got)
	}

	pay := testPayment(f, uid, fmt.Sprintf("PURSQL%d", time.Now().UnixNano()%1000000000))
	f.Exec(markPaidSQL, id, pay)
	if net := f.StrRow(`SELECT net_amount::text FROM public.tbl_purchase WHERE purchase_id = $1`, id); net != "862.07" {
		t.Fatalf("net %s, want 862.07", net)
	}
	if vat := f.StrRow(`SELECT vat_amount::text FROM public.tbl_purchase WHERE purchase_id = $1`, id); vat != "137.93" {
		t.Fatalf("vat %s, want 137.93", vat)
	}
	if !f.BoolRow(`SELECT status = 'paid' AND paid_at IS NOT NULL AND mpesa_payment_id = $2 FROM public.tbl_purchase WHERE purchase_id = $1`, id, pay) {
		t.Fatal("a paid purchase carries the paid time and its payment id")
	}

	// Marking paid again changes nothing, whatever payment id comes with it.
	before := purchaseSnapshot(f, id)
	f.Exec(markPaidSQL, id, nil)
	f.Exec(markPaidSQL, id, pay)
	if after := purchaseSnapshot(f, id); after != before {
		t.Fatalf("second mark_paid changed the purchase: %q -> %q", before, after)
	}
	// A paid purchase cannot be failed, an unknown id is ignored without an error.
	f.Exec(markFailedSQL, id)
	if after := purchaseSnapshot(f, id); after != before {
		t.Fatalf("mark_failed changed a paid purchase: %q -> %q", before, after)
	}
	f.Exec(markPaidSQL, int64(-1), nil)
	f.Exec(markFailedSQL, int64(-1))
}

func TestPurchaseDuplicateAndRetry(t *testing.T) {
	f := testutil.NewTx(t)
	uid := f.NewUser("student", fmt.Sprintf("pur-dup-%d", time.Now().UnixNano()), true)

	id, _ := startPurchaseRow(f, uid, "b1")
	f.ExpectCode("P0409", "already_purchased", "second start while pending", startPurchaseSQL, uid, "b1")

	// Another category of the same student is a separate purchase.
	startPurchaseRow(f, uid, "c")

	f.Exec(markPaidSQL, id, nil)
	f.ExpectCode("P0409", "already_purchased", "second start while paid", startPurchaseSQL, uid, "b1")
	// Another student may buy the same category.
	other := f.NewUser("student", fmt.Sprintf("pur-dup2-%d", time.Now().UnixNano()), true)
	startPurchaseRow(f, other, "b1")

	// A failed purchase can be started again, and the old row stays failed.
	failed, _ := startPurchaseRow(f, uid, "b2")
	f.Exec(markFailedSQL, failed)
	if st := f.StrRow(`SELECT status FROM public.tbl_purchase WHERE purchase_id = $1`, failed); st != "failed" {
		t.Fatalf("status %s, want failed", st)
	}
	f.Exec(markFailedSQL, failed) // idempotent
	retry, _ := startPurchaseRow(f, uid, "b2")
	if retry == failed {
		t.Fatal("a retry is a new purchase row")
	}
	if st := f.StrRow(`SELECT status FROM public.tbl_purchase WHERE purchase_id = $1`, retry); st != "pending" {
		t.Fatalf("retry status %s, want pending", st)
	}
	if st := f.StrRow(`SELECT status FROM public.tbl_purchase WHERE purchase_id = $1`, failed); st != "failed" {
		t.Fatalf("old row status %s, want failed", st)
	}
	// A failed purchase cannot be paid afterwards.
	f.Exec(markPaidSQL, failed, nil)
	if st := f.StrRow(`SELECT status FROM public.tbl_purchase WHERE purchase_id = $1`, failed); st != "failed" {
		t.Fatalf("mark_paid changed a failed purchase to %s", st)
	}
}

func TestPurchaseCategoryInvalid(t *testing.T) {
	f := testutil.NewTx(t)
	uid := f.NewUser("student", fmt.Sprintf("pur-cat-%d", time.Now().UnixNano()), true)
	for _, c := range []string{"zz", "", "B1", "A_TAXI", " b1"} {
		f.ExpectCode("P0422", "category_invalid", "category "+c, startPurchaseSQL, uid, c)
	}
	for _, c := range []string{"a", "a_taxi", "b1", "b2", "c"} {
		startPurchaseRow(f, uid, c)
	}
	if n := f.IntRow(`SELECT count(*) FROM public.tbl_purchase WHERE user_id = $1`, uid); n != 5 {
		t.Fatalf("%d purchases, want one per licence category (5)", n)
	}
}

func TestStudentRegisterRules(t *testing.T) {
	f := testutil.NewTx(t)
	tag := fmt.Sprintf("%d", time.Now().UnixNano())
	email, phone := "purreg"+tag+"@example.invalid", "+2547"+tag[len(tag)-8:]

	var raw string
	if err := f.Tx.QueryRowContext(f.Ctx, registerSQL, "Pur", "Reg", email, phone).Scan(&raw); err != nil {
		t.Fatalf("register: %v", err)
	}
	var out struct {
		UserID int `json:"user_id"`
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out.UserID == 0 {
		t.Fatalf("answer %q: %v", raw, err)
	}
	if !f.BoolRow(`SELECT u.role = 'student' AND u.enabled AND EXISTS (SELECT 1 FROM public.tbl_user_role ur JOIN public.tbl_role r ON r.role_id = ur.role_id
		WHERE ur.usr_id = u.usr_id AND r.name = 'student') FROM public.tbl_user u WHERE u.usr_id = $1`, out.UserID) {
		t.Fatal("the new user is an enabled student with its role row")
	}
	f.ExpectCode("P0409", "account_exists", "duplicate email", registerSQL, "Pur", "Two", email, "+2547"+tag[len(tag)-8:]+"0")
	f.ExpectCode("P0409", "account_exists", "duplicate phone", registerSQL, "Pur", "Three", "other"+email, phone)
	f.ExpectCode("P0422", "first_name_required", "blank first name", registerSQL, " ", "Reg", "x"+email, "1"+phone)
	f.ExpectCode("P0422", "email_required", "blank email", registerSQL, "Pur", "Reg", "", "2"+phone)
	f.ExpectCode("P0422", "phone_required", "blank phone", registerSQL, "Pur", "Reg", "y"+email, "")
}

var purchaseKeys = []string{"purchase_id", "user_id", "student_name", "category_code", "category_label", "amount",
	"net_amount", "vat_amount", "status", "mpesa_payment_id", "mpesa_receipt_number", "paid_at", "date_created"}

func decodeRows(t *testing.T, raw string) []map[string]any {
	t.Helper()
	var rows []map[string]any
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		t.Fatalf("decode %q: %v", raw, err)
	}
	return rows
}

func checkKeys(t *testing.T, row map[string]any) {
	t.Helper()
	if len(row) != len(purchaseKeys) {
		t.Errorf("row has %d keys, want %d: %v", len(row), len(purchaseKeys), row)
	}
	for _, k := range purchaseKeys {
		if _, ok := row[k]; !ok {
			t.Errorf("key %q missing", k)
		}
	}
}

func TestPurchaseListFunctions(t *testing.T) {
	f := testutil.NewTx(t)
	uid := f.NewUser("student", fmt.Sprintf("pur-list-%d", time.Now().UnixNano()), true)
	other := f.NewUser("student", fmt.Sprintf("pur-list2-%d", time.Now().UnixNano()), true)

	paidID, _ := startPurchaseRow(f, uid, "b1")
	pendingID, _ := startPurchaseRow(f, uid, "c")
	pay := testPayment(f, uid, fmt.Sprintf("PURLST%d", time.Now().UnixNano()%1000000000))
	f.Exec(markPaidSQL, paidID, pay)
	startPurchaseRow(f, other, "b1")

	mine := decodeRows(t, f.StrRow(`SELECT public.fnc_get_my_purchases($1::integer)::text`, uid))
	if len(mine) != 2 {
		t.Fatalf("my purchases: %d rows, want 2 (not the other student's)", len(mine))
	}
	for _, r := range mine {
		checkKeys(t, r)
		if int(r["user_id"].(float64)) != uid {
			t.Fatalf("a row of another student: %v", r)
		}
	}
	byID := map[int64]map[string]any{}
	for _, r := range mine {
		byID[int64(r["purchase_id"].(float64))] = r
	}
	p := byID[paidID]
	if p["status"] != "paid" || p["net_amount"].(float64) != 862.07 || p["vat_amount"].(float64) != 137.93 || p["paid_at"] == nil ||
		p["mpesa_receipt_number"] == nil || p["category_label"] == "" || p["category_label"] == "b1" {
		t.Fatalf("paid row %v: want paid, net 862.07, vat 137.93, a paid time, the receipt and the category label", p)
	}
	q := byID[pendingID]
	if q["status"] != "pending" || q["net_amount"] != nil || q["vat_amount"] != nil || q["paid_at"] != nil || q["mpesa_receipt_number"] != nil {
		t.Fatalf("pending row %v: want no net, VAT, paid time or receipt", q)
	}
	if empty := decodeRows(t, f.StrRow(`SELECT public.fnc_get_my_purchases(0)::text`)); len(empty) != 0 {
		t.Fatalf("a user without purchases gets %d rows", len(empty))
	}

	all := decodeRows(t, f.StrRow(`SELECT public.fnc_get_purchases(NULL, NULL, 0, 0)::text`))
	if len(all) < 3 {
		t.Fatalf("all purchases: %d rows, want at least the 3 of this test", len(all))
	}
	for _, r := range all {
		checkKeys(t, r)
	}
	has := func(rows []map[string]any, id int64) bool {
		for _, r := range rows {
			if int64(r["purchase_id"].(float64)) == id {
				return true
			}
		}
		return false
	}
	paidOnly := decodeRows(t, f.StrRow(`SELECT public.fnc_get_purchases('paid', NULL, 0, 0)::text`))
	for _, r := range paidOnly {
		if r["status"] != "paid" {
			t.Fatalf("status filter let %v through", r["status"])
		}
	}
	if !has(paidOnly, paidID) || has(paidOnly, pendingID) {
		t.Fatal("the paid filter keeps the paid purchase and drops the pending one")
	}
	cOnly := decodeRows(t, f.StrRow(`SELECT public.fnc_get_purchases('', 'c', 0, 0)::text`))
	for _, r := range cOnly {
		if r["category_code"] != "c" {
			t.Fatalf("category filter let %v through", r["category_code"])
		}
	}
	if !has(cOnly, pendingID) || has(cOnly, paidID) {
		t.Fatal("the category filter keeps category c only")
	}
	// Limit 0 (and NULL) means no limit; a limit cuts the list, an offset skips the newest.
	if n := len(decodeRows(t, f.StrRow(`SELECT public.fnc_get_purchases(NULL, NULL, NULL, NULL)::text`))); n < len(all) {
		t.Fatalf("NULL limit gave %d rows, limit 0 gave at least %d", n, len(all))
	}
	if n := len(decodeRows(t, f.StrRow(`SELECT public.fnc_get_purchases(NULL, NULL, 1, 0)::text`))); n != 1 {
		t.Fatalf("limit 1 gave %d rows", n)
	}
	if n := len(decodeRows(t, f.StrRow(`SELECT public.fnc_get_purchases(NULL, NULL, 0, 1)::text`))); n < len(all)-1 {
		t.Fatalf("offset 1 gave %d rows, want at least %d", n, len(all)-1)
	}
}
