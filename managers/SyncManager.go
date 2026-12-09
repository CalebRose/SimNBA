package managers

import (
	"context"
	"fmt"
	"log"
	"math"
	"math/rand"
	"sort"
	"strconv"
	"time"

	"github.com/CalebRose/SimNBA/dbprovider"
	"github.com/CalebRose/SimNBA/firebase"
	fb "github.com/CalebRose/SimNBA/firebase"
	fbsvc "github.com/CalebRose/SimNBA/firebase"
	"github.com/CalebRose/SimNBA/repository"
	"github.com/CalebRose/SimNBA/structs"
	"github.com/CalebRose/SimNBA/util"
	"gorm.io/gorm"
)

func allocateRecruitProfilePoints(profiles []structs.RecruitPlayerProfile, weekID uint, teamPoints map[string]float64, saveAllocation func(structs.RecruitPointAllocation)) bool {
	pointsPlaced := false
	for i := range profiles {
		profile := &profiles[i]
		if profile.CurrentWeeksPoints == 0 {
			continue
		}

		pointsPlaced = true
		rpa := structs.RecruitPointAllocation{
			RecruitID:        profile.RecruitID,
			TeamProfileID:    profile.ProfileID,
			RecruitProfileID: profile.ID,
			WeekID:           weekID,
		}
		points := float64(profile.CurrentWeeksPoints)
		modifier := float64(profile.Modifier)
		curr := points * modifier
		if profile.CurrentWeeksPoints > 20 {
			curr = 0
			rpa.ApplyCaughtCheating()
		}

		rpa.UpdatePointsSpent(points, curr)
		teamPoints[profile.TeamAbbreviation] += points
		profile.AllocateTotalPoints(curr)
		saveAllocation(rpa)
	}
	return pointsPlaced
}

func SyncRecruiting() {
	db := dbprovider.GetInstance().GetDB()
	fmt.Println(time.Now().UnixNano())
	//GetCurrentWeek
	timestamp := GetTimestamp()

	if timestamp.RecruitingSynced {
		log.Println("Recruiting already ran for this week. Please wait until next week to sync recruiting again.")
		return
	}

	if !timestamp.IsRecruitingLocked {
		timestamp.ToggleLockRecruiting()
		db.Save(&timestamp)
	}

	var signingLabels []string

	var modifier1 float64 = 75
	var modifierFor5Star float64 = 125
	weeksOfRecruiting := 15
	eligibleThresholdPercentage := 0.66
	recruitProfilePointsMap := make(map[string]float64)
	teamRecruitingProfiles := GetTeamRecruitingProfilesForRecruitSync()
	teamMap := make(map[string]*structs.TeamRecruitingProfile)
	pendingAwards := []PendingAchievement{}

	for i := 0; i < len(teamRecruitingProfiles); i++ {
		teamMap[strconv.Itoa(int(teamRecruitingProfiles[i].ID))] = &teamRecruitingProfiles[i]
		recruitProfilePointsMap[teamRecruitingProfiles[i].TeamAbbr] = 0.0
	}
	allRecruitProfiles := GetAllRecruitPlayerProfiles()
	recruitProfileMap := MakeRecruitProfileMapByRecruitID(allRecruitProfiles)

	// Get every recruit
	recruits := GetAllUnsignedRecruits()

	for _, recruit := range recruits {
		id := recruit.ID
		recruitProfiles := recruitProfileMap[id]

		if len(recruitProfiles) == 0 {
			continue
		}

		var recruitProfilesWithScholarship []structs.RecruitPlayerProfile
		eligibleTeams := 0
		pointsPlaced := false
		var totalPointsOnRecruit float64 = 0
		var eligiblePointThreshold float64 = 0
		var signThreshold float64

		pointsPlaced = allocateRecruitProfilePoints(recruitProfiles, timestamp.CollegeWeekID, recruitProfilePointsMap, func(rpa structs.RecruitPointAllocation) {
			repository.CreateRecruitPointAllocationRecord(rpa, db)
		})

		if !pointsPlaced {
			continue
		}

		sort.Sort(structs.ByPoints(recruitProfiles))

		for i := 0; i < len(recruitProfiles) && pointsPlaced; i++ {
			recruitTeamProfile := teamMap[(strconv.Itoa(int(recruitProfiles[i].ProfileID)))]

			if recruitTeamProfile.TotalCommitments >= recruitTeamProfile.RecruitClassSize {
				continue
			}
			if eligiblePointThreshold == 0 && recruitProfiles[i].Scholarship {
				eligiblePointThreshold = float64(recruitProfiles[i].TotalPoints) * eligibleThresholdPercentage
			}

			if recruitProfiles[i].Scholarship && recruitProfiles[i].TotalPoints >= eligiblePointThreshold {
				totalPointsOnRecruit += recruitProfiles[i].TotalPoints
				eligibleTeams += 1
				recruitProfilesWithScholarship = append(recruitProfilesWithScholarship, recruitProfiles[i])
			}
		}

		var mod1 float64

		if recruit.Stars == 5 {
			mod1 = float64(modifierFor5Star)
		} else {
			mod1 = float64(modifier1)
		}

		// Change?
		// Assign point totals
		// If there are any modifiers
		// Evaluate
		firstMod := mod1 - float64(timestamp.CollegeWeek)
		secondMod := float64(eligibleTeams) / (float64(recruit.RecruitModifier) / 100)
		thirdMod := math.Log10(float64(weeksOfRecruiting - timestamp.CollegeWeek))
		signThreshold = firstMod * secondMod * thirdMod
		// Change logic to withold teams without available scholarships
		passedTheSigningThreshold := totalPointsOnRecruit > signThreshold && eligibleTeams > 0 && pointsPlaced
		recruit.ApplySigningStatus(totalPointsOnRecruit, signThreshold, passedTheSigningThreshold)
		if passedTheSigningThreshold {
			var winningTeamID uint = 0
			var odds float64 = 0

			for winningTeamID == 0 {
				percentageOdds := rand.Float64() * (totalPointsOnRecruit)
				var currentProbability float64 = 0

				for i := 0; i < len(recruitProfilesWithScholarship); i++ {
					// If a team has no available scholarships or if a team has 25 commitments, continue
					currentProbability += recruitProfilesWithScholarship[i].TotalPoints
					if float64(percentageOdds) <= currentProbability {
						// WINNING TEAM
						winningTeamID = recruitProfilesWithScholarship[i].ProfileID
						odds = float64(recruitProfilesWithScholarship[i].TotalPoints) / float64(totalPointsOnRecruit) * 100
						break
					}
				}

				if winningTeamID > 0 {
					recruitTeamProfile := teamMap[(strconv.Itoa(int(winningTeamID)))]
					if recruitTeamProfile.TotalCommitments < recruitTeamProfile.RecruitClassSize {
						recruitTeamProfile.IncreaseCommitCount()
						recruitTeamProfile.AddStarPlayer(recruit.Stars)
						teamAbbreviation := recruitTeamProfile.TeamAbbr
						recruit.AssignCollege(teamAbbreviation)
						message := recruit.FirstName + " " + recruit.LastName + ", " + strconv.Itoa(int(recruit.Stars)) + " star " + recruit.Position + " from " + recruit.State + ", " + recruit.Country + " has signed with " + recruit.Team + " with " + strconv.Itoa(int(odds)) + " percent odds."
						CreateNewsLog("CBB", message, "Commitment", int(winningTeamID), timestamp)
						signingLabels = append(signingLabels, message)
						fmt.Println("Created new log!")

						// Firebase: notify the winning team's coach (best-effort).
						if recruitTeamProfile.IsUserTeam && recruitTeamProfile.Recruiter != "" {
							rID := recruit.ID
							rName := recruit.FirstName + " " + recruit.LastName
							tID := winningTeamID
							tName := recruit.Team
							recruiter := recruitTeamProfile.Recruiter
							go func() {
								ctx := context.Background()
								uids := fbsvc.ResolveUIDsByUsernames(ctx, []string{recruiter})
								if len(uids) > 0 {
									_ = fbsvc.NotifyRecruitSigned(ctx, fbsvc.RecruitSignedNotificationInput{
										League:         "cbb",
										Domain:         fbsvc.DomainCBB,
										TeamID:         tID,
										TeamName:       tName,
										RecruitID:      rID,
										RecruitName:    rName,
										RecipientUIDs:  uids,
										SourceEventKey: fbsvc.BuildSourceEventKey("recruit_signed", "cbb", strconv.Itoa(int(rID))),
									})
								}
							}()

							if recruit.Stars > 5 && recruitTeamProfile.IsUserTeam {
								pAchievement := PendingAchievement{
									username: recruitTeamProfile.Recruiter,
									award: fb.AchievementAward{
										AchievementTypeID: 116,
										TeamID:            int64(recruitTeamProfile.TeamID),
										SeasonID:          int64(timestamp.SeasonID),
									},
								}
								pendingAwards = append(pendingAwards, pAchievement)
							}
							if recruit.Country == "North Korea" && recruitTeamProfile.IsUserTeam {
								pAchievement := PendingAchievement{
									username: recruitTeamProfile.Recruiter,
									award: fb.AchievementAward{
										AchievementTypeID: 86,
										TeamID:            int64(recruitTeamProfile.TeamID),
										SeasonID:          int64(timestamp.SeasonID),
									},
								}
								pendingAwards = append(pendingAwards, pAchievement)
							}
							if recruit.Country == "Antarctica" && recruitTeamProfile.IsUserTeam {
								pAchievement := PendingAchievement{
									username: recruitTeamProfile.Recruiter,
									award: fb.AchievementAward{
										AchievementTypeID: 87,
										TeamID:            int64(recruitTeamProfile.TeamID),
										SeasonID:          int64(timestamp.SeasonID),
									},
								}
								pendingAwards = append(pendingAwards, pAchievement)
							}
						}

						for i := 0; i < len(recruitProfiles); i++ {
							if recruitProfiles[i].ProfileID == winningTeamID {
								recruitProfiles[i].SignPlayer()
							} else {
								recruitProfiles[i].LockPlayer()
								if recruitProfiles[i].Scholarship {
									tp := teamMap[strconv.Itoa(int(recruitProfiles[i].ProfileID))]

									tp.ReallocateScholarship()
									err := db.Save(&tp).Error
									if err != nil {
										fmt.Println(err.Error())
										log.Println("Could not sync recruiting profile.")
									}

									fmt.Println("Reallocated Scholarship to " + tp.TeamAbbr)
								}
							}
						}
					} else {
						recruitProfilesWithScholarship = util.FilterOutRecruitingProfile(recruitProfilesWithScholarship, int(winningTeamID))
						// If there are no longer any teams contending due to reaching the max class size, break the loop
						winningTeamID = 0
						if len(recruitProfilesWithScholarship) == 0 {
							break
						}

						totalPointsOnRecruit = 0
						for _, rp := range recruitProfilesWithScholarship {
							totalPointsOnRecruit += rp.TotalPoints
						}
					}
				}
			}
			recruit.UpdateTeamID(winningTeamID)
		}

		// Save Player Files towards Recruit
		for _, rp := range recruitProfiles {
			// Save Team Profile
			repository.SaveRecruitProfileRecord(rp, db)
			fmt.Println("Save recruit profile from " + rp.TeamAbbreviation + " towards " + recruit.FirstName + " " + recruit.LastName)
		}

		// Save Recruit
		repository.SaveRecruitRecord(recruit, db)
	}

	// Admin Reports for teams that missed recruiting
	for _, report := range firebase.MissedRecruitingReports(teamRecruitingProfiles, timestamp) {
		id := fmt.Sprintf("missed-recruiting-cbb-%d-%d-%d", report.TeamID, report.WeekID, report.Phase)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := fbsvc.CreateAdminReport(ctx, id, report)
		cancel()
		if err != nil {
			log.Printf("RecruitingSyncManager: failed to create missed recruiting report for team %d: %v", report.TeamID, err)
		}
	}

	updateTeamRankings(teamRecruitingProfiles, recruitProfilePointsMap, db)

	if timestamp.IsRecruitingLocked {
		timestamp.ToggleLockRecruiting()
	}

	// Create a recruiting sync forum thread (best-effort).
	season, week, labels := timestamp.Season, timestamp.CollegeWeek, signingLabels
	go CreateRecruitingSyncForumThread(season, week, labels)

	awardCtx := context.Background()
	achievementCtx, cancelAchievements := context.WithTimeout(awardCtx, 30*time.Second)
	err := AwardPendingAchievements(achievementCtx, pendingAwards, make(map[string]string))
	cancelAchievements()
	if err != nil {
		log.Printf("RecruitingSyncManager: failed to award achievements: %v", err)
	}

	repository.SaveTimeStamp(timestamp, db)
}

func FillAIRecruitingBoards() {
	db := dbprovider.GetInstance().GetDB()
	fmt.Println(time.Now().UnixNano())
	ts := GetTimestamp()

	AITeams := GetOnlyAITeamRecruitingProfiles()

	getAIQuality := func(quality string) int {
		switch quality {
		case "Blue Blood":
			return 4
		case "P6":
			return 3
		case "Cinderella":
			return 2
		case "Mid-Major":
			return 1
		default:
			return 0
		}
	}

	// Sort AI teams by AI Quality (Blue Blood, P6, Cinderella, Mid-Major)
	sort.Slice(AITeams, func(i, j int) bool {
		// AIQuality is a string
		return getAIQuality(AITeams[i].AIQuality) > getAIQuality(AITeams[j].AIQuality)
	})

	unsignedRecruits := GetAllUnsignedRecruits()
	// sort unsigned Recruits by star rating in descending order
	sort.Slice(unsignedRecruits, func(i, j int) bool {
		return unsignedRecruits[i].Stars > unsignedRecruits[j].Stars
	})

	profiles := GetAllRecruitPlayerProfiles()
	recruitProfileMapByRecruit := MakeRecruitProfileMapByRecruitID(profiles)
	recruitProfileMapByProfile := MakeRecruitProfileMapByProfileID(profiles)

	regionMap := util.GetRegionMap()

	boardCount := 20

	profileBatch := []structs.RecruitPlayerProfile{}

	for _, team := range AITeams {
		count := 0
		lateSeasonCount := 0
		if !team.IsAI || team.TotalCommitments >= team.RecruitClassSize || team.ScholarshipsAvailable == 0 || team.SpentPoints == 50 {
			continue
		}
		id := strconv.Itoa(int(team.ID))
		existingBoard := recruitProfileMapByProfile[team.ID]

		count = len(existingBoard)
		boardCount = team.RecruitClassSize * 5
		if count >= boardCount {
			continue
		}
		currentRoster := GetCollegePlayersByTeamId(id)
		teamNeedsMap := make(map[string]bool)
		positionCount := make(map[string]int)

		if _, ok := teamNeedsMap["G"]; !ok {
			teamNeedsMap["G"] = true
		}
		if _, ok := teamNeedsMap["F"]; !ok {
			teamNeedsMap["F"] = true
		}
		if _, ok := teamNeedsMap["C"]; !ok {
			teamNeedsMap["C"] = true
		}

		if _, ok := positionCount["G"]; !ok {
			positionCount["G"] = 0
		}
		if _, ok := positionCount["F"]; !ok {
			positionCount["F"] = 0
		}
		if _, ok := positionCount["C"]; !ok {
			positionCount["C"] = 0
		}

		for _, r := range currentRoster {
			if r.WillDeclare {
				continue
			}
			positionCount[r.Position] += 1
		}

		if positionCount["G"] >= 7 {
			teamNeedsMap["G"] = false
		} else if positionCount["F"] >= 8 {
			teamNeedsMap["F"] = false
		} else if positionCount["C"] >= 3 {
			teamNeedsMap["C"] = false
		}

		for _, croot := range unsignedRecruits {
			if count == boardCount || (ts.CollegeWeek > 12 && lateSeasonCount > 12) {
				break
			}
			recruitingNeed := teamNeedsMap[croot.Position]
			willPursue := true
			if croot.IsCustomCroot || (!recruitingNeed && ts.CollegeWeek < 12) ||
				(int(croot.Stars) > team.AIStarMax || int(croot.Stars) < team.AIStarMin) {
				willPursue = false
			}

			crootProfiles := recruitProfileMapByRecruit[croot.ID]
			crootProfile := FindRecruitPlayerProfileByProfileID(crootProfiles, team.ID)

			leadingVal := util.IsAITeamContendingForCroot(crootProfiles)
			if leadingVal > 14 {
				willPursue = false
			}

			if ts.CollegeWeek > 12 {
				willPursue = true
			}

			if !willPursue || crootProfile.RemovedFromBoard || crootProfile.IsLocked || crootProfile.ID > 0 {
				continue
			}

			odds := 5

			if ts.CollegeWeek > 5 {
				odds = 15
			}

			if ts.CollegeWeek > 12 {
				odds = 35
			}

			if croot.Country == "USA" {
				if regionMap[croot.State] == team.Region {
					odds += 30
				}
				if croot.State == team.State {
					odds += 38
				}
				if regionMap[croot.State] != team.Region && croot.State != team.State && team.AIQuality == "Mid-Major" && !team.IsUserTeam {
					odds -= 15
				}
			}

			if team.AIQuality == "Cinderella" && util.IsPlayerHighPotential(croot) {
				odds += 5
			}

			switch team.AIValue {
			case "Star":
				odds += getOddsIncrementByStar(8, int(croot.Stars))
			case "Potential":
				odds += getOddsIncrementByPotential(8, croot.Potential, team.AIQuality == "Mid-Major", team.IsUserTeam)
			case "Talent":
				odds += getOddsIncrementByTalent(croot.MidRangeShooting, croot.Stars, croot.SpecMidRangeShooting, team.AIAttribute1 == "Shooting2" || team.AIAttribute2 == "Shooting2", team.AIQuality == "Mid-Major", team.IsUserTeam)
				odds += getOddsIncrementByTalent(croot.ThreePointShooting, croot.Stars, croot.SpecThreePointShooting, team.AIAttribute1 == "Shooting3" || team.AIAttribute2 == "Shooting3", team.AIQuality == "Mid-Major", team.IsUserTeam)
				odds += getOddsIncrementByTalent(croot.InsideShooting, croot.Stars, croot.SpecInsideShooting, team.AIAttribute1 == "Finishing" || team.AIAttribute2 == "Finishing", team.AIQuality == "Mid-Major", team.IsUserTeam)
				odds += getOddsIncrementByTalent(croot.FreeThrow, croot.Stars, croot.SpecFreeThrow, team.AIAttribute1 == "FreeThrow" || team.AIAttribute2 == "FreeThrow", team.AIQuality == "Mid-Major", team.IsUserTeam)
				odds += getOddsIncrementByTalent(croot.Ballwork, croot.Stars, croot.SpecBallwork, team.AIAttribute1 == "Ballwork" || team.AIAttribute2 == "Ballwork", team.AIQuality == "Mid-Major", team.IsUserTeam)
				odds += getOddsIncrementByTalent(croot.Rebounding, croot.Stars, croot.SpecRebounding, team.AIAttribute1 == "Rebounding" || team.AIAttribute2 == "Rebounding", team.AIQuality == "Mid-Major", team.IsUserTeam)
				odds += getOddsIncrementByTalent(croot.InteriorDefense, croot.Stars, croot.SpecInteriorDefense, team.AIAttribute1 == "InteriorDefense" || team.AIAttribute2 == "InteriorDefense", team.AIQuality == "Mid-Major", team.IsUserTeam)
				odds += getOddsIncrementByTalent(croot.PerimeterDefense, croot.Stars, croot.SpecPerimeterDefense, team.AIAttribute1 == "PerimeterDefense" || team.AIAttribute2 == "PerimeterDefense", team.AIQuality == "Mid-Major", team.IsUserTeam)
				odds += getOddsIncrementByTalent(croot.Agility, croot.Stars, croot.SpecAgility, team.AIAttribute1 == "Agility" || team.AIAttribute2 == "Agility", team.AIQuality == "Mid-Major", team.IsUserTeam)
				odds += getOddsIncrementByTalent(croot.Stealing, croot.Stars, croot.SpecStealing, team.AIAttribute1 == "Stealing" || team.AIAttribute2 == "Stealing", team.AIQuality == "Mid-Major", team.IsUserTeam)
				odds += getOddsIncrementByTalent(croot.Blocking, croot.Stars, croot.SpecBlocking, team.AIAttribute1 == "Blocking" || team.AIAttribute2 == "Blocking", team.AIQuality == "Mid-Major", team.IsUserTeam)
			}

			chance := util.GenerateIntFromRange(1, 100)

			teamCount := 0

			for _, p := range crootProfiles {
				if p.RemovedFromBoard {
					continue
				}
				teamCount++
			}

			teamLimit := 10
			if ts.CollegeWeek > 12 {
				teamLimit = 6
			}

			if chance <= odds && teamCount < teamLimit {
				if ts.CollegeWeek > 12 {
					lateSeasonCount += 1
				}
				playerProfile := structs.RecruitPlayerProfile{
					RecruitID:          croot.ID,
					ProfileID:          team.ID,
					SeasonID:           ts.SeasonID,
					TotalPoints:        0,
					CurrentWeeksPoints: 0,
					SpendingCount:      0,
					Scholarship:        false,
					ScholarshipRevoked: false,
					TeamAbbreviation:   team.TeamAbbr,
					RecruitModifier:    croot.RecruitModifier,
					IsSigned:           false,
					IsLocked:           false,
				}
				crootProfiles = append(crootProfiles, playerProfile)
				recruitProfileMapByRecruit[croot.ID] = crootProfiles
				profileBatch = append(profileBatch, playerProfile)
				count++
				positionCount[croot.Position] += 1
				if positionCount["G"] >= 7 {
					teamNeedsMap["G"] = false
				}
				if positionCount["F"] >= 8 {
					teamNeedsMap["F"] = false
				}
				if positionCount["C"] >= 3 {
					teamNeedsMap["C"] = false
				}
			}
		}
	}

	repository.CreatePlayerRecruitProfileRecordsBatch(db, profileBatch, 100)
}

func AllocatePointsToAIBoards() {
	db := dbprovider.GetInstance().GetDB()
	fmt.Println(time.Now().UnixNano())
	ts := GetTimestamp()

	AITeams := GetOnlyAITeamRecruitingProfiles()
	collegePlayers := GetAllCollegePlayers()
	collegePlayerMapByTeamID := MakeCollegePlayerMapByTeamID(collegePlayers, true)

	recruits := GetAllRecruitRecords()
	recruitMap := MakeRecruitMap(recruits)
	signedRecruitMap := MakeSignedRecruitMapByTeamID(recruits)
	recruitProfiles := repository.FindRecruitPlayerProfileRecords(repository.RecruitProfileClauses{RemoveFromBoard: true})
	recruitProfileMapByTeamID := MakeRecruitProfileMapByProfileID(recruitProfiles)

	// Shuffles the list of AI teams so that it's not always iterating from A-Z. Gives the teams at the lower end of the list a chance to recruit other croots
	rand.Shuffle(len(AITeams), func(i, j int) {
		AITeams[i], AITeams[j] = AITeams[j], AITeams[i]
	})

	for _, team := range AITeams {
		if team.SpentPoints >= team.WeeklyPoints || team.TotalCommitments >= team.RecruitClassSize {
			continue
		}
		currentRoster := collegePlayerMapByTeamID[team.ID]
		signedCroots := signedRecruitMap[team.ID]
		teamNeedsMap := make(map[string]bool)
		positionCount := make(map[string]int)

		if _, ok := teamNeedsMap["G"]; !ok {
			teamNeedsMap["G"] = true
		}
		if _, ok := teamNeedsMap["F"]; !ok {
			teamNeedsMap["F"] = true
		}
		if _, ok := teamNeedsMap["C"]; !ok {
			teamNeedsMap["C"] = true
		}

		if _, ok := positionCount["G"]; !ok {
			positionCount["G"] = 0
		}
		if _, ok := positionCount["F"]; !ok {
			positionCount["F"] = 0
		}
		if _, ok := positionCount["C"]; !ok {
			positionCount["C"] = 0
		}

		for _, r := range currentRoster {
			if r.WillDeclare {
				continue
			}
			positionCount[r.Position] += 1
		}

		for _, r := range signedCroots {
			positionCount[r.Position] += 1
		}

		if positionCount["G"] >= 7 {
			teamNeedsMap["G"] = false
		}
		if positionCount["F"] >= 8 {
			teamNeedsMap["F"] = false
		}
		if positionCount["C"] >= 3 {
			teamNeedsMap["C"] = false
		}

		teamRecruits := recruitProfileMapByTeamID[team.ID]

		for _, crootProfile := range teamRecruits {
			// If a team has no more points to spend, break the loop
			pointsRemaining := team.WeeklyPoints - team.SpentPoints
			if team.SpentPoints >= team.WeeklyPoints || pointsRemaining <= 0 || (pointsRemaining < 1 && pointsRemaining > 0) {
				break
			}
			croot := recruitMap[crootProfile.RecruitID]
			recruitingNeed := teamNeedsMap[croot.Position]
			// If a croot was signed OR has points already placed on the croot, move on to the next croot
			if croot.IsSigned || crootProfile.CurrentWeeksPoints > 0 || crootProfile.ScholarshipRevoked || !recruitingNeed {
				continue
			}

			removeCrootFromBoard := false
			num := 0
			// If a croot is locked and signed with a different team, remove from the team board and continue
			if crootProfile.IsLocked && crootProfile.TeamAbbreviation != croot.Team {
				removeCrootFromBoard = true
			}

			if !removeCrootFromBoard {
				profiles := GetRecruitPlayerProfilesByRecruitId(strconv.Itoa(int(crootProfile.RecruitID)))

				// If an AI team previously spent points on a croot, use the previous week allocation.
				if crootProfile.PreviouslySpentPoints > 0 {
					leadingTeamVal := util.IsAITeamContendingForCroot(profiles)
					// If the allocation to be placed keeps the team in the lead, or if the lead is by 11 points or less
					if float64(crootProfile.PreviouslySpentPoints)+crootProfile.TotalPoints >= float64(leadingTeamVal)*0.66 || leadingTeamVal < 14 {
						num = int(crootProfile.PreviouslySpentPoints)
						if num > pointsRemaining {
							num = pointsRemaining
						}
					} else {
						removeCrootFromBoard = true
					}
				} else {
					// Flip a coin. If heads, the team spends points on the croot.
					// Else, move on to the next croot
					maxChance := 2
					if ts.CollegeWeek > 3 {
						maxChance = 4
					}
					chance := util.GenerateIntFromRange(1, maxChance)
					if (chance < 2 && ts.CollegeWeek <= 3) || (chance < 4 && ts.CollegeWeek > 3) {
						continue
					}

					min := team.AIMaxThreshold
					max := team.AIMinThreshold

					if team.AIBehavior == "Conservative" && !team.IsUserTeam {
						max -= 2
					} else if team.AIBehavior == "Aggressive" && !team.IsUserTeam {
						min += 2
						max += 2
					}
					if max > 20 {
						max = 20
					}

					if min > max {
						temp := min
						min = max
						max = temp
					}

					if min == max && min == 0 {
						min = 1
						max = 10
					} else if min == max {
						min = max - 2
						if min < 1 {
							min = 1
						}
					}

					num = util.GenerateIntFromRange(min, max)
					if num > pointsRemaining {
						num = pointsRemaining
					}
					// Check to see if other teams are contending
					leadingValPoints := util.IsAITeamContendingForCroot(profiles)
					if float64(num)+crootProfile.TotalPoints < float64(leadingValPoints)*0.66 {
						removeCrootFromBoard = true
					}
					if leadingValPoints < 14 {
						removeCrootFromBoard = false
					}
				}
			}

			// If the Croot needs to be removed from the board, remove it and move on.
			if removeCrootFromBoard || (team.ScholarshipsAvailable == 0 && !crootProfile.Scholarship) {
				if crootProfile.Scholarship {
					crootProfile.RevokeScholarship()
					team.ReallocateScholarship()
				}
				crootProfile.RemoveRecruitFromBoard()
				if crootProfile.IsLocked {
					fmt.Println("Because " + croot.FirstName + " " + croot.LastName + " signed with a different team, they are being removed from " + team.TeamAbbr + "'s Recruiting Board.")
				} else {
					fmt.Println("Because " + croot.FirstName + " " + croot.LastName + " is heavily considering other teams, they are being removed from " + team.TeamAbbr + "'s Recruiting Board.")
				}
				repository.SaveRecruitProfileRecord(crootProfile, db)
				continue
			}

			// If final week, do a spread of points
			if ts.CollegeWeek == 14 {
				num = 5
			}

			// Allocate points and save
			crootProfile.AllocatePoints(num)
			if !crootProfile.Scholarship && team.ScholarshipsAvailable > 0 {
				crootProfile.ToggleScholarship(true, false)
				team.SubtractScholarshipsAvailable()
			}
			team.AIAllocateSpentPoints(num)
			// Save croot
			repository.SaveRecruitProfileRecord(crootProfile, db)
			fmt.Println(team.TeamAbbr + " allocating " + strconv.Itoa(num) + " points to " + croot.FirstName + " " + croot.LastName)

			positionCount[croot.Position] += 1
			if positionCount["G"] >= 7 {
				teamNeedsMap["G"] = false
			}
			if positionCount["F"] >= 8 {
				teamNeedsMap["F"] = false
			}
			if positionCount["C"] >= 3 {
				teamNeedsMap["C"] = false
			}
		}
		// Save Team Profile after iterating through recruits
		fmt.Println("Saved " + team.TeamAbbr + " Recruiting Board!")
		repository.SaveTeamRecruitingProfileRecord(team, db)
	}
}

func ResetAIBoardsForCompletedTeams() {
	db := dbprovider.GetInstance().GetDB()

	AITeams := GetTeamRecruitingProfilesForRecruitSync()
	recruitProfiles := repository.FindRecruitPlayerProfileRecords(repository.RecruitProfileClauses{RemoveFromBoard: true})
	recruitProfileMapByTeamID := MakeRecruitProfileMapByProfileID(recruitProfiles)
	for _, team := range AITeams {
		// If a team already has the maximum allowed for their recruiting class, take all Recruit Profiles for that team where the recruit hasn't signed, and reset their total points.
		// This is so that these unsigned recruits can be recruited for and will allow the AI to put points onto those recruits.

		if team.TotalCommitments >= team.RecruitClassSize {
			teamRecruits := recruitProfileMapByTeamID[team.ID]

			for _, croot := range teamRecruits {
				if croot.IsSigned || croot.IsLocked || croot.TotalPoints == 0 {
					continue
				}
				croot.ResetTotalPoints()
				if team.IsAI {
					croot.ToggleTotalMax()
				}
				repository.SaveRecruitProfileRecord(croot, db)
			}
			team.ResetSpentPoints()
			repository.SaveTeamRecruitingProfileRecord(team, db)
		}
	}
}

func getOddsIncrementByStar(init int, stars int) int {
	return init * stars
}

func getOddsIncrementByPotential(init int, potential uint8, isMidMajor, IsUserTeam bool) int {
	divisor := 10
	if isMidMajor && !IsUserTeam {
		divisor = 20
	}
	potentialFloor := int(potential) / divisor
	return init * potentialFloor
}

func getOddsIncrementByTalent(attr, stars uint8, attrspec, attrMatch bool, isMidMajor, IsUserTeam bool) int {
	attrRequirement := 14
	if attrMatch && (attrspec || int(attr) > attrRequirement) {
		if stars > 3 && isMidMajor && !IsUserTeam {
			return 10
		}
		return 25
	}
	return 0
}

func updateTeamRankings(teamRecruitingProfiles []structs.TeamRecruitingProfile, recruitProfilePointsMap map[string]float64, db *gorm.DB) {
	// Update rank system for all teams
	var maxESPNScore float64 = 0
	var minESPNScore float64 = 100000
	var maxRivalsScore float64 = 0
	var minRivalsScore float64 = 100000
	var max247Score float64 = 0
	var min247Score float64 = 100000

	for i := 0; i < len(teamRecruitingProfiles); i++ {

		signedRecruits := GetSignedRecruitsByTeamProfileID(strconv.Itoa(int(teamRecruitingProfiles[i].TeamID)))

		teamRecruitingProfiles[i].UpdateTotalSignedRecruits(len(signedRecruits))

		team247Rank := util.Get247TeamRanking(teamRecruitingProfiles[i], signedRecruits)
		teamESPNRank := util.GetESPNTeamRanking(teamRecruitingProfiles[i], signedRecruits)
		teamRivalsRank := util.GetRivalsTeamRanking(teamRecruitingProfiles[i], signedRecruits)
		if teamESPNRank > maxESPNScore {
			maxESPNScore = teamESPNRank
		}
		if teamESPNRank < minESPNScore {
			minESPNScore = teamESPNRank
		}
		if teamRivalsRank > maxRivalsScore {
			maxRivalsScore = teamRivalsRank
		}
		if teamRivalsRank < minRivalsScore {
			minRivalsScore = teamRivalsRank
		}
		if team247Rank > max247Score {
			max247Score = team247Rank
		}
		if team247Rank < min247Score {
			min247Score = team247Rank
		}

		teamRecruitingProfiles[i].Assign247Rank(team247Rank)
		teamRecruitingProfiles[i].AssignESPNRank(teamESPNRank)
		teamRecruitingProfiles[i].AssignRivalsRank(teamRivalsRank)
	}

	espnDivisor := (maxESPNScore - minESPNScore)
	divisor247 := (max247Score - min247Score)
	rivalsDivisor := (maxRivalsScore - minRivalsScore)
	for _, rp := range teamRecruitingProfiles {
		if recruitProfilePointsMap[rp.TeamAbbr] > float64(rp.WeeklyPoints) {
			rp.ApplyCaughtCheating()
		}

		var avg float64 = 0
		if espnDivisor > 0 && divisor247 > 0 && rivalsDivisor > 0 {
			distributionESPN := (rp.ESPNScore - minESPNScore) / espnDivisor
			distribution247 := (rp.Rank247Score - min247Score) / divisor247
			distributionRivals := (rp.RivalsScore - minRivalsScore) / rivalsDivisor

			avg = (distributionESPN + distribution247 + distributionRivals)

			rp.AssignCompositeRank(avg)
		}
		rp.ResetSpentPoints()

		// Save TEAM Recruiting Profile
		repository.SaveTeamRecruitingProfileRecord(rp, db)
		fmt.Println("Saved Rank Scores for Team " + rp.TeamAbbr)
	}
}
