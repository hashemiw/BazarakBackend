package middleware

import (
	"net/http"

	"github.com/hashemiw/BazarakBackend/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RequireRole restricts a route to users whose role is in allowedRoles.
// It also stores the loaded user in context under "current_user" for handlers to reuse.
func RequireRole(db *gorm.DB, allowedRoles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := c.MustGet("user_id").(uint)

		var user models.User
		if err := db.First(&user, userID).Error; err != nil {
			c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "user not found"})
			return
		}

		for _, r := range allowedRoles {
			if user.Role == r {
				c.Set("current_user", user)
				c.Next()
				return
			}
		}

		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "access denied"})
	}
}
