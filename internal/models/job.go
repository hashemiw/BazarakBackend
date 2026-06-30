package models

import "time"

type JobPost struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	Title        string    `gorm:"not null" json:"title"`
	Description  string    `gorm:"type:text" json:"description"`
	Salary       string    `gorm:"default:''" json:"salary"`
	Skills       string    `gorm:"default:''" json:"skills"` // comma-separated
	Location     string    `gorm:"default:''" json:"location"`
	Type         string    `gorm:"default:'full-time'" json:"type"` // full-time, part-time, remote, contract
	EmployerID   uint      `gorm:"index" json:"employer_id"`
	Employer     User      `gorm:"foreignKey:EmployerID" json:"employer,omitempty"`
	IsActive     bool      `gorm:"default:true" json:"is_active"`
	AppliedCount int       `gorm:"default:0" json:"applied_count"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type JobApplication struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	JobPostID   uint      `gorm:"index" json:"job_post_id"`
	JobPost     JobPost   `gorm:"foreignKey:JobPostID" json:"job_post,omitempty"`
	UserID      uint      `gorm:"index" json:"user_id"`
	User        User      `gorm:"foreignKey:UserID" json:"user,omitempty"`
	ResumeURL   string    `gorm:"type:varchar(500)" json:"resume_url"`
	CoverLetter string    `gorm:"type:text" json:"cover_letter"`
	Status      string    `gorm:"default:'pending'" json:"status"` // pending, viewed, shortlisted, rejected, hired
	CreatedAt   time.Time `json:"created_at"`
}
