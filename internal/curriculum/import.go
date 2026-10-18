// Package curriculum installs the reviewed initial curriculum as one atomic release.
package curriculum

import (
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"github.com/hashemiw/BazarakBackend/internal/models"
	"gorm.io/gorm"
)

//go:embed initial.json
var content embed.FS

type question struct {
	Prompt       string
	Options      []string
	CorrectIndex int `json:"correct_index"`
	Explanation  string
}
type entry struct {
	Code          string
	ModuleCode    string `json:"module_code"`
	TrackSlug     string `json:"track_slug"`
	Position      int
	Prerequisites []string `json:"prerequisite_codes"`
	Body          struct {
		Title, Summary, Content string
		Minutes                 int
		PassPercent             int `json:"pass_percent"`
		Questions               []question
	} `json:"body_without_resolved_ids"`
}
type release struct {
	ID     string `gorm:"primaryKey"`
	Digest string `gorm:"not null"`
}

func (release) TableName() string { return "curriculum_releases" }

// Install is deliberately immutable: a repeated release is a no-op. It refuses
// occupied positions instead of overwriting editor content or learner history.
func Install(db *gorm.DB) error {
	raw, err := content.ReadFile("initial.json")
	if err != nil {
		return err
	}
	var data struct{ Lessons []entry }
	if err = json.Unmarshal(raw, &data); err != nil {
		return err
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(raw))
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(73261903)").Error; err != nil {
			return err
		}
		if err := tx.AutoMigrate(&release{}); err != nil {
			return err
		}
		var previous release
		result := tx.Where("id = ?", "pelleh-0.1").Find(&previous)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected > 0 {
			if previous.Digest != digest {
				return fmt.Errorf("release changed: create a reviewed content migration")
			}
			return nil
		}
		titles := map[string]string{"E01": "فکر کردن مثل یک اقتصاددان", "I01": "پیش از اولین سرمایه‌گذاری", "M01": "یک معامله چگونه انجام می‌شود؟"}
		modules := map[string]uint{}
		lessons := map[string]uint{}
		for _, e := range data.Lessons {
			if e.Code == "" || lessons[e.Code] != 0 || titles[e.ModuleCode] == "" || e.Position < 1 || e.Body.Content == "" || len(e.Body.Questions) == 0 {
				return fmt.Errorf("invalid lesson %s", e.Code)
			}
			if modules[e.ModuleCode] == 0 {
				var track models.Track
				if err := tx.Where("slug = ?", e.TrackSlug).First(&track).Error; err != nil {
					return err
				}
				m := models.Module{TrackID: track.ID, Title: titles[e.ModuleCode], Position: 1}
				if err := tx.Create(&m).Error; err != nil {
					return fmt.Errorf("module position occupied; import rolled back: %w", err)
				}
				modules[e.ModuleCode] = m.ID
			}
			l := models.Lesson{ModuleID: modules[e.ModuleCode], Title: e.Body.Title, Summary: e.Body.Summary, Content: e.Body.Content, Minutes: e.Body.Minutes, PassPercent: e.Body.PassPercent, Position: e.Position, Published: true, Revision: 1}
			if err := tx.Create(&l).Error; err != nil {
				return err
			}
			lessons[e.Code] = l.ID
			for i, q := range e.Body.Questions {
				if q.CorrectIndex < 0 || q.CorrectIndex >= len(q.Options) {
					return fmt.Errorf("invalid answer %s", e.Code)
				}
				row := models.Question{LessonID: l.ID, Prompt: q.Prompt, Options: q.Options, CorrectIndex: q.CorrectIndex, Explanation: q.Explanation, Position: i + 1}
				if err := tx.Create(&row).Error; err != nil {
					return err
				}
			}
			// Only backwards references are accepted, making import cycles impossible.
			for _, code := range e.Prerequisites {
				id := lessons[code]
				if id == 0 || id == l.ID {
					return fmt.Errorf("invalid prerequisite %s", code)
				}
				if err := tx.Create(&models.Prerequisite{LessonID: l.ID, RequiredLessonID: id}).Error; err != nil {
					return err
				}
			}
		}
		return tx.Create(&release{ID: "pelleh-0.1", Digest: digest}).Error
	})
}
