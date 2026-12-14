package structs

import "testing"

func collegeLineupFor(position string, first, second, third uint) CollegeLineup {
	return CollegeLineup{GameplanLineup: GameplanLineup{
		Position:       position,
		FirstStringID:  first,
		FSMinutes:      20,
		SecondStringID: second,
		SSMinutes:      10,
		ThirdStringID:  third,
		TSMinutes:      4, TSInsideProportion: 50, TSMidProportion: 25, TSThreeProportion: 25,
	}}
}

func TestClearPlayerFromCollegeLineupsClearsOnlyThatPlayer(t *testing.T) {
	// The Chicago State case: player 14315 is the third-string F and nowhere else.
	lineups := []CollegeLineup{
		collegeLineupFor("G", 1, 2, 3),
		collegeLineupFor("F", 10, 11, 14315),
		collegeLineupFor("C", 20, 21, 22),
	}

	changed := ClearPlayerFromCollegeLineups(lineups, 14315)

	if len(changed) != 1 || changed[0].Position != "F" {
		t.Fatalf("expected only the F lineup to change, got %+v", changed)
	}
	f := lineups[1]
	if f.ThirdStringID != 0 || f.TSMinutes != 0 || f.TSInsideProportion != 0 || f.TSMidProportion != 0 || f.TSThreeProportion != 0 {
		t.Fatalf("the cleared slot and its minutes/shot allocations should be reset, got %+v", f.GameplanLineup)
	}
	if f.FirstStringID != 10 || f.FSMinutes != 20 || f.SecondStringID != 11 || f.SSMinutes != 10 {
		t.Fatalf("the other slots in that lineup must be untouched, got %+v", f.GameplanLineup)
	}
	if lineups[0].ThirdStringID != 3 || lineups[2].ThirdStringID != 22 {
		t.Fatal("lineups that did not contain the player must be untouched")
	}
	if changed[0].ThirdStringID != 0 {
		t.Fatal("the returned lineup should reflect the cleared slot so it can be saved")
	}
}

func TestClearPlayerFromCollegeLineupsHandlesPlayerInSeveralLineups(t *testing.T) {
	lineups := []CollegeLineup{
		collegeLineupFor("F", 7, 8, 9),
		collegeLineupFor("C", 5, 7, 6),
		collegeLineupFor("G", 1, 2, 3),
	}
	changed := ClearPlayerFromCollegeLineups(lineups, 7)
	if len(changed) != 2 {
		t.Fatalf("expected both lineups that named player 7 to be returned, got %d", len(changed))
	}
	if lineups[0].FirstStringID != 0 || lineups[1].SecondStringID != 0 {
		t.Fatal("player 7 should be cleared from both lineups")
	}
	if lineups[0].SecondStringID != 8 || lineups[1].FirstStringID != 5 {
		t.Fatal("other players must stay")
	}
}

func TestClearPlayerFromCollegeLineupsIgnoresUnknownPlayerAndZeroID(t *testing.T) {
	// Empty slots are stored as 0; asking to clear player 0 must not "change" them.
	lineups := []CollegeLineup{collegeLineupFor("C", 10, 0, 0), collegeLineupFor("F", 20, 21, 22)}

	if changed := ClearPlayerFromCollegeLineups(lineups, 999); len(changed) != 0 {
		t.Fatalf("a player who is in no lineup should change nothing, got %+v", changed)
	}
	if changed := ClearPlayerFromCollegeLineups(lineups, 0); len(changed) != 0 {
		t.Fatalf("player ID 0 means an empty slot and must change nothing, got %+v", changed)
	}
	if lineups[0].FirstStringID != 10 || lineups[0].FSMinutes != 20 {
		t.Fatal("lineups must be unchanged")
	}
}

func TestClearPlayerFromCollegeLineupsWithNoLineups(t *testing.T) {
	if changed := ClearPlayerFromCollegeLineups(nil, 5); len(changed) != 0 {
		t.Fatalf("expected no changes for no lineups, got %+v", changed)
	}
}
