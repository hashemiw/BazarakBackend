package learning

import (
	"errors"
	"fmt"
	"github.com/hashemiw/BazarakBackend/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

var ErrLocked = errors.New("lesson is locked")
var ErrInvalid = errors.New("invalid answers")
var ErrConflict = errors.New("request or lesson revision conflict")

// RequiredIDs includes all published predecessors plus explicit cross-track prerequisites.
func RequiredIDs(db *gorm.DB, lesson models.Lesson) ([]uint, error) {
	var m models.Module
	if err := db.First(&m, lesson.ModuleID).Error; err != nil {
		return nil, err
	}
	var ids []uint
	err := db.Model(&models.Lesson{}).Joins("JOIN modules ON modules.id = lessons.module_id").Where("modules.track_id = ? AND lessons.published = ? AND (modules.position < ? OR (modules.position = ? AND lessons.position < ?))", m.TrackID, true, m.Position, m.Position, lesson.Position).Pluck("lessons.id", &ids).Error
	if err != nil {
		return nil, err
	}
	var explicit []uint
	if err = db.Model(&models.Prerequisite{}).Where("lesson_id = ?", lesson.ID).Pluck("required_lesson_id", &explicit).Error; err != nil {
		return nil, err
	}
	seen := map[uint]bool{}
	out := []uint{}
	for _, id := range append(ids, explicit...) {
		if !seen[id] {
			out = append(out, id)
			seen[id] = true
		}
	}
	return out, nil
}
func Unlocked(db *gorm.DB, userID uint, l models.Lesson) (bool, error) {
	var done int64
	if err := db.Model(&models.LessonProgress{}).Where("user_id = ? AND lesson_id = ? AND completed_at IS NOT NULL", userID, l.ID).Count(&done).Error; err != nil {
		return false, err
	}
	if done > 0 {
		return true, nil
	}
	ids, err := RequiredIDs(db, l)
	if err != nil {
		return false, err
	}
	if len(ids) == 0 {
		return true, nil
	}
	var count int64
	err = db.Model(&models.LessonProgress{}).Where("user_id = ? AND lesson_id IN ? AND completed_at IS NOT NULL", userID, ids).Count(&count).Error
	return count == int64(len(ids)), err
}
func Grade(qs []models.Question, answers []models.Answer, passPercent int) (int, bool, []models.Feedback, error) {
	if len(qs) == 0 || len(answers) != len(qs) {
		return 0, false, nil, ErrInvalid
	}
	byID := map[uint]int{}
	for _, a := range answers {
		if _, exists := byID[a.QuestionID]; exists {
			return 0, false, nil, ErrInvalid
		}
		byID[a.QuestionID] = a.Option
	}
	correct := 0
	feedback := make([]models.Feedback, 0, len(qs))
	for _, q := range qs {
		option, ok := byID[q.ID]
		if !ok || option < 0 || option >= len(q.Options) {
			return 0, false, nil, ErrInvalid
		}
		right := option == q.CorrectIndex
		if right {
			correct++
		}
		feedback = append(feedback, models.Feedback{QuestionID: q.ID, Correct: right, Explanation: q.Explanation})
	}
	score := correct * 100 / len(qs)
	return score, correct*100 >= passPercent*len(qs), feedback, nil
}
func Submit(db *gorm.DB, userID, lessonID uint, revision int, requestID, hash string, answers []models.Answer) (models.Attempt, error) {
	var result models.Attempt
	err := db.Transaction(func(tx *gorm.DB) error {
		// Serializes all progress writes for a learner, including retries from multiple devices.
		var user models.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, userID).Error; err != nil {
			return err
		}
		err := tx.Where("user_id = ? AND request_id = ?", userID, requestID).First(&result).Error
		if err == nil {
			if result.RequestHash != hash || result.LessonID != lessonID {
				return ErrConflict
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		var l models.Lesson
		if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("published = ?", true).First(&l, lessonID).Error; err != nil {
			return err
		}
		if l.Revision != revision {
			return ErrConflict
		}
		unlocked, err := Unlocked(tx, userID, l)
		if err != nil {
			return err
		}
		if !unlocked {
			return ErrLocked
		}
		var qs []models.Question
		if err = tx.Where("lesson_id = ?", l.ID).Order("position, id").Find(&qs).Error; err != nil {
			return err
		}
		score, passed, feedback, err := Grade(qs, answers, l.PassPercent)
		if err != nil {
			return err
		}
		result = models.Attempt{UserID: userID, LessonID: l.ID, RequestID: requestID, RequestHash: hash, Revision: l.Revision, Score: score, Passed: passed, Answers: answers, Feedback: feedback}
		if err = tx.Create(&result).Error; err != nil {
			return err
		}
		var p models.LessonProgress
		err = tx.Where("user_id = ? AND lesson_id = ?", userID, l.ID).First(&p).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		p.UserID = userID
		p.LessonID = l.ID
		if score > p.BestScore {
			p.BestScore = score
		}
		if passed && p.CompletedAt == nil {
			now := time.Now()
			p.CompletedAt = &now
		}
		return tx.Save(&p).Error
	})
	return result, err
}

// ValidatePrerequisites rejects cycles, including cycles through implicit sequential edges.
func ValidatePrerequisites(db *gorm.DB, l models.Lesson, required []uint) error {
	seen := map[uint]bool{}
	var visit func(uint) error
	visit = func(id uint) error {
		if id == l.ID {
			return fmt.Errorf("prerequisite cycle")
		}
		if seen[id] {
			return nil
		}
		seen[id] = true
		var next models.Lesson
		if err := db.Where("published = ?", true).First(&next, id).Error; err != nil {
			return fmt.Errorf("prerequisite must be a published lesson")
		}
		parents, err := RequiredIDs(db, next)
		if err != nil {
			return err
		}
		for _, p := range parents {
			if err = visit(p); err != nil {
				return err
			}
		}
		return nil
	}
	for _, id := range required {
		if err := visit(id); err != nil {
			return err
		}
	}
	return nil
}
