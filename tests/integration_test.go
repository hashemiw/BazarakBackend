package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/hashemiw/BazarakBackend/internal/config"
	"github.com/hashemiw/BazarakBackend/internal/database"
	"github.com/hashemiw/BazarakBackend/internal/models"
	"github.com/hashemiw/BazarakBackend/internal/routes"
)

func TestLearningAPI(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	root, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	rootSQL, _ := root.DB()
	defer rootSQL.Close()
	schema := fmt.Sprintf("pelleh_test_%d", time.Now().UnixNano())
	if err = root.Exec("CREATE SCHEMA " + schema).Error; err != nil {
		t.Fatal(err)
	}
	defer root.Exec("DROP SCHEMA " + schema + " CASCADE")
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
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
	legacy := models.User{Email: "legacy@example.com", Password: "legacy-hash", Name: "Legacy", Role: models.RoleCandidate, RefreshToken: "retired-plaintext-token"}
	if err = db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	legacyJob := models.JobPost{Title: "Existing job", EmployerID: legacy.ID}
	if err = db.Create(&legacyJob).Error; err != nil {
		t.Fatal(err)
	}
	if err = database.Migrate(db); err != nil {
		t.Fatal("migration not repeatable", err)
	}
	var preserved models.User
	if err = db.First(&preserved, legacy.ID).Error; err != nil || preserved.Role != models.RoleCandidate || preserved.RefreshToken != "" {
		t.Fatal("legacy user migration", err)
	}
	var preservedJob models.JobPost
	if err = db.First(&preservedJob, legacyJob.ID).Error; err != nil || preservedJob.Title != "Existing job" {
		t.Fatal("legacy job migration", err)
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(gin.Recovery())
	_ = r.SetTrustedProxies(nil)
	routes.Register(r, db, &config.Config{JWTSecret: "integration-secret-at-least-thirty-two-bytes", FrontendURL: "http://localhost:5173"})
	call := func(method, path, token string, body interface{}) (int, map[string]interface{}) {
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		out := map[string]interface{}{}
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	must := func(want int, method, path, token string, body interface{}) map[string]interface{} {
		t.Helper()
		code, out := call(method, path, token, body)
		if code != want {
			t.Fatalf("%s %s: wanted %d got %d: %#v", method, path, want, code, out)
		}
		return out
	}
	signup := func(email string) map[string]interface{} {
		return must(201, "POST", "/auth/signup", "", gin.H{"email": email, "password": "test-password-123", "name": "یادگیرنده"})
	}
	must(200, "GET", "/readyz", "", nil)
	tracks := must(200, "GET", "/api/tracks", "", nil)["tracks"].([]interface{})
	if len(tracks) != 3 {
		t.Fatal("expected three tracks")
	}
	must(400, "POST", "/auth/signup", "", gin.H{"email": "bad@example.com", "password": "test-password-123", "name": "x", "role": "admin"})
	student := signup("student@example.com")
	token := student["access_token"].(string)
	refresh := student["refresh_token"].(string)
	studentID := uint(student["user"].(map[string]interface{})["id"].(float64))
	if student["user"].(map[string]interface{})["role"] != "student" {
		t.Fatal("default role")
	}
	must(409, "POST", "/auth/signup", "", gin.H{"email": "STUDENT@example.com", "password": "test-password-123", "name": "x"})
	editor := signup("editor@example.com")
	editorToken := editor["access_token"].(string)
	if err = db.Model(&models.User{}).Where("email = ?", "editor@example.com").Update("role", models.RoleEditor).Error; err != nil {
		t.Fatal(err)
	}
	must(403, "GET", "/api/admin/lessons", token, nil)
	module := func(trackID float64) uint {
		out := must(201, "POST", "/api/admin/modules", editorToken, gin.H{"track_id": trackID, "title": "فصل اول"})
		return uint(out["module"].(map[string]interface{})["id"].(float64))
	}
	m1 := module(tracks[0].(map[string]interface{})["id"].(float64))
	m2 := module(tracks[1].(map[string]interface{})["id"].(float64))
	m3 := module(tracks[2].(map[string]interface{})["id"].(float64))
	lessonBody := func(mid uint, published bool, pre []uint) gin.H {
		return gin.H{"module_id": mid, "title": "درس آزمایشی", "content": "متن درس", "minutes": 5, "pass_percent": 80, "published": published, "prerequisites": pre, "questions": []gin.H{{"prompt": "کدام؟", "options": []string{"الف", "ب"}, "correct_index": 1, "explanation": "ب درست است"}}}
	}
	create := func(mid uint, published bool, pre []uint) uint {
		out := must(201, "POST", "/api/admin/lessons", editorToken, lessonBody(mid, published, pre))
		return uint(out["lesson"].(map[string]interface{})["id"].(float64))
	}
	first := create(m1, true, nil)
	second := create(m1, true, nil)
	independent := create(m2, true, nil)
	cross := create(m3, true, []uint{second})
	draft := create(m2, false, nil)
	later := create(m2, true, nil)
	cyclicPublication := lessonBody(m2, true, []uint{later})
	cyclicPublication["revision"] = 1
	must(400, "PUT", fmt.Sprintf("/api/admin/lessons/%d", draft), editorToken, cyclicPublication)
	path := func(id uint, suffix string) string { return fmt.Sprintf("/api/lessons/%d%s", id, suffix) }
	must(401, "GET", path(first, ""), "", nil)
	must(403, "GET", path(second, ""), token, nil)
	must(200, "GET", path(independent, ""), token, nil)
	must(403, "GET", path(cross, ""), token, nil)
	must(404, "GET", path(draft, ""), token, nil)
	quiz := must(200, "GET", path(first, "/quiz"), token, nil)
	encoded, _ := json.Marshal(quiz)
	if bytes.Contains(encoded, []byte("correct_index")) || bytes.Contains(encoded, []byte("explanation")) {
		t.Fatal("quiz leaked answers")
	}
	qid := uint(quiz["questions"].([]interface{})[0].(map[string]interface{})["id"].(float64))
	answers := func(request string, revision int, qid uint, option int) gin.H {
		return gin.H{"request_id": request, "revision": revision, "answers": []gin.H{{"question_id": qid, "option": option}}}
	}
	must(400, "POST", path(first, "/attempts"), token, answers("bad-option", 1, qid, -1))
	failed := must(200, "POST", path(first, "/attempts"), token, answers("first-fail", 1, qid, 0))
	if failed["attempt"].(map[string]interface{})["passed"].(bool) {
		t.Fatal("failed attempt passed")
	}
	must(403, "GET", path(second, ""), token, nil)
	payload := answers("first-pass", 1, qid, 1)
	passed := must(200, "POST", path(first, "/attempts"), token, payload)
	retry := must(200, "POST", path(first, "/attempts"), token, payload)
	if passed["attempt"].(map[string]interface{})["id"] != retry["attempt"].(map[string]interface{})["id"] {
		t.Fatal("retry duplicated attempt")
	}
	must(409, "POST", path(first, "/attempts"), token, answers("first-pass", 1, qid, 0))
	must(200, "GET", path(second, ""), token, nil)
	// Concurrent retries create one result and one progress update.
	quiz2 := must(200, "GET", path(second, "/quiz"), token, nil)
	qid2 := uint(quiz2["questions"].([]interface{})[0].(map[string]interface{})["id"].(float64))
	payload2 := answers("parallel-pass", 1, qid2, 1)
	var wg sync.WaitGroup
	codes := make(chan int, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, _ := call("POST", path(second, "/attempts"), token, payload2)
			codes <- code
		}()
	}
	wg.Wait()
	close(codes)
	for code := range codes {
		if code != 200 {
			t.Fatal("concurrent submit", code)
		}
	}
	var count int64
	db.Model(&models.Attempt{}).Where("request_id = ?", "parallel-pass").Count(&count)
	if count != 1 {
		t.Fatal("duplicate concurrent attempt")
	}
	// XP comes from distinct completions only; passing a review again adds activity, not XP.
	must(200, "POST", path(first, "/attempts"), token, answers("review-pass", 1, qid, 1))
	motivation := must(200, "GET", "/api/motivation", token, nil)
	if motivation["xp"].(float64) != 100 || motivation["completed"].(float64) != 2 || !motivation["today_done"].(bool) || motivation["review_lesson_id"].(float64) == 0 {
		t.Fatal("unexpected motivation", motivation)
	}
	must(401, "GET", "/api/motivation", "", nil)
	must(200, "GET", path(cross, ""), token, nil)
	// Another learner has independent progress and cannot inherit unlocks.
	other := signup("other@example.com")
	otherToken := other["access_token"].(string)
	must(403, "GET", path(second, ""), otherToken, nil)
	rows := must(200, "GET", "/api/progress", otherToken, nil)["progress"].([]interface{})
	if len(rows) != 0 {
		t.Fatal("progress leak")
	}
	if fresh := must(200, "GET", "/api/motivation", otherToken, nil); fresh["xp"].(float64) != 0 || fresh["review_lesson_id"].(float64) != 0 {
		t.Fatal("motivation leak", fresh)
	}
	// Published-content edits are versioned, stale submissions and cycles are rejected.
	edit := lessonBody(m1, true, nil)
	edit["revision"] = 1
	must(200, "PUT", fmt.Sprintf("/api/admin/lessons/%d", first), editorToken, edit)
	must(409, "POST", path(first, "/attempts"), otherToken, answers("stale-request", 1, qid, 1))
	must(409, "PUT", fmt.Sprintf("/api/admin/lessons/%d", first), editorToken, edit)
	edit["revision"] = 2
	edit["prerequisites"] = []uint{second}
	must(400, "PUT", fmt.Sprintf("/api/admin/lessons/%d", first), editorToken, edit)
	must(200, "GET", "/api/attempts", token, nil)
	// Refresh is one-time, access and refresh tokens are not interchangeable.
	must(401, "GET", "/api/profile", refresh, nil)
	newPair := must(200, "POST", "/auth/refresh", "", gin.H{"refresh_token": refresh})
	must(401, "POST", "/auth/refresh", "", gin.H{"refresh_token": refresh})
	must(401, "POST", "/auth/refresh", "", gin.H{"refresh_token": token})
	secondLogin := must(200, "POST", "/auth/login", "", gin.H{"email": "STUDENT@example.com", "password": "test-password-123"})
	secondToken := secondLogin["access_token"].(string)
	newAccess := newPair["access_token"].(string)
	must(204, "POST", "/api/auth/logout", newAccess, nil)
	must(401, "GET", "/api/profile", newAccess, nil)
	must(401, "POST", "/auth/refresh", "", gin.H{"refresh_token": newPair["refresh_token"]})
	must(200, "GET", "/api/profile", secondToken, nil)
	must(403, "PATCH", "/api/profile", secondToken, gin.H{"password": "new-password-123"})
	must(200, "PATCH", "/api/profile", secondToken, gin.H{"password": "new-password-123", "current_password": "test-password-123"})
	must(401, "GET", "/api/profile", secondToken, nil)
	db.Model(&models.Session{}).Where("user_id = ?", studentID).Count(&count)
	if count != 0 {
		t.Fatal("password change did not revoke sessions")
	}
	// Stored refresh material is hashed; profile responses never expose it or passwords.
	profile := must(200, "GET", "/api/profile", otherToken, nil)
	raw, _ := json.Marshal(profile)
	if strings.Contains(string(raw), "password") || strings.Contains(string(raw), "refresh_token") {
		t.Fatal("private data leaked")
	}
	var sessions []models.Session
	db.Find(&sessions)
	for _, s := range sessions {
		if len(s.RefreshHash) != 64 || strings.Contains(s.RefreshHash, ".") {
			t.Fatal("raw refresh token stored")
		}
	}
}
