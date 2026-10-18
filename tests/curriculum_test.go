package tests

import (
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/hashemiw/BazarakBackend/internal/curriculum"
	"github.com/hashemiw/BazarakBackend/internal/database"
	"github.com/hashemiw/BazarakBackend/internal/learning"
	"github.com/hashemiw/BazarakBackend/internal/models"
	"github.com/hashemiw/BazarakBackend/internal/webui"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestInitialCurriculum(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires PostgreSQL")
	}
	root, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	rootSQL, _ := root.DB()
	defer rootSQL.Close()
	schema := fmt.Sprintf("curriculum_test_%d", time.Now().UnixNano())
	if err = root.Exec("CREATE SCHEMA " + schema).Error; err != nil {
		t.Fatal(err)
	}
	defer root.Exec("DROP SCHEMA " + schema + " CASCADE")
	u, _ := url.Parse(dsn)
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	db, err := database.Open(u.String())
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	defer sqlDB.Close()
	if err = database.Migrate(db); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err = curriculum.Install(db); err != nil {
			t.Fatal(err)
		}
	}
	var count int64
	db.Model(&models.Lesson{}).Count(&count)
	if count != 18 {
		t.Fatalf("lessons: %d", count)
	}
	db.Model(&models.Question{}).Count(&count)
	if count != 60 {
		t.Fatalf("questions: %d", count)
	}
	user := models.User{Name: "Curriculum test", Email: "curriculum@example.test", Password: "unused", Role: models.RoleStudent}
	if err = db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	var tracks []models.Track
	db.Order("position").Find(&tracks)
	for _, track := range tracks {
		var module models.Module
		if err = db.Where("track_id = ?", track.ID).First(&module).Error; err != nil {
			t.Fatal(err)
		}
		var lessons []models.Lesson
		db.Where("module_id = ?", module.ID).Order("position").Find(&lessons)
		if len(lessons) != 6 {
			t.Fatal("each track needs six units")
		}
		for i, l := range lessons {
			if l.Published != true {
				t.Fatal("lesson not published")
			}
			unlocked, e := learning.Unlocked(db, user.ID, l)
			if e != nil || !unlocked {
				t.Fatalf("next unit locked: %s %v", l.Title, e)
			}
			if i+1 < len(lessons) {
				open, e := learning.Unlocked(db, user.ID, lessons[i+1])
				if e != nil || open {
					t.Fatal("future lesson open")
				}
			}
			var questions []models.Question
			db.Where("lesson_id = ?", l.ID).Order("position").Find(&questions)
			var answers []models.Answer
			for _, q := range questions {
				answers = append(answers, models.Answer{QuestionID: q.ID, Option: q.CorrectIndex})
			}
			score, passed, _, e := learning.Grade(questions, answers, l.PassPercent)
			if e != nil || !passed || score != 100 {
				t.Fatal("invalid quiz", e)
			}
			now := time.Now()
			if err = db.Create(&models.LessonProgress{UserID: user.ID, LessonID: l.ID, BestScore: 100, CompletedAt: &now}).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	// An immutable release cannot silently replace content after an editor migration.
	if err = db.Exec("UPDATE curriculum_releases SET digest = ?", "different-release").Error; err != nil {
		t.Fatal(err)
	}
	if err = curriculum.Install(db); err == nil {
		t.Fatal("changed release accepted")
	}
	db.Model(&models.LessonProgress{}).Count(&count)
	if count != 18 {
		t.Fatal("progress lost")
	}
	// Without a release marker, occupied positions must abort the entire import.
	db.Exec("DELETE FROM curriculum_releases")
	if err = curriculum.Install(db); err == nil {
		t.Fatal("occupied curriculum overwritten")
	}
	db.Model(&models.Lesson{}).Count(&count)
	if count != 18 {
		t.Fatal("partial import persisted")
	}
}
func TestWebAssets(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	webui.Register(r)
	for _, path := range []string{"/", "/app.js", "/style.css", "/roadmap.json", "/assets/vazirmatn.woff2"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 {
			t.Fatalf("%s: %d", path, w.Code)
		}
		if w.Header().Get("Content-Security-Policy") == "" {
			t.Fatal("missing CSP")
		}
		if strings.Contains(w.Body.String(), "correct_index") {
			t.Fatal("answer keys exposed")
		}
	}
	for _, path := range []string{"/initial.json", "/curriculum.json", "/api-drafts.json"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 404 {
			t.Fatal("private source exposed")
		}
	}
}
