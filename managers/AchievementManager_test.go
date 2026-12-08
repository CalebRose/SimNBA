package managers

import (
	"testing"

	"github.com/CalebRose/SimNBA/structs"
)

func TestCollegeGameAchievements(t *testing.T) {
	game := structs.Match{SeasonID: 5, Week: 18, GameComplete: true,
		HomeTeamID: 1, AwayTeamID: 2, HomeTeamCoach: "Coach", AwayTeamCoach: "TuscanSota",
		HomeTeamWin: true, HomeTeamScore: 150, AwayTeamScore: 50}
	awards, err := collegeGameAchievements(game, 2025, game.SeasonID, nil, nil)
	if err != nil || len(awards) != 3 || awards[0].award.AchievementTypeID != 98 ||
		awards[1].award.AchievementTypeID != 99 || awards[2].award.AchievementTypeID != 111 {
		t.Fatalf("blowout awards = %+v, %v", awards, err)
	}
	game.HomeTeamScore = 149
	awards, err = collegeGameAchievements(game, 2025, game.SeasonID, nil, nil)
	if err != nil || len(awards) != 1 || awards[0].award.AchievementTypeID != 111 {
		t.Fatalf("99-point margin = %+v, %v", awards, err)
	}
	game.IsPlayoffGame = true
	game.MatchName = "Final Four"
	game.AwayTeamCoach = "AI"
	awards, err = collegeGameAchievements(game, 2025, game.SeasonID, nil, nil)
	if err != nil || len(awards) != 1 || awards[0].award.AchievementTypeID != 90 || awards[0].username != "Coach" {
		t.Fatalf("final four awards = %+v, %v", awards, err)
	}
	if _, err := collegeGameAchievements(game, 0, game.SeasonID, nil, nil); err == nil {
		t.Fatal("expected missing season error")
	}
	game.Week = 0
	if awards, err := collegeGameAchievements(game, 2025, game.SeasonID, nil, nil); err != nil || len(awards) != 0 {
		t.Fatalf("preseason awards = %+v, %v", awards, err)
	}
}

func TestCollegeConferenceFinalAchievement(t *testing.T) {
	game := structs.Match{SeasonID: 5, Week: 16, GameComplete: true,
		HomeTeamID: 1, AwayTeamID: 2, HomeTeamCoach: "Coach", AwayTeamCoach: "AI",
		HomeTeamWin: true, IsConferenceTournament: true, MatchName: "Big East Tournament Finals"}
	awards, err := collegeGameAchievements(game, 2025, game.SeasonID, nil, nil)
	if err != nil || len(awards) != 1 || awards[0].award.AchievementTypeID != 14 ||
		awards[0].award.Replacements["Conference"] != "Big East" {
		t.Fatalf("conference awards = %+v, %v", awards, err)
	}
	game.MatchName = "Big East Tournament Semifinals"
	if awards, err := collegeGameAchievements(game, 2025, game.SeasonID, nil, nil); err != nil || len(awards) != 0 {
		t.Fatalf("semifinal awards = %+v, %v", awards, err)
	}
}

func TestRegularConferenceStandingsUseSeasonMembership(t *testing.T) {
	standings := []structs.CollegeStandings{
		{TeamID: 1, SeasonID: 2, ConferenceID: 7},
		{TeamID: 1, SeasonID: 3, ConferenceID: 9},
		{TeamID: 2, SeasonID: 2, ConferenceID: 14},
		{TeamID: 2, SeasonID: 3, ConferenceID: 14},
		{TeamID: 3, SeasonID: 3, ConferenceID: 7},
		{TeamID: 4, SeasonID: 3},
	}
	season2 := groupRegularConferenceStandings(standings, 2)
	if len(season2[7]) != 1 || season2[7][0].TeamID != 1 || len(season2[14]) != 1 {
		t.Fatalf("season 2 conference groups = %+v", season2)
	}
	season3 := groupRegularConferenceStandings(standings, 3)
	if len(season3[9]) != 1 || season3[9][0].TeamID != 1 ||
		len(season3[7]) != 1 || season3[7][0].TeamID != 3 ||
		len(season3[14]) != 0 || len(season3[0]) != 0 {
		t.Fatalf("season 3 conference groups = %+v", season3)
	}
	season4 := groupRegularConferenceStandings([]structs.CollegeStandings{
		{TeamID: 2, SeasonID: 4, ConferenceID: 14},
	}, 4)
	if len(season4) != 0 {
		t.Fatalf("season 4 independents should be excluded: %+v", season4)
	}
}

func TestRegularConferenceChampionUsesHistoricalConference(t *testing.T) {
	standing := structs.CollegeStandings{
		TeamID: 1, SeasonID: 2, Season: 2022, ConferenceID: 7, ConferenceName: "Former Conference",
	}
	game := structs.Match{HomeTeamID: 1, HomeTeamCoach: "Coach", AwayTeamID: 2}
	awards, err := regularConferenceChampionAchievement(standing, game)
	if err != nil || len(awards) != 1 || awards[0].username != "Coach" ||
		awards[0].award.AchievementTypeID != 12 || awards[0].award.SeasonID != 2 ||
		awards[0].award.Replacements["Conference"] != "Former Conference" {
		t.Fatalf("historical conference champion award = %+v, %v", awards, err)
	}
	standing.ConferenceName = ""
	if _, err := regularConferenceChampionAchievement(standing, game); err == nil {
		t.Fatal("expected an error for a missing historical conference name")
	}
}

func TestCollegeAwayDestinationAchievements(t *testing.T) {
	away := structs.Team{Coach: "Coach", IsUserCoached: true}
	away.ID = 2
	teams := map[uint]structs.Team{away.ID: away}
	standing := structs.CollegeStandings{
		TeamID: away.ID, SeasonID: 5, BaseStandings: structs.BaseStandings{Coach: "Coach"},
	}
	game := structs.Match{SeasonID: 5, Week: 2, GameComplete: true,
		AwayTeamID: away.ID, AwayTeamCoach: "Coach", AwayTeamWin: true}

	for _, tt := range []struct {
		homeID uint
		typeID int64
	}{{364, 83}, {368, 85}} {
		game.HomeTeamID = tt.homeID
		standings := map[uint][]structs.CollegeStandings{away.ID: {standing}}
		awards, err := collegeGameAchievements(game, 2025, game.SeasonID, standings, teams)
		if err != nil || len(awards) != 1 || awards[0].award.AchievementTypeID != tt.typeID ||
			awards[0].username != "Coach" || awards[0].award.SeasonID != int64(game.SeasonID) {
			t.Fatalf("destination %d awards = %+v, %v", tt.homeID, awards, err)
		}
		standings[away.ID][0].SeasonID = 4
		if awards, err := collegeGameAchievements(game, 2025, game.SeasonID, standings, teams); err != nil || len(awards) != 0 {
			t.Fatalf("destination %d with unrelated standings = %+v, %v", tt.homeID, awards, err)
		}
	}
}

func TestCollegeSeasonAchievements(t *testing.T) {
	standings := []structs.CollegeStandings{{TeamID: 1, SeasonID: 5}}
	home := structs.Match{SeasonID: 5, Week: 1, HomeTeamID: 1, AwayTeamID: 2,
		HomeTeamCoach: "Coach", HomeTeamWin: true, GameComplete: true}
	away := structs.Match{SeasonID: 5, Week: 2, HomeTeamID: 2, AwayTeamID: 1,
		AwayTeamCoach: "Coach", HomeTeamWin: true, GameComplete: true}
	awards := collegeSeasonAchievements(standings, []structs.Match{home, away})
	if len(awards) != 1 || awards[0].award.AchievementTypeID != 61 {
		t.Fatalf("season awards = %+v", awards)
	}
	away.GameComplete = false
	if awards := collegeSeasonAchievements(standings, []structs.Match{home, away}); len(awards) != 0 {
		t.Fatalf("unfinished game should disqualify: %+v", awards)
	}
	away.GameComplete = true
	away.AwayTeamCoach = "Other"
	if awards := collegeSeasonAchievements(standings, []structs.Match{home, away}); len(awards) != 0 {
		t.Fatalf("coach change should disqualify: %+v", awards)
	}
}

func TestCollegeJourneymanAchievements(t *testing.T) {
	var standings []structs.CollegeStandings
	for i := uint(1); i <= 5; i++ {
		standings = append(standings, structs.CollegeStandings{
			TeamID: i, SeasonID: i,
			BaseStandings: structs.BaseStandings{Coach: "Coach", TotalWins: 1},
		})
	}
	if awards := collegeSeasonAchievements(standings[:4], nil); len(awards) != 0 {
		t.Fatalf("four teams should not qualify: %+v", awards)
	}
	awards := collegeSeasonAchievements(standings, nil)
	if len(awards) != 1 || awards[0].award.AchievementTypeID != 50 || awards[0].award.TeamID != 5 {
		t.Fatalf("journeyman awards = %+v", awards)
	}
	standings[4].TotalWins = 0
	if awards := collegeSeasonAchievements(standings, nil); len(awards) != 0 {
		t.Fatalf("empty standings should not qualify: %+v", awards)
	}
}

func TestProfessionalChampionRecipients(t *testing.T) {
	team := structs.NBATeam{NBAOwnerName: "Owner", NBAGMName: "Owner", NBACoachName: "AI", NBAAssistantName: "Assistant"}
	awards := professionalChampionAchievements(team, 5, 2025)
	if len(awards) != 2 || awards[0].username != "Owner" || awards[1].username != "Assistant" ||
		awards[0].award.AchievementTypeID != 7 {
		t.Fatalf("championship awards = %+v", awards)
	}
}

func TestLotteryWinnerAchievements(t *testing.T) {
	pick := structs.DraftPick{DraftRound: 1, DraftNumber: 1, SeasonID: 6, TeamID: 2, OriginalTeamID: 1}
	pick.ID = 10
	team := structs.NBATeam{LeagueID: 1, NBAOwnerName: "Owner", NBAGMName: "Owner", NBACoachName: "AI", NBAAssistantName: "Assistant"}
	team.ID = 2
	awards := lotteryWinnerAchievements(pick, team)
	if len(awards) != 2 || awards[0].username != "Owner" || awards[1].username != "Assistant" ||
		awards[0].award.AchievementTypeID != 41 || awards[0].award.TeamID != 2 {
		t.Fatalf("lottery awards for traded pick = %+v", awards)
	}
	pick.DraftNumber = 2
	if awards := lotteryWinnerAchievements(pick, team); len(awards) != 0 {
		t.Fatalf("second pick should not qualify: %+v", awards)
	}
	pick.DraftNumber = 1
	team.ID = 1
	if awards := lotteryWinnerAchievements(pick, team); len(awards) != 0 {
		t.Fatalf("original team should not receive traded pick award: %+v", awards)
	}
}

func TestDraftDevelopmentAchievements(t *testing.T) {
	pick := structs.DraftPick{DraftRound: 1, DraftNumber: 10, DrafteeID: 3, SeasonID: 6}
	draftee := structs.NBADraftee{CollegeID: 7}
	draftee.ID = 3
	standing := structs.CollegeStandings{TeamID: 7, SeasonID: 5, Season: 2025,
		BaseStandings: structs.BaseStandings{Coach: "Coach"}}
	awards, err := draftDevelopmentAchievements(pick, draftee, standing)
	if err != nil || len(awards) != 1 || awards[0].username != "Coach" ||
		awards[0].award.AchievementTypeID != 35 || awards[0].award.SeasonID != 5 ||
		awards[0].award.Replacements["Season"] != "2025" {
		t.Fatalf("tenth pick awards = %+v, %v", awards, err)
	}
	for _, number := range []uint{0, 11} {
		pick.DraftNumber = number
		if awards, err := draftDevelopmentAchievements(pick, draftee, standing); err != nil || len(awards) != 0 {
			t.Fatalf("pick %d awards = %+v, %v", number, awards, err)
		}
	}
	pick.DraftNumber = 1
	draftee.IsInternational = true
	if awards, err := draftDevelopmentAchievements(pick, draftee, standing); err != nil || len(awards) != 0 {
		t.Fatalf("international player awards = %+v, %v", awards, err)
	}
	draftee.IsInternational = false
	standing.SeasonID = 6
	if _, err := draftDevelopmentAchievements(pick, draftee, standing); err == nil {
		t.Fatal("expected error for standings from the wrong season")
	}
}

func TestScholarshipRevocationAchievements(t *testing.T) {
	team := structs.Team{Coach: "Coach", IsUserCoached: true}
	team.ID = 7
	profile := structs.RecruitPlayerProfile{ScholarshipRevoked: true, SeasonID: 5}
	awards := scholarshipRevocationAchievements(team, true, profile)
	if len(awards) != 1 || awards[0].username != "Coach" || awards[0].award.AchievementTypeID != 106 ||
		awards[0].award.TeamID != 7 {
		t.Fatalf("revocation awards = %+v", awards)
	}
	if awards := scholarshipRevocationAchievements(team, false, profile); len(awards) != 0 {
		t.Fatalf("no previous offer awards = %+v", awards)
	}
	profile.Scholarship = true
	if awards := scholarshipRevocationAchievements(team, true, profile); len(awards) != 0 {
		t.Fatalf("active scholarship awards = %+v", awards)
	}
	profile.Scholarship = false
	team.Coach = "AI"
	if awards := scholarshipRevocationAchievements(team, true, profile); len(awards) != 0 {
		t.Fatalf("AI coach awards = %+v", awards)
	}
}
