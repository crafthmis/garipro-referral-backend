package services_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"referral.garipro.com/services"
)

func TestMaskPhoneForDisplay(t *testing.T) {
	for in, want := range map[string]string{
		"254712345678":  "0712 ••• 678",
		"+254712345678": "0712 ••• 678",
		"0712345678":    "0712 ••• 678",
		"123":           "•••",
	} {
		if got := services.MaskPhoneForDisplay(in); got != want {
			t.Errorf("MaskPhoneForDisplay(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMapMpesaResolveDBError(t *testing.T) {
	cases := []struct {
		code, msg string
		status    int
	}{
		{"P0404", "payment_not_found", http.StatusNotFound},
		{"P0409", "payment_not_pending", http.StatusConflict},
		{"P0409", "receipt_taken", http.StatusConflict},
		{"22023", "invalid_receipt", http.StatusUnprocessableEntity},
		{"22023", "invalid_action", http.StatusUnprocessableEntity},
	}
	for _, c := range cases {
		err := services.MapMpesaResolveDBError(&pgconn.PgError{Code: c.code, Message: c.msg})
		var pe *services.PaymentError
		if !errors.As(err, &pe) || pe.Status != c.status || pe.Code != c.msg {
			t.Errorf("%s/%s mapped to %v", c.code, c.msg, err)
		}
	}
	other := errors.New("boom")
	if services.MapMpesaResolveDBError(other) != other {
		t.Error("unknown errors must pass through")
	}
}
