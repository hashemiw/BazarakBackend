package handlers

import (
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/hashemiw/BazarakBackend/internal/models"
	"github.com/hashemiw/BazarakBackend/pkg/utils"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
)

type UserHandler struct{ DB *gorm.DB }

func (h *UserHandler) GetProfile(c *gin.Context) {
	var u models.User
	if h.DB.First(&u, c.MustGet("user_id")).Error != nil {
		c.JSON(404, gin.H{"error": "user not found"})
		return
	}
	c.JSON(200, gin.H{"user": u})
}
func (h *UserHandler) UpdateProfile(c *gin.Context) {
	var req struct {
		Name            string `json:"name" binding:"max=120"`
		Position        string `json:"position" binding:"max=200"`
		Email           string `json:"email" binding:"omitempty,email,max=254"`
		Password        string `json:"password" binding:"omitempty,min=8,max=72"`
		CurrentPassword string `json:"current_password"`
	}
	if c.ShouldBindJSON(&req) != nil || len(req.Password) > 72 {
		c.JSON(400, gin.H{"error": "invalid profile fields"})
		return
	}
	denied := errors.New("current password required")
	var user models.User
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, c.MustGet("user_id")).Error; err != nil {
			return err
		}
		if req.Password != "" || (req.Email != "" && req.Email != user.Email) {
			if !utils.CheckPassword(user.Password, req.CurrentPassword) {
				return denied
			}
		}
		if strings.TrimSpace(req.Name) != "" {
			user.Name = strings.TrimSpace(req.Name)
		}
		if req.Position != "" {
			user.Position = req.Position
		}
		if req.Email != "" {
			user.Email = strings.ToLower(strings.TrimSpace(req.Email))
		}
		if req.Password != "" {
			hash, err := utils.HashPassword(req.Password)
			if err != nil {
				return err
			}
			user.Password = hash
			if err = tx.Where("user_id = ?", user.ID).Delete(&models.Session{}).Error; err != nil {
				return err
			}
		}
		return tx.Save(&user).Error
	})
	if err != nil {
		switch {
		case errors.Is(err, denied):
			c.JSON(403, gin.H{"error": denied.Error()})
		case errors.Is(err, gorm.ErrDuplicatedKey):
			c.JSON(409, gin.H{"error": "email already registered"})
		default:
			c.JSON(500, gin.H{"error": "profile update failed"})
		}
		return
	}
	c.JSON(200, gin.H{"user": user, "reauthenticate": req.Password != ""})
}
