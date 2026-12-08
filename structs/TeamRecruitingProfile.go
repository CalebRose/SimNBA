package structs

import "gorm.io/gorm"

type ProfileAttributes struct {
	ProgramPrestige      uint8
	ProfessionalPrestige uint8
	Traditions           uint8
	Facilities           uint8
	Atmosphere           uint8
	Academics            uint8
	CampusLife           uint8
	ConferencePrestige   uint8
	CoachRating          uint8
	SeasonMomentum       uint8
	MediaSpotlight       uint8
}

// TeamRecruitingProfile - The profile for a team for recruiting
type TeamRecruitingProfile struct {
	gorm.Model
	TeamID                  uint
	TeamAbbr                string
	State                   string
	Region                  string
	ScholarshipsAvailable   int
	WeeklyPoints            int
	WeeklyScoutingPoints    uint8
	BonusPoints             int
	SpentPoints             int
	TotalCommitments        int
	WeeksMissed             uint8
	RecruitClassSize        int
	PortalReputation        int // A value between 1-100 signifying the coach's reputation and behavior in the transfer portal.
	IsAI                    bool
	IsUserTeam              bool
	AIBehavior              string // Aggressive, Normal, Conservative -- will be for determining how likely they'll generate a good coach
	AIQuality               string // Blue Blood, P6, Cinderella, Mid-Major
	AIValue                 string // Star, Talent, Potential
	AIPrestige              string // A new column which will be used to determine how likely a school/boosters will fire a coach pending on how they do. "Very High", "High", "Average", "Low", "Very Low"
	AIAttribute1            string
	AIAttribute2            string
	ESPNScore               float64
	RivalsScore             float64
	Rank247Score            float64
	CompositeScore          float64
	FiveStars               uint8
	FourStars               uint8
	ThreeStars              uint8
	AIMinThreshold          int
	AIMaxThreshold          int
	AIStarMin               int
	AIStarMax               int
	AIAutoOfferscholarships bool
	OffensiveScheme         string
	DefensiveScheme         string
	Recruiter               string
	CaughtCheating          bool
	Y1Rank                  uint16
	Y2Rank                  uint16
	Y3Rank                  uint16
	Y4Rank                  uint16
	Y5Rank                  uint16
	Recruits                []RecruitPlayerProfile `gorm:"foreignKey:ProfileID"`
	ProfileAttributes
}

func (r *TeamRecruitingProfile) ResetSpentPoints() {
	if r.SpentPoints == 0 && r.TotalCommitments < r.RecruitClassSize {
		r.WeeksMissed += 1
	} else {
		r.WeeksMissed = 0
	}
	if r.TotalCommitments >= r.RecruitClassSize {
		r.WeeksMissed = 0
	}
	r.SpentPoints = 0
	if r.WeeklyScoutingPoints < 30 {
		r.WeeklyScoutingPoints = 30
	}
}

func (r *TeamRecruitingProfile) SubtractScholarshipsAvailable() {
	if r.ScholarshipsAvailable > 0 {
		r.ScholarshipsAvailable--
	}
}

func (r *TeamRecruitingProfile) ReallocateScholarship() {
	if r.ScholarshipsAvailable < 15 {
		r.ScholarshipsAvailable++
	}
}

func (r *TeamRecruitingProfile) ResetScholarshipCount() {
	r.ScholarshipsAvailable = 15
	r.FiveStars = 0
	r.FourStars = 0
	r.ThreeStars = 0
}

func (r *TeamRecruitingProfile) AllocateSpentPoints(points int) {
	r.SpentPoints = points
}

func (r *TeamRecruitingProfile) AIAllocateSpentPoints(points int) {
	r.SpentPoints += points
	if r.SpentPoints < 0 {
		r.SpentPoints = 0
	}
}

func (r *TeamRecruitingProfile) AIResetPoints() {
	r.SpentPoints = 0
}

func (r *TeamRecruitingProfile) SubtractScoutingPoints(attr string) {
	if r.WeeklyScoutingPoints > 0 && attr != "Potential" {
		r.WeeklyScoutingPoints--
	} else if r.WeeklyScoutingPoints >= 3 {
		r.WeeklyScoutingPoints -= 3
	}
	if r.WeeklyScoutingPoints > 100 {
		r.WeeklyScoutingPoints = 0
	}
}

func (r *TeamRecruitingProfile) ResetWeeklyPoints(points int) {
	r.WeeklyPoints = points
}

func (r *TeamRecruitingProfile) AddRecruitsToProfile(croots []RecruitPlayerProfile) {
	r.Recruits = croots
}

func (r *TeamRecruitingProfile) AssignRivalsRank(score float64) {
	r.RivalsScore = score
}

func (r *TeamRecruitingProfile) Assign247Rank(score float64) {
	r.Rank247Score = score
}

func (r *TeamRecruitingProfile) AssignESPNRank(score float64) {
	r.ESPNScore = score
}

func (r *TeamRecruitingProfile) AssignCompositeRank(score float64) {
	r.CompositeScore = score
}

func (r *TeamRecruitingProfile) AddStarPlayer(stars uint8) {
	switch stars {
	case 5:
		r.FiveStars += 1
	case 4:
		r.FourStars += 1
	case 3:
		r.ThreeStars += 1
	}
}

func (r *TeamRecruitingProfile) UpdateTotalSignedRecruits(num int) {
	r.TotalCommitments = num
}

func (r *TeamRecruitingProfile) IncreaseCommitCount() {
	r.TotalCommitments++
}

func (r *TeamRecruitingProfile) ApplyCaughtCheating() {
	r.CaughtCheating = true
}

func (r *TeamRecruitingProfile) ToggleAIBehavior() {
	r.IsAI = !r.IsAI
}

func (r *TeamRecruitingProfile) ActivateUserTeam() {
	r.IsUserTeam = true
	r.IsAI = false
}

func (r *TeamRecruitingProfile) DeactivateUserTeam() {
	r.IsUserTeam = false
	r.IsAI = true
}

func (r *TeamRecruitingProfile) SetClassSize(size int) {
	r.RecruitClassSize = size
}

func (r *TeamRecruitingProfile) SetNewBehaviors(value, attr1, attr2 string) {
	r.AIValue = value
	r.AIAttribute1 = attr1
	r.AIAttribute2 = attr2
}

func (r *TeamRecruitingProfile) UpdateAIBehavior(isAi, autoOffer bool, starMax, starMin, min, max int, value, offScheme, defScheme string) {
	r.IsAI = isAi
	r.AIAutoOfferscholarships = autoOffer
	r.AIStarMax = starMax
	r.AIStarMin = starMin
	r.AIMinThreshold = min
	r.AIMaxThreshold = max
	r.AIValue = value
	r.OffensiveScheme = offScheme
	r.DefensiveScheme = defScheme
}

func (r *TeamRecruitingProfile) AssignRecruiter(name string) {
	r.Recruiter = name
}

func (r *TeamRecruitingProfile) IncreaseClassSize() {
	r.RecruitClassSize += 1
}

func (r *TeamRecruitingProfile) AssignBonusPoints(bonus int) {
	r.BonusPoints = 0
	r.RivalsScore = 0
	r.ESPNScore = 0
	r.Rank247Score = 0
	r.CompositeScore = 0
}

func (r *TeamRecruitingProfile) AdjustPortalReputation(points int) {
	r.PortalReputation += points
	if r.PortalReputation > 120 {
		r.PortalReputation = 120
	}
	if r.PortalReputation < 1 {
		r.PortalReputation = 1
	}
}

func (r *TeamRecruitingProfile) UpdateTeamProfileAffinities(profile ProfileAttributes) {
	r.ProfileAttributes = profile
}

func (r *TeamRecruitingProfile) AssignHistoricRank(rank int) {
	r.Y5Rank = r.Y4Rank
	r.Y4Rank = r.Y3Rank
	r.Y3Rank = r.Y2Rank
	r.Y2Rank = r.Y1Rank
	r.Y1Rank = uint16(rank)
}

func (r *TeamRecruitingProfile) ResetStarCount() {
	r.ThreeStars = 0
	r.FourStars = 0
	r.FiveStars = 0
}

func (r *TeamRecruitingProfile) ResetScores() {
	r.CompositeScore = 0
	r.ESPNScore = 0
	r.Rank247Score = 0
	r.RivalsScore = 0
	r.TotalCommitments = 0
}
