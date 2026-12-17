package utils_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/utils"
)

func limited(max int, window time.Duration) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/x", utils.RateLimit("test", max, window), func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
	return r
}

func hit(r *gin.Engine, ip string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/x", nil)
	req.RemoteAddr = ip + ":4000"
	r.ServeHTTP(w, req)
	return w
}

func TestRateLimitThrottlesAfterMax(t *testing.T) {
	r := limited(3, time.Minute)
	for i := 1; i <= 3; i++ {
		if w := hit(r, "10.0.0.1"); w.Code != http.StatusOK {
			t.Fatalf("request %d: %d, want 200", i, w.Code)
		}
	}
	w := hit(r, "10.0.0.1")
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("request 4: %d, want 429", w.Code)
	}
	wait, err := strconv.Atoi(w.Header().Get("Retry-After"))
	if err != nil || wait < 1 || wait > 60 {
		t.Fatalf("Retry-After %q, want 1..60", w.Header().Get("Retry-After"))
	}
	var body struct {
		Success bool   `json:"success"`
		Error   string `json:"error"`
		Message string `json:"message"`
		Data    struct {
			RetryAfter int `json:"retry_after_seconds"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Success || body.Error != utils.CodeRateLimited || body.Data.RetryAfter != wait || body.Message == "" {
		t.Fatalf("body %s, want success false, error %q, retry_after_seconds %d and a message", w.Body.String(), utils.CodeRateLimited, wait)
	}
}

func TestRateLimitCountsAddressesApart(t *testing.T) {
	r := limited(1, time.Minute)
	if hit(r, "10.0.0.1").Code != http.StatusOK || hit(r, "10.0.0.2").Code != http.StatusOK {
		t.Fatal("each address has its own allowance")
	}
	if hit(r, "10.0.0.1").Code != http.StatusTooManyRequests {
		t.Fatal("the first address is over its allowance")
	}
	if hit(r, "10.0.0.2").Code != http.StatusTooManyRequests {
		t.Fatal("the second address is over its allowance")
	}
	if hit(r, "10.0.0.3").Code != http.StatusOK {
		t.Fatal("a third address is not affected")
	}
}

func TestRateLimitWindowReopens(t *testing.T) {
	r := limited(1, 200*time.Millisecond)
	hit(r, "10.0.0.1")
	if hit(r, "10.0.0.1").Code != http.StatusTooManyRequests {
		t.Fatal("second request inside the window must be throttled")
	}
	time.Sleep(300 * time.Millisecond)
	if hit(r, "10.0.0.1").Code != http.StatusOK {
		t.Fatal("after the window the address may try again")
	}
}

// Many distinct addresses neither get throttled nor break the limiter (the table is bounded and idle
// entries are swept; neither is visible from outside, so this checks the limiter keeps answering).
func TestRateLimitSurvivesManyAddresses(t *testing.T) {
	r := limited(1, 50*time.Millisecond)
	for i := 0; i < 12000; i++ {
		ip := fmt.Sprintf("10.%d.%d.%d", (i>>16)&255, (i>>8)&255, i&255)
		if w := hit(r, ip); w.Code != http.StatusOK {
			t.Fatalf("address %s: %d, want 200", ip, w.Code)
		}
	}
	time.Sleep(100 * time.Millisecond)
	if hit(r, "10.0.0.0").Code != http.StatusOK {
		t.Fatal("an old address may try again after the window")
	}
}
