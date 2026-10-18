package middleware

import (
	"github.com/gin-gonic/gin"
	"github.com/hashemiw/BazarakBackend/internal/models"
	"github.com/hashemiw/BazarakBackend/pkg/auth"
	"gorm.io/gorm"
	"net/http"
	"strings"
	"time"
)

func Auth(secret string, db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		parts := strings.Fields(c.GetHeader("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "bearer token required"})
			return
		}
		claims, err := auth.ValidateToken(parts[1], secret, "access")
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
			return
		}
		var count int64
		if err = db.Model(&models.Session{}).Where("id = ? AND user_id = ? AND expires_at > ?", claims.SessionID, claims.UserID, time.Now()).Count(&count).Error; err != nil {
			c.AbortWithStatusJSON(503, gin.H{"error": "authentication unavailable"})
			return
		}
		if count != 1 {
			c.AbortWithStatusJSON(401, gin.H{"error": "session expired or revoked"})
			return
		}
		c.Set("user_id", claims.UserID)
		c.Set("session_id", claims.SessionID)
		c.Next()
	}
}
