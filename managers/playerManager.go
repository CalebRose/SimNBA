package managers

import (
	"fmt"
	"log"
	"sort"
	"strconv"
	"sync"

	"github.com/CalebRose/SimNBA/dbprovider"
	"github.com/CalebRose/SimNBA/repository"
	"github.com/CalebRose/SimNBA/structs"
	"github.com/CalebRose/SimNBA/util"
	"gorm.io/gorm"
)

type nbaDesignationRules struct {
	maxExperience    uint8
	maxContractYears *uint
	maxDesignations  int64
}

var (
	nbaTwoWayRules = nbaDesignationRules{
		maxExperience:    4,
		maxContractYears: uintPointer(2),
		maxDesignations:  3,
	}
	nbaGLeagueRules = nbaDesignationRules{
		maxExperience:   3,
		maxDesignations: 12,
	}
)

func uintPointer(value uint) *uint {
	return &value
}

func GetAllPlayers() []structs.Player {
	db := dbprovider.GetInstance().GetDB()

	var players []structs.Player

	db.Find(&players)

	return players
}

func GetTeamRosterForRosterPage(teamId string) []structs.CollegePlayerResponse {
	db := dbprovider.GetInstance().GetDB()

	var players []structs.CollegePlayer

	var responseList []structs.CollegePlayerResponse
	err := db.Order("team_id asc").Where("team_id = ?", teamId).Find(&players).Error
	if err != nil {
		log.Fatalln("Could not retrieve players from CollegePlayer Table")
	}

	for _, p := range players {
		shooting2Grade := util.GetAttributeGrade(p.MidRangeShooting, int(p.Year))
		shooting3Grade := util.GetAttributeGrade(p.ThreePointShooting, int(p.Year))
		freeThrowGrade := util.GetAttributeGrade(p.FreeThrow, int(p.Year))
		finishingGrade := util.GetAttributeGrade(p.InsideShooting, int(p.Year))
		reboundingGrade := util.GetAttributeGrade(p.Rebounding, int(p.Year))
		ballworkGrade := util.GetAttributeGrade(p.Ballwork, int(p.Year))
		interiorDefenseGrade := util.GetAttributeGrade(p.InteriorDefense, int(p.Year))
		perimeterDefenseGrade := util.GetAttributeGrade(p.PerimeterDefense, int(p.Year))
		agilityGrade := util.GetAttributeGrade(p.Agility, int(p.Year))
		stealingGrade := util.GetAttributeGrade(p.Stealing, int(p.Year))
		blockingGrade := util.GetAttributeGrade(p.Blocking, int(p.Year))
		potentialGrade := util.GetPotentialGrade(p.Potential)
		overallGrade := util.GetAttributeGrade(p.Overall, int(p.Year))
		discGrade := util.GetPotentialGrade(p.Discipline)
		injGrade := util.GetPotentialGrade(p.InjuryRating)

		res := structs.CollegePlayerResponse{
			FirstName:             p.FirstName,
			LastName:              p.LastName,
			Position:              p.Position,
			Age:                   p.Age,
			Year:                  p.Year,
			State:                 p.State,
			Country:               p.Country,
			Stars:                 p.Stars,
			Height:                p.Height,
			PotentialGrade:        potentialGrade,
			Shooting2Grade:        shooting2Grade,
			Shooting3Grade:        shooting3Grade,
			FreeThrowGrade:        freeThrowGrade,
			FinishingGrade:        finishingGrade,
			BallworkGrade:         ballworkGrade,
			AgilityGrade:          agilityGrade,
			StealingGrade:         stealingGrade,
			BlockingGrade:         blockingGrade,
			ReboundingGrade:       reboundingGrade,
			InteriorDefenseGrade:  interiorDefenseGrade,
			PerimeterDefenseGrade: perimeterDefenseGrade,
			OverallGrade:          overallGrade,
			Stamina:               p.Stamina,
			PlaytimeExpectations:  p.PlaytimeExpectations,
			Potential:             p.Potential,
			Personality:           p.Personality,
			RecruitingBias:        p.RecruitingBias,
			WorkEthic:             p.WorkEthic,
			AcademicBias:          p.AcademicBias,
			PlayerID:              p.PlayerID,
			TeamID:                p.TeamID,
			Team:                  p.Team,
			IsRedshirting:         p.IsRedshirting,
			IsRedshirt:            p.IsRedshirt,
			TransferStatus:        p.TransferStatus,
			TransferLikeliness:    p.TransferLikeliness,
			IsInjured:             p.IsInjured,
			InjuryName:            p.InjuryName,
			InjuryType:            p.InjuryType,
			WeeksOfRecovery:       p.WeeksOfRecovery,
			InjuryReserve:         p.InjuryReserve,
			DisciplineGrade:       discGrade,
			InjuryGrade:           injGrade,
		}

		responseList = append(responseList, res)
	}

	return responseList
}

func GetCollegePlayersByTeamId(teamId string) []structs.CollegePlayer {
	db := dbprovider.GetInstance().GetDB()

	var players []structs.CollegePlayer
	err := db.Order("overall desc").Order("team_id asc").Where("team_id = ?", teamId).Find(&players).Error
	if err != nil {
		log.Fatalln("Could not retrieve players from CollegePlayer Table")
	}

	return players
}

func GetCollegePlayersByTeamIdForProgression(teamId string, ts structs.Timestamp) []structs.CollegePlayer {
	db := dbprovider.GetInstance().GetDB()

	seasonID := strconv.Itoa(int(ts.SeasonID))

	var players []structs.CollegePlayer
	err := db.Preload("Stats", "season_id = ?", seasonID).
		Order("overall desc").
		Order("team_id asc").
		Where("team_id = ?", teamId).
		Find(&players).Error
	if err != nil {
		log.Fatalln("Could not retrieve players from CollegePlayer Table")
	}

	return players
}

func GetCollegePlayersWithMatchStatsByTeamId(homeTeamID, awayTeamID uint, matchID string) []structs.MatchResultsPlayer {
	db := dbprovider.GetInstance().GetDB()

	var matchRows []structs.MatchResultsPlayer

	var stats []structs.CollegePlayerStats

	err := db.Where("match_id = ?", matchID).Find(&stats).Error
	if err != nil {
		log.Fatalln("Could not retrieve players from CollegePlayer Table")
	}

	playerIDs := []string{}
	statMap := make(map[uint]structs.CollegePlayerStats)

	for _, s := range stats {
		playerIDs = append(playerIDs, strconv.Itoa(int(s.CollegePlayerID)))
		statMap[s.CollegePlayerID] = s
	}

	var players []structs.CollegePlayer
	err = db.Where("id in (?)", playerIDs).Find(&players).Error
	if err != nil {
		log.Fatalln("Could not retrieve players from CollegePlayer Table")
	}

	for _, p := range players {
		s := statMap[p.ID]
		if s.Minutes == 0 {
			continue
		}
		teamId := homeTeamID
		if s.TeamID == awayTeamID {
			teamId = awayTeamID
		}
		row := structs.MatchResultsPlayer{
			ID:                 p.ID,
			TeamID:             teamId,
			FirstName:          p.FirstName,
			LastName:           p.LastName,
			Position:           p.Position,
			Archetype:          p.Archetype,
			Year:               s.Year,
			League:             "CBB",
			Minutes:            s.Minutes,
			Possessions:        s.Possessions,
			FGM:                s.FGM,
			FGA:                s.FGA,
			FGPercent:          s.FGPercent,
			ThreePointsMade:    s.ThreePointsMade,
			ThreePointAttempts: s.ThreePointAttempts,
			ThreePointPercent:  s.ThreePointPercent,
			FTM:                s.FTM,
			FTA:                s.FTA,
			FTPercent:          s.FTPercent,
			Points:             s.Points,
			TotalRebounds:      s.TotalRebounds,
			OffRebounds:        s.OffRebounds,
			DefRebounds:        s.DefRebounds,
			Assists:            s.Assists,
			Steals:             s.Steals,
			Blocks:             s.Blocks,
			Turnovers:          s.Turnovers,
			Fouls:              s.Fouls,
			Exhaustion:         s.Exhaustion,
		}

		matchRows = append(matchRows, row)
	}

	var historicPlayers []structs.HistoricCollegePlayer
	err = db.Where("id in (?)", playerIDs).Find(&historicPlayers).Error
	if err != nil {
		log.Fatalln("Could not retrieve players from CollegePlayer Table")
	}

	for _, p := range historicPlayers {
		s := statMap[p.ID]
		if s.Minutes == 0 {
			continue
		}
		teamId := homeTeamID
		if s.TeamID == awayTeamID {
			teamId = awayTeamID
		}
		row := structs.MatchResultsPlayer{
			ID:                 p.ID,
			TeamID:             teamId,
			FirstName:          p.FirstName,
			LastName:           p.LastName,
			Position:           p.Position,
			Archetype:          p.Archetype,
			League:             "CBB",
			Year:               s.Year,
			Minutes:            s.Minutes,
			Possessions:        s.Possessions,
			FGM:                s.FGM,
			FGA:                s.FGA,
			FGPercent:          s.FGPercent,
			ThreePointsMade:    s.ThreePointsMade,
			ThreePointAttempts: s.ThreePointAttempts,
			ThreePointPercent:  s.ThreePointPercent,
			FTM:                s.FTM,
			FTA:                s.FTA,
			FTPercent:          s.FTPercent,
			Points:             s.Points,
			TotalRebounds:      s.TotalRebounds,
			OffRebounds:        s.OffRebounds,
			DefRebounds:        s.DefRebounds,
			Assists:            s.Assists,
			Steals:             s.Steals,
			Blocks:             s.Blocks,
			Turnovers:          s.Turnovers,
			Fouls:              s.Fouls,
			Exhaustion:         s.Exhaustion,
		}

		matchRows = append(matchRows, row)
	}

	// Merge both sets of players into one -- new struct: GameResultRow struct

	sort.Sort(structs.ByPlayedMinutes(matchRows))
	return matchRows
}

func GetNBAPlayersWithMatchStatsByTeamId(homeTeamID, awayTeamID uint, matchID string) []structs.MatchResultsPlayer {
	db := dbprovider.GetInstance().GetDB()

	var matchRows []structs.MatchResultsPlayer
	var playerIDs []string
	statMap := make(map[uint]structs.NBAPlayerStats)
	var players []structs.NBAPlayer
	var stats []structs.NBAPlayerStats

	err := db.Where("match_id = ?", matchID).Find(&stats).Error
	if err != nil {
		log.Fatalln("Could not retrieve players from NBAPlayerStats Table")
	}

	for _, s := range stats {
		playerIDs = append(playerIDs, strconv.Itoa(int(s.NBAPlayerID)))
		statMap[s.NBAPlayerID] = s
	}

	err = db.Where("id in (?)", playerIDs).Find(&players).Error
	if err != nil {
		log.Fatalln("Could not retrieve players from NBAPlayer Table")
	}

	for _, p := range players {
		s := statMap[p.ID]
		if s.Minutes == 0 {
			continue
		}
		teamId := homeTeamID
		if s.TeamID == awayTeamID {
			teamId = awayTeamID
		}
		row := structs.MatchResultsPlayer{
			ID:                 p.ID,
			TeamID:             teamId,
			FirstName:          p.FirstName,
			LastName:           p.LastName,
			Position:           p.Position,
			Archetype:          p.Archetype,
			Year:               s.Year,
			League:             "Pro",
			Minutes:            s.Minutes,
			Possessions:        s.Possessions,
			FGM:                s.FGM,
			FGA:                s.FGA,
			FGPercent:          s.FGPercent,
			ThreePointsMade:    s.ThreePointsMade,
			ThreePointAttempts: s.ThreePointAttempts,
			ThreePointPercent:  s.ThreePointPercent,
			FTM:                s.FTM,
			FTA:                s.FTA,
			FTPercent:          s.FTPercent,
			Points:             s.Points,
			TotalRebounds:      s.TotalRebounds,
			OffRebounds:        s.OffRebounds,
			DefRebounds:        s.DefRebounds,
			Assists:            s.Assists,
			Steals:             s.Steals,
			Blocks:             s.Blocks,
			Turnovers:          s.Turnovers,
			Fouls:              s.Fouls,
			Exhaustion:         s.Exhaustion,
		}

		matchRows = append(matchRows, row)
	}

	var historicPlayers []structs.RetiredPlayer
	err = db.Where("id in (?)", playerIDs).Find(&historicPlayers).Error
	if err != nil {
		log.Fatalln("Could not retrieve players from CollegePlayer Table")
	}

	for _, p := range historicPlayers {
		s := statMap[p.ID]
		if s.Minutes == 0 {
			continue
		}
		teamId := homeTeamID
		if s.TeamID == awayTeamID {
			teamId = awayTeamID
		}
		row := structs.MatchResultsPlayer{
			ID:                 p.ID,
			TeamID:             teamId,
			FirstName:          p.FirstName,
			LastName:           p.LastName,
			Position:           p.Position,
			Archetype:          p.Archetype,
			League:             "Pro",
			Year:               s.Year,
			Minutes:            s.Minutes,
			Possessions:        s.Possessions,
			FGM:                s.FGM,
			FGA:                s.FGA,
			FGPercent:          s.FGPercent,
			ThreePointsMade:    s.ThreePointsMade,
			ThreePointAttempts: s.ThreePointAttempts,
			ThreePointPercent:  s.ThreePointPercent,
			FTM:                s.FTM,
			FTA:                s.FTA,
			FTPercent:          s.FTPercent,
			Points:             s.Points,
			TotalRebounds:      s.TotalRebounds,
			OffRebounds:        s.OffRebounds,
			DefRebounds:        s.DefRebounds,
			Assists:            s.Assists,
			Steals:             s.Steals,
			Blocks:             s.Blocks,
			Turnovers:          s.Turnovers,
			Fouls:              s.Fouls,
			Exhaustion:         s.Exhaustion,
		}

		matchRows = append(matchRows, row)
	}

	// Merge both sets of players into one -- new struct: GameResultRow struct

	sort.Sort(structs.ByPlayedMinutes(matchRows))
	return matchRows
}

func GetCollegePlayerByPlayerID(playerID string) structs.CollegePlayer {
	db := dbprovider.GetInstance().GetDB()

	var player structs.CollegePlayer
	err := db.Where("id = ?", playerID).Find(&player).Error
	if err != nil {
		log.Fatalln("Could not retrieve players from CollegePlayer Table")
	}

	return player
}

func GetAllHistoricCollegePlayers() []structs.HistoricCollegePlayer {
	db := dbprovider.GetInstance().GetDB()

	var players []structs.HistoricCollegePlayer

	db.Find(&players)

	return players
}

func GetAllCollegePlayers() []structs.CollegePlayer {
	db := dbprovider.GetInstance().GetDB()

	var players []structs.CollegePlayer

	db.Find(&players)

	return players
}

func GetTransferPortalPlayers() []structs.CollegePlayer {
	db := dbprovider.GetInstance().GetDB()

	var players []structs.CollegePlayer

	db.Where("transfer_status > 0").Find(&players)

	return players
}

func GetTransferPortalPlayersForPage() []structs.TransferPlayerResponse {
	db := dbprovider.GetInstance().GetDB()

	var players []structs.CollegePlayer

	db.Preload("Profiles").Where("transfer_status = 2").Find(&players)

	playerList := []structs.TransferPlayerResponse{}

	for _, p := range players {
		res := structs.TransferPlayerResponse{}
		ovr := util.GetAttributeGrade(p.Overall, int(p.Year))
		res.Map(p, ovr)

		playerList = append(playerList, res)
	}

	return playerList
}

func GetNBAPlayerMap() map[uint]structs.NBAPlayer {

	portalMap := make(map[uint]structs.NBAPlayer)

	players := GetAllNBAPlayers()

	for _, p := range players {
		portalMap[p.ID] = p
	}

	return portalMap
}

func GetCollegePlayerMap() map[uint]structs.CollegePlayer {

	portalMap := make(map[uint]structs.CollegePlayer)

	players := GetAllCollegePlayers()

	for _, p := range players {
		portalMap[p.ID] = p
	}

	return portalMap
}

func GetHistoricCollegePlayerMap() map[uint]structs.CollegePlayer {

	portalMap := make(map[uint]structs.CollegePlayer)

	players := GetAllHistoricCollegePlayers()

	for _, p := range players {
		player := (structs.CollegePlayer)(p)
		portalMap[p.ID] = player
	}

	return portalMap
}

func GetAllCollegePlayersWithSeasonStats(seasonID, weekID, matchType, viewType string) []structs.CollegePlayerResponse {
	db := dbprovider.GetInstance().GetDB()

	ts := GetTimestamp()

	seasonIDVal := util.ConvertStringToInt(seasonID)

	var players []structs.CollegePlayer
	var distinctCollegeStats []structs.CollegePlayerSeasonStats
	db.Distinct("college_player_id").Where("minutes > 0 AND season_id = ?", seasonID).Find(&distinctCollegeStats)
	distinctCollegePlayerIDs := util.GetCollegePlayerIDsBySeasonStats(distinctCollegeStats)

	if viewType == "SEASON" {
		db.Preload("SeasonStats", "season_id = ?", seasonID).
			Where("id in ?", distinctCollegePlayerIDs).Find(&players)
	} else {
		db.Preload("Stats", "season_id = ? AND week_id = ? AND match_type = ? AND reveal_results = ?", seasonID, weekID, matchType, true).
			Where("id in ?", distinctCollegePlayerIDs).Find(&players)
	}

	playerList := []structs.CollegePlayerResponse{}

	for _, p := range players {
		if len(p.Stats) == 0 && viewType == "WEEK" {
			continue
		}
		var stat structs.CollegePlayerStats
		if viewType == "WEEK" {
			stat = p.Stats[0]
		}
		shooting2Grade := util.GetAttributeGrade(p.MidRangeShooting, int(p.Year))
		shooting3Grade := util.GetAttributeGrade(p.ThreePointShooting, int(p.Year))
		freeThrowGrade := util.GetAttributeGrade(p.FreeThrow, int(p.Year))
		finishingGrade := util.GetAttributeGrade(p.InsideShooting, int(p.Year))
		reboundingGrade := util.GetAttributeGrade(p.Rebounding, int(p.Year))
		ballworkGrade := util.GetAttributeGrade(p.Ballwork, int(p.Year))
		interiorDefenseGrade := util.GetAttributeGrade(p.InteriorDefense, int(p.Year))
		perimeterDefenseGrade := util.GetAttributeGrade(p.PerimeterDefense, int(p.Year))
		agilityGrade := util.GetAttributeGrade(p.Agility, int(p.Year))
		stealingGrade := util.GetAttributeGrade(p.Stealing, int(p.Year))
		blockingGrade := util.GetAttributeGrade(p.Blocking, int(p.Year))
		potentialGrade := util.GetPotentialGrade(p.Potential)
		overallGrade := util.GetAttributeGrade(p.Overall, int(p.Year))
		var playerRes = structs.CollegePlayerResponse{
			FirstName:             p.FirstName,
			LastName:              p.LastName,
			Position:              p.Position,
			Age:                   p.Age,
			Year:                  p.Year,
			State:                 p.State,
			Country:               p.Country,
			Stars:                 p.Stars,
			Height:                p.Height,
			PotentialGrade:        potentialGrade,
			Shooting2Grade:        shooting2Grade,
			Shooting3Grade:        shooting3Grade,
			FreeThrowGrade:        freeThrowGrade,
			FinishingGrade:        finishingGrade,
			AgilityGrade:          agilityGrade,
			StealingGrade:         stealingGrade,
			BlockingGrade:         blockingGrade,
			BallworkGrade:         ballworkGrade,
			ReboundingGrade:       reboundingGrade,
			InteriorDefenseGrade:  interiorDefenseGrade,
			PerimeterDefenseGrade: perimeterDefenseGrade,
			OverallGrade:          overallGrade,
			Stamina:               p.Stamina,
			PlaytimeExpectations:  p.PlaytimeExpectations,
			Potential:             p.Potential,
			Personality:           p.Personality,
			RecruitingBias:        p.RecruitingBias,
			WorkEthic:             p.WorkEthic,
			AcademicBias:          p.AcademicBias,
			PlayerID:              p.PlayerID,
			TeamID:                p.TeamID,
			Team:                  p.Team,
			IsRedshirting:         p.IsRedshirting,
			IsRedshirt:            p.IsRedshirt,
			SeasonStats:           p.SeasonStats,
			Stats:                 stat,
		}

		playerList = append(playerList, playerRes)
	}

	if seasonIDVal < int(ts.SeasonID) {
		var historicCollegePlayers []structs.HistoricCollegePlayer
		if viewType == "SEASON" {
			db.Preload("SeasonStats", func(db *gorm.DB) *gorm.DB {
				return db.Where("season_id = ?", seasonID)
			}).Where("id in ?", distinctCollegePlayerIDs).Find(&historicCollegePlayers)
		} else {
			db.Preload("Stats", func(db *gorm.DB) *gorm.DB {
				return db.Where("season_id = ? AND week_id = ?", seasonID, weekID)
			}).Where("id in ?", distinctCollegePlayerIDs).Find(&historicCollegePlayers)
		}

		for _, p := range historicCollegePlayers {
			if len(p.Stats) == 0 && viewType == "WEEK" {
				continue
			}
			var stat structs.CollegePlayerStats
			if viewType == "WEEK" {
				stat = p.Stats[0]
			}
			shooting2Grade := util.GetAttributeGrade(p.MidRangeShooting, int(p.Year))
			shooting3Grade := util.GetAttributeGrade(p.ThreePointShooting, int(p.Year))
			freeThrowGrade := util.GetAttributeGrade(p.FreeThrow, int(p.Year))
			finishingGrade := util.GetAttributeGrade(p.InsideShooting, int(p.Year))
			reboundingGrade := util.GetAttributeGrade(p.Rebounding, int(p.Year))
			ballworkGrade := util.GetAttributeGrade(p.Ballwork, int(p.Year))
			interiorDefenseGrade := util.GetAttributeGrade(p.InteriorDefense, int(p.Year))
			perimeterDefenseGrade := util.GetAttributeGrade(p.PerimeterDefense, int(p.Year))
			agilityGrade := util.GetAttributeGrade(p.Agility, int(p.Year))
			stealingGrade := util.GetAttributeGrade(p.Stealing, int(p.Year))
			blockingGrade := util.GetAttributeGrade(p.Blocking, int(p.Year))
			potentialGrade := util.GetPotentialGrade(p.Potential)
			overallGrade := util.GetAttributeGrade(p.Overall, int(p.Year))
			var playerRes = structs.CollegePlayerResponse{
				FirstName:             p.FirstName,
				LastName:              p.LastName,
				Position:              p.Position,
				Age:                   p.Age,
				Year:                  p.Year,
				State:                 p.State,
				Country:               p.Country,
				Stars:                 p.Stars,
				Height:                p.Height,
				PotentialGrade:        potentialGrade,
				Shooting2Grade:        shooting2Grade,
				Shooting3Grade:        shooting3Grade,
				FreeThrowGrade:        freeThrowGrade,
				FinishingGrade:        finishingGrade,
				AgilityGrade:          agilityGrade,
				StealingGrade:         stealingGrade,
				BlockingGrade:         blockingGrade,
				BallworkGrade:         ballworkGrade,
				ReboundingGrade:       reboundingGrade,
				InteriorDefenseGrade:  interiorDefenseGrade,
				PerimeterDefenseGrade: perimeterDefenseGrade,
				OverallGrade:          overallGrade,
				Stamina:               p.Stamina,
				PlaytimeExpectations:  p.PlaytimeExpectations,
				Potential:             p.Potential,
				Personality:           p.Personality,
				RecruitingBias:        p.RecruitingBias,
				WorkEthic:             p.WorkEthic,
				AcademicBias:          p.AcademicBias,
				PlayerID:              p.PlayerID,
				TeamID:                p.TeamID,
				Team:                  p.Team,
				IsRedshirting:         p.IsRedshirting,
				IsRedshirt:            p.IsRedshirt,
				SeasonStats:           p.SeasonStats,
				Stats:                 stat,
			}

			playerList = append(playerList, playerRes)
		}
	}

	return playerList
}

func GetAllNBAPlayersWithSeasonStats(seasonID, weekID, matchType, viewType string) []structs.NBAPlayerResponse {
	db := dbprovider.GetInstance().GetDB()

	ts := GetTimestamp()

	seasonIDVal := util.ConvertStringToInt(seasonID)

	var players []structs.NBAPlayer
	var distinctNBAStats []structs.NBAPlayerSeasonStats
	db.Distinct("nba_player_id").Where("minutes > 0 AND season_id = ?", seasonID).Find(&distinctNBAStats)
	distinctNBAPlayerIDs := util.GetNBAPlayerIDsBySeasonStats(distinctNBAStats)

	if viewType == "SEASON" {
		db.Preload("SeasonStats", "season_id = ?", seasonID).
			Where("id in ?", distinctNBAPlayerIDs).Find(&players)
	} else {
		db.Preload("Stats", "season_id = ? AND week_id = ? AND match_type = ? AND minutes > 0 AND reveal_results = ?", seasonID, weekID, matchType, true).
			Where("id in ?", distinctNBAPlayerIDs).Find(&players)
	}

	playerList := []structs.NBAPlayerResponse{}

	for _, p := range players {
		if len(p.Stats) == 0 && viewType == "WEEK" {
			continue
		}
		var stat structs.NBAPlayerStats
		if viewType == "WEEK" {
			stat = p.Stats[0]
		}
		shooting2Grade := util.GetAttributeGrade(p.MidRangeShooting, int(p.Year))
		shooting3Grade := util.GetAttributeGrade(p.ThreePointShooting, int(p.Year))
		freeThrowGrade := util.GetAttributeGrade(p.FreeThrow, int(p.Year))
		finishingGrade := util.GetAttributeGrade(p.InsideShooting, int(p.Year))
		reboundingGrade := util.GetAttributeGrade(p.Rebounding, int(p.Year))
		ballworkGrade := util.GetAttributeGrade(p.Ballwork, int(p.Year))
		interiorDefenseGrade := util.GetAttributeGrade(p.InteriorDefense, int(p.Year))
		perimeterDefenseGrade := util.GetAttributeGrade(p.PerimeterDefense, int(p.Year))
		agilityGrade := util.GetAttributeGrade(p.Agility, int(p.Year))
		stealingGrade := util.GetAttributeGrade(p.Stealing, int(p.Year))
		blockingGrade := util.GetAttributeGrade(p.Blocking, int(p.Year))
		potentialGrade := util.GetPotentialGrade(p.Potential)
		overallGrade := util.GetAttributeGrade(p.Overall, int(p.Year))
		var playerRes = structs.NBAPlayerResponse{
			FirstName:             p.FirstName,
			LastName:              p.LastName,
			Position:              p.Position,
			Age:                   p.Age,
			Year:                  p.Year,
			State:                 p.State,
			Country:               p.Country,
			Stars:                 p.Stars,
			Height:                p.Height,
			PotentialGrade:        potentialGrade,
			Shooting2Grade:        shooting2Grade,
			Shooting3Grade:        shooting3Grade,
			FreeThrowGrade:        freeThrowGrade,
			FinishingGrade:        finishingGrade,
			AgilityGrade:          agilityGrade,
			StealingGrade:         stealingGrade,
			BlockingGrade:         blockingGrade,
			BallworkGrade:         ballworkGrade,
			ReboundingGrade:       reboundingGrade,
			InteriorDefenseGrade:  interiorDefenseGrade,
			PerimeterDefenseGrade: perimeterDefenseGrade,
			OverallGrade:          overallGrade,
			Stamina:               p.Stamina,
			PlaytimeExpectations:  p.PlaytimeExpectations,
			Potential:             p.Potential,
			Personality:           p.Personality,
			RecruitingBias:        p.RecruitingBias,
			WorkEthic:             p.WorkEthic,
			AcademicBias:          p.AcademicBias,
			PlayerID:              p.PlayerID,
			TeamID:                p.TeamID,
			Team:                  p.Team,
			SeasonStats:           p.SeasonStats,
			Stats:                 stat,
		}

		playerList = append(playerList, playerRes)
	}

	if seasonIDVal < int(ts.SeasonID) {
		var historicNBAPlayers []structs.RetiredPlayer
		if viewType == "SEASON" {
			db.Preload("SeasonStats", func(db *gorm.DB) *gorm.DB {
				return db.Where("season_id = ?", seasonID)
			}).Where("id in ?", distinctNBAPlayerIDs).Find(&historicNBAPlayers)
		} else {
			db.Preload("Stats", func(db *gorm.DB) *gorm.DB {
				return db.Where("season_id = ? AND week_id = ?", seasonID, weekID)
			}).Where("id in ?", distinctNBAPlayerIDs).Find(&historicNBAPlayers)
		}

		for _, p := range historicNBAPlayers {
			if len(p.Stats) == 0 && viewType == "WEEK" {
				continue
			}
			var stat structs.NBAPlayerStats
			if viewType == "WEEK" {
				stat = p.Stats[0]
			}
			shooting2Grade := util.GetAttributeGrade(p.MidRangeShooting, int(p.Year))
			shooting3Grade := util.GetAttributeGrade(p.ThreePointShooting, int(p.Year))
			freeThrowGrade := util.GetAttributeGrade(p.FreeThrow, int(p.Year))
			finishingGrade := util.GetAttributeGrade(p.InsideShooting, int(p.Year))
			reboundingGrade := util.GetAttributeGrade(p.Rebounding, int(p.Year))
			ballworkGrade := util.GetAttributeGrade(p.Ballwork, int(p.Year))
			interiorDefenseGrade := util.GetAttributeGrade(p.InteriorDefense, int(p.Year))
			perimeterDefenseGrade := util.GetAttributeGrade(p.PerimeterDefense, int(p.Year))
			agilityGrade := util.GetAttributeGrade(p.Agility, int(p.Year))
			stealingGrade := util.GetAttributeGrade(p.Stealing, int(p.Year))
			blockingGrade := util.GetAttributeGrade(p.Blocking, int(p.Year))
			potentialGrade := util.GetPotentialGrade(p.Potential)
			overallGrade := util.GetAttributeGrade(p.Overall, int(p.Year))
			var playerRes = structs.NBAPlayerResponse{
				FirstName:             p.FirstName,
				LastName:              p.LastName,
				Position:              p.Position,
				Age:                   p.Age,
				Year:                  p.Year,
				State:                 p.State,
				Country:               p.Country,
				Stars:                 p.Stars,
				Height:                p.Height,
				PotentialGrade:        potentialGrade,
				Shooting2Grade:        shooting2Grade,
				Shooting3Grade:        shooting3Grade,
				FreeThrowGrade:        freeThrowGrade,
				FinishingGrade:        finishingGrade,
				AgilityGrade:          agilityGrade,
				StealingGrade:         stealingGrade,
				BlockingGrade:         blockingGrade,
				BallworkGrade:         ballworkGrade,
				ReboundingGrade:       reboundingGrade,
				InteriorDefenseGrade:  interiorDefenseGrade,
				PerimeterDefenseGrade: perimeterDefenseGrade,
				OverallGrade:          overallGrade,
				Stamina:               p.Stamina,
				PlaytimeExpectations:  p.PlaytimeExpectations,
				Potential:             p.Potential,
				Personality:           p.Personality,
				RecruitingBias:        p.RecruitingBias,
				WorkEthic:             p.WorkEthic,
				AcademicBias:          p.AcademicBias,
				PlayerID:              p.PlayerID,
				TeamID:                p.TeamID,
				Team:                  p.Team,
				SeasonStats:           p.SeasonStats,
				Stats:                 stat,
			}

			playerList = append(playerList, playerRes)
		}
	}

	return playerList
}

func GetAllCollegePlayersFromOldTable() []structs.Player {
	db := dbprovider.GetInstance().GetDB()

	var players []structs.Player

	db.Where("is_nba = ?", false).Find(&players)

	return players
}

func GetAllRecruitRecords() []structs.Recruit {
	db := dbprovider.GetInstance().GetDB()

	var recruits []structs.Recruit
	db.Find(&recruits)

	return recruits
}

func GetAllCollegeRecruits() []structs.Croot {
	db := dbprovider.GetInstance().GetDB()

	var recruits []structs.Recruit
	db.Preload("RecruitProfiles", func(db *gorm.DB) *gorm.DB {
		return db.Order("total_points DESC")
	}).Find(&recruits)

	var croots []structs.Croot
	for _, recruit := range recruits {
		var croot structs.Croot
		croot.Map(recruit)

		overallGrade := util.GetAttributeGrade(recruit.Overall, int(recruit.Year))

		croot.SetOverallGrade(overallGrade)

		croots = append(croots, croot)
	}

	sort.Sort(structs.ByCrootRank(croots))

	return croots
}

func GetAllJUCOCollegeRecruits() []structs.Player {
	db := dbprovider.GetInstance().GetDB()

	var recruits []structs.Player

	db.Where("is_nba = ? AND team_id = 0 AND year > 0", false).Find(&recruits)

	return recruits
}

func GetPlayersByConference(seasonId string, conference string) []structs.Player {
	db := dbprovider.GetInstance().GetDB()

	var players []structs.Player

	db.Preload("PlayerStats", "season_id = ?", seasonId).Joins("Team").Where("Team.Conference = ?", conference).Find(&players)

	return players
}

func GetAllNBAPlayers() []structs.NBAPlayer {
	db := dbprovider.GetInstance().GetDB()

	var players []structs.NBAPlayer

	db.Find(&players)

	return players
}

func GetAllRetiredPlayers() []structs.RetiredPlayer {
	db := dbprovider.GetInstance().GetDB()

	var players []structs.RetiredPlayer

	db.Find(&players)

	return players
}

func GetCollegePlayerByPlayerId(playerId string) structs.CollegePlayer {
	db := dbprovider.GetInstance().GetDB()

	var player structs.CollegePlayer

	err := db.Where("id = ?", playerId).Find(&player).Error
	if err != nil {
		log.Fatal(err)
	}

	return player
}

func SetRedshirtStatusForPlayer(playerId string) (structs.CollegePlayer, error) {
	db := dbprovider.GetInstance().GetDB()
	player := GetCollegePlayerByPlayerId(playerId)

	player.SetRedshirtingStatus()

	err := db.Transaction(func(tx *gorm.DB) error {
		var lineups []structs.CollegeLineup
		if err := tx.Where("team_id = ?", player.TeamID).Find(&lineups).Error; err != nil {
			return err
		}

		for _, lineup := range lineups {
			if !lineup.ClearPlayer(player.ID) {
				continue
			}
			if err := tx.Save(&lineup).Error; err != nil {
				return err
			}
		}

		return tx.Save(&player).Error
	})
	if err != nil {
		return structs.CollegePlayer{}, err
	}

	return player, nil
}

func UpdatePlayer(p structs.CollegePlayer) {
	db := dbprovider.GetInstance().GetDB()
	err := db.Save(&p).Error
	if err != nil {
		log.Fatal(err)
	}
}

func CreateNewPlayer(firstName string, lastName string) {
	db := dbprovider.GetInstance().GetDB()

	player := &structs.Player{FirstName: firstName, LastName: lastName,
		Position: "C", Year: 4, State: "WA", Country: "USA",
		Stars: 3, Height: "7'0", TeamID: 10, Shooting: 14,
		Finishing: 20, Ballwork: 18, Rebounding: 20, Defense: 19,
		PotentialGrade: 20, Stamina: 36, PlaytimeExpectations: 25,
		MinutesA: 35, Overall: 20, IsNBA: false,
		IsRedshirt: false, IsRedshirting: false}

	db.Create(&player)
}

func GetNBADrafteeByNameAndCollege(firstName string, lastName string, college string) structs.HistoricCollegePlayer {
	db := dbprovider.GetInstance().GetDB()

	var player structs.HistoricCollegePlayer

	err := db.Where("first_name = ? and last_name = ? and team_abbr = ?", firstName, lastName, college).Find(&player)
	if err != nil {
		fmt.Println("Could not find player in historics DB")
	}

	return player
}

func GetHistoricCollegePlayerByID(id string) structs.HistoricCollegePlayer {
	db := dbprovider.GetInstance().GetDB()

	var player structs.HistoricCollegePlayer

	err := db.Where("id = ?", id).Find(&player).Error
	if err != nil {
		fmt.Println("Could not find player in historics DB")
	}

	return player
}

func GetNBADrafteeByID(id string) structs.NBADraftee {
	db := dbprovider.GetInstance().GetDB()

	var player structs.NBADraftee

	err := db.Where("id = ?", id).Find(&player).Error
	if err != nil {
		fmt.Println("Could not find player in historics DB")
	}

	return player
}

func GetAllNBADraftees() []structs.NBADraftee {
	db := dbprovider.GetInstance().GetDB()

	var players []structs.NBADraftee

	db.Find(&players)

	return players
}

func GetOnlyNBAPlayersByTeamID(teamID string) []structs.NBAPlayer {
	db := dbprovider.GetInstance().GetDB()

	var players []structs.NBAPlayer

	db.Where("team_id = ?", teamID).Find(&players)
	return players
}

func GetAllNBAPlayersByTeamID(teamID string) []structs.NBAPlayer {
	db := dbprovider.GetInstance().GetDB()

	var players []structs.NBAPlayer

	db.Preload("Contract", func(db *gorm.DB) *gorm.DB {
		return db.Where("is_active = true")
	}).Preload("Extensions").Where("team_id = ?", teamID).Find(&players)
	return players
}

func GetAllNBAPlayersByTeamIDForProgression(teamID string, seasonID string) []structs.NBAPlayer {
	db := dbprovider.GetInstance().GetDB()

	var players []structs.NBAPlayer

	db.Preload("SeasonStats", func(db *gorm.DB) *gorm.DB {
		return db.Where("season_id = ?", seasonID)
	}).Preload("Contract", func(db *gorm.DB) *gorm.DB {
		return db.Where("is_active = true")
	}).Preload("Extensions").Where("team_id = ?", teamID).Find(&players)
	return players
}

func GetNBAContractsByTeamID(TeamID string) []structs.NBAContract {
	db := dbprovider.GetInstance().GetDB()

	var players []structs.NBAContract

	db.Where("team_id = ? AND (is_active = ? OR is_dead_cap = ?)", TeamID, true, true).Order("total_remaining desc").Find(&players)

	return players
}

func GetNBAPlayersWithContractsByTeamID(TeamID string) []structs.NBAPlayer {
	db := dbprovider.GetInstance().GetDB()

	var players []structs.NBAPlayer

	db.Preload("Contract").Where("team_id = ?", TeamID).Order("overall desc").Find(&players)

	return players
}

func GetNBAPlayersWithContractsAndExtensionsByTeamID(TeamID string) []structs.NBAPlayer {
	db := dbprovider.GetInstance().GetDB()

	var players []structs.NBAPlayer

	db.Preload("Contract").Preload("Extensions").Where("team_id = ?", TeamID).Order("overall desc").Find(&players)

	return players
}

func GetNBAPlayerRecord(playerID string) structs.NBAPlayer {
	db := dbprovider.GetInstance().GetDB()

	var player structs.NBAPlayer

	db.Preload("Contract").Where("id = ?", playerID).Find(&player)

	return player
}

func GetTradableNBAPlayersByTeamID(TeamID string) []structs.NBAPlayer {
	db := dbprovider.GetInstance().GetDB()

	var players []structs.NBAPlayer

	db.Preload("Contract").Where("team_id = ? AND is_on_trade_block = ?", TeamID, true).Find(&players)

	return players
}

func PlaceNBAPlayerInNBA(playerID string) {
	db := dbprovider.GetInstance().GetDB()

	player := GetNBAPlayerRecord(playerID)
	player.IsGLeague = false
	player.IsTwoWay = false

	db.Save(&player)
}

func canAssignNBADesignation(
	player structs.NBAPlayer,
	rules nbaDesignationRules,
	isTwoWay bool,
) error {
	if player.Year > rules.maxExperience {
		return fmt.Errorf("%s has %d years of experience; the maximum is %d", player.FirstName+" "+player.LastName, player.Year, rules.maxExperience)
	}
	if rules.maxContractYears != nil && player.Contract.YearsRemaining > *rules.maxContractYears {
		return fmt.Errorf("%s has %d contract years remaining; the maximum is %d", player.FirstName+" "+player.LastName, player.Contract.YearsRemaining, *rules.maxContractYears)
	}

	db := dbprovider.GetInstance().GetDB()
	var designationCount int64
	if isTwoWay {
		db.Model(&structs.NBAPlayer{}).Where("team_id = ? AND is_two_way = ?", player.TeamID, true).Count(&designationCount)
	} else {
		db.Model(&structs.NBAPlayer{}).Where("team_id = ? AND is_g_league = ? AND is_two_way = ?", player.TeamID, true, false).Count(&designationCount)
	}
	if designationCount >= rules.maxDesignations {
		return fmt.Errorf("the team already has the maximum of %d %s designations", rules.maxDesignations, map[bool]string{true: "Two-Way", false: "G-League"}[isTwoWay])
	}

	return nil
}

func PlaceNBAPlayerInGLeague(playerID string) error {
	db := dbprovider.GetInstance().GetDB()

	player := GetNBAPlayerRecord(playerID)

	if player.IsGLeague {
		player.IsGLeague = false
	} else {
		if err := canAssignNBADesignation(player, nbaGLeagueRules, false); err != nil {
			return err
		}
		player.IsGLeague = true
		player.IsTwoWay = false

		return db.Transaction(func(tx *gorm.DB) error {
			var lineups []structs.NBALineup
			if err := tx.Where("team_id = ?", player.TeamID).Find(&lineups).Error; err != nil {
				return err
			}

			for _, lineup := range lineups {
				if !lineup.ClearPlayer(player.ID) {
					continue
				}
				if err := tx.Save(&lineup).Error; err != nil {
					return err
				}
			}

			return tx.Save(&player).Error
		})
	}

	return db.Save(&player).Error
}

func AssignPlayerAsTwoWay(playerID string) error {
	db := dbprovider.GetInstance().GetDB()

	player := GetNBAPlayerRecord(playerID)

	if player.IsTwoWay {
		player.IsTwoWay = false
	} else {
		if err := canAssignNBADesignation(player, nbaTwoWayRules, true); err != nil {
			return err
		}
		player.IsTwoWay = true
		player.IsGLeague = false
	}

	db.Save(&player)
	return nil
}

func ActivateNextYearOption(contractID string) {
	db := dbprovider.GetInstance().GetDB()

	contract := GetNBAContractByID(contractID)
	if contract.Year2Opt {
		contract.ActivateOption()
		db.Save(&contract)
	}
}

func CutCBBPlayer(playerID string) {
	db := dbprovider.GetInstance().GetDB()
	ts := GetTimestamp()
	player := GetCollegePlayerByPlayerID(playerID)
	fromTeamID := player.TeamID

	player.DismissFromTeam()

	if !ts.CollegeSeasonOver && !ts.IsOffSeason && ts.CollegeWeek == 0 {
		teamID := strconv.Itoa(int(player.PreviousTeamID))
		teamProfile := GetRecruitingProfileByTeamId(teamID)
		teamProfile.IncreaseClassSize()
		db.Save(&teamProfile)
	}

	message := "Breaking News! " + strconv.Itoa(int(player.Stars)) + " star " + player.Position + " " + player.FirstName + " " + player.LastName + " has been dismissed from the " + player.PreviousTeam + " basketball team. They will immediately enter the transfer portal."
	CreateNewsLog("CBB", message, "Transfer Portal", int(player.PreviousTeamID), ts)

	db.Save(&player)

	removeDepartedCollegePlayerFromLineups(db, fromTeamID, player.ID)
}

func CutNBAPlayer(playerID string) {
	db := dbprovider.GetInstance().GetDB()

	player := GetNBAPlayerRecord(playerID)
	fromTeamID := player.TeamID
	if fromTeamID > 0 && fromTeamID <= 32 {
		team := GetNBATeamByTeamID(strconv.Itoa(int(fromTeamID)))
		contract := GetNBAContractsByPlayerID(playerID)
		rewardProfessionalContract("cut player "+playerID, cutContractAchievements(team, GetTimestamp().SeasonID, contract))
	}

	player.WaivePlayer()

	db.Save(&player)

	if err := clearNBAPlayerFromTeamLineups(db, fromTeamID, player.ID); err != nil {
		log.Printf("Could not clear waived player %d from team %d lineups: %v", player.ID, fromTeamID, err)
	}
}

// clearNBAPlayerFromTeamLineups removes a player from every lineup of the team they are
// leaving, so a lineup never keeps naming someone who is no longer on the roster.
func clearNBAPlayerFromTeamLineups(db *gorm.DB, teamID, playerID uint) error {
	if teamID == 0 || playerID == 0 {
		return nil
	}

	var lineups []structs.NBALineup
	if err := db.Where("team_id = ?", teamID).Find(&lineups).Error; err != nil {
		return err
	}

	changed := structs.ClearPlayerFromNBALineups(lineups, playerID)
	if len(changed) == 0 {
		return nil
	}

	return db.Transaction(func(tx *gorm.DB) error {
		for i := range changed {
			if err := tx.Save(&changed[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func GetFullTeamRosterWithCrootsMap() map[uint][]structs.CollegePlayer {
	m := &sync.Mutex{}
	var wg sync.WaitGroup
	collegeTeams := GetAllActiveCollegeTeams()
	fullMap := make(map[uint][]structs.CollegePlayer)
	wg.Add(len(collegeTeams))
	semaphore := make(chan struct{}, 10)
	for _, team := range collegeTeams {
		semaphore <- struct{}{}
		go func(t structs.Team) {
			defer wg.Done()
			id := strconv.Itoa(int(t.ID))
			collegePlayers := GetCollegePlayersByTeamId(id)
			croots := GetSignedRecruitsByTeamProfileID(id)
			fullList := collegePlayers
			for _, croot := range croots {
				p := structs.CollegePlayer{}
				p.MapFromRecruit(croot)

				fullList = append(fullList, p)
			}

			m.Lock()
			fullMap[t.ID] = fullList
			m.Unlock()
			<-semaphore
		}(team)
	}

	wg.Wait()
	close(semaphore)
	return fullMap
}

func GetFullRosterNBAMap() map[uint][]structs.NBAPlayer {
	players := GetAllNBAPlayers()
	fullMap := MakeNBAPlayerMapByTeamID(players, true)
	return fullMap
}

func ProcessEarlyDeclareeAnnouncements() {
	collegePlayers := GetAllCollegePlayers()
	ts := GetTimestamp()
	for _, c := range collegePlayers {
		if (!c.WillDeclare) ||
			(c.WillDeclare && c.Year == 4 && !c.IsRedshirt) ||
			(c.WillDeclare && c.Year == 5 && c.IsRedshirt) {
			continue
		}
		playerLabel := c.Team + " " + strconv.Itoa(int(c.Stars)) + " star " + c.Position + " " + c.FirstName + " " + c.LastName
		message := "Breaking News! " + playerLabel + " has announced their early declaration for the upcoming SimNBA Draft!"
		CreateNewsLog("CBB", message, "Graduation", int(c.TeamID), ts)
	}
}

func ProcessRecovery() {
	db := dbprovider.GetInstance().GetDB()
	collegePlayers := GetAllCollegePlayers()

	for _, c := range collegePlayers {
		if !c.IsInjured {
			continue
		}
		c.RunRecovery()
		repository.SaveCollegePlayerRecord(c, db)

	}

	professionalPlayers := GetAllNBAPlayers()
	for _, n := range professionalPlayers {
		if !n.IsInjured {
			continue
		}
		n.RunRecovery()
		repository.SaveProfessionalPlayerRecord(n, db)

	}

}

func GetCollegePlayersWithSeasonStatsByTeamID(teamId, seasonID string) []structs.CollegePlayer {
	db := dbprovider.GetInstance().GetDB()

	var players []structs.CollegePlayer
	err := db.Preload("SeasonStats", "season_id = ?", seasonID).Order("overall desc").Order("team_id asc").Where("team_id = ?", teamId).Find(&players).Error
	if err != nil {
		log.Fatalln("Could not retrieve players from CollegePlayer Table")
	}

	return players
}

func GetNBAPlayersWithSeasonStatsByTeamID(teamId, seasonID string) []structs.NBAPlayer {
	db := dbprovider.GetInstance().GetDB()

	var players []structs.NBAPlayer
	err := db.Preload("SeasonStats", "season_id = ?", seasonID).Order("overall desc").Order("team_id asc").Where("team_id = ?", teamId).Find(&players).Error
	if err != nil {
		log.Fatalln("Could not retrieve players from NBAPlayer Table")
	}

	return players
}
