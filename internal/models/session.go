package models

import "time"

type Session struct {
	ID          string    `gorm:"primaryKey;size:64" json:"-"`
	UserID      uint      `gorm:"not null;index" json:"-"`
	User        User      `gorm:"constraint:OnDelete:CASCADE" json:"-"`
	RefreshHash string    `gorm:"not null;size:64" json:"-"`
	ExpiresAt   time.Time `gorm:"not null;index" json:"-"`
	CreatedAt   time.Time
}
