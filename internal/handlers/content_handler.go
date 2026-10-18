package handlers

import (
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/hashemiw/BazarakBackend/internal/learning"
	"github.com/hashemiw/BazarakBackend/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
)

// Authoring uses append-only positions; published content can be corrected but not reordered or unpublished.
// This keeps learner prerequisites stable. A revision check prevents lost editor updates.
type questionInput struct {
	Prompt       string   `json:"prompt" binding:"required,max=4000"`
	Options      []string `json:"options" binding:"required,min=2,max=8,dive,required,max=1000"`
	CorrectIndex *int     `json:"correct_index" binding:"required"`
	Explanation  string   `json:"explanation" binding:"required,max=4000"`
}
type lessonInput struct {
	ModuleID      uint            `json:"module_id" binding:"required"`
	Title         string          `json:"title" binding:"required,max=200"`
	Summary       string          `json:"summary" binding:"max=1000"`
	Content       string          `json:"content" binding:"max=100000"`
	Minutes       int             `json:"minutes" binding:"required,min=1,max=180"`
	PassPercent   int             `json:"pass_percent" binding:"required,min=1,max=100"`
	Published     bool            `json:"published"`
	Revision      int             `json:"revision"`
	Prerequisites []uint          `json:"prerequisites" binding:"max=30"`
	Questions     []questionInput `json:"questions" binding:"max=100,dive"`
}

func (h *LearningHandler) CreateModule(c *gin.Context) {
	var req struct {
		TrackID uint   `json:"track_id" binding:"required"`
		Title   string `json:"title" binding:"required,max=200"`
	}
	if c.ShouldBindJSON(&req) != nil || strings.TrimSpace(req.Title) == "" {
		c.JSON(400, gin.H{"error": "track_id and title required"})
		return
	}
	var m models.Module
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		var t models.Track
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&t, req.TrackID).Error; err != nil {
			return err
		}
		var pos int
		if err := tx.Model(&models.Module{}).Where("track_id = ?", t.ID).Select("COALESCE(MAX(position), 0)").Scan(&pos).Error; err != nil {
			return err
		}
		m = models.Module{TrackID: t.ID, Title: req.Title, Position: pos + 1}
		return tx.Create(&m).Error
	})
	if err != nil {
		learningError(c, err)
		return
	}
	c.JSON(201, gin.H{"module": m})
}
func (h *LearningHandler) SaveLesson(c *gin.Context) {
	var id uint
	var ok bool
	if c.Param("id") != "" {
		id, ok = pathID(c)
		if !ok {
			return
		}
	}
	var req lessonInput
	if c.ShouldBindJSON(&req) != nil || strings.TrimSpace(req.Title) == "" {
		c.JSON(400, gin.H{"error": "invalid lesson fields"})
		return
	}
	if req.Published && (strings.TrimSpace(req.Content) == "" || len(req.Questions) == 0) {
		c.JSON(400, gin.H{"error": "published lessons require content and a quiz"})
		return
	}
	for _, q := range req.Questions {
		if q.CorrectIndex == nil || *q.CorrectIndex < 0 || *q.CorrectIndex >= len(q.Options) {
			c.JSON(400, gin.H{"error": "invalid correct_index"})
			return
		}
	}
	var l models.Lesson
	bad := errors.New("invalid authoring operation")
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		// Global curriculum lock serializes prerequisite graph edits and publication.
		if err := tx.Exec("SELECT pg_advisory_xact_lock(73261903)").Error; err != nil {
			return err
		}
		var m models.Module
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&m, req.ModuleID).Error; err != nil {
			return err
		}
		if id == 0 {
			var pos int
			if err := tx.Model(&models.Lesson{}).Where("module_id = ?", m.ID).Select("COALESCE(MAX(position), 0)").Scan(&pos).Error; err != nil {
				return err
			}
			l = models.Lesson{ModuleID: m.ID, Position: pos + 1, Revision: 1}
		} else {
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&l, id).Error; err != nil {
				return err
			}
			if l.Revision != req.Revision {
				return learning.ErrConflict
			}
			if l.ModuleID != req.ModuleID || (l.Published && !req.Published) {
				return bad
			}
			l.Revision++
		}
		l.Title = req.Title
		l.Summary = req.Summary
		l.Content = req.Content
		l.Minutes = req.Minutes
		l.PassPercent = req.PassPercent
		l.Published = req.Published
		if err := tx.Save(&l).Error; err != nil {
			return err
		}
		if err := tx.Where("lesson_id = ?", l.ID).Delete(&models.Prerequisite{}).Error; err != nil {
			return err
		}
		unique := map[uint]bool{}
		for _, required := range req.Prerequisites {
			if unique[required] {
				return bad
			}
			unique[required] = true
			if err := tx.Create(&models.Prerequisite{LessonID: l.ID, RequiredLessonID: required}).Error; err != nil {
				return fmt.Errorf("%w: prerequisite does not exist", bad)
			}
		}
		// Validate the complete published graph: newly publishing an earlier draft can add implicit edges.
		var published []models.Lesson
		if err := tx.Where("published = ?", true).Find(&published).Error; err != nil {
			return err
		}
		for _, node := range published {
			parents, err := learning.RequiredIDs(tx, node)
			if err != nil {
				return err
			}
			if err = learning.ValidatePrerequisites(tx, node, parents); err != nil {
				return fmt.Errorf("%w: %s", bad, err)
			}
		}
		if !l.Published {
			if err := learning.ValidatePrerequisites(tx, l, req.Prerequisites); err != nil {
				return fmt.Errorf("%w: %s", bad, err)
			}
		}
		if err := tx.Where("lesson_id = ?", l.ID).Delete(&models.Question{}).Error; err != nil {
			return err
		}
		for i, q := range req.Questions {
			row := models.Question{LessonID: l.ID, Prompt: q.Prompt, Options: q.Options, CorrectIndex: *q.CorrectIndex, Explanation: q.Explanation, Position: i + 1}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, bad) {
			c.JSON(400, gin.H{"error": err.Error()})
		} else {
			learningError(c, err)
		}
		return
	}
	status := 200
	if id == 0 {
		status = 201
	}
	c.JSON(status, gin.H{"lesson": l})
}
func (h *LearningHandler) AdminLessons(c *gin.Context) {
	page := 1
	if c.Query("page") != "" {
		if _, err := fmt.Sscan(c.Query("page"), &page); err != nil || page < 1 || page > 100000 {
			c.JSON(400, gin.H{"error": "invalid page"})
			return
		}
	}
	rows := []models.Lesson{}
	if err := h.DB.Order("module_id, position, id").Limit(50).Offset((page - 1) * 50).Find(&rows).Error; err != nil {
		learningError(c, err)
		return
	}
	c.JSON(200, gin.H{"lessons": rows, "page": page, "page_size": 50})
}
func (h *LearningHandler) AdminLesson(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var l models.Lesson
	var questions []models.Question
	var prerequisites []uint
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).First(&l, id).Error; err != nil {
			return err
		}
		if err := tx.Where("lesson_id = ?", id).Order("position, id").Find(&questions).Error; err != nil {
			return err
		}
		return tx.Model(&models.Prerequisite{}).Where("lesson_id = ?", id).Pluck("required_lesson_id", &prerequisites).Error
	})
	if err != nil {
		learningError(c, err)
		return
	}
	qs := []gin.H{}
	for _, q := range questions {
		qs = append(qs, gin.H{"id": q.ID, "prompt": q.Prompt, "options": q.Options, "correct_index": q.CorrectIndex, "explanation": q.Explanation})
	}
	c.JSON(200, gin.H{"lesson": l, "questions": qs, "prerequisites": prerequisites})
}
func (h *LearningHandler) AdminModules(c *gin.Context) {
	rows := []models.Module{}
	if err := h.DB.Order("track_id, position").Find(&rows).Error; err != nil {
		learningError(c, err)
		return
	}
	c.JSON(200, gin.H{"modules": rows})
}
