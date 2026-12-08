# Achievements

This document goes over the proposed achievement system for SimSN. Achievements are accolades that can be earned for users during their career and time at SimSN. It's to indicate what they've achieved from victories in games to participation in forums and chat.

## Achievement Structure

```
export interface Achievement {
id: string;
userId: string;
createdAt: Timestamp;
title: string;
league: string;
teamId: number;
seasonId: number;
description: string;
achievementTypeID: number;
oneTime: boolean;
}
```

This is the proposed structure for the Achievement interface that each achievement document will appear as. There is also a CSV in the /TechDocs directory which includes a full list of all the current achievements.

## Earning Achievements

Some achievements can be earned through using the site and through simulation results. For some achievements that can be earned through specific actions like revoking a scholarship, creating a custom croot, and posting on the forums. Because of this, I think it's important that a reusable function be built where we can intake the achievement type and earn it to the specific user as is.

### Regarding AI teams

Teams that are not owned by a coach cannot earn an achievement. Any team that has the following coach cannot earn an achievement: "", "AI", "ai". Any username that is "", or "AI", or "ai" cannot earn an achievement either.

### League Specific Achievements

Some of these achievements will be attained after specific merits such as playing specific opponents or making it to certain milestones in the post season. For these achievements, we will need to create a reusable function in golang. Don't worry about that, I will likely copy+paste this file into the respective code repository for exactly that.

### Confirming that users cannot earn the same achievement twice.

We will need to keep record of all of the different types of achievements that can be achieved within a json file within the \_constants directory. the achievements listed here will be by achievementTypeID, and will indicate how often the achievement can be aquired. Additionally, the `oneTime` property can be used to indicate whether an achievement can be earned or repeated.

So, basically, if an achievement has `oneTime` === true, or has a seasonId > 0, there cannot be a repeated earned achievement.

### Where we can see achievements

Achievements can be viewed on the profile page. There's an existing part of the profile page right now specifically for achievements. A user's achievements can be viewed in that section specifically. Additionally, a user vieweing their own profile can select whether an achievement they have earned can be shown/hidden on the profile page. Additionally, users can select up to 3 achievements they want to have shown next to their username on forum posts. Pretty cool, huh?

## Current Go implementation

Achievement types are embedded from `data/achievementTypesList.json`. The Firebase
award service writes to `users/{uid}/achievements/{id}` using create-only writes.
One-time IDs are the type ID; seasonal IDs are `typeID-seasonID`. Duplicate
calls do not overwrite existing awards. Repeatable awards without a season
require an event ID, whose hash is used in the document ID. Batch calls validate all inputs first,
then write each award individually; on an error, retrying is safe.

College game processing awards national and conference tournament champions,
invitational winners, Sweet 16, Elite 8 and Final Four participants, Toilet Bowl
participants, 100-point margins and wins over TuscanSota. The coach recorded on
the game receives the award; empty and AI snapshots are skipped. Week zero is
preseason and is excluded.

SimCBB Journeyman (50) counts distinct teams in completed-season standings
bearing the same coach name. This is a proxy and does not prove a full-season
tenure. No Place Like Home (61) requires at least one home and one away game,
all home wins, all away losses and the same human coach in every non-neutral
regular-season game. Unfinished games disqualify the team. Both are checked at
the regular-season boundary and in the historical backfill.

The #1 team in a saved weekly poll earns achievement 66 for its human coach.
Custom recruit creation awards achievement 94 to the specified human user.
The live SimNBA championship award goes to the human owner, GM, coach and
assistant when the non-international finals are clinched.

The lottery winner (41) is awarded to the human staff of the team holding the
first overall pick when the lottery is run, including traded picks. Development-U
(35) is awarded when a top-ten college draftee is exported, using the college
standings coach and season immediately preceding the draft. Standings coaches
are a season-level proxy and can change during a season. Revoking an existing
scholarship awards 106 to the school's human coach. These events are not
historically backfilled.

Awards create idempotent system notifications. Failures are logged without
stopping simulation. `ImportPreviousAchievementsForAllUsers` can retry supported
college game and season awards for previous seasons; it does not run
automatically, excludes the current season and returns processing errors. It
does not infer historical professional staff from the current roster. Poll and
custom recruit awards are not backfilled.

Regular-season conference champion backfill groups teams by their standings
conference for that season and uses the standings conference name for the
award. Conference ID 14 is excluded from season 3 onward as independents.

## Basketball achievements not yet implemented

### SimCBB

- **12 - Regular Season Champion:** Win the conference regular season.
- **38 - Top of the Class:** Recruit a top 25 team.
- **56 - SimCBB Rebuilder:** Make the playoffs after missing them for at least three seasons.
- **75 - SimCBB Coach of the Year:** Win coach of the year honors.
- **83 - Flyer-Miles-Earner:** Face Guam on its home court.
- **85 - To the Bananadome!:** Face American Samoa on its home court.
- **118 - For the Lore:** Coach a school that is not actually a Division I basketball school.

### SimNBA

- **31 - NBA Elite:** Have a player with 45+ overall on the roster.
- **51 - SimNBA Journeyman:** Participate in at least five front offices for at least a full season each.
- **57 - SimNBA Rebuilder:** Make the playoffs after missing them for at least three seasons.
- **76 - SimNBA Coach of the Year:** Win coach of the year honors.
- **121 - Worth the Supermax:** Sign or extend a player qualified for a Supermax contract.
- **129 - Debts to Pay:** Cut a player with at least $30 million remaining on their contract.
