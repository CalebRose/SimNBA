package structs

// ClearPlayerFromCollegeLineups clears the player from every lineup in the slice and
// returns only the lineups that contained them, so callers know which rows to save.
func ClearPlayerFromCollegeLineups(lineups []CollegeLineup, playerID uint) []CollegeLineup {
	changed := []CollegeLineup{}
	if playerID == 0 {
		return changed
	}
	for i := range lineups {
		if lineups[i].ClearPlayer(playerID) {
			changed = append(changed, lineups[i])
		}
	}
	return changed
}
