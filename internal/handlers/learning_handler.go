package handlers

import (
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/hashemiw/BazarakBackend/internal/learning"
	"github.com/hashemiw/BazarakBackend/internal/models"
	"github.com/hashemiw/BazarakBackend/pkg/auth"
	"gorm.io/gorm"
	"strconv"
)

type LearningHandler struct{ DB *gorm.DB }

func pathID(c *gin.Context) (uint, bool) {
	v, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || v == 0 {
		c.JSON(400, gin.H{"error": "invalid id"})
		return 0, false
	}
	return uint(v), true
}
func learningError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(404, gin.H{"error": "not found"})
	case errors.Is(err, learning.ErrLocked):
		c.JSON(403, gin.H{"error": "complete prerequisite lessons first"})
	case errors.Is(err, learning.ErrConflict):
		c.JSON(409, gin.H{"error": "revision changed or request_id reused with different answers"})
	case errors.Is(err, learning.ErrInvalid):
		c.JSON(400, gin.H{"error": "submit exactly one valid option for every question"})
	default:
		c.JSON(500, gin.H{"error": "learning service unavailable"})
	}
}
func (h *LearningHandler) Tracks(c *gin.Context) {
	tracks := []models.Track{}
	if err := h.DB.Order("position, id").Find(&tracks).Error; err != nil {
		learningError(c, err)
		return
	}
	c.JSON(200, gin.H{"tracks": tracks})
}

type lessonCard struct {
	ID        uint   `json:"id"`
	Title     string `json:"title"`
	Summary   string `json:"summary"`
	Position  int    `json:"position"`
	Minutes   int    `json:"minutes"`
	Revision  int    `json:"revision"`
	Unlocked  bool   `json:"unlocked"`
	Completed bool   `json:"completed"`
	BestScore int    `json:"best_score"`
}
type moduleView struct {
	ID       uint         `json:"id"`
	Title    string       `json:"title"`
	Position int          `json:"position"`
	Lessons  []lessonCard `json:"lessons"`
}

func (h *LearningHandler) Track(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var track models.Track
	if err := h.DB.First(&track, id).Error; err != nil {
		learningError(c, err)
		return
	}
	modules := []models.Module{}
	if err := h.DB.Where("track_id = ?", id).Order("position, id").Find(&modules).Error; err != nil {
		learningError(c, err)
		return
	}
	uid := c.MustGet("user_id").(uint)
	var progress []models.LessonProgress
	if err := h.DB.Where("user_id = ?", uid).Find(&progress).Error; err != nil {
		learningError(c, err)
		return
	}
	byID := map[uint]models.LessonProgress{}
	for _, p := range progress {
		byID[p.LessonID] = p
	}
	views := []moduleView{}
	total, completed := 0, 0
	for _, m := range modules {
		var lessons []models.Lesson
		if err := h.DB.Where("module_id = ? AND published = ?", m.ID, true).Order("position, id").Find(&lessons).Error; err != nil {
			learningError(c, err)
			return
		}
		view := moduleView{ID: m.ID, Title: m.Title, Position: m.Position, Lessons: []lessonCard{}}
		for _, l := range lessons {
			unlocked, err := learning.Unlocked(h.DB, uid, l)
			if err != nil {
				learningError(c, err)
				return
			}
			p := byID[l.ID]
			done := p.CompletedAt != nil
			if done {
				completed++
			}
			total++
			view.Lessons = append(view.Lessons, lessonCard{l.ID, l.Title, l.Summary, l.Position, l.Minutes, l.Revision, unlocked, done, p.BestScore})
		}
		views = append(views, view)
	}
	c.JSON(200, gin.H{"track": track, "modules": views, "progress": gin.H{"completed": completed, "total": total}})
}
func (h *LearningHandler) Lesson(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var l models.Lesson
	if err := h.DB.Where("published = ?", true).First(&l, id).Error; err != nil {
		learningError(c, err)
		return
	}
	unlocked, err := learning.Unlocked(h.DB, c.MustGet("user_id").(uint), l)
	if err != nil {
		learningError(c, err)
		return
	}
	if !unlocked {
		learningError(c, learning.ErrLocked)
		return
	}
	c.JSON(200, gin.H{"lesson": l})
}
func (h *LearningHandler) Quiz(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var l models.Lesson
	questions := []models.Question{}
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Raw("SELECT * FROM lessons WHERE id = ? AND published = true FOR SHARE", id).Scan(&l).Error; err != nil {
			return err
		}
		if l.ID == 0 {
			return gorm.ErrRecordNotFound
		}
		ok, err := learning.Unlocked(tx, c.MustGet("user_id").(uint), l)
		if err != nil {
			return err
		}
		if !ok {
			return learning.ErrLocked
		}
		return tx.Where("lesson_id = ?", id).Order("position, id").Find(&questions).Error
	})
	if err != nil {
		learningError(c, err)
		return
	}
	c.JSON(200, gin.H{"lesson_id": id, "revision": l.Revision, "pass_percent": l.PassPercent, "questions": questions})
}
func (h *LearningHandler) Submit(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req struct {
		RequestID string          `json:"request_id" binding:"required,min=8,max=80"`
		Revision  int             `json:"revision" binding:"required,min=1"`
		Answers   []models.Answer `json:"answers" binding:"required,min=1,max=100"`
	}
	if c.ShouldBindJSON(&req) != nil {
		c.JSON(400, gin.H{"error": "request_id, revision and answers are required"})
		return
	}
	payload, _ := json.Marshal(req)
	attempt, err := learning.Submit(h.DB, c.MustGet("user_id").(uint), id, req.Revision, req.RequestID, auth.HashToken(string(payload)), req.Answers)
	if err != nil {
		learningError(c, err)
		return
	}
	c.JSON(200, gin.H{"attempt": attempt})
}
func (h *LearningHandler) Progress(c *gin.Context) {
	rows := []models.LessonProgress{}
	if err := h.DB.Where("user_id = ?", c.MustGet("user_id")).Order("lesson_id").Find(&rows).Error; err != nil {
		learningError(c, err)
		return
	}
	c.JSON(200, gin.H{"progress": rows})
}
func (h *LearningHandler) Attempts(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 || page > 100000 {
		c.JSON(400, gin.H{"error": "invalid page"})
		return
	}
	rows := []models.Attempt{}
	if err := h.DB.Where("user_id = ?", c.MustGet("user_id")).Order("id DESC").Limit(20).Offset((page - 1) * 20).Find(&rows).Error; err != nil {
		learningError(c, err)
		return
	}
	c.JSON(200, gin.H{"attempts": rows, "page": page, "page_size": 20})
}
