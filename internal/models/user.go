package models

import "time"

// Role constants
const (
	RoleAdmin     = "admin"
	RoleStudent   = "student"
	RoleEditor    = "editor"
	RoleEmployer  = "employer"
	RoleCandidate = "candidate"
)

type User struct {
	ID       uint   `gorm:"primaryKey" json:"id"`
	Email    string `gorm:"uniqueIndex;not null" json:"email"`
	Password string `gorm:"not null" json:"-"`
	Name     string `gorm:"default:''" json:"name"`
	Position string `gorm:"default:''" json:"position"`
	Role     string `gorm:"default:'student'" json:"role"`
	ImageURL string `gorm:"column:image_url;default:''" json:"image_url"`
	// RefreshToken is a retired legacy field, cleared by migration. New sessions store only hashes.
	RefreshToken string    `gorm:"column:refresh_token;default:''" json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}
