package managers

import (
	"context"
	"fmt"
	"sort"
	"time"

	fb "github.com/CalebRose/SimNBA/firebase"
	"github.com/CalebRose/SimNBA/structs"
	"gorm.io/gorm"
)

func collegeSeasonAchievements(standings []structs.CollegeStandings, games []structs.Match) []PendingAchievement {
	records := append([]structs.CollegeStandings(nil), standings...)
	sort.Slice(records, func(i, j int) bool {
		if records[i].SeasonID != records[j].SeasonID {
			return records[i].SeasonID < records[j].SeasonID
		}
		return records[i].TeamID < records[j].TeamID
	})
	type key struct{ season, team uint }
	type record struct {
		home, away int
		coach      string
		invalid    bool
	}
	byTeam := make(map[key]*record)
	teamsByCoach := make(map[string]map[uint]bool)
	awarded := make(map[string]bool)
	var awards []PendingAchievement
	for _, s := range records {
		if s.TeamID == 0 || s.SeasonID == 0 {
			continue
		}
		byTeam[key{s.SeasonID, s.TeamID}] = &record{}
		username := humanAchievementUsername(s.Coach)
		if username == "" || s.TotalWins+s.TotalLosses == 0 {
			continue
		}
		if teamsByCoach[username] == nil {
			teamsByCoach[username] = make(map[uint]bool)
		}
		teamsByCoach[username][s.TeamID] = true
		if len(teamsByCoach[username]) >= 5 && !awarded[username] {
			awards = append(awards, PendingAchievement{username: username, award: fb.AchievementAward{
				AchievementTypeID: 50, TeamID: int64(s.TeamID), SeasonID: int64(s.SeasonID),
			}})
			awarded[username] = true
		}
	}
	for _, game := range games {
		if game.Week == 0 || game.Week > 15 || game.IsPlayoffGame || game.IsConferenceTournament ||
			game.IsNationalChampionship || game.IsNITGame || game.IsCBIGame || game.IsNeutralSite {
			continue
		}
		for _, home := range []bool{true, false} {
			teamID, username, won := game.AwayTeamID, game.AwayTeamCoach, game.AwayTeamWin
			if home {
				teamID, username, won = game.HomeTeamID, game.HomeTeamCoach, game.HomeTeamWin
			}
			r := byTeam[key{game.SeasonID, teamID}]
			if r == nil {
				continue
			}
			username = humanAchievementUsername(username)
			if !game.GameComplete || game.HomeTeamWin == game.AwayTeamWin || username == "" ||
				(r.coach != "" && r.coach != username) {
				r.invalid = true
			}
			if r.coach == "" {
				r.coach = username
			}
			if home {
				r.home++
				if !won {
					r.invalid = true
				}
			} else {
				r.away++
				if won {
					r.invalid = true
				}
			}
		}
	}
	for _, s := range records {
		r := byTeam[key{s.SeasonID, s.TeamID}]
		if r != nil && !r.invalid && r.home > 0 && r.away > 0 {
			awards = append(awards, PendingAchievement{username: r.coach, award: fb.AchievementAward{
				AchievementTypeID: 61, TeamID: int64(s.TeamID), SeasonID: int64(s.SeasonID),
			}})
		}
	}
	return awards
}

func awardCompletedCollegeSeasonAchievements(db *gorm.DB, throughSeasonID uint) error {
	var standings []structs.CollegeStandings
	if err := db.Where("season_id <= ?", throughSeasonID).Find(&standings).Error; err != nil {
		return fmt.Errorf("load completed college standings: %w", err)
	}
	var games []structs.Match
	if err := db.Where("season_id <= ? AND week > ? AND week <= ?", throughSeasonID, 0, 15).Find(&games).Error; err != nil {
		return fmt.Errorf("load college regular-season games: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return AwardPendingAchievements(ctx, collegeSeasonAchievements(standings, games), make(map[string]string))
}
