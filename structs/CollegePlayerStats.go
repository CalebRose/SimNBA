package structs

import "github.com/jinzhu/gorm"

type CollegePlayerStats struct {
	gorm.Model
	TeamID             uint
	CollegePlayerID    uint
	MatchID            uint
	SeasonID           uint
	WeekID             uint
	Week               uint
	MatchType          string
	Year               uint
	Minutes            int
	Possessions        int
	FGM                int
	FGA                int
	FGPercent          float64
	ThreePointsMade    int
	ThreePointAttempts int
	ThreePointPercent  float64
	FTM                int
	FTA                int
	FTPercent          float64
	Points             int
	TotalRebounds      int
	OffRebounds        int
	DefRebounds        int
	Assists            int
	Steals             int
	Blocks             int
	Turnovers          int
	Fouls              int
	FouledOut          bool
	Exhaustion         *float64 // End-of-game exhaustion percent, can exceed 100. Nil for games played before it was recorded
	IsInjured          bool
	InjuryName         string
	InjuryType         string
	WeeksOfRecovery    uint8
	RevealResults      bool
	GameType           uint8
}

func (s *CollegePlayerStats) MapNewProperties(weekID uint, matchType string) {
	s.WeekID = weekID
	s.MatchType = matchType
}
