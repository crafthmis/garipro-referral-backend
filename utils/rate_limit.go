package utils

import (
	"log"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/models"
)

// CodeRateLimited is the error word of a throttled request (429).
const CodeRateLimited = "rate_limited"

// rateLimitMaxEntries bounds the memory of one limiter: when the table is full and no entry has expired,
// an arbitrary entry is dropped to make room (nobody is locked out by a flood of other addresses).
const rateLimitMaxEntries = 10000

// RateLimit lets one client address (c.ClientIP(), which follows X-Forwarded-For only from the
// TRUSTED_PROXIES) make at most max requests in a window; the window starts at the address's first
// request and the counters are kept in memory (they restart with the server and are per server instance).
// The next request answers 429 rate_limited with a Retry-After header and data.retry_after_seconds, before
// the handler runs, so a throttled request never reaches the database. name labels the log line.
func RateLimit(name string, max int, window time.Duration) gin.HandlerFunc {
	var mu sync.Mutex
	starts := map[string]time.Time{}
	counts := map[string]int{}
	lastSweep := time.Now()

	return func(c *gin.Context) {
		ip := c.ClientIP()
		now := time.Now()

		mu.Lock()
		if now.Sub(lastSweep) >= window {
			for k, s := range starts {
				if now.Sub(s) >= window {
					delete(starts, k)
					delete(counts, k)
				}
			}
			lastSweep = now
		}
		start, known := starts[ip]
		if known && now.Sub(start) >= window {
			known = false
		}
		if !known {
			if len(starts) >= rateLimitMaxEntries {
				for k := range starts {
					delete(starts, k)
					delete(counts, k)
					break
				}
			}
			starts[ip] = now
			counts[ip] = 0
			start = now
		}
		counts[ip]++
		over := counts[ip] > max
		mu.Unlock()

		if !over {
			c.Next()
			return
		}
		wait := int(math.Ceil((window - now.Sub(start)).Seconds()))
		if wait < 1 {
			wait = 1
		}
		log.Printf("[rate-limit] %s: %s throttled, retry in %ds", name, ip, wait)
		c.Header("Retry-After", strconv.Itoa(wait))
		c.AbortWithStatusJSON(http.StatusTooManyRequests, models.APIResponse{
			Success: false,
			Error:   CodeRateLimited,
			Message: "Too many tries. Wait " + strconv.Itoa(wait) + " seconds and try again.",
			Data:    map[string]any{"retry_after_seconds": wait},
		})
	}
}
