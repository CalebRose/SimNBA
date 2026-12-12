package managers

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/CalebRose/SimNBA/dbprovider"
	fbsvc "github.com/CalebRose/SimNBA/firebase"
	"github.com/CalebRose/SimNBA/repository"
	"github.com/CalebRose/SimNBA/structs"
	"gorm.io/gorm"
)

// ValidateTimeoutSettings rejects invalid trigger values and players outside the team.
func ValidateTimeoutSettings(dto structs.UpdateGameplanDto, nba bool) error {
	if !dto.TimeoutSettingsProvided {
		return nil
	}
	if dto.Trigger1Enabled {
		if dto.Trigger1Type == 1 {
			if dto.Trigger1Value == 0 {
				return fmt.Errorf("select a protected player")
			}
		} else if dto.Trigger1Type != 2 || dto.Trigger1Value < 1 || dto.Trigger1Value > 5 {
			return fmt.Errorf("fouls per half must be between 1 and 5")
		}
	}
	if dto.Trigger2Enabled && (dto.Trigger2Value < 1 || dto.Trigger2Value > 99) {
		return fmt.Errorf("opponent lead must be between 1 and 99")
	}
	if dto.Trigger3Enabled && (dto.Trigger3Value == 0 || dto.Trigger3Exhaustion > 100) {
		return fmt.Errorf("player exhaustion requires a player and threshold from 0 to 100")
	}
	if dto.Trigger4Enabled && dto.Trigger4Value > 100 {
		return fmt.Errorf("team exhaustion must be between 0 and 100")
	}
	db := dbprovider.GetInstance().GetDB()
	playerIDs := []uint{}
	if dto.Trigger1Enabled && dto.Trigger1Type == 1 {
		playerIDs = append(playerIDs, dto.Trigger1Value)
	}
	if dto.Trigger3Enabled {
		playerIDs = append(playerIDs, dto.Trigger3Value)
	}
	for _, playerID := range playerIDs {
		var count int64
		if nba {
			db.Model(&structs.NBAPlayer{}).Where("id = ? AND team_id = ?", playerID, dto.TeamID).Count(&count)
		} else {
			db.Model(&structs.CollegePlayer{}).Where("id = ? AND team_id = ?", playerID, dto.TeamID).Count(&count)
		}
		if count != 1 {
			return fmt.Errorf("trigger player does not belong to this team")
		}
	}
	return nil
}

// collegeLineupHasChanged returns true if any player slot, minutes, or shot proportion differs.
func collegeLineupHasChanged(old, updated structs.CollegeLineup) bool {
	o := old.GameplanLineup
	u := updated.GameplanLineup
	return o.FirstStringID != u.FirstStringID ||
		o.FSMinutes != u.FSMinutes ||
		o.FSInsideProportion != u.FSInsideProportion ||
		o.FSMidProportion != u.FSMidProportion ||
		o.FSThreeProportion != u.FSThreeProportion ||
		o.FSShotVolume != u.FSShotVolume ||
		o.SecondStringID != u.SecondStringID ||
		o.SSMinutes != u.SSMinutes ||
		o.SSInsideProportion != u.SSInsideProportion ||
		o.SSMidProportion != u.SSMidProportion ||
		o.SSThreeProportion != u.SSThreeProportion ||
		o.SSShotVolume != u.SSShotVolume ||
		o.ThirdStringID != u.ThirdStringID ||
		o.TSMinutes != u.TSMinutes ||
		o.TSInsideProportion != u.TSInsideProportion ||
		o.TSMidProportion != u.TSMidProportion ||
		o.TSThreeProportion != u.TSThreeProportion ||
		o.TSShotVolume != u.TSShotVolume
}

// nbaLineupHasChanged returns true if any player slot, minutes, or shot proportion differs.
func nbaLineupHasChanged(old, updated structs.NBALineup) bool {
	o := old.GameplanLineup
	u := updated.GameplanLineup
	return o.FirstStringID != u.FirstStringID ||
		o.FSMinutes != u.FSMinutes ||
		o.FSInsideProportion != u.FSInsideProportion ||
		o.FSMidProportion != u.FSMidProportion ||
		o.FSThreeProportion != u.FSThreeProportion ||
		o.FSShotVolume != u.FSShotVolume ||
		o.SecondStringID != u.SecondStringID ||
		o.SSMinutes != u.SSMinutes ||
		o.SSInsideProportion != u.SSInsideProportion ||
		o.SSMidProportion != u.SSMidProportion ||
		o.SSThreeProportion != u.SSThreeProportion ||
		o.SSShotVolume != u.SSShotVolume ||
		o.ThirdStringID != u.ThirdStringID ||
		o.TSMinutes != u.TSMinutes ||
		o.TSInsideProportion != u.TSInsideProportion ||
		o.TSMidProportion != u.TSMidProportion ||
		o.TSThreeProportion != u.TSThreeProportion ||
		o.TSShotVolume != u.TSShotVolume
}

// UpdateGameplan saves changed college lineup records for a team.
func UpdateGameplan(updateGameplanDto structs.UpdateGameplanDto) structs.UpdateGameplanDto {
	db := dbprovider.GetInstance().GetDB()
	teamID := strconv.Itoa(updateGameplanDto.TeamID)

	team := GetTeamByTeamID(teamID)
	ctx := context.Background()
	if err := RewardAchievement(ctx, team.Coach, 281); err != nil {
		log.Printf("RequestsManager: failed to award new coach achievement: %v", err)
	}

	incomingLineups := updateGameplanDto.CollegeLineups

	// Build a map of incoming lineups keyed by record ID
	collegeLineupMap := MakeIndCollegeLineupMap(incomingLineups)

	// Fetch existing lineup records from DB
	existingLineupRecords := repository.FindCollegeLineupRecords(repository.GameplanQuery{TeamID: teamID})

	for _, rec := range existingLineupRecords {
		updatedLineup, exists := collegeLineupMap[rec.ID]
		if !exists {
			continue
		}
		if !collegeLineupHasChanged(rec, updatedLineup) {
			continue
		}
		rec.MapLineupData(updatedLineup.GameplanLineup)
		repository.SaveCollegeLineupRecord(rec, db)
	}

	gameplan := GetGameplansByTeam(teamID)
	gameplan.UpdateGameplan(updateGameplanDto.Pace, updateGameplanDto.OffensiveFormation, updateGameplanDto.DefensiveFormation, "", updateGameplanDto.FocusPlayer)
	if updateGameplanDto.TimeoutSettingsProvided {
		gameplan.UpdateTimeoutSettings(updateGameplanDto)
	}
	repository.SaveCBBGameplanRecord(gameplan, db)

	return updateGameplanDto
}

// UpdateNBAGameplan saves changed NBA lineup records for a team.
func UpdateNBAGameplan(updateGameplanDto structs.UpdateGameplanDto) structs.UpdateGameplanDto {
	db := dbprovider.GetInstance().GetDB()
	teamID := strconv.Itoa(updateGameplanDto.TeamID)
	incomingLineups := updateGameplanDto.NBALineups

	// Build a map of incoming lineups keyed by record ID
	nbaLineupMap := MakeIndNBALineupMap(incomingLineups)

	// Fetch existing lineup records from DB
	existingLineupRecords := repository.FindNBALineupRecords(repository.GameplanQuery{TeamID: teamID})

	for _, rec := range existingLineupRecords {
		updatedLineup, exists := nbaLineupMap[rec.ID]
		if !exists {
			continue
		}
		if !nbaLineupHasChanged(rec, updatedLineup) {
			continue
		}
		rec.MapLineupData(updatedLineup.GameplanLineup)
		repository.SaveNBALineupRecord(rec, db)
	}

	gameplan := GetNBAGameplanByTeam(teamID)
	gameplan.UpdateGameplan(updateGameplanDto.Pace, updateGameplanDto.OffensiveFormation, updateGameplanDto.DefensiveFormation, "", updateGameplanDto.FocusPlayer)
	if updateGameplanDto.TimeoutSettingsProvided {
		gameplan.UpdateTimeoutSettings(updateGameplanDto)
	}
	repository.SaveNBAGameplanRecord(gameplan, db)

	return updateGameplanDto
}

func GetAllCollegeGameplans() []structs.Gameplan {
	db := dbprovider.GetInstance().GetDB()

	var gameplans []structs.Gameplan

	db.Find(&gameplans)

	return gameplans
}

func GetAllNBAGameplans() []structs.NBAGameplan {
	db := dbprovider.GetInstance().GetDB()

	var gameplans []structs.NBAGameplan

	db.Find(&gameplans)

	return gameplans
}

// GetGameplansByTeam
func GetGameplansByTeam(teamId string) structs.Gameplan {
	db := dbprovider.GetInstance().GetDB()

	var gameplans structs.Gameplan

	db.Where("team_id = ?", teamId).Order("game asc").Find(&gameplans)

	return gameplans
}

// GetGameplansByTeam
func GetNBAGameplanByTeam(teamId string) structs.NBAGameplan {
	db := dbprovider.GetInstance().GetDB()

	var gameplans structs.NBAGameplan

	db.Where("team_id = ?", teamId).Order("game asc").Find(&gameplans)

	return gameplans
}

func GetOpposingCollegiateTeamRoster(teamID string) []structs.CollegePlayer {
	ts := GetTimestamp()

	matches := GetCollegeTeamMatchesBySeasonId(strconv.Itoa(int(ts.SeasonID)), teamID)
	designatedMatch := structs.Match{}

	for _, m := range matches {
		if m.GameComplete {
			continue
		}
		designatedMatch = m
		break
	}

	opposingTeamID := ""
	if teamID == strconv.Itoa(int(designatedMatch.HomeTeamID)) {
		opposingTeamID = strconv.Itoa(int(designatedMatch.AwayTeamID))
	} else {
		opposingTeamID = strconv.Itoa(int(designatedMatch.HomeTeamID))
	}

	if opposingTeamID == "0" {
		return []structs.CollegePlayer{}
	}

	opposingRoster := GetCollegePlayersByTeamId(opposingTeamID)

	return opposingRoster
}

func GetOpposingNBATeamRoster(teamID string) []structs.NBAPlayer {
	ts := GetTimestamp()

	matches := GetNBATeamMatchesBySeasonId(strconv.Itoa(int(ts.SeasonID)), teamID)
	designatedMatch := structs.NBAMatch{}

	for _, m := range matches {
		if m.GameComplete {
			continue
		}
		designatedMatch = m
		break
	}

	opposingTeamID := ""
	if teamID == strconv.Itoa(int(designatedMatch.HomeTeamID)) {
		opposingTeamID = strconv.Itoa(int(designatedMatch.AwayTeamID))
	} else {
		opposingTeamID = strconv.Itoa(int(designatedMatch.HomeTeamID))
	}

	if opposingTeamID == "0" {
		return []structs.NBAPlayer{}
	}

	opposingRoster := GetAllNBAPlayersByTeamID(opposingTeamID)

	return opposingRoster
}

func CheckAllUserGameplans() {
	// db := dbprovider.GetInstance().GetDB()
	// teams := GetAllActiveCollegeTeams()
	// // collegeTeamMap := MakeCollegeTeamMap(teams)
	// collegePlayers := GetAllCollegePlayers()
	// collegePlayerMapByTeamID := MakeCollegePlayerMapByTeamID(collegePlayers, true)
	// gameplans := GetAllCollegeGameplans()
	// gameplanMap := MakeCollegeGameplanMap(gameplans)
	// // NBA
	// nbaTeams := GetAllActiveNBATeams()
	// nbaTeamMap := MakeNBATeamMap(nbaTeams)
	// nbaPlayers := GetAllNBAPlayers()
	// nbaPlayerMapByTeamID := MakeNBAPlayerMapByTeamID(nbaPlayers, false)
	// nbaGameplans := GetAllNBAGameplans()
	// nbaGameplanMap := MakeNBAGameplanMap(nbaGameplans)
	// nbaTeamIDsToCheck := []uint{}
	// nbaTeamIDStrings := []string{}
}

func GetAllCollegeLineups() []structs.CollegeLineup {
	return repository.FindCollegeLineupRecords(repository.GameplanQuery{})
}

func GetAllNBALineups() []structs.NBALineup {
	return repository.FindNBALineupRecords(repository.GameplanQuery{})
}

// isEligibleForSlot returns true if a player's position can fill a lineup slot of the given position.
// G slots accept G or F; F slots accept any; C slots accept F or C.
func isEligibleForSlot(playerPos, slotPos string) bool {
	switch slotPos {
	case "G":
		return playerPos == "G" || playerPos == "F"
	case "F":
		return true
	case "C":
		return playerPos == "F" || playerPos == "C"
	}
	return false
}

// slotRestrictiveness returns a higher value for more constrained slot positions.
// Used to process the most constrained slots first in greedy assignment.
func slotRestrictiveness(pos string) int {
	switch pos {
	case "C":
		return 2
	case "G":
		return 1
	}
	return 0
}

// calcShotProportions derives per-player shot type splits from shooting attributes.
// Returns (inside, mid, threePoint) proportions that sum to 100.
func calcShotProportions(inside, mid, three uint8) (uint8, uint8, uint8) {
	total := uint16(inside) + uint16(mid) + uint16(three)
	if total == 0 {
		return 34, 33, 33
	}
	inProp := uint8(uint16(inside) * 100 / total)
	midProp := uint8(uint16(mid) * 100 / total)
	tpProp := uint8(100) - inProp - midProp
	return inProp, midProp, tpProp
}

// fillCollegeLineupSlots assigns players across all position slots using a greedy
// tier-by-tier approach. Eligibility: G slots accept G/F; F slots accept any; C slots
// accept F/C. Constraints per tier: ≤4 Forwards, ≤2 Centers, ≥1 Forward (when possible).
// College games are 40 minutes per position slot.
func fillCollegeLineupSlots(slots []*structs.CollegeLineup, players []structs.CollegePlayer) {
	if len(slots) == 0 {
		return
	}
	for _, slot := range slots {
		slot.FirstStringID = 0
		slot.FSMinutes = 0
		slot.FSInsideProportion = 0
		slot.FSMidProportion = 0
		slot.FSThreeProportion = 0
		slot.FSShotVolume = structs.ShotVolumeNormal
		slot.SecondStringID = 0
		slot.SSMinutes = 0
		slot.SSInsideProportion = 0
		slot.SSMidProportion = 0
		slot.SSThreeProportion = 0
		slot.SSShotVolume = structs.ShotVolumeNormal
		slot.ThirdStringID = 0
		slot.TSMinutes = 0
		slot.TSInsideProportion = 0
		slot.TSMidProportion = 0
		slot.TSThreeProportion = 0
		slot.TSShotVolume = structs.ShotVolumeNormal
	}

	// Slot fill order: process most-constrained (C) first, then G, then F.
	type indexedSlot struct {
		idx  int
		slot *structs.CollegeLineup
	}
	ordered := make([]indexedSlot, len(slots))
	for i, s := range slots {
		ordered[i] = indexedSlot{i, s}
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		return slotRestrictiveness(ordered[i].slot.Position) > slotRestrictiveness(ordered[j].slot.Position)
	})

	globalUsed := make(map[uint]bool)

	// assignTier picks one eligible player per slot from the global player pool,
	// marking each chosen player as globally used so they appear in at most one tier.
	assignTier := func() []structs.CollegePlayer {
		result := make([]structs.CollegePlayer, len(slots))
		tierUsed := make(map[uint]bool)
		fwdCount, cCount := 0, 0

		for _, is := range ordered {
			for _, p := range players {
				if globalUsed[p.ID] || tierUsed[p.ID] {
					continue
				}
				if !isEligibleForSlot(p.Position, is.slot.Position) {
					continue
				}
				if p.Position == "F" && fwdCount >= 4 {
					continue
				}
				if p.Position == "C" && cCount >= 2 {
					continue
				}
				tierUsed[p.ID] = true
				globalUsed[p.ID] = true
				if p.Position == "F" {
					fwdCount++
				}
				if p.Position == "C" {
					cCount++
				}
				result[is.idx] = p
				break
			}
		}
		return result
	}

	fsPlayers := assignTier()
	ssPlayers := assignTier()
	tsPlayers := assignTier()

	for i, slot := range slots {
		fs := fsPlayers[i]
		ss := ssPlayers[i]
		ts := tsPlayers[i]

		hasFS := fs.ID != 0
		hasSS := ss.ID != 0
		hasTS := ts.ID != 0

		switch {
		case hasFS && hasSS && hasTS:
			slot.FSMinutes = 10
			slot.SSMinutes = 5
			slot.TSMinutes = 1
		case hasFS && hasSS:
			slot.FSMinutes = 10
			slot.SSMinutes = 5
		case hasFS:
			slot.FSMinutes = 10
		}

		if hasFS {
			in, mid, tp := calcShotProportions(fs.InsideShooting, fs.MidRangeShooting, fs.ThreePointShooting)
			slot.FirstStringID = fs.ID
			slot.FSInsideProportion = in
			slot.FSMidProportion = mid
			slot.FSThreeProportion = tp
		}
		if hasSS {
			in, mid, tp := calcShotProportions(ss.InsideShooting, ss.MidRangeShooting, ss.ThreePointShooting)
			slot.SecondStringID = ss.ID
			slot.SSInsideProportion = in
			slot.SSMidProportion = mid
			slot.SSThreeProportion = tp
		}
		if hasTS {
			in, mid, tp := calcShotProportions(ts.InsideShooting, ts.MidRangeShooting, ts.ThreePointShooting)
			slot.ThirdStringID = ts.ID
			slot.TSInsideProportion = in
			slot.TSMidProportion = mid
			slot.TSThreeProportion = tp
		}
	}
}

// fillNBALineupSlots assigns players across all position slots using the same greedy
// tier-by-tier approach as the college variant. NBA games are 48 minutes per slot.
func fillNBALineupSlots(slots []*structs.NBALineup, players []structs.NBAPlayer) {
	if len(slots) == 0 {
		return
	}
	for _, slot := range slots {
		slot.FirstStringID = 0
		slot.FSMinutes = 0
		slot.FSInsideProportion = 0
		slot.FSMidProportion = 0
		slot.FSThreeProportion = 0
		slot.FSShotVolume = structs.ShotVolumeNormal
		slot.SecondStringID = 0
		slot.SSMinutes = 0
		slot.SSInsideProportion = 0
		slot.SSMidProportion = 0
		slot.SSThreeProportion = 0
		slot.SSShotVolume = structs.ShotVolumeNormal
		slot.ThirdStringID = 0
		slot.TSMinutes = 0
		slot.TSInsideProportion = 0
		slot.TSMidProportion = 0
		slot.TSThreeProportion = 0
		slot.TSShotVolume = structs.ShotVolumeNormal
	}

	type indexedSlot struct {
		idx  int
		slot *structs.NBALineup
	}
	ordered := make([]indexedSlot, len(slots))
	for i, s := range slots {
		ordered[i] = indexedSlot{i, s}
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		return slotRestrictiveness(ordered[i].slot.Position) > slotRestrictiveness(ordered[j].slot.Position)
	})

	globalUsed := make(map[uint]bool)

	assignTier := func() []structs.NBAPlayer {
		result := make([]structs.NBAPlayer, len(slots))
		tierUsed := make(map[uint]bool)
		fwdCount, cCount := 0, 0

		for _, is := range ordered {
			for _, p := range players {
				if globalUsed[p.ID] || tierUsed[p.ID] {
					continue
				}
				if !isEligibleForSlot(p.Position, is.slot.Position) {
					continue
				}
				if p.Position == "F" && fwdCount >= 4 {
					continue
				}
				if p.Position == "C" && cCount >= 2 {
					continue
				}
				tierUsed[p.ID] = true
				globalUsed[p.ID] = true
				if p.Position == "F" {
					fwdCount++
				}
				if p.Position == "C" {
					cCount++
				}
				result[is.idx] = p
				break
			}
		}
		return result
	}

	fsPlayers := assignTier()
	ssPlayers := assignTier()
	tsPlayers := assignTier()

	for i, slot := range slots {
		fs := fsPlayers[i]
		ss := ssPlayers[i]
		ts := tsPlayers[i]

		hasFS := fs.ID != 0
		hasSS := ss.ID != 0
		hasTS := ts.ID != 0

		switch {
		case hasFS && hasSS && hasTS:
			slot.FSMinutes = 10
			slot.SSMinutes = 5
			slot.TSMinutes = 1
		case hasFS && hasSS:
			slot.FSMinutes = 10
			slot.SSMinutes = 5
		case hasFS:
			slot.FSMinutes = 10
		}

		if hasFS {
			in, mid, tp := calcShotProportions(fs.InsideShooting, fs.MidRangeShooting, fs.ThreePointShooting)
			slot.FirstStringID = fs.ID
			slot.FSInsideProportion = in
			slot.FSMidProportion = mid
			slot.FSThreeProportion = tp
		}
		if hasSS {
			in, mid, tp := calcShotProportions(ss.InsideShooting, ss.MidRangeShooting, ss.ThreePointShooting)
			slot.SecondStringID = ss.ID
			slot.SSInsideProportion = in
			slot.SSMidProportion = mid
			slot.SSThreeProportion = tp
		}
		if hasTS {
			in, mid, tp := calcShotProportions(ts.InsideShooting, ts.MidRangeShooting, ts.ThreePointShooting)
			slot.ThirdStringID = ts.ID
			slot.TSInsideProportion = in
			slot.TSMidProportion = mid
			slot.TSThreeProportion = tp
		}
	}
}

type lineupPlayerInfo struct {
	name    string
	teamID  uint
	injured bool
}

// lineupIssues lists every invalid player (injured or on another team) found in a team's lineups.
func lineupIssues(teamID uint, lineups []structs.GameplanLineup, players map[uint]lineupPlayerInfo) []string {
	issues := []string{}
	seen := map[uint]bool{}
	for _, lineup := range lineups {
		for _, id := range []uint{lineup.FirstStringID, lineup.SecondStringID, lineup.ThirdStringID} {
			if id == 0 || seen[id] {
				continue
			}
			seen[id] = true
			p, ok := players[id]
			switch {
			case !ok:
				issues = append(issues, fmt.Sprintf("%s lineup: player %d no longer exists", lineup.Position, id))
			case p.teamID != teamID:
				issues = append(issues, fmt.Sprintf("%s lineup: %s (player %d) is not on the team", lineup.Position, p.name, id))
			case p.injured:
				issues = append(issues, fmt.Sprintf("%s lineup: %s (player %d) is injured", lineup.Position, p.name, id))
			}
		}
	}
	return issues
}

func reportLineupIssues(league, abbr string, teamID, weekID uint, phase uint8, issues []string) {
	if len(issues) == 0 {
		return
	}
	message := fmt.Sprintf("%s has invalid players in their lineups:\n%s", abbr, strings.Join(issues, "\n"))
	report, err := fbsvc.BrokenLineupReport(league, teamID, message, weekID, phase)
	if err != nil {
		log.Printf("GameplanManager: cannot report lineup for team %d: %v", teamID, err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	id := fmt.Sprintf("lineup-%s-%d-%d", league, teamID, weekID)
	if err := fbsvc.CreateAdminReport(ctx, id, report); err != nil {
		log.Printf("GameplanManager: failed to create lineup report for team %d: %v", teamID, err)
	}
}

// CheckAllTeamLineupsAndGameplans creates an admin report for every user-controlled team
// whose lineups contain an injured player or a player who is not on the team.
func CheckAllTeamLineupsAndGameplans() bool {
	ts := GetTimestamp()

	collegePlayers := map[uint]lineupPlayerInfo{}
	for _, p := range GetAllCollegePlayers() {
		collegePlayers[p.ID] = lineupPlayerInfo{name: p.FirstName + " " + p.LastName, teamID: p.TeamID, injured: p.IsInjured}
	}
	collegeLineupMap := MakeCollegeLineupMapByTeamID(GetAllCollegeLineups())

	for _, team := range GetAllActiveCollegeTeams() {
		if !team.IsUserCoached {
			continue
		}
		lineups := []structs.GameplanLineup{}
		for _, l := range collegeLineupMap[team.ID] {
			lineups = append(lineups, l.GameplanLineup)
		}
		reportLineupIssues("cbb", team.Abbr, team.ID, ts.CollegeWeekID, ts.Phase, lineupIssues(team.ID, lineups, collegePlayers))
	}

	nbaPlayers := map[uint]lineupPlayerInfo{}
	for _, p := range GetAllNBAPlayers() {
		nbaPlayers[p.ID] = lineupPlayerInfo{name: p.FirstName + " " + p.LastName, teamID: p.TeamID, injured: p.IsInjured}
	}
	nbaLineupMap := MakeNBALineupMapByTeamID(GetAllNBALineups())

	for _, team := range GetAllActiveNBATeams() {
		if len(team.NBAOwnerName) == 0 || team.NBAOwnerName == "AI" {
			continue
		}
		lineups := []structs.GameplanLineup{}
		for _, l := range nbaLineupMap[team.ID] {
			lineups = append(lineups, l.GameplanLineup)
		}
		reportLineupIssues("nba", team.Abbr, team.ID, ts.NBAWeekID, ts.Phase, lineupIssues(team.ID, lineups, nbaPlayers))
	}

	return true
}

func SetAIGameplans() bool {
	db := dbprovider.GetInstance().GetDB()

	teams := GetAllActiveCollegeTeams()
	collegePlayers := GetAllCollegePlayers()
	collegePlayerMapByTeamID := MakeCollegePlayerMapByTeamID(collegePlayers, true)
	collegeLineups := GetAllCollegeLineups()
	collegeLineupMap := MakeCollegeLineupMapByTeamID(collegeLineups)
	gameplans := GetAllCollegeGameplans()
	gameplanMap := MakeCollegeGameplanMap(gameplans)

	for _, team := range teams {
		if team.IsUserCoached {
			continue
		}
		gameplan := gameplanMap[team.ID]
		if gameplan.ID == 0 {
			gameplan = structs.Gameplan{
				TeamID:             team.ID,
				Pace:               "Balanced",
				PreserveTimeouts:   true,
				Trigger1Enabled:    false,
				Trigger1Type:       1,
				Trigger1Value:      0,
				Trigger2Enabled:    false,
				Trigger2Value:      0,
				Trigger3Enabled:    false,
				Trigger3Value:      0,
				Trigger3Exhaustion: 0,
				Trigger4Enabled:    false,
				Trigger4Value:      10,
			}
			repository.SaveCBBGameplanRecord(gameplan, db)
		}

		SetCollegeMinutesAndShotProportions(db, team.ID, collegeLineupMap, collegePlayerMapByTeamID)
	}

	islTeams := GetAllActiveNBATeams()
	nbaPlayers := GetAllNBAPlayers()
	nbaPlayerMapByTeamID := MakeNBAPlayerMapByTeamID(nbaPlayers, false)
	nbaLineups := GetAllNBALineups()
	nbaLineupMap := MakeNBALineupMapByTeamID(nbaLineups)

	for _, team := range islTeams {
		// if !team.IsActive {
		// 	continue
		// }

		if len(team.NBAOwnerName) > 0 && team.NBAOwnerName != "AI" {
			continue
		}

		SetNBAMinutesAndShotProportions(db, team.ID, nbaLineupMap, nbaPlayerMapByTeamID)
	}

	return true
}

func SetCollegeMinutesAndShotProportions(db *gorm.DB, teamID uint, lineupMap map[uint][]structs.CollegeLineup, collegePlayerMapByTeamID map[uint][]structs.CollegePlayer) {

	roster := collegePlayerMapByTeamID[teamID]
	lineups := lineupMap[teamID]
	if len(lineups) == 0 || len(roster) == 0 {
		return
	}

	gPlayers := []structs.CollegePlayer{}
	fPlayers := []structs.CollegePlayer{}
	cPlayers := []structs.CollegePlayer{}

	for _, p := range roster {
		if p.IsRedshirting || p.IsInjured {
			continue
		}
		switch p.Position {
		case "G":
			gPlayers = append(gPlayers, p)
		case "F":
			fPlayers = append(fPlayers, p)
		case "C":
			cPlayers = append(cPlayers, p)
		}
	}

	sort.Slice(gPlayers, func(i, j int) bool { return gPlayers[i].Overall > gPlayers[j].Overall })
	sort.Slice(fPlayers, func(i, j int) bool { return fPlayers[i].Overall > fPlayers[j].Overall })
	sort.Slice(cPlayers, func(i, j int) bool { return cPlayers[i].Overall > cPlayers[j].Overall })

	allSlots := make([]*structs.CollegeLineup, len(lineups))
	for i := range lineups {
		allSlots[i] = &lineups[i]
	}

	allPlayers := make([]structs.CollegePlayer, 0, len(gPlayers)+len(fPlayers)+len(cPlayers))
	allPlayers = append(allPlayers, gPlayers...)
	allPlayers = append(allPlayers, fPlayers...)
	allPlayers = append(allPlayers, cPlayers...)
	sort.Slice(allPlayers, func(i, j int) bool { return allPlayers[i].Overall > allPlayers[j].Overall })

	fillCollegeLineupSlots(allSlots, allPlayers)

	for _, lineup := range lineups {
		repository.SaveCollegeLineupRecord(lineup, db)
	}
}

func SetNBAMinutesAndShotProportions(db *gorm.DB, teamID uint, lineupMap map[uint][]structs.NBALineup, nbaPlayerMapByTeamID map[uint][]structs.NBAPlayer) {
	roster := nbaPlayerMapByTeamID[teamID]
	lineups := lineupMap[teamID]
	if len(lineups) == 0 || len(roster) == 0 {
		return
	}

	gPlayers := []structs.NBAPlayer{}
	fPlayers := []structs.NBAPlayer{}
	cPlayers := []structs.NBAPlayer{}

	for _, p := range roster {
		if p.IsGLeague || p.IsInjured {
			continue
		}
		switch p.Position {
		case "G":
			gPlayers = append(gPlayers, p)
		case "F":
			fPlayers = append(fPlayers, p)
		case "C":
			cPlayers = append(cPlayers, p)
		}
	}

	sort.Slice(gPlayers, func(i, j int) bool { return gPlayers[i].Overall > gPlayers[j].Overall })
	sort.Slice(fPlayers, func(i, j int) bool { return fPlayers[i].Overall > fPlayers[j].Overall })
	sort.Slice(cPlayers, func(i, j int) bool { return cPlayers[i].Overall > cPlayers[j].Overall })

	allSlots := make([]*structs.NBALineup, len(lineups))
	for i := range lineups {
		allSlots[i] = &lineups[i]
	}

	allPlayers := make([]structs.NBAPlayer, 0, len(gPlayers)+len(fPlayers)+len(cPlayers))
	allPlayers = append(allPlayers, gPlayers...)
	allPlayers = append(allPlayers, fPlayers...)
	allPlayers = append(allPlayers, cPlayers...)
	sort.Slice(allPlayers, func(i, j int) bool { return allPlayers[i].Overall > allPlayers[j].Overall })

	fillNBALineupSlots(allSlots, allPlayers)

	for _, lineup := range lineups {
		repository.SaveNBALineupRecord(lineup, db)
	}
}
