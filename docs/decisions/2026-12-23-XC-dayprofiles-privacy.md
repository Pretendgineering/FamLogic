# Day Profiles: who can see and who can set (Coordinator's choice, Proposed)

Date: 23 December 2026. Status: **Proposed**. The cautious defaults below were asked for by the project coordinator on 23 December 2026, not decided by Taylor. Taylor can change them. The spec (XC-DAYPROFILES) names the kinds of day and what reads them; it does not say who may see a person's profile or set one for someone else.

- **Everyone is a role setting.** The capability area `dayprofiles` has the actions `view`, `create_shared` (make a kind of day), `edit_shared`, `edit_own` (set my own days), `assign` (set days for other people and the group) and `manage_area`. Presets only combine these; nothing is tied to a role name.
- **Defaults.** Adults: view, make and edit kinds, edit own, assign. Teenagers, older children, younger children and grandparents: view only, so they cannot set a day for themselves or anyone else until a group admin gives them `edit_own`. Presets never grant `manage_area`.
- **What a person may see.** The list of kinds of day (their names and colours) is visible to everyone who can view the area. What is set for a person (which kind, on which days, and any reason) is visible to that person and to people with `assign`. Nobody else sees it, so a name like Sick Day or Custody Day stays private to the person and the people allowed to set days.
- **Shared screens see nothing.** No Family Display, page or tile is shown a day profile or its name until the owner decides otherwise.
- **Setting for someone else needs `assign`**; setting for myself needs `edit_own`. Taking a setting away needs the same permission as making it.
- **Retiring a kind of day** stops every setting that uses it from applying; nothing else is deleted.
- **Not built:** a free-text reason on a setting, and reading profiles from other modules. Both wait for the pieces that need them.
