package managers

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"time"

	fb "github.com/CalebRose/SimNBA/firebase"
	"github.com/CalebRose/SimNBA/structs"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type conferenceRecord struct {
	wins   uint64
	points uint64
}

// selectRegularConferenceChampion implements the conference seeding order and
// the additional tiebreakers for teams tied on points and total goals.
func selectRegularConferenceChampion(standings []structs.CollegeStandings, games []structs.Match, flip func(int) (int, error)) (structs.CollegeStandings, error) {
	if len(standings) == 0 {
		return structs.CollegeStandings{}, fmt.Errorf("conference has no standings")
	}
	records := make(map[uint]conferenceRecord, len(standings))
	for _, s := range standings {
		if s.TeamID == 0 {
			return structs.CollegeStandings{}, fmt.Errorf("standings record %d has no team", s.ID)
		}
		if _, exists := records[s.TeamID]; exists {
			return structs.CollegeStandings{}, fmt.Errorf("duplicate standings for team %d", s.TeamID)
		}
		records[s.TeamID] = conferenceRecord{}
	}
	conferenceGames := 0
	for _, game := range games {
		home, homeIn := records[game.HomeTeamID]
		away, awayIn := records[game.AwayTeamID]
		if !homeIn && !awayIn {
			continue
		}
		if !game.GameComplete || game.HomeTeamWin == game.AwayTeamWin {
			return structs.CollegeStandings{}, fmt.Errorf("regular-season game %d is incomplete or has no winner", game.ID)
		}
		if homeIn {
			home.points += uint64(game.HomeTeamScore)
		}
		if awayIn {
			away.points += uint64(game.AwayTeamScore)
		}
		if game.IsConference && homeIn && awayIn {
			conferenceGames++
			if game.HomeTeamWin {
				home.wins += 3
			} else {
				away.wins += 3
			}
		}
		if homeIn {
			records[game.HomeTeamID] = home
		}
		if awayIn {
			records[game.AwayTeamID] = away
		}
	}
	if conferenceGames == 0 {
		return structs.CollegeStandings{}, fmt.Errorf("conference has no completed conference games")
	}
	candidates := append([]structs.CollegeStandings(nil), standings...)
	retainMax := func(metric func(structs.CollegeStandings) uint64) {
		maximum := uint64(0)
		for _, candidate := range candidates {
			if value := metric(candidate); value > maximum {
				maximum = value
			}
		}
		retained := candidates[:0]
		for _, candidate := range candidates {
			if metric(candidate) == maximum {
				retained = append(retained, candidate)
			}
		}
		candidates = retained
	}
	retainMax(func(s structs.CollegeStandings) uint64 { return records[s.TeamID].wins })
	retainMax(func(s structs.CollegeStandings) uint64 { return records[s.TeamID].points })
	if len(candidates) == 1 {
		return candidates[0], nil
	}

	tied := make(map[uint]bool, len(candidates))
	opponents := make(map[uint]map[uint]bool, len(candidates))
	for _, s := range candidates {
		tied[s.TeamID] = true
		opponents[s.TeamID] = make(map[uint]bool)
	}
	headWins, headGoals := make(map[uint]uint64), make(map[uint]uint64)
	for _, game := range games {
		if tied[game.HomeTeamID] {
			opponents[game.HomeTeamID][game.AwayTeamID] = true
		}
		if tied[game.AwayTeamID] {
			opponents[game.AwayTeamID][game.HomeTeamID] = true
		}
		if tied[game.HomeTeamID] && tied[game.AwayTeamID] {
			headGoals[game.HomeTeamID] += uint64(game.HomeTeamScore)
			headGoals[game.AwayTeamID] += uint64(game.AwayTeamScore)
			if game.HomeTeamWin {
				headWins[game.HomeTeamID]++
			} else {
				headWins[game.AwayTeamID]++
			}
		}
	}
	common := make(map[uint]bool)
	for opponent := range opponents[candidates[0].TeamID] {
		if tied[opponent] {
			continue
		}
		isCommon := true
		for _, s := range candidates[1:] {
			if !opponents[s.TeamID][opponent] {
				isCommon = false
				break
			}
		}
		if isCommon {
			common[opponent] = true
		}
	}
	commonWins, commonGoals := make(map[uint]uint64), make(map[uint]uint64)
	for _, game := range games {
		if tied[game.HomeTeamID] && common[game.AwayTeamID] {
			commonGoals[game.HomeTeamID] += uint64(game.HomeTeamScore)
			if game.HomeTeamWin {
				commonWins[game.HomeTeamID]++
			}
		}
		if tied[game.AwayTeamID] && common[game.HomeTeamID] {
			commonGoals[game.AwayTeamID] += uint64(game.AwayTeamScore)
			if game.AwayTeamWin {
				commonWins[game.AwayTeamID]++
			}
		}
	}
	retainMax(func(s structs.CollegeStandings) uint64 { return headWins[s.TeamID] })
	retainMax(func(s structs.CollegeStandings) uint64 { return headGoals[s.TeamID] })
	retainMax(func(s structs.CollegeStandings) uint64 { return commonWins[s.TeamID] })
	retainMax(func(s structs.CollegeStandings) uint64 { return commonGoals[s.TeamID] })
	if len(candidates) == 1 {
		return candidates[0], nil
	}
	var persisted *structs.CollegeStandings
	for i := range candidates {
		if candidates[i].IsConferenceChampion {
			if persisted != nil {
				return structs.CollegeStandings{}, fmt.Errorf("multiple persisted champions in a conference tie")
			}
			persisted = &candidates[i]
		}
	}
	if persisted != nil {
		return *persisted, nil
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].TeamID < candidates[j].TeamID })
	index, err := flip(len(candidates))
	if err != nil {
		return structs.CollegeStandings{}, fmt.Errorf("flip conference champion tie: %w", err)
	}
	if index < 0 || index >= len(candidates) {
		return structs.CollegeStandings{}, fmt.Errorf("invalid conference champion coin-flip result %d", index)
	}
	return candidates[index], nil
}

func randomConferenceChampion(count int) (int, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(count)))
	if err != nil {
		return 0, err
	}
	return int(n.Int64()), nil
}

func groupRegularConferenceStandings(standings []structs.CollegeStandings, seasonID uint) map[uint][]structs.CollegeStandings {
	conferences := make(map[uint][]structs.CollegeStandings)
	for _, standing := range standings {
		if standing.SeasonID != seasonID || standing.ConferenceID == 0 ||
			(seasonID >= 3 && standing.ConferenceID == 14) {
			continue
		}
		conferences[standing.ConferenceID] = append(conferences[standing.ConferenceID], standing)
	}
	return conferences
}

// BackfillRegularConferenceChampions derives champions from completed regular
// season games. The selected winner persists the result of a final coin flip.
func BackfillRegularConferenceChampions(db *gorm.DB, seasonID uint) ([]structs.CollegeStandings, error) {
	var champions []structs.CollegeStandings
	err := db.Transaction(func(tx *gorm.DB) error {
		var standings []structs.CollegeStandings
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("season_id = ?", seasonID).Find(&standings).Error; err != nil {
			return fmt.Errorf("load college standings: %w", err)
		}
		if len(standings) == 0 {
			return fmt.Errorf("no college standings for season %d", seasonID)
		}
		var games []structs.Match
		if err := tx.Where("season_id = ? AND is_playoff_game = ? AND is_conference_tournament = ?",
			seasonID, false, false).Find(&games).Error; err != nil {
			return fmt.Errorf("load regular-season games: %w", err)
		}
		conferences := groupRegularConferenceStandings(standings, seasonID)
		for conferenceID, group := range conferences {
			champion, err := selectRegularConferenceChampion(group, games, randomConferenceChampion)
			if err != nil {
				return fmt.Errorf("season %d conference %d: %w", seasonID, conferenceID, err)
			}
			for _, standing := range group {
				winner := standing.ID == champion.ID
				if standing.IsConferenceChampion != winner {
					if err := tx.Model(&standing).Update("is_conference_champion", winner).Error; err != nil {
						return fmt.Errorf("save conference champion: %w", err)
					}
				}
			}
			champion.IsConferenceChampion = true
			champions = append(champions, champion)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return champions, nil
}

func awardRegularConferenceChampions(db *gorm.DB, champions []structs.CollegeStandings) error {
	if len(champions) == 0 {
		return nil
	}
	var awards []PendingAchievement
	for _, champion := range champions {
		var game structs.Match
		err := db.Where("season_id = ? AND game_complete = ? AND is_playoff_game = ? AND is_conference_tournament = ? AND (home_team_id = ? OR away_team_id = ?)",
			champion.SeasonID, true, false, false, champion.TeamID, champion.TeamID).
			Order("week_id desc, match_of_week desc, id desc").First(&game).Error
		if err != nil {
			return fmt.Errorf("find final regular-season game for team %d: %w", champion.TeamID, err)
		}
		pending, err := regularConferenceChampionAchievement(champion, game)
		if err != nil {
			return err
		}
		awards = append(awards, pending...)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return AwardPendingAchievements(ctx, awards, make(map[string]string))
}

func regularConferenceChampionAchievement(champion structs.CollegeStandings, game structs.Match) ([]PendingAchievement, error) {
	conference := strings.TrimSpace(champion.ConferenceName)
	if champion.ConferenceID == 0 || conference == "" {
		return nil, fmt.Errorf("no conference name for season %d team %d", champion.SeasonID, champion.TeamID)
	}
	if champion.Season <= 0 || champion.SeasonID == 0 {
		return nil, fmt.Errorf("no season year or ID for standings record %d", champion.ID)
	}
	username := game.AwayTeamCoach
	if game.HomeTeamID == champion.TeamID {
		username = game.HomeTeamCoach
	}
	username = humanAchievementUsername(username)
	if username == "" {
		return nil, nil
	}
	return []PendingAchievement{{username: username, award: fb.AchievementAward{
		AchievementTypeID: 12, TeamID: int64(champion.TeamID), SeasonID: int64(champion.SeasonID),
		Replacements: map[string]string{
			"Season": strconv.Itoa(champion.Season), "Conference": conference,
		},
	}}}, nil
}
