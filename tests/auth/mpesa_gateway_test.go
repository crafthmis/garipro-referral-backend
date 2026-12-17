package auth_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"referral.garipro.com/auth"
)

func TestInterpretGatewayReply(t *testing.T) {
	paid := `{"status":"00","message":"ok","checkoutRequestId":"ws_CO_1","merchantMsg":{"status":"00","merchantRequestId":"m1"},
	 "mpesaMetaData":{"Item":[{"Name":"Amount","Value":150},{"Name":"MpesaReceiptNumber","Value":"RKT1234567"}]}}`
	cases := []struct {
		name, body, outcome string
	}{
		{"paid", paid, auth.GatewayOutcomePaid},
		{"00 without receipt stays pending", `{"status":"00"}`, auth.GatewayOutcomePending},
		{"cancelled 1032", `{"Status":1032,"message":"Request Cancelled by user."}`, auth.GatewayOutcomeCancelled},
		{"other capital Status fails", `{"Status":2001}`, auth.GatewayOutcomeFailed},
		{"nested merchantMsg 00 is not success", `{"Status":1032,"merchantMsg":{"status":"00"}}`, auth.GatewayOutcomeCancelled},
		{"lowercase non-00 fails", `{"status":"01","message":"declined"}`, auth.GatewayOutcomeFailed},
		{"receipt on a failure shape is ambiguous", `{"status":"01","mpesaMetaData":{"Item":[{"Name":"MpesaReceiptNumber","Value":"ABC123XYZ9"}]}}`, auth.GatewayOutcomePending},
		{"not json", `<html>`, auth.GatewayOutcomePending},
		{"empty", ``, auth.GatewayOutcomePending},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := auth.InterpretGatewayReply([]byte(c.body))
			if got.Outcome != c.outcome {
				t.Fatalf("outcome = %q, want %q", got.Outcome, c.outcome)
			}
		})
	}

	r := auth.InterpretGatewayReply([]byte(paid))
	if r.Receipt != "RKT1234567" || !r.HasAmount || r.Amount != 150 || r.CheckoutRequestID != "ws_CO_1" || r.MerchantRequestID != "m1" {
		t.Fatalf("paid fields wrong: %+v", r)
	}
}

func TestGatewayHTTPRejected(t *testing.T) {
	for status, want := range map[int]bool{200: false, 400: true, 404: true, 408: false, 425: false, 429: false, 500: false} {
		if got := auth.GatewayHTTPRejected(status); got != want {
			t.Errorf("GatewayHTTPRejected(%d) = %v, want %v", status, got, want)
		}
	}
}

func TestRedactMpesaBody(t *testing.T) {
	out := string(auth.RedactMpesaBody([]byte(`{"phone":"254712345678","receipt":"RKT1234567"}`)))
	if strings.Contains(out, "254712345678") || !strings.Contains(out, "254712***678") || !strings.Contains(out, "RKT1234567") {
		t.Fatalf("redaction wrong: %s", out)
	}
}

func setGatewayEnv(t *testing.T, url string) {
	t.Helper()
	t.Setenv("MPESA_GATEWAY_URL", url)
	t.Setenv("MPESA_TILL_NUMBER", "000001")
	t.Setenv("MPESA_SHORTCODE", "000002")
	t.Setenv("MPESA_GATEWAY_TIMEOUT_SECONDS", "5")
	t.Setenv("GO_ENV", "development")
	t.Setenv("MPESA_ALLOW_REAL_GATEWAY", "")
}

func TestSendGatewayPaymentLocalServer(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		_, _ = w.Write([]byte(`{"status":"00","mpesaMetaData":{"Item":[{"Name":"Amount","Value":20},{"Name":"MpesaReceiptNumber","Value":"TST0000001"}]}}`))
	}))
	defer srv.Close()
	setGatewayEnv(t, srv.URL)

	res, err := auth.SendGatewayPayment("0712345678", 20, "GP-COURSE_CATEGORY-LONG", "GariPro test description")
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != auth.GatewayOutcomePaid || res.Receipt != "TST0000001" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if got["phoneNumber"] != "254712345678" || got["amount"] != "20" || got["shortCode"] != "000001" || got["businessShortCode"] != "000002" {
		t.Fatalf("payload wrong: %v", got)
	}
	if len(got["accountReference"].(string)) > 12 || len(got["description"].(string)) > 13 {
		t.Fatalf("field limits not applied: %v", got)
	}
}

func TestSendGatewayPaymentHardRejection(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusBadRequest) }))
	defer srv.Close()
	setGatewayEnv(t, srv.URL)
	res, err := auth.SendGatewayPayment("0712345678", 20, "REF", "desc")
	if err != nil || res.Outcome != auth.GatewayOutcomeFailed {
		t.Fatalf("a bare 400 must be a failure, got %+v err=%v", res, err)
	}
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusBadGateway) }))
	defer srv2.Close()
	t.Setenv("MPESA_GATEWAY_URL", srv2.URL)
	res, err = auth.SendGatewayPayment("0712345678", 20, "REF", "desc")
	if err != nil || res.Outcome != auth.GatewayOutcomePending {
		t.Fatalf("a bare 502 must stay pending, got %+v err=%v", res, err)
	}
}

// The live host is refused outside production before any connection is made, so no test ever reaches it.
func TestRealGatewayGuard(t *testing.T) {
	setGatewayEnv(t, "https://mpesa.chajagrid.com/stkpush/process")
	res, err := auth.SendGatewayPayment("0712345678", 20, "REF", "desc")
	var gwErr *auth.GatewayError
	if res != nil || !errors.As(err, &gwErr) || !gwErr.NotSent {
		t.Fatalf("live host must be blocked with NotSent, got res=%v err=%v", res, err)
	}
	// A host without a scheme gets https:// and is blocked the same way.
	t.Setenv("MPESA_GATEWAY_URL", "MPESA.chajagrid.com/stkpush/process")
	if _, err := auth.SendGatewayPayment("0712345678", 20, "REF", "desc"); !errors.As(err, &gwErr) || !gwErr.NotSent {
		t.Fatalf("scheme-less live host must be blocked, got %v", err)
	}
}

func TestLocalGatewayNotBlockedAndCounted(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		_, _ = w.Write([]byte(`{"Status":1032}`))
	}))
	defer srv.Close()
	setGatewayEnv(t, srv.URL)
	res, err := auth.SendGatewayPayment("0712345678", 20, "REF", "desc")
	if err != nil || res.Outcome != auth.GatewayOutcomeCancelled || atomic.LoadInt32(&hits) != 1 {
		t.Fatalf("res=%+v err=%v hits=%d", res, err, hits)
	}
}

func TestConnectionNeverEstablished(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close() // nothing listens any more: a dial failure
	setGatewayEnv(t, url)
	_, err := auth.SendGatewayPayment("0712345678", 20, "REF", "desc")
	var gwErr *auth.GatewayError
	if !errors.As(err, &gwErr) || !gwErr.NotSent {
		t.Fatalf("a dial failure must be NotSent, got %v", err)
	}
}

func TestMissingShortCodes(t *testing.T) {
	setGatewayEnv(t, "http://127.0.0.1:1")
	t.Setenv("MPESA_TILL_NUMBER", "")
	if _, err := auth.SendGatewayPayment("0712345678", 20, "REF", "desc"); err == nil {
		t.Fatal("missing till must be an error")
	}
}
