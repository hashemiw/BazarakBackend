package middleware

import (
	"github.com/gin-gonic/gin"
	"net/http"
	"sync"
	"time"
)

// Fixed-window IP limit, bounded in memory. Use a shared gateway limit for multiple replicas.
func AuthLimit(max int, window time.Duration) gin.HandlerFunc {
	type bucket struct {
		count int
		until time.Time
	}
	var mu sync.Mutex
	buckets := map[string]bucket{}
	return func(c *gin.Context) {
		now := time.Now()
		key := c.ClientIP()
		mu.Lock()
		b := buckets[key]
		if !now.Before(b.until) {
			b = bucket{until: now.Add(window)}
		}
		if len(buckets) >= 10000 {
			for k, v := range buckets {
				if !now.Before(v.until) {
					delete(buckets, k)
				}
			}
		}
		if _, exists := buckets[key]; !exists && len(buckets) >= 10000 {
			mu.Unlock()
			c.AbortWithStatusJSON(429, gin.H{"error": "try again later"})
			return
		}
		b.count++
		buckets[key] = b
		mu.Unlock()
		if b.count > max {
			c.Header("Retry-After", "60")
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "too many authentication attempts"})
			return
		}
		c.Next()
	}
}
func BodyLimit(bytes int64) gin.HandlerFunc {
	return func(c *gin.Context) { c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, bytes); c.Next() }
}
