package database

import (
	"fmt"
	"github.com/hashemiw/BazarakBackend/internal/config"
	"github.com/hashemiw/BazarakBackend/internal/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func Open(url string) (*gorm.DB, error) {
	return gorm.Open(postgres.Open(url), &gorm.Config{TranslateError: true})
}
func Connect(cfg *config.Config) *gorm.DB {
	db, err := Open(cfg.DBUrl)
	if err != nil {
		panic(err)
	}
	if err = Migrate(db); err != nil {
		panic(err)
	}
	return db
}

// Additive schema migration, serialized across API instances. Existing job tables are retained.
func Migrate(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(73261902)").Error; err != nil {
			return err
		}
		if err := tx.AutoMigrate(&models.User{}, &models.JobPost{}, &models.JobApplication{}, &models.Session{}, &models.Track{}, &models.Module{}, &models.Lesson{}, &models.Prerequisite{}, &models.Question{}, &models.LessonProgress{}, &models.Attempt{}); err != nil {
			return err
		}
		if err := tx.Exec("CREATE UNIQUE INDEX IF NOT EXISTS users_email_lower_unique ON users (LOWER(email))").Error; err != nil {
			return fmt.Errorf("email migration failed: resolve case-insensitive duplicate emails before retrying: %w", err)
		}
		if err := tx.Model(&models.User{}).Where("refresh_token <> ?", "").Update("refresh_token", "").Error; err != nil {
			return err
		}
		return SeedTracks(tx)
	})
}
func SeedTracks(db *gorm.DB) error {
	rows := []models.Track{
		{Slug: "economics", Title: "اقتصاد", Description: "از مفاهیم عمومی تا اقتصاد خرد، کلان و مباحث تخصصی", Position: 1},
		{Slug: "investing", Title: "سرمایه‌گذاری", Description: "اهداف مالی، شناخت دارایی‌ها، تحلیل و مدیریت سبد", Position: 2},
		{Slug: "markets-trading", Title: "بازارهای مالی و معامله‌گری", Description: "سازوکار بازار، مدیریت ریسک، رمزارزها و تمرین معامله‌گری", Position: 3},
	}
	for _, t := range rows {
		if err := db.Where("slug = ?", t.Slug).FirstOrCreate(&t).Error; err != nil {
			return err
		}
	}
	return nil
}
