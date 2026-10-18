package learning

import (
	"testing"
	"time"
)

func TestMotivation(t *testing.T) {
	now := time.Date(2026, 10, 18, 0, 5, 0, 0, tehran)
	yesterday := now.AddDate(0, 0, -1)
	dayBefore := now.AddDate(0, 0, -2)
	m := SummarizeMotivation(3, []time.Time{yesterday, yesterday, dayBefore}, now)
	if m.XP != 150 || m.Level != 2 || m.LevelXP != 0 || m.Streak != 2 || m.TodayDone {
		t.Fatalf("unexpected stats: %+v", m)
	}
	m = SummarizeMotivation(3, []time.Time{now, now, yesterday, dayBefore}, now)
	if m.XP != 150 || m.Streak != 3 || !m.TodayDone || !m.Badges[2].Earned || len(m.Days) != 7 {
		t.Fatalf("duplicate/review issue: %+v", m)
	}
	// Tehran midnight, not UTC midnight, defines a learning day.
	beforeMidnight := now.Add(-10 * time.Minute)
	m = SummarizeMotivation(1, []time.Time{beforeMidnight}, now)
	if m.TodayDone || m.Streak != 1 {
		t.Fatal("wrong timezone day")
	}
	// Earned badges survive a break; future timestamps do not create activity.
	m = SummarizeMotivation(5, []time.Time{now.AddDate(0, 0, -6), now.AddDate(0, 0, -5), now.AddDate(0, 0, -4), now.AddDate(0, 0, 1)}, now)
	if m.Streak != 0 || !m.Badges[2].Earned || m.TodayDone || m.XP != 250 {
		t.Fatal("gap revoked badge or granted future activity")
	}
}
