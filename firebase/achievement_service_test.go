package firebase

import (
	"strings"
	"testing"
	"time"
)

func TestPrepareAchievement(t *testing.T) {
	types, err := loadAchievementTypes()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	award := AchievementAward{UserID: "uid", AchievementTypeID: 14, TeamID: 9, SeasonID: 5,
		Replacements: map[string]string{"Season": "2025", "Conference": "Big East"}}
	got, err := prepareAchievement(award, types, now)
	if err != nil || got.ID != "14-5" || got.Title != "2025 Big East Tournament Champion" || got.UserID != "uid" {
		t.Fatalf("seasonal award = %+v, %v", got, err)
	}
	delete(award.Replacements, "Conference")
	if _, err := prepareAchievement(award, types, now); err == nil {
		t.Fatal("expected missing placeholder error")
	}
	award = AchievementAward{UserID: "uid", AchievementTypeID: 98, SeasonID: 5}
	got, err = prepareAchievement(award, types, now)
	if err != nil || got.ID != "98" {
		t.Fatalf("one-time award = %+v, %v", got, err)
	}
	award.UserID = "bad/id"
	if _, err := prepareAchievement(award, types, now); err == nil {
		t.Fatal("expected invalid recipient error")
	}
}

func TestRepeatableAchievementRequiresEvent(t *testing.T) {
	types := map[int64]AchievementType{1: {ID: 1, Title: "Title", League: "SimCBB"}}
	award := AchievementAward{UserID: "uid", AchievementTypeID: 1}
	if _, err := prepareAchievement(award, types, time.Now()); err == nil {
		t.Fatal("expected missing event ID error")
	}
	award.EventID = "game/1"
	first, err := prepareAchievement(award, types, time.Now())
	if err != nil || !strings.HasPrefix(first.ID, "1-") || strings.Contains(first.ID, "/") {
		t.Fatalf("event award = %+v, %v", first, err)
	}
	second, err := prepareAchievement(award, types, time.Now())
	if err != nil || first.ID != second.ID {
		t.Fatal("event IDs must be deterministic")
	}
}
