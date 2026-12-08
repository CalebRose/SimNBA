package controller

import (
	"net/http"

	"github.com/CalebRose/SimNBA/dbprovider"
	"github.com/CalebRose/SimNBA/managers"
)

func ImportNBATeamsAndArenas(w http.ResponseWriter, r *http.Request) {
	managers.ImportNBATeamsAndArenas()
}

func ImportNewPositions(w http.ResponseWriter, r *http.Request) {
	managers.ImportNewPositions()
}

func ImportNBAStandings(w http.ResponseWriter, r *http.Request) {
	managers.ImportNBAStandings()
}

func MigrateRecruits(w http.ResponseWriter, r *http.Request) {
	managers.MigrateRecruits()
}

func MigrateNewAIRecruitingValues(w http.ResponseWriter, r *http.Request) {
	managers.MigrateNewAIRecruitingValues()
}

func ImportPersonalities(w http.ResponseWriter, r *http.Request) {
	managers.ImportPersonalities()
}

func ImportCBBMatches(w http.ResponseWriter, r *http.Request) {
	managers.ImportCBBGames()
}

func ImportNBAMatchesOLD(w http.ResponseWriter, r *http.Request) {
	managers.ImportNBAGamesOLD()
}

func ImportNBAMatches(w http.ResponseWriter, r *http.Request) {
	managers.ImportNBAGames()
}

func ImportISLMatches(w http.ResponseWriter, r *http.Request) {
	managers.ImportISLGames()
}

func ImportNBASeries(w http.ResponseWriter, r *http.Request) {
	managers.ImportNBASeries()
}

func RollbackNBASeason(w http.ResponseWriter, r *http.Request) {
	managers.RollbackNBAGames()
}

func ImportDraftPicks(w http.ResponseWriter, r *http.Request) {
	managers.ImportDraftPicks()
}

func ImportISLScouting(w http.ResponseWriter, r *http.Request) {
	managers.ImportISLScoutingDepts()
}

// Run Controls
func RunPromises(w http.ResponseWriter, r *http.Request) {
	managers.AICoachPromisePhase()
}

func ImportFAPreferences(w http.ResponseWriter, r *http.Request) {
	managers.ImportFAPreferences()
}

func ImportPlaytimeExpectations(w http.ResponseWriter, r *http.Request) {
	managers.ImportMinutesExpectations()
}

func ImportCustomCroots(w http.ResponseWriter, r *http.Request) {
	managers.CreateCustomCroots()
}

func FixEmptyCountryValues(w http.ResponseWriter, r *http.Request) {
	managers.FixEmptyCountryValues()
}

func AutoGenerateNBAGames(w http.ResponseWriter, r *http.Request) {
	db := dbprovider.GetInstance().GetDB()
	ts := managers.GetTimestamp()
	managers.GenerateNBAPlayoffGames(db, &ts)
}

func RunStandings(w http.ResponseWriter, r *http.Request) {
	managers.DetermineRecruitingClassSize()
	managers.GenerateCollegeStandings()
	managers.GenerateNBAStandings()
}

func BackfillAchievements(w http.ResponseWriter, r *http.Request) {
	managers.ImportPreviousAchievementsForAllUsers()
}
