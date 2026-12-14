package managers

import (
	"log"

	"github.com/CalebRose/SimNBA/structs"
	"gorm.io/gorm"
)

// clearCollegePlayerFromTeamLineups removes a player from every lineup of the team they
// are leaving, so a lineup never keeps naming someone who is no longer on the roster.
func clearCollegePlayerFromTeamLineups(db *gorm.DB, teamID, playerID uint) error {
	if teamID == 0 || playerID == 0 {
		return nil
	}

	var lineups []structs.CollegeLineup
	if err := db.Where("team_id = ?", teamID).Find(&lineups).Error; err != nil {
		return err
	}

	changed := structs.ClearPlayerFromCollegeLineups(lineups, playerID)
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

// removeDepartedCollegePlayerFromLineups is the best-effort wrapper used where a college
// player leaves a team (cut, portal). A failure is logged and does not undo the departure.
func removeDepartedCollegePlayerFromLineups(db *gorm.DB, teamID, playerID uint) {
	if err := clearCollegePlayerFromTeamLineups(db, teamID, playerID); err != nil {
		log.Printf("Could not clear departed college player %d from team %d lineups: %v", playerID, teamID, err)
	}
}
