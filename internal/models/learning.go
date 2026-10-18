package models

import "time"

type Track struct {
	ID          uint   `gorm:"primaryKey" json:"id"`
	Slug        string `gorm:"uniqueIndex;not null;size:80" json:"slug"`
	Title       string `gorm:"not null" json:"title"`
	Description string `gorm:"type:text" json:"description"`
	Position    int    `gorm:"not null" json:"position"`
}
type Module struct {
	ID       uint   `gorm:"primaryKey" json:"id"`
	TrackID  uint   `gorm:"uniqueIndex:module_order;not null" json:"track_id"`
	Track    Track  `gorm:"constraint:OnDelete:RESTRICT" json:"-"`
	Title    string `gorm:"not null" json:"title"`
	Position int    `gorm:"uniqueIndex:module_order;not null" json:"position"`
}
type Lesson struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	ModuleID    uint      `gorm:"uniqueIndex:lesson_order;not null" json:"module_id"`
	Module      Module    `gorm:"constraint:OnDelete:RESTRICT" json:"-"`
	Title       string    `gorm:"not null" json:"title"`
	Summary     string    `gorm:"type:text" json:"summary"`
	Content     string    `gorm:"type:text" json:"content,omitempty"`
	Position    int       `gorm:"uniqueIndex:lesson_order;not null" json:"position"`
	Minutes     int       `gorm:"not null;default:5" json:"minutes"`
	Published   bool      `gorm:"not null;default:false" json:"published"`
	PassPercent int       `gorm:"not null;default:80" json:"pass_percent"`
	Revision    int       `gorm:"not null;default:1" json:"revision"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Cross-track prerequisites supplement the sequential path within each track.
type Prerequisite struct {
	LessonID         uint   `gorm:"primaryKey" json:"lesson_id"`
	RequiredLessonID uint   `gorm:"primaryKey" json:"required_lesson_id"`
	Lesson           Lesson `gorm:"foreignKey:LessonID;constraint:OnDelete:CASCADE" json:"-"`
	RequiredLesson   Lesson `gorm:"foreignKey:RequiredLessonID;constraint:OnDelete:RESTRICT" json:"-"`
}
type Question struct {
	ID           uint     `gorm:"primaryKey" json:"id"`
	LessonID     uint     `gorm:"not null;index" json:"lesson_id"`
	Lesson       Lesson   `gorm:"constraint:OnDelete:CASCADE" json:"-"`
	Prompt       string   `gorm:"type:text;not null" json:"prompt"`
	Options      []string `gorm:"serializer:json;type:jsonb;not null" json:"options"`
	CorrectIndex int      `gorm:"not null" json:"-"`
	Explanation  string   `gorm:"type:text" json:"-"`
	Position     int      `gorm:"not null" json:"position"`
}
type LessonProgress struct {
	UserID      uint       `gorm:"primaryKey" json:"-"`
	LessonID    uint       `gorm:"primaryKey" json:"lesson_id"`
	User        User       `gorm:"constraint:OnDelete:CASCADE" json:"-"`
	Lesson      Lesson     `gorm:"constraint:OnDelete:RESTRICT" json:"-"`
	BestScore   int        `gorm:"not null" json:"best_score"`
	CompletedAt *time.Time `json:"completed_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}
type Attempt struct {
	ID          uint       `gorm:"primaryKey" json:"id"`
	UserID      uint       `gorm:"uniqueIndex:attempt_request;not null;index" json:"-"`
	User        User       `gorm:"constraint:OnDelete:CASCADE" json:"-"`
	LessonID    uint       `gorm:"not null;index" json:"lesson_id"`
	Lesson      Lesson     `gorm:"constraint:OnDelete:RESTRICT" json:"-"`
	RequestID   string     `gorm:"uniqueIndex:attempt_request;not null;size:80" json:"-"`
	RequestHash string     `gorm:"not null;size:64" json:"-"`
	Revision    int        `gorm:"not null" json:"revision"`
	Score       int        `gorm:"not null" json:"score"`
	Passed      bool       `gorm:"not null" json:"passed"`
	Answers     []Answer   `gorm:"serializer:json;type:jsonb;not null" json:"-"`
	Feedback    []Feedback `gorm:"serializer:json;type:jsonb;not null" json:"feedback"`
	CreatedAt   time.Time  `json:"created_at"`
}
type Answer struct {
	QuestionID uint `json:"question_id"`
	Option     int  `json:"option"`
}
type Feedback struct {
	QuestionID  uint   `json:"question_id"`
	Correct     bool   `json:"correct"`
	Explanation string `json:"explanation"`
}
