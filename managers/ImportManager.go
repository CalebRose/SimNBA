package managers

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"time"

	edmondsblossom "github.com/CalebRose/SimNBA/EdmondsBlossom"
	"github.com/CalebRose/SimNBA/dbprovider"
	fbsvc "github.com/CalebRose/SimNBA/firebase"
	"github.com/CalebRose/SimNBA/repository"
	"github.com/CalebRose/SimNBA/secrets"
	"github.com/CalebRose/SimNBA/structs"
	"github.com/CalebRose/SimNBA/util"
	"gorm.io/gorm"
)

func ImportMatchResultsToDB(Results structs.ImportMatchResultsDTO) {
	db := dbprovider.GetInstance().GetDB()
	fmt.Println("Starting import...")

	tsChn := make(chan structs.Timestamp)

	go func() {
		ts := GetTimestamp()
		tsChn <- ts
	}()

	ts := <-tsChn
	close(tsChn)

	matchType := ""

	if !ts.GamesARan {
		matchType = "A"
	} else if !ts.GamesBRan {
		matchType = "B"
	} else if !ts.GamesCRan {
		matchType = "C"
	} else if !ts.GamesDRan {
		matchType = "D"
	}

	cbbGameType, _ := ts.GetCurrentGameType(true)
	nbaGameType, _ := ts.GetCurrentGameType(false)

	collegePlayers := GetAllCollegePlayers()
	collegePlayerMap := MakeCollegePlayerMap(collegePlayers)
	collegeTeams := GetAllActiveCollegeTeams()
	collegeTeamMap := MakeCollegeTeamMap(collegeTeams)
	nbaTeams := GetAllActiveNBATeams()
	nbaTeamMap := MakeNBATeamMap(nbaTeams)
	nbaPlayers := GetAllNBAPlayers()
	nbaPlayerMap := MakeNBAPlayerMap(nbaPlayers)
	collegeMatches := GetMatchesByWeekIdAndMatchType(strconv.Itoa(int(ts.CollegeWeekID)), strconv.Itoa(int(ts.SeasonID)), matchType)
	nbaMatches := GetNBAMatchesByWeekIdAndMatchType(strconv.Itoa(int(ts.NBAWeekID)), strconv.Itoa(int(ts.SeasonID)), matchType)
	collegePlayByPlays := []structs.CollegePlayByPlay{}
	nbaPlayByPlays := []structs.NBAPlayByPlay{}

	collegeMatchMap := MakeCollegeMatchMap(collegeMatches)
	nbaMatchMap := MakeNBAMatchMap(nbaMatches)

	var teamStats []structs.TeamStats
	var nbaTeamStats []structs.NBATeamStats

	// Import College Game Results
	for _, dto := range Results.CBBResults {
		gameRecord := collegeMatchMap[dto.GameID]

		var playerStats []structs.CollegePlayerStats

		ht := collegeTeamMap[uint(dto.TeamOne.ID)]

		matchID := dto.GameID

		homeTeam := mapToCollegeTeamStatsObject(ht.ID, matchID, ts.CollegeWeekID, uint(ts.NBAWeek), ts.SeasonID, matchType, dto.TeamOne, dto.TeamTwo, uint8(cbbGameType))

		teamStats = append(teamStats, homeTeam)

		at := collegeTeamMap[uint(dto.TeamTwo.ID)]

		awayTeam := mapToCollegeTeamStatsObject(at.ID, matchID, ts.CollegeWeekID, uint(ts.NBAWeek), ts.SeasonID, matchType, dto.TeamTwo, dto.TeamOne, uint8(cbbGameType))

		teamStats = append(teamStats, awayTeam)

		var homePlayerStats []structs.CollegePlayerStats
		var awayPlayerStats []structs.CollegePlayerStats
		// cbbPlayerMap := make(map[uint]structs.CollegePlayer)
		sentCBBInjury := make(map[uint]bool)

		for _, player := range dto.PlayerStats {
			id := player.PlayerID
			collegePlayerRecord := collegePlayerMap[uint(id)]
			collegeTeam := collegeTeamMap[uint(collegePlayerRecord.TeamID)]
			collegePlayerStats := mapToCBBPlayerStatsObject(player, id, int(collegePlayerRecord.TeamID), matchID, ts.SeasonID, ts.CollegeWeekID, uint(ts.NBAWeek), matchType, uint8(cbbGameType))
			playerStats = append(playerStats, collegePlayerStats)
			if collegeTeam.ID == ht.ID {
				homePlayerStats = append(homePlayerStats, collegePlayerStats)
			} else {
				awayPlayerStats = append(awayPlayerStats, collegePlayerStats)
			}

			if player.IsInjured && collegeTeam.IsUserCoached && collegeTeam.Coach != "" && !sentCBBInjury[collegeTeam.ID] {
				sentCBBInjury[collegeTeam.ID] = true
				collegePlayerRecord.SetInjury(player.InjuryName, player.InjuryType, player.WeeksOfRecovery)
				repository.SaveCollegePlayerRecord(collegePlayerRecord, db)
				t, gID := collegeTeam, dto.GameID
				go func() {
					ctx := context.Background()
					uids := fbsvc.ResolveUIDsByUsernames(ctx, []string{t.Coach})
					if len(uids) > 0 {
						_ = fbsvc.NotifyTeamInjury(ctx, fbsvc.TeamInjuryNotificationInput{
							League:          "cbb",
							Domain:          fbsvc.DomainCBB,
							TeamID:          t.ID,
							TeamName:        t.Team,
							PlayerID:        uint(player.PlayerID),
							PlayerName:      collegePlayerRecord.FirstName + " " + collegePlayerRecord.LastName,
							Position:        collegePlayerRecord.Position,
							InjuryType:      player.InjuryType,
							WeeksOfRecovery: int(player.WeeksOfRecovery),
							GameID:          gID,
							RecipientUIDs:   uids,
							SourceEventKey:  fbsvc.BuildSourceEventKey("injury", "cbb", strconv.Itoa(int(gID)), strconv.Itoa(player.PlayerID)),
						})
					}
				}()
			}
		}

		// Play by Play Data
		playByPlays := dto.PlayByPlay
		for _, pbp := range playByPlays {
			cpbp := structs.CollegePlayByPlay{
				BasePlayByPlay: structs.BasePlayByPlay{
					GameID:              pbp.GameID,
					Quarter:             pbp.Quarter,
					TimeOnClock:         pbp.TimeOnClock,
					ShotClock:           pbp.ShotClock,
					SecondsConsumed:     pbp.SecondsConsumed,
					HomeTeamScore:       pbp.HomeTeamScore,
					AwayTeamScore:       pbp.AwayTeamScore,
					TeamID:              pbp.TeamID,
					BallCarrierID:       pbp.BallCarrierID,
					AssistingPlayerID:   pbp.AssistingPlayerID,
					PassedPlayerID:      pbp.PassedPlayerID,
					DefenderID:          pbp.DefenderID,
					BlockingPlayerID:    pbp.BlockingPlayerID,
					StealingPlayerID:    pbp.StealingPlayerID,
					FoulingPlayerID:     pbp.FoulingPlayerID,
					SubstitutePlayerID:  pbp.SubstitutePlayerID,
					SubstitutedPlayerID: pbp.SubstitutedPlayerID,
					InjuryID:            pbp.InjuryID,
					InjuryType:          pbp.InjuryType,
					InjuryDuration:      pbp.InjuryDuration,
					PenaltyID:           pbp.PenaltyID,
					HomeOffensiveSystem: getOffensiveSystem(pbp.HomeOffensiveSystem),
					HomeDefensiveSystem: getDefensiveSystem(pbp.HomeDefensiveSystem),
					AwayOffensiveSystem: getOffensiveSystem(pbp.AwayOffensiveSystem),
					AwayDefensiveSystem: getDefensiveSystem(pbp.AwayDefensiveSystem),
					EventID:             pbp.EventID,
					OutcomeID:           pbp.OutcomeID,
					XAxis:               pbp.XAxis,
					YAxis:               pbp.YAxis,
					NextXAxis:           pbp.NextXAxis,
					NextYAxis:           pbp.NextYAxis,
					ReboundingPlayerID:  pbp.ReboundingPlayerID,
					ReboundTeamID:       pbp.ReboundTeamID,
					ReboundOutcomeID:    pbp.ReboundOutcomeID,
				},
			}
			// If this is an AI only game and teams are ranked outside of the top 25 (so rank == 0), do not record play by play results
			if !ht.IsUserCoached && !at.IsUserCoached && (gameRecord.HomeTeamRank == 0 && gameRecord.AwayTeamRank == 0) {
				continue
			}
			collegePlayByPlays = append(collegePlayByPlays, cpbp)
		}

		gameRecord.UpdateScore(dto.TeamOne.Stats.Points, dto.TeamTwo.Stats.Points)

		err := db.Save(&gameRecord).Error
		if err != nil {
			log.Panicln("Could not save Game " + strconv.Itoa(int(gameRecord.ID)) + "Between " + gameRecord.HomeTeam + " and " + gameRecord.AwayTeam)
		}

		err = repository.CreateCollegePlayerStatsBatch(db, homePlayerStats, 100)
		if err != nil {
			log.Panicln("Could not save college player stats from week " + strconv.Itoa(ts.CollegeWeek))
		}
		err = repository.CreateCollegePlayerStatsBatch(db, awayPlayerStats, 100)
		if err != nil {
			log.Panicln("Could not save college player stats from week " + strconv.Itoa(ts.CollegeWeek))
		}

		// Create a post-game discussion thread for user-coached games (best-effort).
		// if gameRecord.HomeTeamCoach != "" || gameRecord.AwayTeamCoach != "" {
		// 	gr, htStats, atStats, hpStats, apStats, pm, sid := gameRecord, homeTeam, awayTeam, homePlayerStats, awayPlayerStats, cbbPlayerMap, ts.SeasonID
		// 	go CreatePostGameDiscussionThreadForCBBGame(gr, sid, htStats, atStats, hpStats, apStats, pm)
		// }

		fmt.Println("Finished Game " + strconv.Itoa(int(gameRecord.ID)) + " Between " + gameRecord.HomeTeam + " and " + gameRecord.AwayTeam)
	}

	// Import NBA Game Results
	for _, dto := range Results.NBAResults {
		gameRecord := nbaMatchMap[dto.GameID]

		var playerStats []structs.NBAPlayerStats

		ht := nbaTeamMap[uint(dto.TeamOne.ID)]

		matchID := dto.GameID

		homeTeam := mapToNBATeamStatsObject(ht.ID, uint(matchID), ts.NBAWeekID, uint(ts.NBAWeek), ts.SeasonID, matchType, dto.TeamOne, dto.TeamTwo, uint8(nbaGameType))

		nbaTeamStats = append(nbaTeamStats, homeTeam)

		at := nbaTeamMap[uint(dto.TeamTwo.ID)]

		awayTeam := mapToNBATeamStatsObject(at.ID, uint(matchID), ts.NBAWeekID, uint(ts.NBAWeek), ts.SeasonID, matchType, dto.TeamTwo, dto.TeamOne, uint8(nbaGameType))

		nbaTeamStats = append(nbaTeamStats, awayTeam)

		sentNBAInjury := make(map[uint]bool)

		for _, player := range dto.PlayerStats {
			id := player.PlayerID
			nbaPlayerRecord := nbaPlayerMap[uint(id)]
			team := nbaTeamMap[uint(nbaPlayerRecord.TeamID)]
			nbaPlayerStats := mapToNBAPlayerStatsObject(player, id, int(nbaPlayerRecord.TeamID), matchID, ts.SeasonID, ts.NBAWeekID, uint(ts.NBAWeek), matchType, uint8(nbaGameType))
			playerStats = append(playerStats, nbaPlayerStats)
			if player.IsInjured && !sentNBAInjury[team.ID] {
				nbaPlayerRecord.SetInjury(player.InjuryName, player.InjuryType, player.WeeksOfRecovery)
				repository.SaveNBAPlayerRecord(nbaPlayerRecord, db)
				usernames := collectNBATeamUsernames(team)
				if len(usernames) > 0 {
					sentNBAInjury[team.ID] = true
					p, t, gID := player, team, dto.GameID
					go func() {
						ctx := context.Background()
						uids := fbsvc.ResolveUIDsByUsernames(ctx, usernames)
						if len(uids) > 0 {
							_ = fbsvc.NotifyTeamInjury(ctx, fbsvc.TeamInjuryNotificationInput{
								League:          "nba",
								Domain:          fbsvc.DomainNBA,
								TeamID:          t.ID,
								TeamName:        t.Team,
								PlayerID:        uint(nbaPlayerRecord.ID),
								PlayerName:      nbaPlayerRecord.FirstName + " " + nbaPlayerRecord.LastName,
								Position:        nbaPlayerRecord.Position,
								InjuryType:      nbaPlayerRecord.InjuryType,
								WeeksOfRecovery: int(nbaPlayerRecord.WeeksOfRecovery),
								GameID:          gID,
								RecipientUIDs:   uids,
								SourceEventKey:  fbsvc.BuildSourceEventKey("injury", "nba", strconv.Itoa(int(gID)), strconv.Itoa(p.PlayerID)),
							})
						}
					}()
				}
			}
		}

		playByPlays := dto.PlayByPlay
		for _, pbp := range playByPlays {
			npbp := structs.NBAPlayByPlay{
				BasePlayByPlay: structs.BasePlayByPlay{
					GameID:              pbp.GameID,
					Quarter:             pbp.Quarter,
					TimeOnClock:         pbp.TimeOnClock,
					ShotClock:           pbp.ShotClock,
					SecondsConsumed:     pbp.SecondsConsumed,
					HomeTeamScore:       pbp.HomeTeamScore,
					AwayTeamScore:       pbp.AwayTeamScore,
					TeamID:              pbp.TeamID,
					BallCarrierID:       pbp.BallCarrierID,
					AssistingPlayerID:   pbp.AssistingPlayerID,
					PassedPlayerID:      pbp.PassedPlayerID,
					DefenderID:          pbp.DefenderID,
					BlockingPlayerID:    pbp.BlockingPlayerID,
					StealingPlayerID:    pbp.StealingPlayerID,
					FoulingPlayerID:     pbp.FoulingPlayerID,
					SubstitutePlayerID:  pbp.SubstitutePlayerID,
					SubstitutedPlayerID: pbp.SubstitutedPlayerID,
					InjuryID:            pbp.InjuryID,
					InjuryType:          pbp.InjuryType,
					InjuryDuration:      pbp.InjuryDuration,
					PenaltyID:           pbp.PenaltyID,
					HomeOffensiveSystem: getOffensiveSystem(pbp.HomeOffensiveSystem),
					HomeDefensiveSystem: getDefensiveSystem(pbp.HomeDefensiveSystem),
					AwayOffensiveSystem: getOffensiveSystem(pbp.AwayOffensiveSystem),
					AwayDefensiveSystem: getDefensiveSystem(pbp.AwayDefensiveSystem),
					EventID:             pbp.EventID,
					OutcomeID:           pbp.OutcomeID,
					XAxis:               pbp.XAxis,
					YAxis:               pbp.YAxis,
					NextXAxis:           pbp.NextXAxis,
					NextYAxis:           pbp.NextYAxis,
					ReboundingPlayerID:  pbp.ReboundingPlayerID,
					ReboundTeamID:       pbp.ReboundTeamID,
					ReboundOutcomeID:    pbp.ReboundOutcomeID,
				},
			}
			if gameRecord.IsInternational && ts.NBAWeek < 20 {
				continue
			}
			nbaPlayByPlays = append(nbaPlayByPlays, npbp)
		}

		gameRecord.UpdateScore(dto.TeamOne.Stats.Points, dto.TeamTwo.Stats.Points)

		err := db.Save(&gameRecord).Error
		if err != nil {
			log.Panicln("Could not save Game " + strconv.Itoa(int(gameRecord.ID)) + "Between " + gameRecord.HomeTeam + " and " + gameRecord.AwayTeam)
		}

		err = repository.CreateNBAPlayerStatsBatch(db, playerStats, 100)
		if err != nil {
			log.Panicln("Could not save NBA player stats from week " + strconv.Itoa(ts.NBAWeek))
		}

		fmt.Println("Finished Game " + strconv.Itoa(int(gameRecord.ID)) + " Between " + gameRecord.HomeTeam + " and " + gameRecord.AwayTeam)
	}

	// Import all college team stats
	repository.CreateCollegeTeamStatsBatch(db, teamStats, 100)

	// Import All nba team stats
	repository.CreateNBATeamStatsBatch(db, nbaTeamStats, 100)

	// Import all college and NBA play-by-play data
	repository.CreateCollegePlayByPlayBatch(db, collegePlayByPlays, 200)
	repository.CreateNBAPlayByPlayBatch(db, nbaPlayByPlays, 200)

	fmt.Println("Finished Import for all games")
}

// collectNBATeamUsernames returns the distinct, non-empty usernames assigned to
// an NBA team's owner, head coach, GM, and assistant so they can be resolved to
// Firebase UIDs for notifications.
func collectNBATeamUsernames(team structs.NBATeam) []string {
	seen := make(map[string]bool)
	usernames := make([]string, 0, 4)
	for _, u := range []string{team.NBAOwnerName, team.NBACoachName, team.NBAGMName, team.NBAAssistantName} {
		if u != "" && !seen[u] {
			seen[u] = true
			usernames = append(usernames, u)
		}
	}
	return usernames
}

func ImportNBATeamsAndArenas() {
	db := dbprovider.GetInstance().GetDB()
	path := secrets.GetPath()["nbateams"]
	nbaTeamsCSV := util.ReadCSV(path)

	for idx, row := range nbaTeamsCSV {
		if idx < 2 {
			continue
		}

		id := util.ConvertStringToInt(row[0])
		team := row[1]
		nickname := row[2]
		abbr := row[3]
		conferenceID := util.ConvertStringToInt(row[5])
		conference := row[6]
		city := row[8]
		state := row[9]
		country := row[10]
		arenaID := util.ConvertStringToInt(row[11])
		arena := row[12]
		// capacity := util.ConvertStringToInt(row[13])

		nbaTeam := structs.NBATeam{
			Team:         team,
			Nickname:     nickname,
			Abbr:         abbr,
			City:         city,
			State:        state,
			Country:      country,
			LeagueID:     2,
			League:       "International Super League",
			ConferenceID: uint(conferenceID),
			Conference:   conference,
			ArenaID:      uint(arenaID),
			Arena:        arena,
			IsActive:     true,
		}

		nbaTeam.AssignID(uint(id))

		db.Create(&nbaTeam)

		// teamArena := structs.Arena{
		// 	Model: gorm.Model{
		// 		ID: uint(arenaID),
		// 	},
		// 	ArenaName: arena,
		// 	City:      city,
		// 	State:     state,
		// 	Country:   country,
		// 	Capacity:  uint(capacity),
		// 	HomeTeam:  team,
		// }

		// teamArena.AssignID(uint(arenaID))

		// err := db.Create(&arena).Error
		// if err != nil {
		// 	log.Panicln(err)
		// }
	}

}

func SyncContractValues() {
	db := dbprovider.GetInstance().GetDB()

	ts := GetTimestamp()

	SalaryCap := ts.Y1Capspace

	players := GetAllNBAPlayers()

	for _, player := range players {
		val := 0.0

		// Check if Max or Supermax qualified
		if player.Overall > 109 && !player.MaxRequested {
			player.ToggleMaxRequested()
		}

		if (player.IsDPOY || player.IsMVP || player.IsFirstTeamANBA) && !player.IsSuperMaxQualified {
			// SUPER MAX
			player.ToggleSuperMax()
		}

		if player.IsSuperMaxQualified {
			if player.Year > 9 {
				val = SalaryCap * 0.35
			} else if player.Year > 6 {
				val = SalaryCap * 0.3
			} else {
				val = SalaryCap * 0.25
			}
		} else if player.MaxRequested {
			if player.Year > 9 {
				val = SalaryCap * 0.3
			} else if player.Year > 6 {
				val = SalaryCap * 0.25
			} else {
				val = SalaryCap * 0.2
			}
		}
		player.AssignMinimumContractValue(val)

		db.Save(&player)
	}
}

func ImportFAPreferences() {
	fmt.Println(time.Now().UnixNano())
	db := dbprovider.GetInstance().GetDB()
	nbaPlayers := GetAllNBAPlayers()

	for _, p := range nbaPlayers {
		NegotiationRound := 0
		if p.Overall > 95 {
			NegotiationRound = util.GenerateIntFromRange(2, 4)
		} else {
			NegotiationRound = util.GenerateIntFromRange(3, 6)
		}

		SigningRound := NegotiationRound + 1

		p.AssignFAPreferences(uint(NegotiationRound), uint(SigningRound))

		repository.SaveProfessionalPlayerRecord(p, db)
	}
}

func ImportMinutesExpectations() {
	db := dbprovider.GetInstance().GetDB()
	nbaPlayers := GetAllNBAPlayers()

	for _, p := range nbaPlayers {
		if p.PlaytimeExpectations > 0 {
			continue
		}
		minutes := util.GetProfessionalPlaytimeExpectations(p.Age, p.PrimeAge, p.Overall)
		if minutes < 0 {
			minutes = util.GenerateNormalizedIntFromRange(0, 12)
		}
		p.SetMinutesExpectations(uint8(minutes))
		repository.SaveProfessionalPlayerRecord(p, db)
	}
}

func ImportPersonalities() {
	fmt.Println(time.Now().UnixNano())
	db := dbprovider.GetInstance().GetDB()
	recruits := GetAllRecruitRecords()

	for _, p := range recruits {
		if len(p.RecruitingBias) > 0 {
			continue
		}
		recruitingBias := util.GetRecruitingBias()

		p.SetRecruitingBias(recruitingBias)

		db.Save(&p)
	}

	collegePlayers := GetAllCollegePlayers()

	for _, p := range collegePlayers {
		if len(p.RecruitingBias) > 0 {
			continue
		}
		recruitingBias := util.GetRecruitingBias()

		p.SetRecruitingBias(recruitingBias)

		db.Save(&p)
	}
}

func ImportCBBGames() {
	db := dbprovider.GetInstance().GetDB()
	ts := GetTimestamp()
	key := "cbbmatches"
	if ts.CollegeWeek >= 14 && ts.CollegeWeek < 17 {
		key = "cbbconftournamentmatches"
	} else if ts.CollegeWeek >= 16 {
		key = "cbbpostseasonmatches"
	}
	path := secrets.GetPath()[key]
	collegeMatches := util.ReadCSV(path)

	collegeTeams := GetAllActiveCollegeTeams()
	collegeMap := make(map[string]structs.Team)

	for _, t := range collegeTeams {
		collegeMap[t.Abbr] = t
	}

	collegeGames := []structs.Match{}

	for idx, row := range collegeMatches {
		if idx < 1 {
			continue
		}

		id := util.ConvertStringToInt(row[0])
		season := util.ConvertStringToInt(row[1])
		seasonID := season - 2020
		week := util.ConvertStringToInt(row[2])
		seasonDiff := season - 2000
		baseWeekID := seasonDiff * 100
		weekID := week + baseWeekID
		timeSlot := row[3]
		homeTeamAbbr := row[6]
		awayTeamAbbr := row[7]
		htRankStr := row[5]
		atRankStr := row[8]
		htRank := 0
		atRank := 0
		if htRankStr != "" {
			htRank = util.ConvertStringToInt(htRankStr)
		}
		if atRankStr != "" {
			atRank = util.ConvertStringToInt(atRankStr)
		}

		homeTeam := collegeMap[homeTeamAbbr]
		awayTeam := collegeMap[awayTeamAbbr]
		isConf := false
		neutralSite := util.ConvertStringToBool(row[9])
		invitational := util.ConvertStringToBool(row[10])
		conferenceTournament := util.ConvertStringToBool(row[11])
		cbi := util.ConvertStringToBool(row[12])
		nit := util.ConvertStringToBool(row[13])
		tournament := util.ConvertStringToBool(row[14])
		nationalChamp := util.ConvertStringToBool(row[15])
		if homeTeam.ConferenceID == awayTeam.ConferenceID && !invitational && !conferenceTournament && !cbi && !nit && !tournament {
			isConf = true
		}
		gameTitle := row[21]
		nextGameID := util.ConvertStringToInt(row[23])
		hoA := row[24]

		arena := row[18]
		city := row[19]
		state := row[20]
		homeCoach := homeTeam.Coach
		if homeCoach == "" {
			homeCoach = "AI"
		}
		awayCoach := awayTeam.Coach
		if awayCoach == "" {
			awayCoach = "AI"
		}

		match := structs.Match{
			Model:                  gorm.Model{ID: uint(id)},
			SeasonID:               uint(seasonID),
			WeekID:                 uint(weekID),
			Week:                   uint(week),
			MatchOfWeek:            timeSlot,
			IsConference:           isConf,
			HomeTeam:               homeTeamAbbr,
			HomeTeamID:             homeTeam.ID,
			AwayTeamID:             awayTeam.ID,
			HomeTeamCoach:          homeCoach,
			HomeTeamRank:           uint(htRank),
			AwayTeam:               awayTeamAbbr,
			AwayTeamCoach:          awayCoach,
			AwayTeamRank:           uint(atRank),
			MatchName:              gameTitle,
			NextGameID:             uint(nextGameID),
			NextGameHOA:            hoA,
			IsNeutralSite:          neutralSite,
			IsInvitational:         invitational,
			IsConferenceTournament: conferenceTournament,
			IsNITGame:              nit,
			IsCBIGame:              cbi,
			IsPlayoffGame:          tournament,
			IsNationalChampionship: nationalChamp,
			Arena:                  arena,
			City:                   city,
			State:                  state,
		}

		collegeGames = append(collegeGames, match)
	}
	repository.CreateCollegeMatchesRecordsBatch(db, collegeGames, 500)
}

func ImportNBAGames() {
	db := dbprovider.GetInstance().GetDB()
	ts := GetTimestamp()

	nbaTeams := GetOnlyNBATeams()
	schedule, err := GenerateNBASeasonSchedule(nbaTeams, ts.SeasonID, 10000, 68)
	if err != nil {
		log.Println("Generation Failed: ", err)
		return
	}
	finalUpload := []structs.NBAMatch{}
	for _, game := range schedule {
		seasonBase := ts.Season - 2000 // 2025
		game.AddWeekData((uint(seasonBase)*100 + uint(game.Round)), uint(game.Round), game.Slot)
		finalUpload = append(finalUpload, game.NBAMatch)
	}
	repository.CreateNBAGameRecordsBatch(db, finalUpload, 100)
}

func ImportISLGames() {
	db := dbprovider.GetInstance().GetDB()
	ts := GetTimestamp()

	nbaTeams := GetInternationalTeams()

	fullSchedule, err := GenerateISLSeasonSchedule(nbaTeams, ts.SeasonID, 15000)
	if err != nil {
		log.Println("Generation Failed: ", err)
		return
	}

	finalUpload := []structs.NBAMatch{}
	for _, game := range fullSchedule {
		seasonBase := ts.Season - 2000 // 2025
		game.AddWeekData((uint(seasonBase)*100 + uint(game.Round)), uint(game.Round), game.TimeSlot)
		finalUpload = append(finalUpload, game.NBAMatch)
	}
	repository.CreateNBAGameRecordsBatch(db, finalUpload, 100)
}

type ScheduledGame struct {
	structs.NBAMatch
	Round int
	Slot  string // "A", "B", "C", or "D"
}

func (sg *ScheduledGame) ApplyRoundAndSlot(round int, slot string) {
	sg.Round = round
	sg.TimeSlot = slot
}

func GenerateNBASeasonSchedule(
	teams []structs.NBATeam,
	seasonID uint,
	maxPartitionAttempts,
	totalRounds int,
) ([]ScheduledGame, error) {
	src := rand.NewSource(time.Now().UnixNano())
	rng := rand.New(src)

	var master []ScheduledGame
	for i := 0; i < len(teams); i++ {
		for j := i + 1; j < len(teams); j++ {
			teamA := teams[i]
			teamB := teams[j]
			if teamA.ID == teamB.ID {
				continue
			}
			numGames := 0
			if teamA.DivisionID == teamB.DivisionID {
				numGames = 4
			} else {
				numGames = 2
			}
			half := numGames / 2
			extra := numGames % 2
			for x := 0; x < half+extra; x++ {
				g := generateProGameRecord(teamA, teamB, seasonID)
				master = append(master, ScheduledGame{NBAMatch: g})
			}
			// Team B hosts half
			for x := 0; x < half; x++ {
				g := generateProGameRecord(teamB, teamA, seasonID)
				master = append(master, ScheduledGame{NBAMatch: g})
			}
		}
	}
	counts := make(map[uint]int)
	for _, g := range master {
		counts[g.HomeTeamID]++
		counts[g.AwayTeamID]++
	}
	for _, t := range teams {
		if counts[t.ID] != totalRounds {
			log.Printf("⚠️ team %d has %d games (expected %d)\n",
				t.ID, counts[t.ID], totalRounds)
		}
	}

	rng.Shuffle(len(master), func(i, j int) {
		master[i], master[j] = master[j], master[i]
	})

	teamIDs := make([]uint, len(teams))
	for i, t := range teams {
		teamIDs[i] = t.ID
	}
	matchesPerRound := len(teams) / 2 // 32 teams → 16 games per round

	rounds, err := greedyPartition(rng, master, totalRounds, matchesPerRound, maxPartitionAttempts)
	if err != nil {
		return nil, err
	}
	var final []ScheduledGame
	for rIdx, roundGames := range rounds {
		roundNum := rIdx + 1
		// zero-based week index, then +1 to make it 1-based
		week := (roundNum-1)/4 + 1
		slot := []string{"A", "B", "C", "D"}[(roundNum-1)%4]

		for _, g := range roundGames {
			g.ApplyRoundAndSlot(week, slot)
			final = append(final, g)
		}
	}

	return final, nil
}

func GenerateISLSeasonSchedule(
	teams []structs.NBATeam,
	seasonID uint,
	maxPartitionAttempts int,
) ([]ScheduledGame, error) {
	// 1) Group teams by conference
	confGroups := make(map[uint][]structs.NBATeam)
	for _, t := range teams {
		confGroups[t.ConferenceID] = append(confGroups[t.ConferenceID], t)
	}
	// must be exactly 8 conferences of 20
	if len(confGroups) != 8 {
		return nil, fmt.Errorf("expected 8 conferences, got %d", len(confGroups))
	}
	for conf, grp := range confGroups {
		if len(grp) != 20 {
			return nil, fmt.Errorf("conf %d has %d teams (want 20)", conf, len(grp))
		}
	}

	// 2) Build each conference's 76 rounds of 10 games
	perConfRounds := make(map[uint][][]ScheduledGame, 8)
	totalRounds := 0
	for conf, grp := range confGroups {
		// leg1 = 19 rounds (single-leg RR)
		leg1 := makeRoundRobinRounds(grp, seasonID) // 19×10
		// leg2 = mirror of leg1
		leg2 := mirrorRounds(leg1) // 19×10
		// stack 4 legs => 76 rounds
		rounds := make([][]ScheduledGame, 0, 38)
		rounds = append(rounds, leg1...)
		rounds = append(rounds, leg2...)

		// sanity check
		if len(rounds) != 38 {
			return nil, fmt.Errorf("conf %d has %d rounds (want 76)", conf, len(rounds))
		}
		for i, rnd := range rounds {
			if len(rnd) != 10 {
				return nil, fmt.Errorf("conf %d round %d has %d games (want 10)", conf, i, len(rnd))
			}
		}

		perConfRounds[conf] = rounds
		totalRounds = len(rounds)
	}

	// 3) Zip into league rounds of 8×10=80 games
	confIDs := make([]uint, 0, len(perConfRounds))
	for c := range perConfRounds {
		confIDs = append(confIDs, c)
	}
	sort.Slice(confIDs, func(i, j int) bool { return confIDs[i] < confIDs[j] })

	leagueRounds := make([][]ScheduledGame, totalRounds)
	for r := 0; r < totalRounds; r++ {
		leagueRounds[r] = make([]ScheduledGame, 0, 80)
		for _, conf := range confIDs {
			leagueRounds[r] = append(leagueRounds[r], perConfRounds[conf][r]...)
		}
		if len(leagueRounds[r]) != 80 {
			return nil, fmt.Errorf("league round %d has %d games (want 80)", r, len(leagueRounds[r]))
		}
	}

	// 4) Slot into weeks A/B/C and flatten
	var final []ScheduledGame
	slots := []string{"A", "B", "C"}
	for r, rnd := range leagueRounds {
		week := (r / 3) + 1
		slot := slots[r%3]
		for _, g := range rnd {
			g.ApplyRoundAndSlot(week, slot)
			final = append(final, g)
		}
	}

	// 5) Final check: each team must appear exactly totalRounds times
	counts := make(map[uint]int, len(teams))
	for _, g := range final {
		counts[g.HomeTeamID]++
		counts[g.AwayTeamID]++
	}
	for _, t := range teams {
		if counts[t.ID] != totalRounds {
			return nil, fmt.Errorf("team %d has %d games (want %d)", t.ID, counts[t.ID], totalRounds)
		}
	}

	return final, nil
}

func greedyPartition(
	rng *rand.Rand,
	allGames []ScheduledGame,
	totalRounds, matchesPerRound, perRoundMaxAttempts int,
) ([][]ScheduledGame, error) {
	// start with full pool
	remaining := append([]ScheduledGame(nil), allGames...)
	rounds := make([][]ScheduledGame, 0, totalRounds)

	for round := 1; round <= totalRounds; round++ {
		var thisRound []ScheduledGame
		success := false

		// keep an immutable snapshot for retries
		orig := append([]ScheduledGame(nil), remaining...)

		for attempt := 1; attempt <= perRoundMaxAttempts; attempt++ {
			// copy the snapshot
			pool := append([]ScheduledGame(nil), orig...)
			// shuffle the copy
			rng.Shuffle(len(pool), func(i, j int) {
				pool[i], pool[j] = pool[j], pool[i]
			})

			used := make(map[uint]bool, matchesPerRound*2)
			candidate := make([]ScheduledGame, 0, matchesPerRound)

			// greedily pull non‑conflicting games
			for i := 0; i < len(pool) && len(candidate) < matchesPerRound; {
				g := pool[i]
				if !used[g.HomeTeamID] && !used[g.AwayTeamID] {
					used[g.HomeTeamID] = true
					used[g.AwayTeamID] = true
					candidate = append(candidate, g)
					// remove from pool
					pool = append(pool[:i], pool[i+1:]...)
				} else {
					i++
				}
			}

			if len(candidate) == matchesPerRound {
				// success: lock in this round and remaining pool
				thisRound = candidate
				remaining = pool
				success = true
				break
			}
			// else: try again with fresh snapshot
		}

		if !success {
			return nil, fmt.Errorf(
				"round %d: failed to fill after %d attempts (got %d/%d games)",
				round, perRoundMaxAttempts, len(thisRound), matchesPerRound,
			)
		}

		rounds = append(rounds, thisRound)
	}

	if len(remaining) != 0 {
		return nil, fmt.Errorf(
			"leftover games after %d rounds: %d",
			totalRounds, len(remaining),
		)
	}
	return rounds, nil
}

func ImportNBAGamesOLD() {
	db := dbprovider.GetInstance().GetDB()
	path := secrets.GetPath()["nbamatches"]
	professionalMatches := util.ReadCSV(path)

	professionalTeams := GetAllActiveNBATeams()
	teamMap := make(map[uint]structs.NBATeam)

	for _, t := range professionalTeams {
		teamMap[t.ID] = t
	}

	for idx, row := range professionalMatches {
		if idx < 1 {
			continue
		}

		// id := util.ConvertStringToInt(row[0])
		season := util.ConvertStringToInt(row[1])
		seasonID := season - 2020
		week := util.ConvertStringToInt(row[2])
		weekID := util.GetWeekIDBySeasonAndWeek(uint(season), uint(week))
		homeTeamID := util.ConvertStringToInt(row[3])
		awayTeamID := util.ConvertStringToInt(row[4])
		timeSlot := row[5]
		homeTeam := teamMap[uint(homeTeamID)]
		awayTeam := teamMap[uint(awayTeamID)]
		gameTitle := ""
		nextGameID := 0
		hoA := ""
		conference := homeTeam.ConferenceID == awayTeam.ConferenceID && homeTeam.ConferenceID > 0
		divisional := homeTeam.DivisionID == awayTeam.DivisionID && homeTeam.DivisionID > 0
		international := homeTeam.LeagueID > 1 && awayTeam.LeagueID > 1
		arenaID := homeTeam.ArenaID
		arena := homeTeam.Arena
		city := homeTeam.City
		state := homeTeam.State
		country := homeTeam.Country
		homeCoach := homeTeam.NBACoachName
		if homeCoach == "" {
			homeCoach = homeTeam.NBAOwnerName
			if homeCoach == "" {
				homeCoach = "AI"
			}
		}
		awayCoach := awayTeam.NBACoachName
		if awayCoach == "" {
			awayCoach = awayTeam.NBAOwnerName
			if awayCoach == "" {
				awayCoach = "AI"
			}
		}

		match := structs.NBAMatch{
			SeasonID:        uint(seasonID),
			WeekID:          uint(weekID),
			Week:            uint(week),
			MatchOfWeek:     timeSlot,
			IsConference:    conference,
			IsDivisional:    divisional,
			HomeTeam:        homeTeam.Team + " " + homeTeam.Nickname,
			HomeTeamID:      homeTeam.ID,
			AwayTeamID:      awayTeam.ID,
			HomeTeamCoach:   homeCoach,
			AwayTeam:        awayTeam.Team + " " + awayTeam.Nickname,
			AwayTeamCoach:   awayCoach,
			MatchName:       gameTitle,
			NextGameID:      uint(nextGameID),
			NextGameHOA:     hoA,
			IsNeutralSite:   conference,
			IsPlayoffGame:   false,
			IsTheFinals:     false,
			IsInternational: international,
			ArenaID:         arenaID,
			Arena:           arena,
			City:            city,
			State:           state,
			Country:         country,
			IsPreseason:     util.ConvertStringToBool(row[6]),
		}

		db.Create(&match)
	}
}

func ImportNBASeries() {
	db := dbprovider.GetInstance().GetDB()
	path := secrets.GetPath()["nbaseries"]
	professionalMatches := util.ReadCSV(path)
	professionalTeams := GetAllActiveNBATeams()
	teamMap := make(map[string]structs.NBATeam)

	for _, t := range professionalTeams {
		teamStr := t.Team + " " + t.Nickname
		trimmedStr := strings.TrimSpace(teamStr)
		teamMap[trimmedStr] = t
	}

	for idx, row := range professionalMatches {
		if idx < 1 {
			continue
		}

		id := util.ConvertStringToInt(row[0])
		season := util.ConvertStringToInt(row[1])
		seasonID := season - 2020
		homeTeamStr := strings.TrimSpace(row[5])
		awayTeamStr := strings.TrimSpace(row[6])
		homeTeam := teamMap[homeTeamStr]
		homeTeamRank := util.ConvertStringToInt(row[4])
		awayTeamRank := util.ConvertStringToInt(row[7])
		awayTeam := teamMap[awayTeamStr]
		nextGameID := util.ConvertStringToInt(row[14])
		hoA := row[15]
		seriesTitle := row[13]
		international := util.ConvertStringToBool(row[9])
		playoff := util.ConvertStringToBool(row[8])
		finals := util.ConvertStringToBool(row[10])
		homeCoach := homeTeam.NBACoachName
		if homeCoach == "" {
			homeCoach = homeTeam.NBAOwnerName
			if homeCoach == "" {
				homeCoach = "AI"
			}
		}
		awayCoach := awayTeam.NBACoachName
		if awayCoach == "" {
			awayCoach = awayTeam.NBAOwnerName
			if awayCoach == "" {
				awayCoach = "AI"
			}
		}

		series := structs.NBASeries{
			Model:           gorm.Model{ID: uint(id)},
			SeriesName:      seriesTitle,
			SeasonID:        uint(seasonID),
			HomeTeam:        homeTeamStr,
			HomeTeamID:      homeTeam.ID,
			AwayTeamID:      awayTeam.ID,
			HomeTeamCoach:   homeCoach,
			HomeTeamWins:    0,
			HomeTeamWin:     false,
			HomeTeamRank:    uint(homeTeamRank),
			AwayTeam:        awayTeamStr,
			AwayTeamCoach:   awayCoach,
			AwayTeamWins:    0,
			AwayTeamWin:     false,
			AwayTeamRank:    uint(awayTeamRank),
			GameCount:       0,
			NextSeriesID:    uint(nextGameID),
			NextSeriesHOA:   hoA,
			IsPlayoffGame:   playoff,
			IsTheFinals:     finals,
			IsInternational: international,
			SeriesComplete:  false,
		}

		db.Create(&series)
	}
}

func RollbackNBAGames() {
	db := dbprovider.GetInstance().GetDB()
	path := secrets.GetPath()["nbamatches"]
	professionalMatches := util.ReadCSV(path)

	professionalTeams := GetAllActiveNBATeams()
	teamMap := make(map[string]structs.NBATeam)
	// teamStatMap := make(map[uint][]structs.NBATeamStats)
	// teamStats := GetNBATeamStatsBySeasonID("3")
	existingMatchMap := make(map[uint]structs.NBAMatch)

	nbaMatches := GetNBAMatchesBySeasonID("3")
	islMatches := GetISLMatchesBySeasonID("3")

	for _, match := range nbaMatches {
		existingMatchMap[match.ID] = match
	}

	for _, match := range islMatches {
		existingMatchMap[match.ID] = match
	}

	// Collect all team stats
	// for _, stat := range teamStats {
	// 	id := stat.MatchID
	// 	teamStatMap[id] = append(teamStatMap[id], stat)
	// }

	for _, t := range professionalTeams {
		teamStr := t.Team + " " + t.Nickname
		trimmedStr := strings.TrimSpace(teamStr)
		teamMap[trimmedStr] = t
	}

	for idx, row := range professionalMatches {
		if idx < 1313 {
			continue
		}

		id := util.ConvertStringToInt(row[0])
		match := existingMatchMap[uint(id)]
		// No need for stats updates considering that the scores are the same. Only team information + arena
		homeTeamStr := strings.TrimSpace(row[6])
		awayTeamStr := strings.TrimSpace(row[7])
		homeTeam := teamMap[homeTeamStr]
		awayTeam := teamMap[awayTeamStr]
		city := homeTeam.City
		arena := homeTeam.Arena
		state := homeTeam.State
		homeCoach := homeTeam.NBACoachName
		if homeCoach == "" {
			homeCoach = homeTeam.NBAOwnerName
			if homeCoach == "" {
				homeCoach = "AI"
			}
		}
		awayCoach := awayTeam.NBACoachName
		if awayCoach == "" {
			awayCoach = awayTeam.NBAOwnerName
			if awayCoach == "" {
				awayCoach = "AI"
			}
		}
		match.RollbackMatch(homeTeamStr, homeCoach, awayTeamStr, awayCoach, city, state, arena, homeTeam.ID, awayTeam.ID)
		db.Save(&match)
	}
}

func ImportNBAStandings() {
	db := dbprovider.GetInstance().GetDB()
	path := secrets.GetPath()["nbastandings"]
	nbaStandingsCSV := util.ReadCSV(path)

	for idx, row := range nbaStandingsCSV {
		if idx < 1 {
			continue
		}

		id := util.ConvertStringToInt(row[0])
		teamID := util.ConvertStringToInt(row[1])
		team := row[2]
		seasonID := util.ConvertStringToInt(row[3])
		season := util.ConvertStringToInt(row[4])
		leagueID := util.ConvertStringToInt(row[5])
		league := row[6]
		conferenceID := util.ConvertStringToInt(row[7])
		conference := row[8]
		divisionID := util.ConvertStringToInt(row[9])
		division := row[10]
		postSeasonStatus := row[11]
		isConferenceChampion := util.ConvertStringToBool(row[12])
		totalWins := util.ConvertStringToInt(row[13])
		totalLosses := util.ConvertStringToInt(row[14])

		standings := structs.NBAStandings{
			TeamID:               uint(teamID),
			TeamName:             team,
			SeasonID:             uint(seasonID),
			Season:               season,
			LeagueID:             uint(leagueID),
			League:               league,
			ConferenceID:         uint(conferenceID),
			ConferenceName:       conference,
			DivisionID:           uint(divisionID),
			DivisionName:         division,
			PostSeasonStatus:     postSeasonStatus,
			IsConferenceChampion: isConferenceChampion,
			BaseStandings: structs.BaseStandings{
				TotalWins:   totalWins,
				TotalLosses: totalLosses,
			},
		}

		standings.AssignID(uint(id))

		db.Create(&standings)
	}
}

func ImportNewPositions() {
	db := dbprovider.GetInstance().GetDB()

	collegePlayers := GetAllCollegePlayers()
	recruits := GetAllRecruitRecords()

	for _, c := range collegePlayers {
		if c.Position == "C" {
			continue
		}
		shooting := (c.MidRangeShooting + c.ThreePointShooting) / 2
		if c.Position == "G" {
			if shooting > c.Ballwork || c.Archetype == "Floor General" {
				c.SetNewPosition("PG")
			} else {
				c.SetNewPosition("SG")
			}
		} else {
			if c.Rebounding > shooting || c.Archetype == "Point Forward" {
				c.SetNewPosition("PF")
			} else {
				c.SetNewPosition("SF")
			}
		}
		db.Save(&c)
	}

	for _, r := range recruits {
		if r.Position == "C" {
			continue
		}
		shooting := (r.MidRangeShooting + r.ThreePointShooting) / 2
		if r.Position == "G" {
			if shooting > r.Ballwork || r.Archetype == "Floor General" {
				r.SetNewPosition("PG")
			} else {
				r.SetNewPosition("SG")
			}
		} else {
			if r.Rebounding > shooting || r.Archetype == "Point Forward" {
				r.SetNewPosition("PF")
			} else {
				r.SetNewPosition("SF")
			}
		}
		db.Save(&r)
	}
}

func ImportNewTeams() {
	db := dbprovider.GetInstance().GetDB()

	path := secrets.GetPath()["teams"]
	teams := util.ReadCSV(path)

	for idx, row := range teams {
		if idx == 0 {
			continue
		}
		teamID := util.ConvertStringToInt(row[0])
		team := row[1]
		nickname := row[2]
		abbr := row[3]
		city := row[4]
		state := row[5]
		country := row[6]
		conferenceID := util.ConvertStringToInt(row[7])
		conference := row[8]
		season := row[9]
		coach := row[10]
		arenaName := row[11]
		capacity := util.ConvertStringToInt(row[12])
		colorOne := row[13]
		colorTwo := row[14]
		colorThree := row[15]

		t := structs.Team{
			Team:         team,
			Nickname:     nickname,
			Abbr:         abbr,
			City:         city,
			State:        state,
			Country:      country,
			ConferenceID: uint(conferenceID),
			Conference:   conference,
			Coach:        coach,
			Arena:        arenaName,
			ColorOne:     colorOne,
			ColorTwo:     colorTwo,
			ColorThree:   colorThree,
			IsActive:     true,
			IsNBA:        false,
			FirstSeason:  season,
			Model:        gorm.Model{ID: uint(teamID)},
		}

		db.Create(&t)

		region := "Pacific"
		switch teamID {
		case 370:
			region = "Northeast"
		case 378:
			region = "Southeast"
		}

		teamRecruitingProfile := structs.TeamRecruitingProfile{
			TeamID:                uint(teamID),
			TeamAbbr:              abbr,
			State:                 state,
			Region:                region,
			ScholarshipsAvailable: 25,
			WeeklyPoints:          50,
			BonusPoints:           0,
			SpentPoints:           0,
			TotalCommitments:      0,
			RecruitClassSize:      10,
			PortalReputation:      100,
			IsAI:                  true,
			AIBehavior:            "Normal",
			AIQuality:             "Mid-Major",
			AIPrestige:            "Average",
			AIValue:               "Talent",
			AIAttribute1:          "Ballwork",
			AIAttribute2:          "Finishing",
			AIMinThreshold:        2,
			AIMaxThreshold:        8,
			AIStarMin:             1,
			AIStarMax:             3,
		}

		db.Create(&teamRecruitingProfile)

		arena := structs.Arena{
			HomeTeam:  team,
			ArenaName: arenaName,
			City:      city,
			State:     state,
			Country:   country,
			Capacity:  uint(capacity),
		}
		db.Create(&arena)
	}
}

func ImportDraftPicks() {
	db := dbprovider.GetInstance().GetDB()

	path := secrets.GetPath()["draftpicks"]
	picks := util.ReadCSV(path)

	for idx, row := range picks {
		if idx == 0 {
			continue
		}
		id := util.ConvertStringToInt(row[0])
		round := util.ConvertStringToInt(row[1])
		draftNumber := util.ConvertStringToInt(row[2])
		season_id := util.ConvertStringToInt(row[3])
		season := util.ConvertStringToInt(row[4])
		drafteeID := 0
		teamID := util.ConvertStringToInt(row[5])
		team := row[6]
		originalTeamID := util.ConvertStringToInt(row[7])
		originalTeam := row[8]
		notes := ""

		draftPick := structs.DraftPick{
			DraftRound:     uint(round),
			DraftNumber:    uint(draftNumber),
			DrafteeID:      uint(drafteeID),
			TeamID:         uint(teamID),
			Team:           team,
			OriginalTeamID: uint(originalTeamID),
			OriginalTeam:   originalTeam,
			Season:         uint(season),
			Notes:          notes,
			SeasonID:       uint(season_id),
			Model:          gorm.Model{ID: uint(id)},
		}

		db.Create(&draftPick)
	}
}

func ImportISLScoutingDepts() {
	db := dbprovider.GetInstance().GetDB()

	islTeams := GetAllActiveNBATeams()

	for _, t := range islTeams {
		// Iterate over all NBA Teams
		if t.LeagueID == 1 {
			continue
		}

		id := strconv.Itoa(int(t.ID))

		existingDept := GetScoutingDeptByTeamID(id)

		if existingDept.ID > 0 {
			continue
		}
		teamName := t.Team + " " + t.Nickname
		formattedName := strings.TrimSpace(teamName)
		prestige := util.GenerateNormalizedIntFromRange(1, 5)
		identityBias := prestige > 3
		behaviorBias := util.GenerateNormalizedIntFromRange(1, 3)
		bonusPoints := 5 + (2 * prestige)
		fn := 0
		sh2 := 0
		sh3 := 0
		ft := 0
		bw := 0
		rb := 0
		ind := 0
		prd := 0
		pot := 0
		idn := 0

		selectionList := []string{"fn", "sh2", "sh3", "ft", "bw", "rb", "ind", "prd", "pot", "idn"}
		rand.Shuffle(len(selectionList), func(i, j int) {
			selectionList[i], selectionList[j] = selectionList[j], selectionList[i]
		})

		for bonusPoints > 0 {
			for _, attr := range selectionList {
				num := util.GenerateIntFromRange(1, 5)
				if bonusPoints-num < 0 {
					num += (bonusPoints - num)
				}
				switch attr {
				case "fn":
					fn += num
				case "sh2":
					sh2 += num
				case "sh3":
					sh3 += num
				case "ft":
					ft += num
				case "bw":
					bw += num
				case "rb":
					rb += num
				case "ind":
					ind += num
				case "prd":
					prd += num
				case "pot":
					pot += num
				case "idn":
					idn += num
				}

				bonusPoints -= num
			}
		}

		newDept := structs.ISLScoutingDept{
			TeamID:         t.ID,
			TeamLabel:      formattedName,
			Prestige:       uint8(prestige),
			Resources:      100,
			IdentityPool:   0,
			ScoutingPool:   0,
			InvestingPool:  0,
			ScoutingCount:  0,
			IdentityBias:   identityBias,
			BehaviorBias:   uint8(behaviorBias),
			Finishing:      uint8(fn),
			Shooting2:      uint8(sh2),
			Shooting3:      uint8(sh3),
			FreeThrow:      uint8(ft),
			Ballwork:       uint8(bw),
			Rebounding:     uint8(rb),
			IntDefense:     uint8(ind),
			PerDefense:     uint8(prd),
			Potential:      uint8(pot),
			IdentityMod:    uint8(idn),
			ModifierPoints: 0,
		}

		db.Create(&newDept)
	}
}

func filterLotteryPicks(list []structs.DraftLottery, id uint) []structs.DraftLottery {
	newList := []structs.DraftLottery{}
	for _, l := range list {
		if l.ID != id {
			newList = append(newList, l)
		}
	}
	return newList
}

func mapToCollegeTeamStatsObject(teamID, matchID, weekID, week, seasonID uint, matchType string, TeamOne, TeamTwo structs.TeamResultsDTO, gameType uint8) structs.TeamStats {
	return structs.TeamStats{
		TeamID:                    teamID,
		MatchID:                   matchID,
		WeekID:                    weekID,
		Week:                      week,
		SeasonID:                  seasonID,
		MatchType:                 matchType,
		Points:                    TeamOne.Stats.Points,
		Possessions:               TeamOne.Stats.Possessions,
		FGM:                       TeamOne.Stats.FGM,
		FGA:                       TeamOne.Stats.FGA,
		FGPercent:                 TeamOne.Stats.FGPercent,
		ThreePointsMade:           TeamOne.Stats.ThreePointsMade,
		ThreePointAttempts:        TeamOne.Stats.ThreePointAttempts,
		ThreePointPercent:         TeamOne.Stats.ThreePointPercent,
		FTM:                       TeamOne.Stats.FTM,
		FTA:                       TeamOne.Stats.FTA,
		FTPercent:                 TeamOne.Stats.FTPercent,
		Rebounds:                  TeamOne.Stats.Rebounds,
		OffRebounds:               TeamOne.Stats.OffRebounds,
		DefRebounds:               TeamOne.Stats.DefRebounds,
		Assists:                   TeamOne.Stats.Assists,
		Steals:                    TeamOne.Stats.Steals,
		Blocks:                    TeamOne.Stats.Blocks,
		TotalTurnovers:            TeamOne.Stats.TotalTurnovers,
		LargestLead:               TeamOne.Stats.LargestLead,
		FirstHalfScore:            TeamOne.Stats.FirstHalfScore,
		SecondHalfScore:           TeamOne.Stats.SecondHalfScore,
		OvertimeScore:             TeamOne.Stats.OvertimeScore,
		Fouls:                     TeamOne.Stats.Fouls,
		PointsAgainst:             TeamTwo.Stats.Points,
		FGMAgainst:                TeamTwo.Stats.FGM,
		FGAAgainst:                TeamTwo.Stats.FGA,
		FGPercentAgainst:          TeamTwo.Stats.FGPercent,
		ThreePointsMadeAgainst:    TeamTwo.Stats.ThreePointsMade,
		ThreePointAttemptsAgainst: TeamTwo.Stats.ThreePointAttempts,
		ThreePointPercentAgainst:  TeamTwo.Stats.ThreePointPercent,
		FTMAgainst:                TeamTwo.Stats.FTM,
		FTAAgainst:                TeamTwo.Stats.FTA,
		FTPercentAgainst:          TeamTwo.Stats.FTPercent,
		ReboundsAllowed:           TeamTwo.Stats.Rebounds,
		GameType:                  gameType,
		OffReboundsAllowed:        TeamTwo.Stats.OffRebounds,
		DefReboundsAllowed:        TeamTwo.Stats.DefRebounds,
		AssistsAllowed:            TeamTwo.Stats.Assists,
		StealsAllowed:             TeamTwo.Stats.Steals,
		BlocksAllowed:             TeamTwo.Stats.Blocks,
		TurnoversAllowed:          TeamTwo.Stats.TotalTurnovers,
	}
}

func mapToNBATeamStatsObject(teamID, matchID, weekID, week, seasonID uint, matchType string, TeamOne, TeamTwo structs.TeamResultsDTO, gameType uint8) structs.NBATeamStats {
	return structs.NBATeamStats{
		TeamID:                    teamID,
		MatchID:                   matchID,
		WeekID:                    weekID,
		Week:                      week,
		SeasonID:                  seasonID,
		MatchType:                 matchType,
		GameType:                  gameType,
		Points:                    TeamOne.Stats.Points,
		Possessions:               TeamOne.Stats.Possessions,
		FGM:                       TeamOne.Stats.FGM,
		FGA:                       TeamOne.Stats.FGA,
		FGPercent:                 TeamOne.Stats.FGPercent,
		ThreePointsMade:           TeamOne.Stats.ThreePointsMade,
		ThreePointAttempts:        TeamOne.Stats.ThreePointAttempts,
		ThreePointPercent:         TeamOne.Stats.ThreePointPercent,
		FTM:                       TeamOne.Stats.FTM,
		FTA:                       TeamOne.Stats.FTA,
		FTPercent:                 TeamOne.Stats.FTPercent,
		Rebounds:                  TeamOne.Stats.Rebounds,
		OffRebounds:               TeamOne.Stats.OffRebounds,
		DefRebounds:               TeamOne.Stats.DefRebounds,
		Assists:                   TeamOne.Stats.Assists,
		Steals:                    TeamOne.Stats.Steals,
		Blocks:                    TeamOne.Stats.Blocks,
		TotalTurnovers:            TeamOne.Stats.TotalTurnovers,
		LargestLead:               TeamOne.Stats.LargestLead,
		FirstHalfScore:            TeamOne.Stats.FirstHalfScore,
		SecondQuarterScore:        TeamOne.Stats.SecondQuarterScore,
		SecondHalfScore:           TeamOne.Stats.SecondHalfScore,
		FourthQuarterScore:        TeamOne.Stats.FourthQuarterScore,
		OvertimeScore:             TeamOne.Stats.OvertimeScore,
		Fouls:                     TeamOne.Stats.Fouls,
		PointsAgainst:             TeamTwo.Stats.Points,
		FGMAgainst:                TeamTwo.Stats.FGM,
		FGAAgainst:                TeamTwo.Stats.FGA,
		FGPercentAgainst:          TeamTwo.Stats.FGPercent,
		ThreePointsMadeAgainst:    TeamTwo.Stats.ThreePointsMade,
		ThreePointAttemptsAgainst: TeamTwo.Stats.ThreePointAttempts,
		ThreePointPercentAgainst:  TeamTwo.Stats.ThreePointPercent,
		FTMAgainst:                TeamTwo.Stats.FTM,
		FTAAgainst:                TeamTwo.Stats.FTA,
		FTPercentAgainst:          TeamTwo.Stats.FTPercent,
		ReboundsAllowed:           TeamTwo.Stats.Rebounds,
		OffReboundsAllowed:        TeamTwo.Stats.OffRebounds,
		DefReboundsAllowed:        TeamTwo.Stats.DefRebounds,
		AssistsAllowed:            TeamTwo.Stats.Assists,
		StealsAllowed:             TeamTwo.Stats.Steals,
		BlocksAllowed:             TeamTwo.Stats.Blocks,
		TurnoversAllowed:          TeamTwo.Stats.TotalTurnovers,
	}
}

func mapToCBBPlayerStatsObject(player structs.PlayerStatsDTO, id, teamID int, matchID, seasonID, weekID, week uint, matchType string, gameType uint8) structs.CollegePlayerStats {
	return structs.CollegePlayerStats{
		TeamID:             uint(teamID),
		CollegePlayerID:    uint(id),
		MatchID:            matchID,
		SeasonID:           seasonID,
		MatchType:          matchType,
		GameType:           gameType,
		WeekID:             weekID,
		Week:               week,
		Year:               uint(player.Year),
		Minutes:            player.Minutes,
		Possessions:        player.Possessions,
		FGM:                player.FGM,
		FGA:                player.FGA,
		FGPercent:          player.FGPercent,
		ThreePointsMade:    player.ThreePointsMade,
		ThreePointAttempts: player.ThreePointAttempts,
		ThreePointPercent:  player.ThreePointPercent,
		FTM:                player.FTM,
		FTA:                player.FTA,
		FTPercent:          player.FTPercent,
		Points:             player.Points,
		TotalRebounds:      player.TotalRebounds,
		OffRebounds:        player.OffRebounds,
		DefRebounds:        player.DefRebounds,
		Assists:            player.Assists,
		Steals:             player.Steals,
		Blocks:             player.Blocks,
		Turnovers:          player.Turnovers,
		Fouls:              player.Fouls,
		FouledOut:          player.FouledOut,
		Exhaustion:         player.Exhaustion,
		IsInjured:          player.IsInjured,
		InjuryName:         player.InjuryName,
		InjuryType:         player.InjuryType,
		WeeksOfRecovery:    player.WeeksOfRecovery,
	}
}

func mapToNBAPlayerStatsObject(player structs.PlayerStatsDTO, id, teamID int, matchID, seasonID, weekID, week uint, matchType string, gameType uint8) structs.NBAPlayerStats {
	return structs.NBAPlayerStats{
		TeamID:             uint(teamID),
		NBAPlayerID:        uint(id),
		MatchID:            matchID,
		SeasonID:           seasonID,
		WeekID:             weekID,
		Week:               week,
		Year:               uint(player.Year),
		MatchType:          matchType,
		GameType:           gameType,
		Minutes:            player.Minutes,
		Possessions:        player.Possessions,
		FGM:                player.FGM,
		FGA:                player.FGA,
		FGPercent:          player.FGPercent,
		ThreePointsMade:    player.ThreePointsMade,
		ThreePointAttempts: player.ThreePointAttempts,
		ThreePointPercent:  player.ThreePointPercent,
		FTM:                player.FTM,
		FTA:                player.FTA,
		FTPercent:          player.FTPercent,
		Points:             player.Points,
		TotalRebounds:      player.TotalRebounds,
		OffRebounds:        player.OffRebounds,
		DefRebounds:        player.DefRebounds,
		Assists:            player.Assists,
		Steals:             player.Steals,
		Blocks:             player.Blocks,
		Turnovers:          player.Turnovers,
		Fouls:              player.Fouls,
		FouledOut:          player.FouledOut,
		Exhaustion:         player.Exhaustion,
		IsInjured:          player.IsInjured,
		InjuryName:         player.InjuryName,
		InjuryType:         player.InjuryType,
		WeeksOfRecovery:    player.WeeksOfRecovery,
	}
}

// makeRoundRobin returns N−1 rounds of a single home+away visit per opponent
func makeRoundRobinRounds(grp []structs.NBATeam, seasonID uint) [][]ScheduledGame {
	N := len(grp)
	rounds := make([][]ScheduledGame, N-1)

	// build the rotating array (teams[1..])
	rotating := make([]structs.NBATeam, N-1)
	copy(rotating, grp[1:])

	for r := 0; r < N-1; r++ {
		var games []ScheduledGame
		// 1) anchor vs its rotating opponent
		games = append(games, ScheduledGame{NBAMatch: generateProGameRecord(grp[0], rotating[r], seasonID)})
		// 2) the remaining N/2−1 cross‐pairs
		for i := 1; i < N/2; i++ {
			a := rotating[(r+i)%(N-1)]
			b := rotating[(r-i+(N-1))%(N-1)]
			games = append(games, ScheduledGame{NBAMatch: generateProGameRecord(a, b, seasonID)})
		}
		rounds[r] = games
	}
	return rounds
}

// mirrorRounds returns a “swap home/away” copy of each round
func mirrorRounds(legs [][]ScheduledGame) [][]ScheduledGame {
	out := make([][]ScheduledGame, len(legs))
	for i, rnd := range legs {
		mirror := make([]ScheduledGame, len(rnd))
		for j, sg := range rnd {
			rev := sg
			rev.HomeTeamID, rev.AwayTeamID = sg.AwayTeamID, sg.HomeTeamID
			rev.HomeTeam, rev.AwayTeam = sg.AwayTeam, sg.HomeTeam
			rev.Arena, rev.City, rev.State, rev.Country =
				sg.Arena, sg.City, sg.State, sg.Country
			mirror[j] = rev
		}
		out[i] = mirror
	}
	return out
}

func generateProGameRecord(teamA structs.NBATeam, teamB structs.NBATeam, seasonID uint) structs.NBAMatch {
	return structs.NBAMatch{
		SeasonID:        seasonID,
		HomeTeamID:      teamA.ID,
		HomeTeam:        teamA.Team,
		AwayTeamID:      teamB.ID,
		AwayTeam:        teamB.Team,
		Arena:           teamA.Arena,
		City:            teamA.City,
		State:           teamA.State,
		Country:         teamA.Country,
		IsConference:    teamA.ConferenceID == teamB.ConferenceID,
		IsDivisional:    teamA.DivisionID == teamB.DivisionID,
		IsInternational: teamA.ID > 32,
	}
}

// pair represents an undirected matchup between two teams
type pair struct{ A, B int }

// pickInterConferencePairs returns exactly 6 non-conference opponents per team,
// by making 6 “stubs” per team and randomly pairing them.
// It will either succeed or return an error after N attempts.
func pickInterConferencePairs(
	teams []structs.NBATeam,
) ([]pair, error) {
	N := len(teams)
	// map team ID -> index 0..N-1
	idxOf := make(map[uint]int, N)
	for i, t := range teams {
		idxOf[t.ID] = i
	}
	// build the set of *allowed* inter-conference edges
	allowed := make(map[pair]bool)
	for i := 0; i < N; i++ {
		for j := i + 1; j < N; j++ {
			if teams[i].ConferenceID != teams[j].ConferenceID {
				allowed[pair{A: i, B: j}] = true
			}
		}
	}

	var allPairs []pair
	// we need exactly 6 perfect matchings
	for round := 0; round < 6; round++ {
		// build a new Graph
		g := edmondsblossom.NewGraph(N)
		// add only the allowed edges
		for e := range allowed {
			u, v := int(e.A), int(e.B)
			g.G[u][v] = 1
			g.G[v][u] = 1
		}

		// find one perfect matching on the inter-conference graph
		edmondsblossom.FindMaxMatching(g)
		// ensure this was a *perfect* matching
		matched := 0
		for u := 0; u < N; u++ {
			if g.M[u] >= 0 {
				matched++
			}
		}
		log.Printf("After full matching: %d/%d matched\n", matched, N)

		// extract matched pairs, and remove them from allowed
		for u, v := range g.M {
			if v > u {
				key := pair{A: u, B: v}
				if !allowed[key] {
					// this should never happen if Blossom found only allowed edges
					return nil, fmt.Errorf("unexpected edge %v in matching", key)
				}
				allPairs = append(allPairs, key)
				// remove so we never pick this same inter-conf matchup again
				delete(allowed, key)
			}
		}

		// sanity check
		if len(allPairs) != (round+1)*(N/2) {
			return nil, fmt.Errorf("round %d: only %d pairs found", round+1, len(allPairs))
		}
	}

	return allPairs, nil

}

func BlossomPartition(teams []structs.NBATeam, master []ScheduledGame, totalRounds int) ([][]ScheduledGame, error) {
	teamIDs := make([]uint, len(teams))
	for i, t := range teams {
		teamIDs[i] = t.ID
	}
	idxOf := map[uint]int{}
	for i, id := range teamIDs {
		idxOf[id] = i
	}
	pool := map[pair][]ScheduledGame{}
	for _, g := range master { // master from your GenerateISL code
		A, B := idxOf[g.HomeTeamID], idxOf[g.AwayTeamID]
		if A > B {
			A, B = B, A
		}
		pool[pair{A, B}] = append(pool[pair{A, B}], g)
	}

	rounds := [][]ScheduledGame{}

	for round := 1; round <= totalRounds; round++ {
		// a) build a Graph of size N
		g := edmondsblossom.NewGraph(len(teams))
		// b) add an edge between i and j iff pool[[i,j]] is non-empty
		for key, games := range pool {
			if len(games) > 0 {
				g.G[key.A][key.B] = 1
				g.G[key.B][key.A] = 1
			}
		}
		// c) run blossom matching
		edmondsblossom.FindMaxMatching(g)
		// d) extract all matched pairs, pick one ScheduledGame from pool
		thisRound := make([]ScheduledGame, 0, len(teams)/2)
		used := make(map[pair]bool)
		for u, v := range g.M {
			if v > u {
				key := pair{A: u, B: v}
				if !used[key] {
					used[key] = true
					game := pool[key][0] // pop the first game
					pool[key] = pool[key][1:]
					thisRound = append(thisRound, game)
				}
			}
		}
		if len(thisRound) != len(teams)/2 {
			return nil, fmt.Errorf("round %d: only %d games scheduled", round, len(thisRound))
		}
		rounds = append(rounds, thisRound)
	}

	return rounds, nil
}

func FixEmptyCountryValues() {
	db := dbprovider.GetInstance().GetDB()

	nbaPlayers := GetAllNBAPlayers()

	for _, p := range nbaPlayers {
		if len(p.Country) > 0 {
			continue
		}

		// Country == "" at this point
		country := pickISLCountry()
		p.ApplyCountry(country)
		repository.SaveNBAPlayerRecord(p, db)
	}
}

func getOffensiveSystem(systemEnum string) uint8 {
	switch systemEnum {
	case "Balanced":
		return 1
	case "Motion":
		return 2
	case "Pick-and-Roll":
		return 3
	case "Post-Up":
		return 4
	case "Space-and-Post":
		return 5
	default:
		return 0 // Unknown Offense
	}
}

func getDefensiveSystem(systemEnum string) uint8 {
	switch systemEnum {
	case "Man-to-Man":
		return 1
	case "1-3-1 Zone":
		return 2
	case "3-2 Zone":
		return 3
	case "2-3 Zone":
		return 4
	case "Box-and-One Zone":
		return 5
	default:
		return 0 // Unknown Defense
	}
}

// ImportPreviousAchievementsForAllUsers backfills supported achievements from
// prior-season games and standings.
func ImportPreviousAchievementsForAllUsers() error {
	db := dbprovider.GetInstance().GetDB()

	teams := GetAllActiveCollegeTeams()
	collegeTeamMap := MakeCollegeTeamMap(teams)
	var ts structs.Timestamp
	if err := db.First(&ts).Error; err != nil {
		return fmt.Errorf("load timestamp for achievement backfill: %w", err)
	}
	var standings []structs.CollegeStandings
	if err := db.Where("season_id < ?", ts.SeasonID).Find(&standings).Error; err != nil {
		return fmt.Errorf("load standings for achievement backfill: %w", err)
	}
	standingsMapByTeamID := make(map[uint][]structs.CollegeStandings)
	for _, standing := range standings {
		standingsMapByTeamID[standing.TeamID] = append(standingsMapByTeamID[standing.TeamID], standing)
	}
	seasons := make(map[uint]int)
	for _, standing := range standings {
		if standing.Season > 0 {
			if previous, ok := seasons[standing.SeasonID]; ok && previous != standing.Season {
				return fmt.Errorf("conflicting years for season %d", standing.SeasonID)
			}
			seasons[standing.SeasonID] = standing.Season
		}
	}
	var games []structs.Match
	if err := db.Where("season_id < ? AND game_complete = ? AND week > ?", ts.SeasonID, true, 0).Find(&games).Error; err != nil {
		return fmt.Errorf("load games for achievement backfill: %w", err)
	}
	if err := BackfillCollegeTournamentChampions(db, games); err != nil {
		return fmt.Errorf("backfill college tournament champions: %w", err)
	}

	uids := make(map[string]string)
	var errs []error
	if ts.SeasonID > 1 {
		if err := awardCompletedCollegeSeasonAchievements(db, ts.SeasonID-1); err != nil {
			errs = append(errs, fmt.Errorf("college season achievements: %w", err))
		}
		if err := awardHistoricalCollegeRebuilders(standings, games); err != nil {
			errs = append(errs, fmt.Errorf("historical college rebuilder: %w", err))
		}
		if err := awardHistoricalProfessionalJourneyman(db, ts.SeasonID-1); err != nil {
			errs = append(errs, fmt.Errorf("historical professional journeyman: %w", err))
		}
	}
	for seasonID := range seasons {
		champions, err := BackfillRegularConferenceChampions(db, seasonID)
		if err == nil {
			err = awardRegularConferenceChampions(db, champions)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("regular-season champions for season %d: %w", seasonID, err))
		}
	}
	for _, team := range teams {
		awards, err := collegeTeamAchievements(team, ts.SeasonID)
		if err != nil {
			errs = append(errs, fmt.Errorf("college team %d: %w", team.ID, err))
			continue
		}
		if len(awards) == 0 {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err = AwardPendingAchievements(ctx, awards, uids)
		cancel()
		if err != nil {
			errs = append(errs, fmt.Errorf("college team %d: %w", team.ID, err))
		}
	}
	for _, game := range games {
		if !game.GameComplete {
			continue
		}
		awards, err := collegeGameAchievements(game, seasons[game.SeasonID], game.SeasonID, standingsMapByTeamID, collegeTeamMap)
		if err == nil && len(awards) > 0 {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			err = AwardPendingAchievements(ctx, awards, uids)
			cancel()
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("college game %d: %w", game.ID, err))
		}
	}

	return errors.Join(errs...)
}
