package services_test

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/auth"
	"referral.garipro.com/db"
	"referral.garipro.com/models"
	"referral.garipro.com/services"
	"referral.garipro.com/tests/testutil"
)

// The purchase service runs against the dev database through the real db layer, so it COMMITS; every row
// belongs to a user whose first name starts with "PurTest" and the cleanup removes the payments, purchases
// and users again. The gateway is a fake: no prompt, SMS or email is ever sent.

const purPrefix = "PurTest"

func cleanupPurchases(conn *sql.DB) {
	users := `(SELECT usr_id FROM public.tbl_user WHERE first_name LIKE 'PurTest%')`
	for _, s := range []string{
		`UPDATE public.tbl_mpesa_payment SET purchase_id = NULL WHERE user_id IN ` + users,
		`DELETE FROM public.tbl_purchase WHERE user_id IN ` + users,
		`DELETE FROM public.tbl_mpesa_payment WHERE user_id IN ` + users,
		`DELETE FROM public.tbl_audit_log WHERE resource = 'user' AND resource_id IN ` + users,
		`DELETE FROM public.tbl_user_role WHERE usr_id IN ` + users,
		`DELETE FROM public.tbl_user WHERE first_name LIKE 'PurTest%'`,
	} {
		if _, err := conn.Exec(s); err != nil {
			fmt.Printf("cleanup failed: %v (%s)\n", err, s)
		}
	}
}

// purchaseEnv opens the database, registers the real fulfilment hook (restored afterwards) and returns a
// helper that adds a committed student.
type purchaseEnv struct {
	t    *testing.T
	conn *sql.DB
	ctx  *gin.Context
	seq  int
}

func newPurchaseEnv(t *testing.T) *purchaseEnv {
	t.Helper()
	conn := testutil.OpenDB(t)
	if err := db.DatabaseInit(); err != nil {
		testutil.Skip(t, "database layer not initialised: %v", err)
	}
	cleanupPurchases(conn)
	t.Cleanup(func() { cleanupPurchases(conn) })

	restoreHook := services.SetPaymentFulfilmentHook(nil)
	services.RegisterPurchaseFulfilmentHook()
	t.Cleanup(restoreHook)

	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	return &purchaseEnv{t: t, conn: conn, ctx: ctx}
}

func (e *purchaseEnv) student(role string) uint {
	e.t.Helper()
	e.seq++
	tag := fmt.Sprintf("%d-%d", time.Now().UnixNano(), e.seq)
	var id int
	if err := e.conn.QueryRow(`INSERT INTO public.tbl_user (first_name, last_name, email, phone, role) VALUES ($1, 'Student', $2, $2, $3) RETURNING usr_id`,
		purPrefix+role, "purtest-"+tag, role).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.conn.Exec(`INSERT INTO public.tbl_user_role (usr_id, role_id) SELECT $1, role_id FROM public.tbl_role WHERE name = $2`, id, role); err != nil {
		e.t.Fatal(err)
	}
	return uint(id)
}

var purReceiptSeq int64

func nextReceipt() string {
	return fmt.Sprintf("PUR%d%d", time.Now().UnixNano()%100000000, atomic.AddInt64(&purReceiptSeq, 1))
}

type gatewayCalls struct{ n int32 }

// fakeGateway installs a gateway that answers with the result of reply (called once per prompt) and counts the calls.
func fakeGateway(t *testing.T, reply func(amount int64) (*auth.GatewayPaymentResult, error)) *gatewayCalls {
	t.Helper()
	calls := &gatewayCalls{}
	restore := services.SetMpesaGatewayForTest(func(phone string, amount int64, reference, description string) (*auth.GatewayPaymentResult, error) {
		atomic.AddInt32(&calls.n, 1)
		return reply(amount)
	})
	t.Cleanup(restore)
	return calls
}

func paidReply(amount int64) (*auth.GatewayPaymentResult, error) {
	receipt := nextReceipt()
	return &auth.GatewayPaymentResult{Outcome: auth.GatewayOutcomePaid, Message: "Paid", Receipt: receipt,
		Amount: float64(amount), HasAmount: true, CheckoutRequestID: "ws_CO_" + receipt}, nil
}

func (e *purchaseEnv) purchases(uid uint) map[string]models.Purchase {
	e.t.Helper()
	list, err := services.GetMyPurchases(e.ctx, uid)
	if err != nil {
		e.t.Fatalf("my purchases: %v", err)
	}
	// Newest first: the first row of a category wins in this map; use purchaseList for the whole history.
	out := map[string]models.Purchase{}
	for _, p := range list.Purchases {
		if _, seen := out[p.CategoryCode]; !seen {
			out[p.CategoryCode] = p
		}
	}
	return out
}

const purPhone = "0712345678"

func TestStartPurchasePaid(t *testing.T) {
	e := newPurchaseEnv(t)
	uid := e.student("student")
	fakeGateway(t, paidReply)

	res, err := services.StartPurchase(e.ctx, uid, models.StartPurchaseRequest{CategoryCode: "B1", Phone: purPhone})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if res.PurchaseID == 0 || res.Amount != 1000 || res.Payment == nil || res.Payment.Status != services.MpesaStatusCompleted {
		t.Fatalf("result %+v, want a purchase of 1000 with a completed payment", res)
	}
	p := e.purchases(uid)["b1"]
	if p.PurchaseID != res.PurchaseID || p.Status != models.PurchaseStatusPaid || p.NetAmount != 862.07 || p.VATAmount != 137.93 ||
		p.PaidAt == nil || p.MpesaReceiptNumber == nil || *p.MpesaReceiptNumber == "" || p.MpesaPaymentID == nil {
		t.Fatalf("purchase %+v: want paid with net 862.07, VAT 137.93, a paid time, the payment id and the receipt", p)
	}
	// The payment is marked fulfilled, so the reconciler has nothing left to repair.
	var fulfilled bool
	e.conn.QueryRow(`SELECT fulfilled_at IS NOT NULL FROM public.tbl_mpesa_payment WHERE payment_id = $1`, *p.MpesaPaymentID).Scan(&fulfilled)
	if !fulfilled {
		t.Fatal("the payment is marked fulfilled")
	}
	// Buying it again is refused.
	_, err = services.StartPurchase(e.ctx, uid, models.StartPurchaseRequest{CategoryCode: "b1", Phone: purPhone})
	if ie, ok := services.AsInstructorError(err); !ok || ie.Status != http.StatusConflict || ie.Code != "already_purchased" {
		t.Fatalf("second purchase: %v, want 409 already_purchased", err)
	}
}

func TestStartPurchaseRefusals(t *testing.T) {
	e := newPurchaseEnv(t)
	uid := e.student("student")
	calls := fakeGateway(t, paidReply)

	_, err := services.StartPurchase(e.ctx, uid, models.StartPurchaseRequest{CategoryCode: "b1", Phone: "  "})
	ie, ok := services.AsInstructorError(err)
	if !ok || ie.Status != http.StatusUnprocessableEntity || ie.Code != "validation_failed" {
		t.Fatalf("no phone: %v, want 422 validation_failed", err)
	}
	_, err = services.StartPurchase(e.ctx, uid, models.StartPurchaseRequest{CategoryCode: "zz", Phone: purPhone})
	if ie, ok := services.AsInstructorError(err); !ok || ie.Status != http.StatusUnprocessableEntity || ie.Code != "category_invalid" {
		t.Fatalf("bad category: %v, want 422 category_invalid", err)
	}
	if n := atomic.LoadInt32(&calls.n); n != 0 {
		t.Fatalf("the gateway was called %d times for a refused purchase", n)
	}
	if len(e.purchases(uid)) != 0 {
		t.Fatal("a refused purchase leaves no row")
	}
}

func TestStartPurchaseDeclinedCanRetry(t *testing.T) {
	for _, c := range []struct{ name, outcome, status string }{
		{"cancelled", auth.GatewayOutcomeCancelled, services.MpesaStatusCancelled},
		{"failed", auth.GatewayOutcomeFailed, services.MpesaStatusFailed},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newPurchaseEnv(t)
			uid := e.student("student")
			var decline atomic.Bool
			decline.Store(true)
			fakeGateway(t, func(amount int64) (*auth.GatewayPaymentResult, error) {
				if decline.Load() {
					return &auth.GatewayPaymentResult{Outcome: c.outcome, Message: "Declined"}, nil
				}
				return paidReply(amount)
			})

			_, err := services.StartPurchase(e.ctx, uid, models.StartPurchaseRequest{CategoryCode: "c", Phone: purPhone})
			var declined *services.PaymentDeclinedError
			if !errors.As(err, &declined) || declined.Status != c.status {
				t.Fatalf("start: %v, want a declined payment (%s)", err, c.status)
			}
			if p := e.purchases(uid)["c"]; p.Status != models.PurchaseStatusFailed {
				t.Fatalf("purchase %q after a %s payment, want failed", p.Status, c.name)
			}

			decline.Store(false)
			res, err := services.StartPurchase(e.ctx, uid, models.StartPurchaseRequest{CategoryCode: "c", Phone: purPhone})
			if err != nil {
				t.Fatalf("retry: %v", err)
			}
			if p := e.purchases(uid)["c"]; p.PurchaseID != res.PurchaseID || p.Status != models.PurchaseStatusPaid {
				t.Fatalf("retry purchase %+v, want the new row paid", p)
			}
			list, _ := services.GetMyPurchases(e.ctx, uid)
			if list.Count != 2 || list.Purchases[0].Status != "paid" || list.Purchases[1].Status != "failed" {
				t.Fatalf("history %+v, want the paid retry above the failed first try", list.Purchases)
			}
		})
	}
}

func TestStartPurchaseGatewayDownFailsPurchase(t *testing.T) {
	e := newPurchaseEnv(t)
	uid := e.student("student")
	fakeGateway(t, func(int64) (*auth.GatewayPaymentResult, error) {
		return nil, &auth.GatewayError{NotSent: true, Err: errors.New("dial failed")}
	})
	_, err := services.StartPurchase(e.ctx, uid, models.StartPurchaseRequest{CategoryCode: "a", Phone: purPhone})
	var unavailable *services.GatewayUnavailableError
	if !errors.As(err, &unavailable) || unavailable.Code != "gateway_unavailable" {
		t.Fatalf("start: %v, want gateway_unavailable", err)
	}
	if p := e.purchases(uid)["a"]; p.Status != models.PurchaseStatusFailed {
		t.Fatalf("purchase %q when nothing was charged, want failed", p.Status)
	}
}

func TestStartPurchaseTimeoutStaysPendingThenHookPays(t *testing.T) {
	e := newPurchaseEnv(t)
	uid := e.student("student")
	admin := e.student("admin")
	fakeGateway(t, func(int64) (*auth.GatewayPaymentResult, error) {
		return nil, &auth.GatewayError{Timeout: true, Err: errors.New("no answer")}
	})

	_, err := services.StartPurchase(e.ctx, uid, models.StartPurchaseRequest{CategoryCode: "b2", Phone: purPhone})
	var unavailable *services.GatewayUnavailableError
	if !errors.As(err, &unavailable) || unavailable.Code != "gateway_timeout" {
		t.Fatalf("start: %v, want gateway_timeout", err)
	}
	p := e.purchases(uid)["b2"]
	if p.Status != models.PurchaseStatusPending {
		t.Fatalf("purchase %q after a timeout, want pending (the charge may still happen)", p.Status)
	}
	// While it is pending the category cannot be bought a second time.
	_, err = services.StartPurchase(e.ctx, uid, models.StartPurchaseRequest{CategoryCode: "b2", Phone: purPhone})
	if err == nil {
		t.Fatal("a second start while the first is pending must be refused")
	}

	// Staff settle the stuck payment as paid; the reconciler path delivers it through the hook.
	var paymentID int64
	var reference string
	if err := e.conn.QueryRow(`SELECT payment_id, checkout_request_id FROM public.tbl_mpesa_payment WHERE user_id = $1 AND purchase_id = $2`, uid, p.PurchaseID).
		Scan(&paymentID, &reference); err != nil {
		t.Fatalf("find the payment: %v", err)
	}
	if _, err := services.ResolveMpesaPayment(e.ctx, paymentID, admin, models.ResolveMpesaPaymentRequest{Action: models.MpesaResolveActionResolve, Receipt: nextReceipt()}); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	payment, err := services.GetMpesaPaymentStatus(e.ctx, reference)
	if err != nil || payment == nil || payment.Status != services.MpesaStatusCompleted {
		t.Fatalf("payment after the settlement: %+v, %v", payment, err)
	}
	if _, err := services.ReconcileMpesaPayment(e.ctx, payment); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	paid := e.purchases(uid)["b2"]
	if paid.Status != models.PurchaseStatusPaid || paid.NetAmount != 862.07 || paid.VATAmount != 137.93 || paid.PaidAt == nil ||
		paid.MpesaPaymentID == nil || *paid.MpesaPaymentID != paymentID {
		t.Fatalf("purchase after delivery %+v, want paid with the split and the payment id", paid)
	}
	// Delivery is idempotent: the same payment delivered again changes nothing.
	if _, err := services.ReconcileMpesaPayment(e.ctx, payment); err != nil {
		t.Fatalf("second reconcile: %v", err)
	}
	again := e.purchases(uid)["b2"]
	if again.Status != paid.Status || again.NetAmount != paid.NetAmount || again.VATAmount != paid.VATAmount ||
		again.PaidAt == nil || *again.PaidAt != *paid.PaidAt || again.MpesaPaymentID == nil || *again.MpesaPaymentID != *paid.MpesaPaymentID {
		t.Fatalf("second delivery changed the purchase: %+v -> %+v", paid, again)
	}
	list, _ := services.GetMyPurchases(e.ctx, uid)
	if list.Count != 1 {
		t.Fatalf("%d purchases, want 1", list.Count)
	}
}

func TestPurchaseListsForStaff(t *testing.T) {
	e := newPurchaseEnv(t)
	uid := e.student("student")
	fakeGateway(t, paidReply)
	if _, err := services.StartPurchase(e.ctx, uid, models.StartPurchaseRequest{CategoryCode: "a_taxi", Phone: purPhone}); err != nil {
		t.Fatalf("start: %v", err)
	}
	all, err := services.GetPurchases(e.ctx, models.PurchaseFilters{Status: " PAID ", CategoryCode: "A_TAXI"})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range all.Purchases {
		if p.UserID == int64(uid) && p.CategoryCode == "a_taxi" && p.Status == "paid" && p.StudentName != "" {
			found = true
		}
		if p.Status != "paid" || p.CategoryCode != "a_taxi" {
			t.Fatalf("filter let %s/%s through", p.Status, p.CategoryCode)
		}
	}
	if !found || all.Count != len(all.Purchases) {
		t.Fatalf("the paid a_taxi purchase of the test student is in the staff list (count %d)", all.Count)
	}
	none, err := services.GetPurchases(e.ctx, models.PurchaseFilters{Status: "refunded", CategoryCode: "a_taxi", Limit: 5})
	if err != nil || none.Purchases == nil {
		t.Fatalf("an empty list is [] not null: %+v %v", none, err)
	}
}
