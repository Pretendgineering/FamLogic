-- Which calendar layers a member has hidden (spec 06P). Kept per membership so
-- the choice follows the person to every device. Hiding a layer changes only
-- what is drawn, never who may see an event.
CREATE TABLE calendar_layers_hidden (
    membership_id TEXT NOT NULL,
    calendar_id   TEXT NOT NULL,
    PRIMARY KEY (membership_id, calendar_id)
) STRICT, WITHOUT ROWID;
