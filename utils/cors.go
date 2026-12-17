package utils

import (
	"github.com/gin-gonic/gin"
)

// CORSMiddleware allows all origins and common headers/methods.
// Origin is echoed back to support credentialed browser requests.
func CORSMiddleware(_ string) gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.Request.Header.Get("Origin")

		if origin == "" {
			// Non-browser and same-origin requests may not send Origin.
			c.Header("Access-Control-Allow-Origin", "*")
		} else {
			// Echoing Origin keeps credentialed requests valid.
			c.Header("Access-Control-Allow-Origin", origin)
		}

		c.Header("Vary", "Origin")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Content-Length, Accept-Encoding, Accept, Authorization, X-Requested-With, x-tenant-hash")
		c.Header("Access-Control-Expose-Headers", "Content-Disposition")
		c.Header("Access-Control-Allow-Credentials", "true")
		c.Header("Access-Control-Max-Age", "86400")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}

		c.Next()
	}
}
