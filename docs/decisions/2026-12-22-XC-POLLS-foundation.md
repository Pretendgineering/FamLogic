# Shared polls: one service, hosts supply the audience (Proposed)

Date: 22 December 2026. Status: **Proposed** (engineering choices under XC-POLLS; the spec gives behaviour, not storage or grants).

- **One service.** `polls` is its own package and API. A poll hangs off a **host record** (a board, Feed post, event, meal, meeting; chat later) and follows that host's audience through the same rule that notices follow boards. Someone who cannot read the host cannot see, list or vote in the poll. If a host's audience changes, the host module calls `records.AlignAudience` for its polls, as boards do for notices.
- **Votes are stored apart** from the sealed poll record, one row per voter, so many people can vote at once without editing the record. Option ids are random, so a row says nothing without the poll.
- **Anonymous polls** store a one-way hash of the poll's own salt and the voter's membership id instead of the membership id. No call returns a voter list for an anonymous poll, to admins or anyone else; the voter still sees and can change their own vote. (Someone with the database and the unsealed poll could recompute the hashes; that is the same trust as any record the server can read, and is stated here rather than hidden.)
- **Results default to "after you vote".** Choices are always, after you vote (or it closes) and only after it closes. Single choice by default; multiple choice is a setting.
- **Grants (polls area).** Adults and teenagers make polls; every preset that can see a poll may vote, young children included, because the dinner poll is for the family; only a poll's maker, or someone with edit on polls, closes it by hand. Presets copy the Bulletin Board where the spec is silent. Easy to change in `contracts/capabilities/areas/polls.yaml`.
- **Limits:** question 200 characters, 2 to 20 options of up to 100 characters, no duplicate options (any letter case).
- **Not built yet:** closing notification, sending a result to Meal Planner or Calendar, participation requests, and each host's screen.
