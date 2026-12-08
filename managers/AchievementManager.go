package managers

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/CalebRose/SimNBA/dbprovider"
	fb "github.com/CalebRose/SimNBA/firebase"
	"github.com/CalebRose/SimNBA/structs"
	"github.com/CalebRose/SimNBA/util"
	"gorm.io/gorm"
)

type postseasonTeamSeason struct {
	season, team uint
}

type PendingAchievement struct {
	username string
	award    fb.AchievementAward
}

func humanAchievementUsername(username string) string {
	username = strings.TrimSpace(username)
	if strings.EqualFold(username, "ai") {
		return ""
	}
	return username
}

func collegeGameAchievements(game structs.Match, season int, seasonID uint, standingsMapByTeamID map[uint][]structs.CollegeStandings, collegeTeamMap map[uint]structs.Team) ([]PendingAchievement, error) {
	if !game.GameComplete || game.Week == 0 {
		return nil, nil
	}
	if game.HomeTeamWin == game.AwayTeamWin {
		return nil, fmt.Errorf("college game %d does not have exactly one winner", game.ID)
	}
	var awards []PendingAchievement
	add := func(username string, team uint, typ int64, replacements map[string]string) {
		if username = humanAchievementUsername(username); username == "" || team == 0 {
			return
		}
		awards = append(awards, PendingAchievement{username: username, award: fb.AchievementAward{
			AchievementTypeID: typ, TeamID: int64(team), SeasonID: int64(seasonID), Replacements: replacements,
		}})
	}
	homeTeam := collegeTeamMap[game.HomeTeamID]
	awayTeam := collegeTeamMap[game.AwayTeamID]
	midMajorConferences := []uint{4, 6, 7, 8, 9, 10, 12, 13, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34}
	winner, loser := game.AwayTeamCoach, game.HomeTeamCoach
	winnerID, loserID := game.AwayTeamID, game.HomeTeamID
	winnerScore, loserScore := game.AwayTeamScore, game.HomeTeamScore
	winnerRank, loserRank := game.AwayTeamRank, game.HomeTeamRank
	if game.HomeTeamWin {
		winner, loser = game.HomeTeamCoach, game.AwayTeamCoach
		winnerID, loserID = game.HomeTeamID, game.AwayTeamID
		winnerScore, loserScore = game.HomeTeamScore, game.AwayTeamScore
		winnerRank, loserRank = game.HomeTeamRank, game.AwayTeamRank
	}
	replacement := map[string]string{"Season": strconv.Itoa(season)}
	if game.IsNationalChampionship {
		add(winner, winnerID, 3, replacement)
	}
	if game.IsPlayoffGame {
		var typ int64
		switch strings.TrimSpace(game.MatchName) {
		case "Sweet 16":
			typ = 92
		case "Elite 8":
			typ = 91
		case "Final Four":
			typ = 90
		}
		if typ != 0 {
			add(game.HomeTeamCoach, game.HomeTeamID, typ, replacement)
			add(game.AwayTeamCoach, game.AwayTeamID, typ, replacement)

			if winnerRank > 11 && typ == 92 {
				winnerTeam := collegeTeamMap[winnerID]
				isMidMajor := isMidMajor(midMajorConferences, winnerTeam)
				if isMidMajor {
					add(winner, winnerID, 134, replacement)
				}
			}
		}
	}
	if strings.Contains(game.MatchName, "Toilet Bowl") {
		add(winner, winnerID, 70, nil)
		add(loser, loserID, 65, nil)
	}
	if game.IsConferenceTournament {
		for _, suffix := range []string{" Tournament Finals", " Tournament Championship"} {
			if strings.HasSuffix(game.MatchName, suffix) {
				conference := strings.TrimSpace(strings.TrimSuffix(game.MatchName, suffix))
				if conference == "" {
					return nil, fmt.Errorf("college game %d has no conference name", game.ID)
				}
				add(winner, winnerID, 14, map[string]string{"Season": strconv.Itoa(season), "Conference": conference})
				break
			}
		}
	}
	if game.IsInvitational && strings.HasSuffix(game.MatchName, " Finals") {
		add(winner, winnerID, 46, replacement)
	}
	if winnerScore-loserScore >= 100 {
		add(winner, winnerID, 98, nil)
		add(loser, loserID, 99, nil)
	}
	if strings.EqualFold(strings.TrimSpace(loser), "TuscanSota") {
		add(winner, winnerID, 111, nil)
	}

	if game.HomeTeamID == 107 && game.HomeTeamID == loserID {
		add(winner, winnerID, 127, nil)
	}

	if game.HomeTeamID == 47 && game.HomeTeamID == loserID {
		add(winner, winnerID, 135, nil)
	}

	if game.HomeTeamID == 52 && game.HomeTeamID == loserID {
		add(winner, winnerID, 136, nil)
	}

	if game.HomeTeamID == 115 && game.HomeTeamID == loserID {
		add(winner, winnerID, 137, nil)
	}

	if homeTeam.ConferenceID == 34 {
		stateKey := util.GetStateKey(awayTeam.State)
		if stateKey == "ME" || stateKey == "MA" || stateKey == "RI" ||
			stateKey == "NH" || stateKey == "VT" || stateKey == "CT" ||
			stateKey == "NY" || stateKey == "NJ" {
			add(winner, winnerID, 138, nil)
		}
	}

	if game.HomeTeamID == 364 && awayTeam.IsUserCoached {
		standingsByTeam := standingsMapByTeamID[awayTeam.ID]
		for _, standing := range standingsByTeam {
			if standing.SeasonID == game.SeasonID && (standing.Coach != "" && standing.Coach != "AI") {
				add(awayTeam.Coach, awayTeam.ID, 83, nil)
				break
			}
		}
	}

	if game.HomeTeamID == 368 && awayTeam.IsUserCoached {
		standingsByTeam := standingsMapByTeamID[awayTeam.ID]
		for _, standing := range standingsByTeam {
			if standing.SeasonID == game.SeasonID && (standing.Coach != "" && standing.Coach != "AI") {
				add(awayTeam.Coach, awayTeam.ID, 85, nil)
				break
			}
		}
	}

	if (game.HomeTeamID == 364 && game.AwayTeamID == 88) ||
		(game.HomeTeamID == 88 && game.AwayTeamID == 364) {
		add(winner, winnerID, 139, nil)
	}

	if game.HomeTeamID == 44 && game.HomeTeamID == loserID {
		add(winner, winnerID, 140, nil)
	}

	if game.HomeTeamID == 71 && game.HomeTeamID == loserID {
		add(winner, winnerID, 141, nil)
	}

	if game.HomeTeamID == 26 && game.HomeTeamID == loserID {
		add(winner, winnerID, 142, nil)
	}

	if loserID == 86 {
		add(winner, winnerID, 114, nil)
	}

	if game.IsPlayoffGame && winnerRank == 16 && loserRank == 1 {
		add(loser, loserID, 88, nil)
	}

	if game.IsPlayoffGame && winnerRank > loserRank && winnerRank > 14 {
		add(winner, winnerID, 133, nil)
	}

	for _, pending := range awards {
		switch pending.award.AchievementTypeID {
		case 3, 14, 46, 90, 91, 92:
			if season <= 0 || game.SeasonID == 0 {
				return nil, fmt.Errorf("college game %d has no season", game.ID)
			}
		}
	}
	return awards, nil
}

func isMidMajor(midMajorConferences []uint, winnerTeam structs.Team) bool {
	isMidMajor := false
	for _, conf := range midMajorConferences {
		if winnerTeam.ConferenceID == conf {
			isMidMajor = true
			break
		}
	}
	return isMidMajor
}

func AwardPendingAchievements(ctx context.Context, awards []PendingAchievement, uids map[string]string) error {
	var ready []fb.AchievementAward
	var errs []error
	for _, pending := range awards {
		uid, found := uids[pending.username]
		if !found {
			var err error
			uid, err = fb.ResolveAchievementRecipient(ctx, pending.username)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			uids[pending.username] = uid
		}
		pending.award.UserID = uid
		ready = append(ready, pending.award)
	}
	if err := fb.AwardAchievements(ctx, ready); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func rewardAchievements(label string, awards []PendingAchievement, err error) {
	if err == nil && len(awards) != 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err = AwardPendingAchievements(ctx, awards, make(map[string]string))
	}
	if err != nil {
		log.Printf("achievement: %s: %v", label, err)
	}
}

func professionalChampionAchievements(team structs.NBATeam, seasonID uint, season int) []PendingAchievement {
	seen := make(map[string]bool)
	var awards []PendingAchievement
	for _, username := range []string{team.NBAOwnerName, team.NBAGMName, team.NBACoachName, team.NBAAssistantName} {
		username = humanAchievementUsername(username)
		if username == "" || seen[username] {
			continue
		}
		seen[username] = true
		awards = append(awards, PendingAchievement{username: username, award: fb.AchievementAward{
			AchievementTypeID: 7, TeamID: int64(team.ID), SeasonID: int64(seasonID),
			Replacements: map[string]string{"Season": strconv.Itoa(season)},
		}})
	}
	return awards
}

func topRecruitingClassAchievements(profiles []structs.TeamRecruitingProfile, seasonID, season uint) []PendingAchievement {
	profiles = append([]structs.TeamRecruitingProfile(nil), profiles...)
	sort.Slice(profiles, func(i, j int) bool {
		return profiles[i].CompositeScore > profiles[j].CompositeScore
	})
	var awards []PendingAchievement
	for i, profile := range profiles {
		if i >= 20 {
			break
		}
		username := humanAchievementUsername(profile.Recruiter)
		if !profile.IsUserTeam || username == "" || profile.TeamID == 0 {
			continue
		}
		awards = append(awards, PendingAchievement{username: username, award: fb.AchievementAward{
			AchievementTypeID: 38, TeamID: int64(profile.TeamID), SeasonID: int64(seasonID),
			Replacements: map[string]string{"Season": strconv.FormatUint(uint64(season), 10)},
		}})
	}
	return awards
}

func eliteRosterAchievements(teams []structs.NBATeam, players []structs.NBAPlayer, seasonID uint) []PendingAchievement {
	elite := make(map[uint]bool)
	for _, player := range players {
		if player.TeamID != 0 && player.Overall >= 45 && !player.IsGLeague && !player.IsFreeAgent && !player.IsWaived {
			elite[uint(player.TeamID)] = true
		}
	}
	var awards []PendingAchievement
	for _, team := range teams {
		if team.LeagueID == 1 && elite[team.ID] {
			awards = append(awards, professionalStaffAchievements(team, seasonID, 31, nil)...)
		}
	}
	return awards
}

func professionalJourneymanAchievements(standings []structs.NBAStandings, teams []structs.NBATeam) []PendingAchievement {
	records := append([]structs.NBAStandings(nil), standings...)
	nbaTeams := make(map[uint]bool)
	for _, team := range teams {
		nbaTeams[team.ID] = true
	}
	sort.Slice(records, func(i, j int) bool {
		if records[i].SeasonID != records[j].SeasonID {
			return records[i].SeasonID < records[j].SeasonID
		}
		return records[i].TeamID < records[j].TeamID
	})
	teamsByCoach := make(map[string]map[uint]bool)
	var awards []PendingAchievement
	for _, record := range records {
		username := humanAchievementUsername(record.Coach)
		if record.LeagueID != 1 || !nbaTeams[record.TeamID] || record.SeasonID == 0 || username == "" {
			continue
		}
		if teamsByCoach[username] == nil {
			teamsByCoach[username] = make(map[uint]bool)
		}
		teams := teamsByCoach[username]
		if teams[record.TeamID] {
			continue
		}
		teams[record.TeamID] = true
		if len(teams) == 5 {
			awards = append(awards, PendingAchievement{username: username, award: fb.AchievementAward{
				AchievementTypeID: 51, TeamID: int64(record.TeamID), SeasonID: int64(record.SeasonID),
			}})
		}
	}
	return awards
}

func hasSeasonResults(s structs.BaseStandings) bool {
	return s.TotalWins > 0 || s.TotalLosses > 0
}

// Missing standings or an incomplete postseason field are not evidence of missed playoffs.
func missedThreePostseasons(teamID, seasonID uint, standings map[postseasonTeamSeason]structs.BaseStandings,
	qualified map[postseasonTeamSeason]bool, completeField map[uint]bool) bool {
	if seasonID <= 3 {
		return false
	}
	for prior := seasonID - 3; prior < seasonID; prior++ {
		key := postseasonTeamSeason{prior, teamID}
		s, found := standings[key]
		if !found || !hasSeasonResults(s) || !completeField[prior] || qualified[key] {
			return false
		}
	}
	return true
}

func collegeRebuilderAchievements(standings []structs.CollegeStandings, games []structs.Match, seasonID uint) []PendingAchievement {
	records := make(map[postseasonTeamSeason]structs.BaseStandings)
	for _, s := range standings {
		if s.SeasonID != 0 && s.TeamID != 0 {
			records[postseasonTeamSeason{s.SeasonID, s.TeamID}] = s.BaseStandings
		}
	}
	games = append([]structs.Match(nil), games...)
	sort.Slice(games, func(i, j int) bool {
		if games[i].WeekID != games[j].WeekID {
			return games[i].WeekID < games[j].WeekID
		}
		return games[i].ID < games[j].ID
	})
	qualified := make(map[postseasonTeamSeason]bool)
	coaches := make(map[postseasonTeamSeason]string)
	completedParticipants := make(map[uint]map[uint]bool)
	for _, game := range games {
		title := strings.ToLower(game.MatchName)
		if !game.IsPlayoffGame || game.IsConferenceTournament || game.IsInvitational ||
			strings.Contains(title, "toilet") ||
			(!strings.Contains(title, "round of 16") && !strings.Contains(title, "quarterfinal") &&
				!strings.Contains(title, "frozen four") && !strings.Contains(title, "national championship") && !game.IsNationalChampionship) {
			continue
		}
		home := postseasonTeamSeason{game.SeasonID, game.HomeTeamID}
		away := postseasonTeamSeason{game.SeasonID, game.AwayTeamID}
		if game.HomeTeamID == 0 || game.AwayTeamID == 0 || game.HomeTeamID == game.AwayTeamID {
			continue
		}
		if _, ok := records[home]; !ok {
			continue
		}
		if _, ok := records[away]; !ok {
			continue
		}
		for _, participant := range []struct {
			key   postseasonTeamSeason
			coach string
		}{{home, game.HomeTeamCoach}, {away, game.AwayTeamCoach}} {
			if !qualified[participant.key] {
				coaches[participant.key] = participant.coach
			}
			qualified[participant.key] = true
			if game.GameComplete {
				if completedParticipants[game.SeasonID] == nil {
					completedParticipants[game.SeasonID] = make(map[uint]bool)
				}
				completedParticipants[game.SeasonID][participant.key.team] = true
			}
		}
	}
	completeField := make(map[uint]bool)
	for season, teams := range completedParticipants {
		completeField[season] = len(teams) >= 16
	}
	var awards []PendingAchievement
	for key := range qualified {
		if key.season != seasonID || !missedThreePostseasons(key.team, seasonID, records, qualified, completeField) {
			continue
		}
		username := coaches[key]
		if strings.TrimSpace(username) == "" {
			username = records[key].Coach
		}
		username = humanAchievementUsername(username)
		if username != "" {
			awards = append(awards, PendingAchievement{username: username, award: fb.AchievementAward{
				AchievementTypeID: 56, TeamID: int64(key.team), SeasonID: int64(seasonID),
			}})
		}
	}
	return awards
}

func professionalRebuilderAchievements(standings []structs.NBAStandings, series []structs.NBASeries, teams []structs.NBATeam, seasonID uint) []PendingAchievement {
	records := make(map[postseasonTeamSeason]structs.BaseStandings)
	phlTeams := make(map[uint]bool)
	for _, team := range teams {
		if team.LeagueID == 1 {
			phlTeams[team.ID] = true
		}
	}
	for _, s := range standings {
		if s.LeagueID == 1 && s.SeasonID != 0 && phlTeams[s.TeamID] {
			records[postseasonTeamSeason{s.SeasonID, s.TeamID}] = s.BaseStandings
		}
	}
	qualified := make(map[postseasonTeamSeason]bool)
	completedParticipants := make(map[uint]map[uint]bool)
	for _, matchup := range series {
		if !matchup.IsPlayoffGame || matchup.IsInternational || matchup.HomeTeamID == 0 ||
			matchup.AwayTeamID == 0 || matchup.HomeTeamID == matchup.AwayTeamID {
			continue
		}
		home := postseasonTeamSeason{matchup.SeasonID, matchup.HomeTeamID}
		away := postseasonTeamSeason{matchup.SeasonID, matchup.AwayTeamID}
		if _, ok := records[home]; !ok {
			continue
		}
		if _, ok := records[away]; !ok {
			continue
		}
		for _, key := range []postseasonTeamSeason{home, away} {
			qualified[key] = true
			if matchup.SeriesComplete {
				if completedParticipants[key.season] == nil {
					completedParticipants[key.season] = make(map[uint]bool)
				}
				completedParticipants[key.season][key.team] = true
			}
		}
	}
	completeField := make(map[uint]bool)
	for season, participants := range completedParticipants {
		completeField[season] = len(participants) >= 8
	}
	var awards []PendingAchievement
	for _, team := range teams {
		key := postseasonTeamSeason{seasonID, team.ID}
		if team.LeagueID == 1 && qualified[key] &&
			missedThreePostseasons(team.ID, seasonID, records, qualified, completeField) {
			awards = append(awards, professionalStaffAchievements(team, seasonID, 57, nil)...)
		}
	}
	return awards
}

// HandlePostSeasonAchievements runs before recruiting scores are reset. Failures are
// returned for logging; migration deliberately continues even if awards fail.
func HandlePostSeasonAchievements(ts structs.Timestamp) error {
	if ts.SeasonID == 0 || ts.Season == 0 {
		return fmt.Errorf("missing postseason season ID or year")
	}
	db := dbprovider.GetInstance().GetDB()
	uids := make(map[string]string)
	var errs []error
	award := func(label string, awards []PendingAchievement, err error) {
		if err == nil && len(awards) > 0 {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			err = AwardPendingAchievements(ctx, awards, uids)
			cancel()
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", label, err))
		}
	}
	var profiles []structs.TeamRecruitingProfile
	err := db.Find(&profiles).Error
	award("top recruiting classes", topRecruitingClassAchievements(profiles, ts.SeasonID, uint(ts.Season)), err)

	var teams []structs.NBATeam
	teamErr := db.Where("league_id = ?", 1).Find(&teams).Error
	var players []structs.NBAPlayer
	playerErr := db.Where("overall >= ?", 45).Find(&players).Error
	award("elite professional rosters", eliteRosterAchievements(teams, players, ts.SeasonID), errors.Join(teamErr, playerErr))

	var proStandings []structs.NBAStandings
	proErr := db.Where("season_id <= ? AND league_id = ?", ts.SeasonID, 1).Find(&proStandings).Error
	award("professional journeyman", professionalJourneymanAchievements(proStandings, teams), errors.Join(proErr, teamErr))

	if ts.SeasonID > 3 {
		first := ts.SeasonID - 3
		var collegeStandings []structs.CollegeStandings
		collegeErr := db.Where("season_id BETWEEN ? AND ? AND league_id = ?", first, ts.SeasonID, 1).Find(&collegeStandings).Error
		var games []structs.Match
		gameErr := db.Where("season_id BETWEEN ? AND ? AND is_playoff_game = ?", first, ts.SeasonID, true).Find(&games).Error
		award("college rebuilder", collegeRebuilderAchievements(collegeStandings, games, ts.SeasonID), errors.Join(collegeErr, gameErr))

		var series []structs.NBASeries
		seriesErr := db.Where("season_id BETWEEN ? AND ? AND is_playoff_game = ?", first, ts.SeasonID, true).Find(&series).Error
		award("professional rebuilder", professionalRebuilderAchievements(proStandings, series, teams, ts.SeasonID), errors.Join(proErr, teamErr, seriesErr))
	}
	return errors.Join(errs...)
}

func awardHistoricalProfessionalJourneyman(db *gorm.DB, throughSeasonID uint) error {
	var standings []structs.NBAStandings
	if err := db.Where("season_id <= ? AND league_id = ?", throughSeasonID, 1).Find(&standings).Error; err != nil {
		return fmt.Errorf("load historical professional standings: %w", err)
	}
	var teams []structs.NBATeam
	if err := db.Where("league_id = ?", 1).Find(&teams).Error; err != nil {
		return fmt.Errorf("load professional teams: %w", err)
	}
	awards := professionalJourneymanAchievements(standings, teams)
	if len(awards) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return AwardPendingAchievements(ctx, awards, make(map[string]string))
}

func awardHistoricalCollegeRebuilders(standings []structs.CollegeStandings, games []structs.Match) error {
	seasons := make(map[uint]bool)
	for _, s := range standings {
		if s.SeasonID > 3 {
			seasons[s.SeasonID] = true
		}
	}
	var seasonIDs []uint
	for seasonID := range seasons {
		seasonIDs = append(seasonIDs, seasonID)
	}
	sort.Slice(seasonIDs, func(i, j int) bool { return seasonIDs[i] < seasonIDs[j] })
	var awards []PendingAchievement
	for _, seasonID := range seasonIDs {
		awards = append(awards, collegeRebuilderAchievements(standings, games, seasonID)...)
	}
	if len(awards) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return AwardPendingAchievements(ctx, awards, make(map[string]string))
}

func professionalStaffAchievements(team structs.NBATeam, seasonID uint, typeID int64, replacements map[string]string) []PendingAchievement {
	seen := make(map[string]bool)
	var awards []PendingAchievement
	for _, username := range []string{team.NBAOwnerName, team.NBAGMName, team.NBAAssistantName, team.NBACoachName} {
		username = strings.TrimSpace(username)
		if username == "" || strings.EqualFold(username, "ai") || seen[username] {
			continue
		}
		seen[username] = true
		awards = append(awards, PendingAchievement{
			username: username,
			award: fb.AchievementAward{
				AchievementTypeID: typeID, TeamID: int64(team.ID), SeasonID: int64(seasonID),
				Replacements: replacements,
			},
		})
	}
	return awards
}

func lotteryWinnerAchievements(pick structs.DraftPick, team structs.NBATeam) []PendingAchievement {
	if pick.ID == 0 || pick.DraftRound != 1 || pick.DraftNumber != 1 ||
		pick.TeamID == 0 || pick.TeamID > 32 || team.ID != pick.TeamID || team.LeagueID != 1 {
		return nil
	}
	return professionalStaffAchievements(team, pick.SeasonID, 41, nil)
}

func draftDevelopmentAchievements(pick structs.DraftPick, draftee structs.NBADraftee, standing structs.CollegeStandings) ([]PendingAchievement, error) {
	if pick.DraftRound != 1 || pick.DraftNumber == 0 || pick.DraftNumber > 10 ||
		pick.DrafteeID == 0 || draftee.ID != pick.DrafteeID || draftee.IsInternational || draftee.CollegeID == 0 {
		return nil, nil
	}
	if pick.SeasonID <= 1 || standing.TeamID != draftee.CollegeID ||
		standing.SeasonID != pick.SeasonID-1 || standing.Season <= 0 {
		return nil, fmt.Errorf("missing previous-season standings for college team %d and draft season %d", draftee.CollegeID, pick.SeasonID)
	}
	username := humanAchievementUsername(standing.Coach)
	if username == "" {
		return nil, nil
	}
	return []PendingAchievement{{username: username, award: fb.AchievementAward{
		AchievementTypeID: 35, TeamID: int64(standing.TeamID), SeasonID: int64(standing.SeasonID),
		Replacements: map[string]string{"Season": strconv.Itoa(standing.Season)},
	}}}, nil
}

func scholarshipRevocationAchievements(team structs.Team, previouslyOffered bool, profile structs.RecruitPlayerProfile) []PendingAchievement {
	username := humanAchievementUsername(team.Coach)
	if !previouslyOffered || profile.Scholarship || !profile.ScholarshipRevoked ||
		team.ID == 0 || !team.IsUserCoached || username == "" {
		return nil
	}
	return []PendingAchievement{{username: username, award: fb.AchievementAward{
		AchievementTypeID: 106, TeamID: int64(team.ID), SeasonID: int64(profile.SeasonID),
	}}}
}

// Worth the Supermax (121): signing or extending a supermax-qualified player.
func supermaxContractAchievements(team structs.NBATeam, seasonID uint, player structs.NBAPlayer) []PendingAchievement {
	if !player.IsSuperMaxQualified || team.ID == 0 || team.ID > 32 {
		return nil
	}
	return professionalStaffAchievements(team, seasonID, 121, nil)
}

// Debts to Pay (129): cutting a player with at least $30 million remaining. Contract totals are in millions.
func cutContractAchievements(team structs.NBATeam, seasonID uint, contract structs.NBAContract) []PendingAchievement {
	if team.ID == 0 || team.ID > 32 || contract.ID == 0 || contract.TotalRemaining < 30 {
		return nil
	}
	return professionalStaffAchievements(team, seasonID, 129, nil)
}

func rewardProfessionalContract(label string, awards []PendingAchievement) {
	rewardAchievements(label, awards, nil)
}

func rewardProfessionalChampionship(team structs.NBATeam, seasonID, season uint) {
	awards := professionalChampionAchievements(team, seasonID, int(season))
	if len(awards) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := AwardPendingAchievements(ctx, awards, make(map[string]string)); err != nil {
		log.Printf("achievement: professional champion team %d: %v", team.ID, err)
	}
}

func collegeTeamAchievements(team structs.Team, season uint) ([]PendingAchievement, error) {
	add := func(awards *[]PendingAchievement, username string, teamID uint, typeID int64, replacements map[string]string) {
		username = strings.TrimSpace(username)
		if username == "" || strings.EqualFold(username, "ai") {
			return
		}
		*awards = append(*awards, PendingAchievement{
			username: username,
			award: fb.AchievementAward{
				AchievementTypeID: typeID, TeamID: int64(teamID),
				Replacements: replacements,
			},
		})
	}
	var awards []PendingAchievement
	ghostTeamIDs := []uint{353, 360, 364, 365, 366, 368, 371, 372, 373, 374, 375, 376, 377}

	if util.Contains(ghostTeamIDs, team.ID) && team.IsUserCoached {
		add(&awards, team.Coach, team.ID, 118, nil)
	}
	return awards, nil
}

// BackfillCollegeTournamentChampions marks winners of completed conference finals.
// It only adds missing flags; it does not clear or infer existing champion records.
func BackfillCollegeTournamentChampions(db *gorm.DB, games []structs.Match) error {
	for _, game := range games {
		if !game.GameComplete ||
			!game.IsConferenceTournament || !strings.Contains(game.MatchName, "Finals") {
			continue
		}
		if game.HomeTeamWin == game.AwayTeamWin {
			return fmt.Errorf("college game %d does not have exactly one winner", game.ID)
		}
		teamID := game.AwayTeamID
		if game.HomeTeamWin {
			teamID = game.HomeTeamID
		}
		var standings []structs.CollegeStandings
		if err := db.Where("season_id = ? AND team_id = ?", game.SeasonID, teamID).
			Find(&standings).Error; err != nil {
			return fmt.Errorf("find conference tournament winner for game %d: %w", game.ID, err)
		}
		if len(standings) != 1 {
			return fmt.Errorf("expected one standings record for conference tournament winner in game %d, got %d", game.ID, len(standings))
		}
		if !standings[0].IsConfTournamentChampion {
			if err := db.Model(&standings[0]).Update("is_conf_tournament_champion", true).Error; err != nil {
				return fmt.Errorf("mark conference tournament winner for game %d: %w", game.ID, err)
			}
		}
	}
	return nil
}
