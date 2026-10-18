package learning

import (
	"github.com/hashemiw/BazarakBackend/internal/models"
	"gorm.io/gorm"
	"sort"
	"time"
	_ "time/tzdata"
)

type ActivityDay struct {
	Date   string `json:"date"`
	Active bool   `json:"active"`
}
type Badge struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Earned      bool   `json:"earned"`
}
type Motivation struct {
	XP             int           `json:"xp"`
	Level          int           `json:"level"`
	LevelXP        int           `json:"level_xp"`
	LevelTarget    int           `json:"level_target"`
	Completed      int           `json:"completed"`
	Streak         int           `json:"streak"`
	TodayDone      bool          `json:"today_done"`
	Days           []ActivityDay `json:"days"`
	Badges         []Badge       `json:"badges"`
	ReviewLessonID uint          `json:"review_lesson_id"`
	ReviewTitle    string        `json:"review_title"`
}

var tehran = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		panic(err)
	}
	return loc
}()

// Awards are derived from distinct completed lessons, so replayed/concurrent
// attempts cannot mint XP. A passed review counts as activity, not extra XP.
func SummarizeMotivation(completed int, activity []time.Time, now time.Time) Motivation {
	today := now.In(tehran)
	days := map[string]bool{}
	for _, at := range activity {
		if !at.After(now) {
			days[at.In(tehran).Format("2006-01-02")] = true
		}
	}
	m := Motivation{Completed: completed, XP: completed * 50, Level: completed/3 + 1, LevelXP: completed % 3 * 50, LevelTarget: 150, Days: []ActivityDay{}, Badges: []Badge{}}
	m.TodayDone = days[today.Format("2006-01-02")]
	start := today
	if !m.TodayDone {
		start = start.AddDate(0, 0, -1)
	}
	for d := start; days[d.Format("2006-01-02")]; d = d.AddDate(0, 0, -1) {
		m.Streak++
	}
	for i := 6; i >= 0; i-- {
		d := today.AddDate(0, 0, -i).Format("2006-01-02")
		m.Days = append(m.Days, ActivityDay{d, days[d]})
	}
	m.Badges = []Badge{
		{"first", "اولین قدم", "یک مرحله را با موفقیت تمام کن", completed >= 1},
		{"five", "کاشف مفهوم‌ها", "پنج مرحله را کامل کن", completed >= 5},
		{"three-days", "ریتم یادگیری", "سه روز پیاپی یک آزمون را با موفقیت تمام کن", longestRun(days) >= 3},
		{"eighteen", "هجده قدم جلوتر", "هجده مرحله را کامل کن", completed >= 18},
	}
	return m
}
func longestRun(days map[string]bool) int {
	keys := make([]string, 0, len(days))
	for d := range days {
		keys = append(keys, d)
	}
	sort.Strings(keys)
	best, run := 0, 0
	var previous time.Time
	for _, key := range keys {
		d, _ := time.Parse("2006-01-02", key)
		if d.Sub(previous) == 24*time.Hour {
			run++
		} else {
			run = 1
		}
		if run > best {
			best = run
		}
		previous = d
	}
	return best
}
func GetMotivation(db *gorm.DB, uid uint, now time.Time) (Motivation, error) {
	var count int64
	if err := db.Model(&models.LessonProgress{}).Where("user_id = ? AND completed_at IS NOT NULL", uid).Count(&count).Error; err != nil {
		return Motivation{}, err
	}
	var activity []time.Time
	if err := db.Model(&models.Attempt{}).Where("user_id = ? AND passed = true", uid).Pluck("created_at", &activity).Error; err != nil {
		return Motivation{}, err
	}
	m := SummarizeMotivation(int(count), activity, now)
	// Rotate completed lessons daily; until then suggest the first published unit.
	var lessons []models.Lesson
	err := db.Model(&models.Lesson{}).Joins("JOIN lesson_progresses p ON p.lesson_id = lessons.id").Where("p.user_id = ? AND p.completed_at IS NOT NULL AND lessons.published = true", uid).Order("lessons.id").Find(&lessons).Error
	if err != nil {
		return m, err
	}
	if len(lessons) > 0 {
		d := now.In(tehran)
		i := (d.Year()*366 + d.YearDay()) % len(lessons)
		m.ReviewLessonID = lessons[i].ID
		m.ReviewTitle = lessons[i].Title
	}
	return m, nil
}
