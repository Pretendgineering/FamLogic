# A new trip is private to its maker and the travelers

Status: Proposed (the profiles thread, 23 December 2026; not yet seen by Taylor)

Spec 06S says publishing to a wider group needs a deliberate action, and that a guest or traveler must not gain private documents by joining. So a new trip is readable only by its maker and the group members they name as travelers; its stops follow it. Sharing with the whole group is a separate step with a confirmation, and can be undone by limiting it to the travelers again. People outside the group are listed by name only and see nothing.

Permission area `trips` presets (also Proposed): adults plan trips and edit shared ones; teenagers plan their own; older children and grandparents view trips they are on; younger children and friends see nothing. A person can only ever see a trip they are on or one shared with everyone, whatever the preset says.

Easy to change: the presets are one file, `contracts/capabilities/areas/trips.yaml`.
