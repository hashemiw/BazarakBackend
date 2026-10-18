package handlers

import (
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/hashemiw/BazarakBackend/internal/models"
	"github.com/hashemiw/BazarakBackend/pkg/auth"
	"github.com/hashemiw/BazarakBackend/pkg/utils"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"net/http"
	"strings"
	"time"
)

type AuthHandler struct {
	DB     *gorm.DB
	Secret string
}
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

func (h *AuthHandler) tokens(db *gorm.DB, user *models.User) (TokenResponse, error) {
	sid, err := auth.NewID()
	if err != nil {
		return TokenResponse{}, err
	}
	a, r, err := auth.GenerateTokens(user.ID, sid, h.Secret)
	if err != nil {
		return TokenResponse{}, err
	}
	err = db.Create(&models.Session{ID: sid, UserID: user.ID, RefreshHash: auth.HashToken(r), ExpiresAt: time.Now().Add(auth.RefreshTTL)}).Error
	return TokenResponse{a, r}, err
}
func (h *AuthHandler) Signup(c *gin.Context) {
	var req struct {
		Email    string `json:"email" binding:"required,email,max=254"`
		Password string `json:"password" binding:"required,min=8,max=72"`
		Name     string `json:"name" binding:"required,max=120"`
		Position string `json:"position" binding:"max=200"`
		Role     string `json:"role" binding:"omitempty,oneof=student candidate employer"`
	}
	if c.ShouldBindJSON(&req) != nil || len(req.Password) > 72 || strings.TrimSpace(req.Name) == "" {
		c.JSON(400, gin.H{"error": "valid email, name and password (8–72 bytes) required"})
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if req.Role == "" {
		req.Role = models.RoleStudent
	}
	hash, err := utils.HashPassword(req.Password)
	if err != nil {
		c.JSON(500, gin.H{"error": "password hashing failed"})
		return
	}
	user := models.User{Email: req.Email, Password: hash, Name: strings.TrimSpace(req.Name), Position: req.Position, Role: req.Role}
	var tokens TokenResponse
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		var err error
		tokens, err = h.tokens(tx, &user)
		return err
	})
	if err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			c.JSON(409, gin.H{"error": "email already registered"})
		} else {
			c.JSON(500, gin.H{"error": "registration failed"})
		}
		return
	}
	c.JSON(http.StatusCreated, gin.H{"access_token": tokens.AccessToken, "refresh_token": tokens.RefreshToken, "user": user})
}
func (h *AuthHandler) Login(c *gin.Context) {
	var req struct {
		Email    string `json:"email" binding:"required,email"`
		Password string `json:"password" binding:"required,max=72"`
	}
	if c.ShouldBindJSON(&req) != nil {
		c.JSON(400, gin.H{"error": "invalid request"})
		return
	}
	var user models.User
	err := h.DB.Where("LOWER(email) = ?", strings.ToLower(strings.TrimSpace(req.Email))).First(&user).Error
	if err != nil || !utils.CheckPassword(user.Password, req.Password) {
		c.JSON(401, gin.H{"error": "invalid credentials"})
		return
	}
	var tokens TokenResponse
	// Serialize login with password changes so a stale password cannot create a new session.
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		var current models.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, user.ID).Error; err != nil {
			return err
		}
		if current.Password != user.Password {
			return errors.New("credentials changed")
		}
		var err error
		tokens, err = h.tokens(tx, &current)
		return err
	})
	if err != nil {
		c.JSON(500, gin.H{"error": "login failed"})
		return
	}
	c.JSON(200, gin.H{"access_token": tokens.AccessToken, "refresh_token": tokens.RefreshToken, "user": user})
}
func (h *AuthHandler) RefreshToken(c *gin.Context) {
	var req struct {
		RefreshToken string `json:"refresh_token" binding:"required,max=4096"`
	}
	if c.ShouldBindJSON(&req) != nil {
		c.JSON(400, gin.H{"error": "refresh_token required"})
		return
	}
	claims, err := auth.ValidateToken(req.RefreshToken, h.Secret, "refresh")
	if err != nil {
		c.JSON(401, gin.H{"error": "invalid refresh token"})
		return
	}
	a, r, err := auth.GenerateTokens(claims.UserID, claims.SessionID, h.Secret)
	if err != nil {
		c.JSON(500, gin.H{"error": "token generation failed"})
		return
	}
	result := h.DB.Model(&models.Session{}).Where("id = ? AND user_id = ? AND refresh_hash = ? AND expires_at > ?", claims.SessionID, claims.UserID, auth.HashToken(req.RefreshToken), time.Now()).Update("refresh_hash", auth.HashToken(r))
	if result.Error != nil {
		c.JSON(500, gin.H{"error": "refresh failed"})
		return
	}
	if result.RowsAffected != 1 {
		c.JSON(401, gin.H{"error": "refresh token expired, revoked or already used"})
		return
	}
	c.JSON(200, TokenResponse{a, r})
}
func (h *AuthHandler) Logout(c *gin.Context) {
	if err := h.DB.Where("id = ? AND user_id = ?", c.MustGet("session_id"), c.MustGet("user_id")).Delete(&models.Session{}).Error; err != nil {
		c.JSON(500, gin.H{"error": "logout failed"})
		return
	}
	c.Status(204)
}
