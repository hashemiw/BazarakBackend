package handlers

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/hashemiw/BazarakBackend/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type JobHandler struct {
	DB *gorm.DB
}

// CreateJobPost lets an employer or admin publish a new job post.
func (h *JobHandler) CreateJobPost(c *gin.Context) {
	userID := c.MustGet("user_id").(uint)

	var req struct {
		Title       string   `json:"title" binding:"required"`
		Description string   `json:"description" binding:"required"`
		Salary      string   `json:"salary"`
		Skills      []string `json:"skills"`
		Location    string   `json:"location"`
		Type        string   `json:"type"`
	}

	if err := c.BindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	jobType := req.Type
	if jobType == "" {
		jobType = "full-time"
	}

	job := models.JobPost{
		Title:       req.Title,
		Description: req.Description,
		Salary:      req.Salary,
		Skills:      strings.Join(req.Skills, ", "),
		Location:    req.Location,
		Type:        jobType,
		EmployerID:  userID,
		IsActive:    true,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	if err := h.DB.Create(&job).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create job post"})
		return
	}

	h.DB.Preload("Employer", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "name", "image_url")
	}).First(&job, job.ID)

	c.JSON(http.StatusCreated, job)
}

// GetAllJobPosts returns a public list of active job posts, optionally filtered.
func (h *JobHandler) GetAllJobPosts(c *gin.Context) {
	var jobs []models.JobPost

	query := h.DB.Model(&models.JobPost{}).Where("is_active = ?", true)

	if q := c.Query("q"); q != "" {
		query = query.Where("title ILIKE ? OR description ILIKE ?", "%"+q+"%", "%"+q+"%")
	}
	if location := c.Query("location"); location != "" {
		query = query.Where("location = ?", location)
	}
	if jobType := c.Query("type"); jobType != "" {
		query = query.Where("type = ?", jobType)
	}

	if err := query.Order("created_at desc").
		Preload("Employer", func(db *gorm.DB) *gorm.DB {
			return db.Select("id", "name", "image_url")
		}).
		Find(&jobs).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch jobs"})
		return
	}

	c.JSON(http.StatusOK, jobs)
}

// GetJobPost returns the details of a single job post.
func (h *JobHandler) GetJobPost(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid job id"})
		return
	}

	var job models.JobPost
	if err := h.DB.Preload("Employer", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "name", "image_url")
	}).First(&job, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "job not found"})
		return
	}

	c.JSON(http.StatusOK, job)
}

// ApplyForJob lets the current user apply to a job post.
func (h *JobHandler) ApplyForJob(c *gin.Context) {
	userID := c.MustGet("user_id").(uint)

	jobID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid job id"})
		return
	}

	var req struct {
		ResumeURL   string `json:"resume_url"`
		CoverLetter string `json:"cover_letter"`
	}
	if err := c.BindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	var job models.JobPost
	if err := h.DB.First(&job, jobID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "job not found"})
		return
	}
	if !job.IsActive {
		c.JSON(http.StatusBadRequest, gin.H{"error": "job is no longer active"})
		return
	}

	var existingCount int64
	h.DB.Model(&models.JobApplication{}).
		Where("job_post_id = ? AND user_id = ?", jobID, userID).
		Count(&existingCount)
	if existingCount > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "you have already applied to this job"})
		return
	}

	application := models.JobApplication{
		JobPostID:   uint(jobID),
		UserID:      userID,
		ResumeURL:   req.ResumeURL,
		CoverLetter: req.CoverLetter,
		Status:      "pending",
		CreatedAt:   time.Now(),
	}

	if err := h.DB.Create(&application).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to apply"})
		return
	}

	h.DB.Model(&models.JobPost{}).Where("id = ?", jobID).
		Update("applied_count", gorm.Expr("applied_count + 1"))

	c.JSON(http.StatusCreated, application)
}

// GetMyApplications returns the applications submitted by the current user.
func (h *JobHandler) GetMyApplications(c *gin.Context) {
	userID := c.MustGet("user_id").(uint)

	var applications []models.JobApplication
	if err := h.DB.Where("user_id = ?", userID).
		Preload("JobPost", func(db *gorm.DB) *gorm.DB {
			return db.Select("id", "title", "employer_id")
		}).
		Preload("JobPost.Employer", func(db *gorm.DB) *gorm.DB {
			return db.Select("id", "name", "image_url")
		}).
		Order("created_at desc").
		Find(&applications).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch applications"})
		return
	}

	c.JSON(http.StatusOK, applications)
}

// GetJobApplications lists applicants for a job. Only the job's owner or an admin can view it.
func (h *JobHandler) GetJobApplications(c *gin.Context) {
	userID := c.MustGet("user_id").(uint)

	jobID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid job id"})
		return
	}

	var job models.JobPost
	if err := h.DB.First(&job, jobID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "job not found"})
		return
	}

	currentUser := c.MustGet("current_user").(models.User)
	if job.EmployerID != userID && currentUser.Role != models.RoleAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied"})
		return
	}

	var applications []models.JobApplication
	if err := h.DB.Where("job_post_id = ?", jobID).
		Preload("User", func(db *gorm.DB) *gorm.DB {
			return db.Select("id", "name", "email", "image_url")
		}).
		Order("created_at desc").
		Find(&applications).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch applications"})
		return
	}

	c.JSON(http.StatusOK, applications)
}

// UpdateApplicationStatus lets the job owner or an admin change an application's status.
func (h *JobHandler) UpdateApplicationStatus(c *gin.Context) {
	userID := c.MustGet("user_id").(uint)

	appID, err := strconv.ParseUint(c.Param("app_id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid application id"})
		return
	}

	var req struct {
		Status string `json:"status" binding:"required,oneof=pending viewed shortlisted rejected hired"`
	}
	if err := c.BindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid status"})
		return
	}

	var application models.JobApplication
	if err := h.DB.Preload("JobPost").First(&application, appID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "application not found"})
		return
	}

	currentUser := c.MustGet("current_user").(models.User)
	if application.JobPost.EmployerID != userID && currentUser.Role != models.RoleAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied"})
		return
	}

	if err := h.DB.Model(&application).Update("status", req.Status).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update status"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "updated", "new_status": req.Status})
}

// GetMyJobPosts returns the job posts created by the current employer/admin.
func (h *JobHandler) GetMyJobPosts(c *gin.Context) {
	userID := c.MustGet("user_id").(uint)

	var jobs []models.JobPost
	if err := h.DB.Where("employer_id = ?", userID).
		Order("created_at desc").
		Find(&jobs).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch jobs"})
		return
	}

	c.JSON(http.StatusOK, jobs)
}
